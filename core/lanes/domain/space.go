package domain

import shared "github.com/apourman/qbs/core/shared/domain"

// Space is what a sandbox has and what of it is free, in MB.
type Space struct {
	Disk, DiskFree, Memory, MemoryFree int
	// MostMemory is how far its memory can grow, in GB.
	MostMemory int
}

const (
	// lowDisk is little enough that one more install could fill it.
	lowDisk = 4 << 10
	// moreDisk is what it then gets, up to mostDisk. Only what is written takes space.
	moreDisk, mostDisk = 16, 512
	// fullDisk is so little that something has failed, or is about to.
	fullDisk = 64
)

// Full reports whether there is no space left on the disk.
func (s Space) Full() bool { return s.DiskFree < fullDisk }

// Has is the size of the sandbox. Linux keeps a part of its memory and disk for itself, so what
// it says is a little less than it got.
func (s Space) Has() shared.SandboxSize {
	whole := func(mb int) int { return (mb + 1023) / 1024 }
	return shared.SandboxSize{Memory: whole(s.Memory), Disk: whole(s.Disk)}
}

// WantsDisk returns the disk it should get now, in GB, or 0 when it has enough.
func (s Space) WantsDisk() int {
	if has := s.Has().Disk; s.DiskFree < lowDisk && has < mostDisk {
		return min(has+moreDisk, mostDisk)
	}
	return 0
}

// WantsMemory returns the memory it should get now, in GB, or 0 when it has enough.
func (s Space) WantsMemory() int {
	if has := s.Has().Memory; s.MemoryFree < s.Memory/8 && has < s.MostMemory {
		return min(has+2, s.MostMemory)
	}
	return 0
}
