package data

import (
	"context"
	"log"
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// Calls implements lanes.Calls for the chats that this process has open.
type Calls struct {
	// Run opens the chat of project and returns when it is closed. rung says that there is
	// something to hear. It is set before the first call.
	Run func(ctx context.Context, project lanes.Project, rung <-chan struct{}) error
	mu  sync.Mutex
	on  map[lanes.Project]*call
}

type call struct {
	stop  context.CancelFunc
	rung  chan struct{}
	ended chan struct{}
	now   lanes.Now
}

// Wake implements lanes.Calls.
func (c *Calls) Wake(project lanes.Project) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if its := c.on[project]; its != nil {
		ring(its.rung)
		return
	}
	if c.on == nil {
		c.on = map[lanes.Project]*call{}
	}
	ctx, stop := context.WithCancel(context.Background())
	its := &call{stop, make(chan struct{}, 1), make(chan struct{}), lanes.Now{Open: true, Busy: true}}
	c.on[project] = its
	go func() {
		defer close(its.ended)
		defer stop()
		for {
			if err := c.Run(ctx, project, its.rung); err != nil {
				log.Print("a chat: ", err)
			}
			if c.leaves(ctx, project, its) {
				return
			}
		}
	}()
}

// leaves closes the call, unless it was rung since it stopped listening.
func (c *Calls) leaves(ctx context.Context, project lanes.Project, its *call) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-its.rung:
		if ctx.Err() == nil {
			its.now = lanes.Now{Open: true, Busy: true}
			return false
		}
	default:
	}
	delete(c.on, project)
	return true
}

// ring leaves word where nobody listens at the moment.
func ring(bell chan struct{}) {
	select {
	case bell <- struct{}{}:
	default: // there is word already
	}
}

// Show implements lanes.Calls.
func (c *Calls) Show(project lanes.Project, now lanes.Now) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if its := c.on[project]; its != nil {
		its.now = now
	}
}

// Now implements lanes.Calls.
func (c *Calls) Now(project lanes.Project) lanes.Now {
	c.mu.Lock()
	defer c.mu.Unlock()
	if its := c.on[project]; its != nil {
		return its.now
	}
	return lanes.Now{}
}

// Busy implements lanes.Calls.
func (c *Calls) Busy() (busy int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, its := range c.on {
		if its.now.Busy {
			busy++
		}
	}
	return busy
}

// End implements lanes.Calls.
func (c *Calls) End(project lanes.Project) {
	c.mu.Lock()
	var these []*call
	for at, its := range c.on {
		if (project == lanes.Project{} || at == project) {
			its.stop()
			these = append(these, its)
		}
	}
	c.mu.Unlock()
	for _, its := range these {
		<-its.ended
	}
}
