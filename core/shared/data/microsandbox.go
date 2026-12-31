package data

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Microsandbox implements domain.Sandboxes with the command of microsandbox, msb. All it
// keeps is in Dir, so it knows nothing of another microsandbox of the user's.
type Microsandbox struct{ Dir string }

// InUse is what new sandboxes are made with. Setting up writes it last, so it always names
// something that was tried.
type InUse struct {
	// Program is the folder in Dir that holds msb.
	Program string `json:"program"`
	// Image is the snapshot that new sandboxes start from.
	Image string `json:"image"`
}

func (m Microsandbox) inUse() string { return filepath.Join(m.Dir, "in-use.json") }

// InUse reads it, or fails with domain.ErrNotSetUp.
func (m Microsandbox) InUse() (InUse, error) {
	data, err := os.ReadFile(m.inUse())
	if errors.Is(err, fs.ErrNotExist) {
		return InUse{}, shared.ErrNotSetUp
	}
	var file InUse
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	if err == nil && (file.Image == "" || !filepath.IsLocal(file.Program)) {
		err = errors.New("it names no program and image")
	}
	if err != nil {
		return InUse{}, fmt.Errorf("qbs cannot read %s: %w", m.inUse(), err)
	}
	return file, nil
}

// Use has new sandboxes made with use from now on.
func (m Microsandbox) Use(use InUse) error {
	data, err := json.Marshal(use)
	if err != nil {
		return err
	}
	next := m.inUse() + ".new"
	if err := os.WriteFile(next, data, 0o600); err != nil {
		return err
	}
	return os.Rename(next, m.inUse())
}

// Command is msb of the folder program with args. It gets no setting of another microsandbox
// that is in the environment.
func (m Microsandbox) Command(ctx context.Context, program string, args ...string) *exec.Cmd {
	name := "msb"
	if runtime.GOOS == "windows" {
		name = "msb.exe"
	}
	cmd := exec.CommandContext(ctx, filepath.Join(m.Dir, program, "bin", name), args...)
	for _, setting := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(setting), "MSB_") {
			cmd.Env = append(cmd.Env, setting)
		}
	}
	cmd.Env = append(cmd.Env, "MSB_HOME="+m.Dir, "MSB_CONFIG_PATH="+filepath.Join(m.Dir, "config.json"))
	cmd.WaitDelay = 5 * time.Second
	hide(cmd)
	return cmd
}

// Do runs msb of the folder program with args and returns what it prints.
func (m Microsandbox) Do(ctx context.Context, program string, args ...string) (string, error) {
	cmd := m.Command(ctx, program, args...)
	var said, wrong bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &wrong
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if _, ended := errors.AsType[*exec.ExitError](err); ended {
		return "", errors.New(reason(wrong.String()))
	}
	return said.String(), err
}

// reason is the part of what msb says that tells what went wrong.
func reason(said string) string {
	for line := range strings.Lines(said) {
		if why, ok := strings.CutPrefix(strings.TrimSpace(line), "error: "); ok {
			return why
		}
	}
	if said = strings.TrimSpace(said); said == "" {
		return "no reason was given"
	}
	return said[max(0, len(said)-300):]
}

// with runs msb of the program in use.
func (m Microsandbox) with(ctx context.Context, args ...string) (string, error) {
	use, err := m.InUse()
	if err != nil {
		return "", err
	}
	return m.Do(ctx, use.Program, args...)
}

// Worker is the user inside, with the number that files of shared folders belong to.
const Worker, workerIDs = "worker", "uid=1000,gid=1000"

// Start makes the sandbox from the image in use.
func (m Microsandbox) Start(ctx context.Context, sandbox shared.Sandbox) error {
	use, err := m.InUse()
	if err != nil {
		return err
	}
	return m.StartWith(ctx, use, sandbox)
}

