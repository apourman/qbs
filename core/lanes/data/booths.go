package data

import (
	"context"
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Booths implements lanes.Booths.
type Booths struct{ Rooms Rooms }

// booth is little, since only the agent's own command runs there. The user's size is for what
// builds a project.
var booth = shared.SandboxSize{Memory: 1, MostMemory: 2, Disk: shared.LeastSandboxDisk}

// Open implements lanes.Booths.
func (b Booths) Open(ctx context.Context, project lanes.Project) error {
	folders, err := b.Rooms.SignIns.folders(Claude{}.Name(), project.ChatSandbox()) // which every chat is
	if err != nil {
		return err
	}
	sandbox := shared.Sandbox{Name: project.ChatSandbox(), Size: booth, Folders: folders}
	made, _, err := b.Rooms.made(ctx, sandbox.Name)
	if err != nil {
		return err
	}
	// It keeps the folders it was made with, such as a sign-in that it could write.
	if made.Name != "" && !same(made.Folders, sandbox.Folders) {
		if err := b.Rooms.Remove(ctx, sandbox.Name); err != nil {
			return err
		}
		made = shared.MadeSandbox{}
	}
	err = b.Rooms.open(ctx, sandbox, made)
	if trouble, ok := errors.AsType[lanes.Trouble](err); ok && trouble.Help == "" {
		// It does not start any more. Nothing in it is worth keeping, so a new one takes its place.
		if err := b.Rooms.Remove(ctx, sandbox.Name); err != nil {
			return err
		}
		return b.Rooms.open(ctx, sandbox, shared.MadeSandbox{})
	}
	return err
}

// Close implements lanes.Booths.
func (b Booths) Close(ctx context.Context, project lanes.Project) error {
	name := project.ChatSandbox()
	if kept, err := b.Rooms.Kept(ctx); err != nil || !kept[name] {
		return err
	}
	return b.Rooms.Sandboxes.Stop(ctx, name)
}
