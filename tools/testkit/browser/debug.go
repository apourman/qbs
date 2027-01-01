package browser

// [DEBUG-hang] throwaway

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type debug struct {
	dir   string
	n     int
	mu    sync.Mutex
	log   strings.Builder
	due   map[int]string
	asked int
	began time.Time
}

var debugNow atomic.Pointer[debug]
var debugRuns atomic.Int64

func debugStart(t *testing.T) *debug {
	root := os.Getenv("QBS_DEBUG_HANG")
	if root == "" {
		debugNow.Store(nil)
		return nil
	}
	d := &debug{dir: filepath.Join(root, fmt.Sprintf("%s-%d-%d", strings.ReplaceAll(t.Name(), "/", "_"), os.Getpid(), debugRuns.Add(1))), due: map[int]string{}, began: time.Now()}
	_ = os.MkdirAll(d.dir, 0o755)
	debugNow.Store(d)
	return d
}

func (d *debug) ask(r *http.Request) func() {
	if d == nil {
		return func() {}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked++
	n := d.asked
	what := fmt.Sprintf("#%d %s %s from %s", n, r.Method, r.URL, r.RemoteAddr)
	d.due[n] = what
	fmt.Fprintf(&d.log, "%8.3f > %s\n", time.Since(d.began).Seconds(), what)
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		delete(d.due, n)
		fmt.Fprintf(&d.log, "%8.3f < #%d %v\n", time.Since(d.began).Seconds(), n, r.Context().Err())
	}
}

func (d *debug) flags() []string {
	if d == nil {
		return nil
	}
	return []string{"--log-net-log=" + filepath.Join(d.dir, "net.json"), "--net-log-capture-mode=Everything"}
}

// watch writes down all there is to know when the browser runs for 40 s.
func (d *debug) watch(cmd *exec.Cmd) func() {
	if d == nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-done:
			return
		case <-time.After(40 * time.Second):
		}
		for round := range 2 {
			d.write(cmd, round)
			time.Sleep(5 * time.Second)
		}
		// Last, as it ends them: what every qbs of this test does.
		for _, pid := range below(os.Getpid()) {
			line, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
			if args := strings.Split(string(line), "\x00"); filepath.Base(args[0]) == "qbs" {
				_ = syscall.Kill(pid, syscall.SIGQUIT)
			}
		}
		time.Sleep(2 * time.Second)
		_ = syscall.Kill(cmd.Process.Pid, syscall.SIGTERM)
	}()
	return func() {
		close(done)
		if time.Since(d.began) < 40*time.Second {
			_ = os.RemoveAll(d.dir)
		}
	}
}

func (d *debug) write(cmd *exec.Cmd, round int) {
	d.mu.Lock()
	said := fmt.Sprintf("at %.3f s, due: %v\n%s", time.Since(d.began).Seconds(), d.due, d.log.String())
	d.mu.Unlock()
	_ = os.WriteFile(filepath.Join(d.dir, fmt.Sprintf("requests-%d.txt", round)), []byte(said), 0o644)
	var b strings.Builder
	sockets, _ := exec.Command("ss", "-tnpo").Output()
	b.Write(sockets)
	for _, pid := range below(os.Getpid()) {
		line, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		fmt.Fprintf(&b, "\n== %d %s\n", pid, strings.ReplaceAll(string(line), "\x00", " "))
		tasks, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*", pid))
		for _, task := range tasks {
			name, _ := os.ReadFile(task + "/comm")
			wait, _ := os.ReadFile(task + "/wchan")
			stat, _ := os.ReadFile(task + "/stat")
			after := string(stat)
			if i := strings.LastIndex(after, ")"); i >= 0 {
				after = after[i+2:]
			}
			f := strings.Fields(after)
			if len(f) > 12 {
				fmt.Fprintf(&b, "  %s %s %s %s utime=%s stime=%s\n", filepath.Base(task), strings.TrimSpace(string(name)), f[0], wait, f[11], f[12])
			}
		}
	}
	_ = os.WriteFile(filepath.Join(d.dir, fmt.Sprintf("processes-%d.txt", round)), []byte(b.String()), 0o644)
}

// below are the processes that pid started, and theirs.
func below(pid int) []int {
	var all []int
	tasks, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", pid))
	for _, file := range tasks {
		data, _ := os.ReadFile(file)
		for _, field := range strings.Fields(string(data)) {
			if child, err := strconv.Atoi(field); err == nil {
				all = append(append(all, child), below(child)...)
			}
		}
	}
	return all
}