// StartWith makes the sandbox with use. Only Counted knows which folders are closed.
func (m Microsandbox) StartWith(ctx context.Context, use InUse, sandbox shared.Sandbox) error {
	if refusal := sandbox.Refusal(); refusal != "" {
		return errors.New(refusal)
	}
	made, err := m.ListWith(ctx, use.Program)
	if err != nil {
		return err
	}
	for _, other := range made {
		if other.Name == sandbox.Name {
			return fmt.Errorf("there is a sandbox called %s already", sandbox.Name)
		}
	}
	gb := func(size int) string { return strconv.Itoa(size) + "G" }
	args := []string{"create", "--quiet", "--name", sandbox.Name,
		"--cpus", strconv.Itoa(min(4, runtime.NumCPU())), "--memory", gb(sandbox.Size.Memory), "--max-memory", gb(sandbox.Size.MostMemory), "--root-disk", gb(sandbox.Size.Disk)}
	if args, err = apart(args); err != nil {
		return err
	}
	for _, folder := range sandbox.Folders {
		may := "ro"
		if folder.Write {
			may = "rw"
		}
		args = append(args, "--mount-dir", folder.Here+":"+folder.Inside+":"+may+","+workerIDs)
	}
	for _, disk := range sandbox.Disks {
		if err := m.makeDisk(ctx, use.Program, disk); err != nil {
			return fmt.Errorf("make the disk %s: %w", disk.Here, err)
		}
		args = append(args, "--mount-disk", disk.Here+":"+disk.Inside+":format=raw,fstype=ext4")
	}
	for _, port := range sandbox.Ports {
		args = append(args, "--port", fmt.Sprintf("%s:%d:%d", cmp.Or(port.At, "127.0.0.1"), port.Here, port.Inside))
	}
	if sandbox.Image == "" {
		args = append(args, "--from-snapshot", use.Image, "--user", Worker, "--workdir", "/home/"+Worker)
	} else {
		args = append(args, sandbox.Image)
	}
	if _, err := m.Do(ctx, use.Program, args...); err != nil {
		// What is left of it would keep its name and disk. ctx may be what ended it.
		_ = m.RemoveWith(context.WithoutCancel(ctx), use.Program, sandbox.Name)
		return fmt.Errorf("the sandbox %s did not start: %w", sandbox.Name, err)
	}
	return nil
}

// makeDisk makes disk unless it is there. msb makes disks only in its own folder, which goes
// with the sandboxes, so it is moved from there.
func (m Microsandbox) makeDisk(ctx context.Context, program string, disk shared.SandboxDisk) error {
	if _, err := os.Stat(disk.Here); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	name := "new-" + strings.ToLower(rand.Text())
	if _, err := m.Do(ctx, program, "volume", "create", "--quiet", "--kind", "disk", "--size", strconv.Itoa(disk.GB)+"G", name); err != nil {
		return err
	}
	defer func() { _, _ = m.Do(context.WithoutCancel(ctx), program, "volume", "remove", "--quiet", name) }()
	return os.Rename(filepath.Join(m.Dir, "volumes", name, "disk.raw"), disk.Here)
}

// apart adds to args that a sandbox reaches the public internet and nothing near this
// computer. Private addresses are never public. A network can also have public ones, as most
// with IPv6 do, so those this computer is in are named too.
func apart(args []string) ([]string, error) {
	args = append(args, "--net", "public")
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("qbs cannot tell which networks this computer is in: %w", err)
	}
	for _, address := range addresses {
		in, ok := address.(*net.IPNet)
		if !ok || !in.IP.IsGlobalUnicast() || in.IP.IsPrivate() {
			continue
		}
		if size, _ := in.Mask.Size(); size == 0 {
			continue // a tunnel that everything goes through is not a network of its own
		}
		near := (&net.IPNet{IP: in.IP.Mask(in.Mask), Mask: in.Mask}).String()
		if in.IP.To4() == nil {
			near = "[" + near + "]"
		}
		args = append(args, "--net-rule", "deny@"+near)
	}
	return args, nil
}

// Resume starts one that was stopped.
func (m Microsandbox) Resume(ctx context.Context, name string) error {
	_, err := m.with(ctx, "start", "--quiet", name)
	return err
}

// Stop shuts one down. One that does not end in time is ended.
func (m Microsandbox) Stop(ctx context.Context, name string) error {
	if _, err := m.with(ctx, "stop", "--quiet", "--timeout", "10", name); err == nil || ctx.Err() != nil {
		return err
	}
	_, err := m.with(ctx, "stop", "--quiet", "--force", name)
	return err
}

// Remove ends one and deletes it.
func (m Microsandbox) Remove(ctx context.Context, name string) error {
	use, err := m.InUse()
	if err != nil {
		return err
	}
	return m.RemoveWith(ctx, use.Program, name)
}

// RemoveWith ends one and deletes it with msb of the folder program.
func (m Microsandbox) RemoveWith(ctx context.Context, program, name string) error {
	_, err := m.Do(ctx, program, "remove", "--quiet", "--force", name)
	return err
}

