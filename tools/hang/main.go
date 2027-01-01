// Command hang plays recorded answers to a browser, with no qbs. [DEBUG-hang] throwaway
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed answers.jsonl
var answers []byte

type heard struct {
	Key, Type, Body string
	Status, Millis  int
}

var (
	chrome  = flag.String("chrome", "", "")
	mode    = flag.String("mode", "virtual", "virtual or real")
	side    = flag.Int("side", 6, "how many at once")
	minutes = flag.Int("minutes", 8, "")
	extra   = flag.String("flags", "", "more flags for the browser")
	edit    = flag.String("edit", "", "noscroll, notimer or nofetch: what the chat leaves out")
	shown   atomic.Int64
)

var edits = map[string][3]string{
	"noscroll": {"/chat.js", "log.scrollTop = log.scrollHeight;", "void 0;"},
	"noanim":   {"/chat.js", `<p class="note at">`, `<p class="note">`},
	"loop":     {"/drive", "await open();\n\ttry {", "for (let k = 0; k < 40; k++) { await open();\n\ttry {"},
	"loopend":  {"/drive", "$('.ct')?.textContent); } };", "$('.ct')?.textContent); } } };"},
}

func main() {
	flag.Parse()
	all := map[string][]heard{}
	lines := bufio.NewScanner(bytes.NewReader(answers))
	lines.Buffer(nil, 1<<22)
	for lines.Scan() {
		var h heard
		if err := json.Unmarshal(lines.Bytes(), &h); err != nil {
			panic(err)
		}
		all[h.Key] = append(all[h.Key], h)
	}
	end := time.Now().Add(time.Duration(*minutes) * time.Minute)
	var ran, hung, odd atomic.Int64
	var wg sync.WaitGroup
	for range *side {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for first := true; first || time.Now().Before(end); first = false {
				ran.Add(1)
				switch once(all) {
				case "hung":
					hung.Add(1)
				case "odd":
					odd.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	fmt.Printf("RESULT mode=%s edit=%s flags=%q ran=%d hung=%d odd=%d\n", *mode, *edit, *extra, ran.Load(), hung.Load(), odd.Load())
}

func once(all map[string][]heard) string {
	var mu sync.Mutex
	asked := map[string]int{}
	var log strings.Builder
	began, last, due := time.Now(), time.Now(), 0
	done := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.RequestURI()
		mu.Lock()
		n := asked[key]
		asked[key]++
		due++
		last = time.Now()
		fmt.Fprintf(&log, "%.3f > %s\n", time.Since(began).Seconds(), key)
		mu.Unlock()
		defer func() {
			mu.Lock()
			due--
			fmt.Fprintf(&log, "%.3f < %s\n", time.Since(began).Seconds(), key)
			mu.Unlock()
		}()
		switch {
		case r.URL.Path == "/tick":
			time.Sleep(20 * time.Millisecond)
			fmt.Fprint(w, time.Since(began).Milliseconds())
			return
		case r.URL.Path == "/done":
			once.Do(func() { close(done) })
			return
		}
		these := all[key]
		if len(these) == 0 {
			http.NotFound(w, r)
			return
		}
		h := these[min(n, len(these)-1)]
		if r.URL.Path == "/drive" {
			// It says that it is done, which a browser with the real clock does not by ending.
			h.Body = strings.Replace(h.Body, "dbg('script done');", "dbg('script done'); fetch('/done');", 1)
		}
		for _, name := range strings.Split(*edit, ",") {
			if e, is := edits[name]; is && e[0] == r.URL.Path {
				if !strings.Contains(h.Body, e[1]) {
					panic(name)
				}
				h.Body = strings.Replace(h.Body, e[1], e[2], 1)
			}
		}
		if key == "GET /api/lanes/harbor" {
			time.Sleep(time.Duration(10+rand.IntN(40)) * time.Millisecond)
		} else {
			time.Sleep(time.Duration(h.Millis) * time.Millisecond)
		}
		w.Header().Set("content-type", h.Type)
		w.WriteHeader(h.Status)
		_, _ = w.Write([]byte(h.Body))
	}))
	defer srv.Close()
	home, _ := os.MkdirTemp("", "hang-")
	defer os.RemoveAll(home)
	args := append([]string{"--disable-gpu", "--no-sandbox", "--enable-logging=stderr", "--user-data-dir=" + home}, strings.Fields(*extra)...)
	if *mode == "virtual" {
		args = append(args, "--dump-dom", "--virtual-time-budget=60000")
	} else {
		args = append(args, "--remote-debugging-port=0")
	}
	cmd := exec.Command(*chrome, append(args, srv.URL+"/drive")...)
	var said bytes.Buffer
	cmd.Stderr = &said
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	kill := func() { _ = cmd.Process.Kill(); <-ended }
	finished := false
	for {
		select {
		case <-done:
			finished, done = true, nil
			if *mode == "real" {
				kill()
				return "ok"
			}
		case <-ended:
			if !finished {
				return "odd"
			}
			return "ok"
		case <-time.After(time.Second):
			mu.Lock()
			quiet, owed, tail := time.Since(last), due, log.String()
			mu.Unlock()
			if quiet > 12*time.Second && owed == 0 {
				kill()
				if shown.Add(1) <= 12 {
					i := strings.Index(tail, "after=0")
					fmt.Printf("HUNG script done=%v, nothing due, quiet %.0f s\n%s\n", finished, quiet.Seconds(), tail[max(i-10, 0):])
					for _, line := range strings.Split(said.String(), "\n") {
						if strings.Contains(line, "DEBUG-hang") {
							fmt.Println(line)
						}
					}
				}
				return "hung"
			}
		}
	}
}
