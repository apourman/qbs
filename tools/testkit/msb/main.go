// Command msb stands in for microsandbox's in tests: it takes the arguments that qbs gives it,
// and a sandbox is a folder below $MSB_HOME/boxes. What runs in one runs on this computer, in
// that folder, so only a test's own commands may.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/apourman/qbs/tools/testkit/machine"
)

type box struct {
	Name    string
	Running bool
	Memory  int
	Disk    int
	// Folders maps a path inside to the one here.
	Folders map[string]string
}

var boxes = filepath.Join(os.Getenv("MSB_HOME"), "boxes")

func fail(why string) {
	fmt.Fprintln(os.Stderr, "error: "+why)
	os.Exit(1)
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func load(name string) box {
	b, there := find(name)
	if !there {
		fail("sandbox not found: " + name)
	}
	return b
}

func find(name string) (b box, there bool) {
	data, err := os.ReadFile(filepath.Join(boxes, name, "box.json"))
	if err != nil {
		return b, false
	}
	check(json.Unmarshal(data, &b))
	return b, true
}

func (b box) save() {
	data, _ := json.Marshal(b)
	next := filepath.Join(boxes, b.Name, "box.json.new")
	check(errors.Join(os.WriteFile(next, data, 0o600), os.Rename(next, filepath.Join(boxes, b.Name, "box.json"))))
}

func gigabytes(text string) int {
	n, err := strconv.Atoi(strings.TrimSuffix(text, "G"))
	check(err)
	return n
}

func main() {
	command, args := os.Args[1], os.Args[2:]
	flag := func(name string) string {
		if i := slices.Index(args, name); i >= 0 {
			return args[i+1]
		}
		return ""
	}
	switch command {
	case "list":
		listed := []map[string]string{}
		entries, _ := os.ReadDir(boxes)
		for _, entry := range entries {
			b, there := find(entry.Name())
			if !there {
				continue // another msb is making or removing it just now
			}
			status := "Stopped"
			if b.Running {
				status = "Running"
			}
			listed = append(listed, map[string]string{"name": entry.Name(), "status": status})
		}
		check(json.NewEncoder(os.Stdout).Encode(listed))
	case "inspect":
		fmt.Printf(`{"config":{"resources":{"memory_mib":%d}}}`, load(args[len(args)-1]).Memory*1024)
	case "create":
		b := box{Name: flag("--name"), Running: true, Memory: gigabytes(flag("--memory")), Disk: gigabytes(flag("--root-disk")), Folders: map[string]string{}}
		for i, arg := range args {
			if arg == "--mount-dir" {
				// A path on Windows has a colon of its own, so the one inside is found from the end.
				parts := strings.Split(args[i+1], ":")
				b.Folders[parts[len(parts)-2]] = strings.Join(parts[:len(parts)-2], ":")
			}
		}
		check(os.MkdirAll(filepath.Join(boxes, b.Name, "home"), 0o700))
		b.save()
	case "start", "stop":
		// A real one takes a moment to stop: here for as long as a test keeps this file.
		for command == "stop" {
			if _, err := os.Stat(filepath.Join(os.Getenv("MSB_HOME"), "slow-stop")); err != nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		b := load(args[len(args)-1])
		b.Running = command == "start"
		b.save()
	case "modify":
		b := load(args[0])
		if memory := flag("--memory"); memory != "" {
			b.Memory = gigabytes(memory)
		}
		if disk := flag("--root-disk"); disk != "" {
			if gigabytes(disk) <= b.Disk {
				fail("only grow is supported")
			}
			b.Disk = gigabytes(disk)
		}
		b.save()
	case "remove":
		load(args[len(args)-1])
		check(os.RemoveAll(filepath.Join(boxes, args[len(args)-1])))
	case "exec":
		machine.EndWithMe() // as what runs in a sandbox does when qbs ends msb
		run(args)
	default:
		fail("unexpected: msb " + command)
	}
}

func run(args []string) {
	split := slices.Index(args, "--")
	b := load(args[split-1])
	if !b.Running {
		fail("sandbox is not running: " + b.Name)
	}
	home := filepath.Join(boxes, b.Name, "home")
	here := func(text string) string {
		for inside, folder := range b.Folders {
			text = strings.ReplaceAll(text, inside, filepath.ToSlash(folder))
		}
		return strings.ReplaceAll(text, "/home/worker", filepath.ToSlash(home))
	}
	command := args[split+1:]
	for i := range command {
		command[i] = here(command[i])
	}
	// The stand-in for claude is beside this program, with a sudo that asks for nothing.
	beside, err := os.Executable()
	check(err)
	check(os.Setenv("PATH", filepath.Dir(beside)+string(os.PathListSeparator)+os.Getenv("PATH")))
	path, err := exec.LookPath(command[0])
	check(err)
	cmd := exec.Command(path, command[1:]...)
	cmd.Dir, cmd.Env = home, append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "GIT_CONFIG_GLOBAL="+filepath.Join(home, ".gitconfig"))
	for i, arg := range args[:split] {
		switch arg {
		case "--env":
			cmd.Env = append(cmd.Env, here(args[i+1]))
		case "--workdir":
			cmd.Dir = here(args[i+1])
		}
	}
	if !slices.Contains(args[:split], "--no-stdin") {
		cmd.Stdin = os.Stdin
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if ended, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(max(ended.ExitCode(), 1))
		}
		fail(err.Error())
	}
}