// Resize changes one that runs.
func (m Microsandbox) Resize(ctx context.Context, name string, memoryGB, diskGB int) error {
	args := []string{"modify", name}
	if memoryGB != 0 {
		args = append(args, "--memory", strconv.Itoa(memoryGB)+"G")
	}
	if diskGB != 0 { // it refuses the size that a disk has
		args = append(args, "--root-disk", strconv.Itoa(diskGB)+"G")
	}
	_, err := m.with(ctx, args...)
	return err
}

// List asks msb. Where nothing was set up there are none.
func (m Microsandbox) List(ctx context.Context) ([]shared.MadeSandbox, error) {
	use, err := m.InUse()
	if errors.Is(err, shared.ErrNotSetUp) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m.ListWith(ctx, use.Program)
}

// Names returns the names of all, also when one of them is broken.
func (m Microsandbox) Names(ctx context.Context, program string) ([]string, error) {
	listed, err := m.listed(ctx, program)
	names := make([]string, len(listed))
	for i, one := range listed {
		names[i] = one.Name
	}
	return names, err
}

type listedSandbox struct{ Name, Status string }

func (m Microsandbox) listed(ctx context.Context, program string) (listed []listedSandbox, err error) {
	said, err := m.Do(ctx, program, "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(said), &listed); err != nil {
		return nil, fmt.Errorf("read the list of sandboxes: %w", err)
	}
	return listed, nil
}

// ListWith asks msb of the folder program.
func (m Microsandbox) ListWith(ctx context.Context, program string) ([]shared.MadeSandbox, error) {
	listed, err := m.listed(ctx, program)
	if err != nil {
		return nil, err
	}
	made := make([]shared.MadeSandbox, 0, len(listed))
	for _, one := range listed {
		said, err := m.Do(ctx, program, "inspect", "--format", "json", one.Name)
		var its struct {
			Config struct {
				Resources struct {
					MemoryMB int `json:"memory_mib"`
				}
				Mounts []struct {
					Type, Host, Guest string
					Options           struct{ ReadOnly bool }
				}
			}
		}
		if err == nil {
			err = json.Unmarshal([]byte(said), &its)
		}
		if err != nil {
			// One that was removed since it was listed is no reason to say nothing of the others.
			if now, again := m.listed(ctx, program); again == nil && !slices.ContainsFunc(now, func(other listedSandbox) bool { return other.Name == one.Name }) {
				continue
			}
			return nil, fmt.Errorf("read what the sandbox %s has: %w", one.Name, err)
		}
		// Whatever else it says, such as Starting or Paused, has its memory.
		ended := one.Status == "Stopped" || one.Status == "Crashed" || one.Status == "Created"
		found := shared.MadeSandbox{Name: one.Name, Running: !ended, MemoryMB: its.Config.Resources.MemoryMB}
		for _, mount := range its.Config.Mounts {
			if mount.Type == "Bind" {
				found.Folders = append(found.Folders, shared.SharedFolder{Here: mount.Host, Inside: mount.Guest, Write: !mount.Options.ReadOnly})
			}
		}
		made = append(made, found)
	}
	return made, nil
}

// Run runs a command.
func (m Microsandbox) Run(ctx context.Context, name string, command shared.SandboxCommand) error {
	use, err := m.InUse()
	if err != nil {
		return err
	}
	return m.RunWith(ctx, use.Program, name, command)
}

// RunWith runs a command with msb of the folder program.
func (m Microsandbox) RunWith(ctx context.Context, program, name string, command shared.SandboxCommand) error {
	args := []string{"exec", "--quiet", "--stream"} // without it nothing is heard until the end
	switch {
	case command.Terminal:
		args = []string{"exec", "--quiet", "--tty"}
	case command.In == nil:
		args = append(args, "--no-stdin")
	}
	if command.Administrator {
		args = append(args, "--user", "root")
	}
	if command.Folder != "" {
		args = append(args, "--workdir", command.Folder)
	}
	for key, value := range command.Env {
		args = append(args, "--env", key+"="+value)
	}
	cmd := m.Command(ctx, program, append(append(args, name, "--"), command.Args...)...)
	cmd.Stdout, cmd.Stderr = command.Out, command.Err
	if command.Terminal {
		cmd.Stdin, cmd.SysProcAttr = command.In, nil // hidden, it would not have the user's terminal on Windows
	} else if command.In != nil {
		// Given In itself, Run would wait for the end of it, also when the command ended long ago.
		in, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		go func() {
			_, _ = io.Copy(in, command.In)
			_ = in.Close()
		}()
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if ended, ok := errors.AsType[*exec.ExitError](err); ok {
		return shared.ExitCode(ended.ExitCode())
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil // it succeeded, and something it left still has its output
	}
	return err
}
