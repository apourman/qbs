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
	// ReadOnly are the paths inside that only say so: nothing here keeps a test from writing. What
	// runs inside finds where they are in STAND_IN_READ_ONLY.
	ReadOnly []string
}

type object = map[string]any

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
	data, err := os.ReadFile(filepath.Join(boxes, name, "box.json"))
	if err != nil {
		fail("sandbox not found: " + name)
	}
	var b box
	check(json.Unmarshal(data, &b))
	return b
}

func (b box) save() {
	data, _ := json.Marshal(b)
	next := filepath.Join(boxes, b.Name, "box.json.new")
	check(errors.Join(os.WriteFile(next, data, 0o600), os.Rename(next, filepath.Join(boxes, b.Name, "box.json"))))
}

// end ends what still runs in it, as the end of a real one does. Where this computer has no list of
// its programs, as on Windows, they end with the msb that ran them.
func (b box) end() {
	home := filepath.Join(boxes, b.Name, "home")
	running, _ := filepath.Glob("/proc/[0-9]*/cwd")
	for _, link := range running {
		if folder, err := os.Readlink(link); err != nil || folder != home && !strings.HasPrefix(folder, home+"/") {
			continue
		}
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(link)))
		if program, err := os.FindProcess(pid); err == nil {
			_ = program.Kill()
		}
	}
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
			if _, err := os.Stat(filepath.Join(boxes, entry.Name(), "box.json")); err != nil {
				continue // it is being made or removed at this moment
			}
			status := "Stopped"
			if load(entry.Name()).Running {
				status = "Running"
			}
			listed = append(listed, map[string]string{"name": entry.Name(), "status": status})
		}
		check(json.NewEncoder(os.Stdout).Encode(listed))
	case "inspect":
		b := load(args[len(args)-1])
		mounts := []object{}
		for inside, folder := range b.Folders {
			mounts = append(mounts, object{"type": "Bind", "host": folder, "guest": inside, "options": object{"readonly": slices.Contains(b.ReadOnly, inside)}})
		}
		check(json.NewEncoder(os.Stdout).Encode(object{"config": object{"resources": object{"memory_mib": b.Memory * 1024}, "mounts": mounts}}))
	case "create":
		b := box{Name: flag("--name"), Running: true, Memory: gigabytes(flag("--memory")), Disk: gigabytes(flag("--root-disk")), Folders: map[string]string{}}
		for i, arg := range args {
			if arg == "--mount-dir" {
				// A path on Windows has a colon of its own, so the one inside is found from the end.
				parts := strings.Split(args[i+1], ":")
				b.Folders[parts[len(parts)-2]] = strings.Join(parts[:len(parts)-2], ":")
				if strings.HasPrefix(parts[len(parts)-1], "ro,") {
					b.ReadOnly = append(b.ReadOnly, parts[len(parts)-2])
				}
			}
		}
		home := filepath.Join(boxes, b.Name, "home")
		check(os.MkdirAll(home, 0o700))
		// What the starting image has for every Git in it.
		check(os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[filter \"lfs\"]\n\tclean = git-lfs clean -- %f\n\tsmudge = git-lfs smudge --skip -- %f\n\trequired = true\n"), 0o600))
		for inside, folder := range b.Folders {
			// What is told where it is by a file or a program finds it there. Windows may allow no link.
			if name, in := strings.CutPrefix(inside, "/home/worker/qbs-notes/"); in {
				at := filepath.Join(home, "qbs-notes", name)
				check(os.MkdirAll(filepath.Dir(at), 0o700))
				_ = os.Symlink(folder, at)
			}
		}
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
		if command == "stop" {
			b.end()
		}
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
		load(args[len(args)-1]).end()
		check(os.RemoveAll(filepath.Join(boxes, args[len(args)-1])))
	case "volume":
		// A disk is a file, which whoever made it moves away. The one for Docker stays unused.
		folder := filepath.Join(os.Getenv("MSB_HOME"), "volumes", args[len(args)-1])
		if args[0] == "create" {
			check(os.MkdirAll(folder, 0o700))
			check(os.WriteFile(filepath.Join(folder, "disk.raw"), nil, 0o600))
		} else {
			check(os.RemoveAll(folder))
		}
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
		// The network that is set in a sandbox is not this computer's.
		text = strings.ReplaceAll(text, "/proc/sys/net/ipv4", filepath.ToSlash(home))
		return strings.ReplaceAll(text, "/home/worker", filepath.ToSlash(home))
	}
	command := args[split+1:]
	for i := range command {
		command[i] = here(command[i])
	}
	// The stand-in for claude is beside this program, with a sudo that asks for nothing.
	beside, err := os.Executable()
	check(err)
	path := []string{filepath.Dir(beside), os.Getenv("PATH")}
	if kit := b.Folders["/qbs-kit"]; kit != "" {
		path = append([]string{filepath.Join(kit, "bin")}, path...)
	}
	check(os.Setenv("PATH", strings.Join(path, string(os.PathListSeparator))))
	program, err := exec.LookPath(command[0])
	check(err)
	cmd := exec.Command(program, command[1:]...)
	cmd.Dir, cmd.Env = home, append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "GIT_CONFIG_GLOBAL="+filepath.Join(home, ".gitconfig"))
	cmd.Env = append(cmd.Env, "STAND_IN_READ_ONLY="+here(strings.Join(b.ReadOnly, string(os.PathListSeparator))))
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
