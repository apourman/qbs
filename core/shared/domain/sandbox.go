package domain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Sandboxes makes small virtual machines and runs commands in them. It knows only those
// that qbs made, by the name they got.
type Sandboxes interface {
	// Start makes a sandbox and starts it, in seconds once its image is here. It fails
	// with a NoRoom when the computer has too little memory left, and with ErrNotSetUp
	// until the user has made sandboxes ready.
	Start(ctx context.Context, sandbox Sandbox) error
	// Resume starts one that was stopped, with everything that is in it.
	Resume(ctx context.Context, name string) error
	// Stop shuts one down and keeps it. Its memory is free again, its disk is not.
	Stop(ctx context.Context, name string) error
	// Remove ends one, also while it runs, and deletes everything in it. Shared folders stay.
	Remove(ctx context.Context, name string) error
	// Resize changes the memory and the disk of one that runs, without a restart. Memory
	// goes up to the most it was started with, and a disk only grows. A 0 leaves either as it is.
	Resize(ctx context.Context, name string, memoryGB, diskGB int) error
	// List returns every sandbox there is, those that were stopped included.
	List(ctx context.Context) ([]MadeSandbox, error)
	// Run runs one command in a sandbox and waits for it. A command that ends with a code
	// other than 0 is an ExitCode. When ctx ends, the command inside ends too.
	Run(ctx context.Context, name string, command SandboxCommand) error
}

// ErrNotSetUp says that this computer has no starting image to make a sandbox from.
var ErrNotSetUp = errors.New("sandboxes are not ready on this computer; make them ready in Setup, or with qbs sandboxes setup")

// Sandbox is one to start. It gets the internet, but neither this computer nor the network
// it is in, and of this computer's files only Folders.
type Sandbox struct {
	// Name is made of small letters, digits and hyphens.
	Name string
	// Size is what it gets. The zero Size is what the user chose for every sandbox.
	Size    SandboxSize
	Folders []SharedFolder
	// Image is what it is made from: one of a registry, by its digest. "" is the starting
	// image with the agents.
	Image string
	Disks []SandboxDisk
	Ports []SandboxPort
}

// SandboxDisk is a disk of its own that stays when the sandbox goes. Only one sandbox at a
// time can have it, so a database in it is safe, which one in a SharedFolder is not.
type SandboxDisk struct {
	// Here is the whole path of the file that holds it on this computer. Start makes one that
	// is not there. Inside is the folder in the sandbox, which belongs to root at first.
	Here, Inside string
	// GB is the most that one that is made can hold. Only what is written takes space.
	GB int
}

// SandboxPort lets this computer, and no other, reach a server in the sandbox at
// port Here of At, one of its own addresses, or of 127.0.0.1 where At is "". Inside is
// the port that the server listens on, at every address.
type SandboxPort struct {
	At           string
	Here, Inside int
}

// SharedFolder is a folder of this computer that a sandbox sees.
type SharedFolder struct {
	// Here is the whole path on this computer, and Inside the one in the sandbox.
	Here, Inside string
	// Write lets the sandbox change what is in it. Without it not even the sandbox's
	// administrator can.
	Write bool
}

// Closed says why no sandbox gets f, or "". Here, home, own and open are real paths, without links.
// Home is not shared whole, nor a folder around it. Own are qbs's own folders, with settings,
// tokens and what belongs to every project: nothing in or around one is shared, but for the
// folders open and what is in them.
func (f SharedFolder) Closed(home string, own, open []string) string {
	switch {
	case filepath.Dir(f.Here) == f.Here:
		return "it is a whole disk"
	case within(home, f.Here):
		return "your home folder is in it"
	case slices.ContainsFunc(open, func(folder string) bool { return within(f.Here, folder) }):
		return ""
	case slices.ContainsFunc(own, func(folder string) bool { return within(folder, f.Here) || within(f.Here, folder) }):
		return "it holds qbs's own files"
	}
	return ""
}

// within reports whether path is folder or in it.
func within(path, folder string) bool {
	rel, err := filepath.Rel(folder, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// MadeSandbox is one that exists.
type MadeSandbox struct {
	Name    string
	Running bool
	// MemoryMB is what it has now if it runs, or gets when it does.
	MemoryMB int
	// Folders are those it was made with. It keeps them for good.
	Folders []SharedFolder
}

// SandboxCommand is a program to run in a sandbox. Whoever is allowed to list this computer's
// programs can read Args and Env while it runs, so neither may hold a secret. What it writes is
// also kept in a file, which only the user can read, until the sandbox is removed, so it must
// print no secret.
type SandboxCommand struct {
	Args []string
	// Folder is where it runs, or "" for the home folder.
	Folder string
	Env    map[string]string
	// Administrator runs it as root. The usual user can become that too, with sudo.
	Administrator bool
	// In is what it reads, and nil for nothing. Out and Err get what it writes, as it
	// writes it.
	In       io.Reader
	Out, Err io.Writer
	// Terminal gives it one of its own that follows the one In and Out are.
	Terminal bool
}

// ExitCode is how a command ended that did not succeed.
type ExitCode int

func (e ExitCode) Error() string { return fmt.Sprintf("the command ended with code %d", int(e)) }

// sandboxImage takes no image by a name alone, which could be another one tomorrow.
var sandboxImage = regexp.MustCompile(`^[a-z0-9][a-z0-9./:_-]*@sha256:[0-9a-f]{64}$`)

var sandboxName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// Refusal says why s cannot be started, or "".
func (s Sandbox) Refusal() string {
	if !sandboxName.MatchString(s.Name) {
		return fmt.Sprintf("a sandbox cannot be called %q: use small letters, digits and hyphens", s.Name)
	}
	if s.Image != "" && !sandboxImage.MatchString(s.Image) {
		return fmt.Sprintf("a sandbox cannot be made from %q: name the image with its digest", s.Image)
	}
	for _, folder := range s.Folders {
		if refusal := pathRefusal("folder", folder.Here, folder.Inside); refusal != "" {
			return refusal
		}
	}
	for _, disk := range s.Disks {
		if refusal := pathRefusal("disk", disk.Here, disk.Inside); refusal != "" {
			return refusal
		}
		if disk.GB < 1 {
			return fmt.Sprintf("the disk %s needs a size", disk.Here)
		}
	}
	for _, port := range s.Ports {
		if min(port.Here, port.Inside) < 1 || max(port.Here, port.Inside) > 65535 {
			return fmt.Sprintf("a sandbox cannot open port %d at port %d", port.Inside, port.Here)
		}
	}
	return ""
}

// pathRefusal says why a sandbox cannot have what, which is at here, at inside.
func pathRefusal(what, here, inside string) string {
	// These three part the path from what comes after it, so a folder with one in its
	// name could be shared at another place, or to write.
	name := strings.TrimPrefix(here, filepath.VolumeName(here))
	switch {
	case !filepath.IsAbs(here) || !path.IsAbs(inside) || path.Clean(inside) == "/":
		return fmt.Sprintf("the %s %q needs a whole path here and in the sandbox", what, here)
	case strings.ContainsAny(name, ":,;") || strings.ContainsAny(inside, ":,;"):
		return fmt.Sprintf("a sandbox cannot be given the %s %s: a path with a colon, a comma or a semicolon does not work", what, here)
	}
	return ""
}

// SandboxSize is what one sandbox gets, in GB.
type SandboxSize struct {
	// Memory is what it starts with, and MostMemory how far that can grow while it runs.
	Memory, MostMemory int
	// Disk is a ceiling: only what is written takes space.
	Disk int
}

// UsualSandboxSize is enough for each real project that was tried, and their tools. With 4 GB
// of disk half of them ran full.
var UsualSandboxSize = SandboxSize{Memory: 4, MostMemory: 8, Disk: 32}

// LeastSandboxDisk holds the starting image with room to work.
const LeastSandboxDisk = 8

// Possible reports whether any sandbox can have s, whatever the computer.
func (s SandboxSize) Possible() bool {
	return s.Memory >= 1 && s.MostMemory >= s.Memory && s.Disk >= LeastSandboxDisk
}

// Refusal says why no sandbox can have s on a computer with memory, or "".
func (s SandboxSize) Refusal(memory ComputerMemory) string {
	most := memory.forSandboxes() / 1024
	switch {
	case s.Memory < 1:
		return "A sandbox needs at least 1 GB of memory."
	case s.Memory > most:
		return fmt.Sprintf("This computer has %s of memory and keeps %d GB of it for itself, so a sandbox can start with %d GB at most.", gb(memory.TotalMB), keptMB/1024, max(most, 0))
	case s.MostMemory < s.Memory:
		return "A sandbox cannot grow to less memory than it starts with."
	case s.MostMemory > 1024:
		return "A sandbox can grow to 1024 GB of memory at most."
	case s.Disk < LeastSandboxDisk || s.Disk > 2048:
		return fmt.Sprintf("Choose between %d and 2048 GB of disk.", LeastSandboxDisk)
	}
	return ""
}

// ComputerMemory is what this computer has, in MB.
type ComputerMemory struct {
	TotalMB int
	// FreeMB is what programs can still get.
	FreeMB int
}

// keptMB is what this computer keeps for itself and its other programs.
const keptMB = 2048

func (m ComputerMemory) forSandboxes() int { return m.TotalMB - keptMB }

// NoRoom says why a sandbox was not started, or got no more memory.
type NoRoom string

func (e NoRoom) Error() string { return string(e) }

// Room returns a NoRoom unless a sandbox can get wantedMB more beside made. Each that runs
// counts with all of its memory, since it holds on to what it once used.
func (m ComputerMemory) Room(wantedMB int, made []MadeSandbox) error {
	taken, running := 0, 0
	for _, sandbox := range made {
		if sandbox.Running {
			taken, running = taken+sandbox.MemoryMB, running+1
		}
	}
	switch {
	case taken+wantedMB > m.forSandboxes():
		beside := "."
		if running > 0 {
			beside = fmt.Sprintf(", and %d running with %s.", running, gb(taken))
		}
		return NoRoom(fmt.Sprintf("There is no room for %s of memory more for sandboxes. This computer has %s, of which it keeps %s%s", gb(wantedMB), gb(m.TotalMB), gb(keptMB), beside))
	case wantedMB > m.FreeMB:
		return NoRoom(fmt.Sprintf("There is no room for %s of memory more for sandboxes. Only %s is free now. Close other programs, or stop a sandbox.", gb(wantedMB), gb(m.FreeMB)))
	}
	return nil
}

// gb writes megabytes the way people say them: 4 GB, 1.5 GB.
func gb(megabytes int) string {
	return strings.Replace(fmt.Sprintf("%.1f GB", float64(megabytes)/1024), ".0 GB", " GB", 1)
}
