package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/apourman/qbs/core/forgejo/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Release is a version of Forgejo and the image that it runs from.
type Release struct {
	Version string `json:"version"`
	Image   string `json:"image"`
}

// first is what the data of a qbs belongs to that did not write down which.
var first = Release{"15.0.15", "codeberg.org/forgejo/forgejo@sha256:976f532ed1953db0464b45f7efacaf5a28da77b57cd2ce56fb5c00a4bc2d8507"}

// newest is the release that this qbs brings.
func (s *Server) newest() Release {
	if s.Newest != (Release{}) {
		return s.Newest
	}
	return Release{Version, image}
}

// releaseFile is release.json, beside the disk: the release that the disk belongs to.
type releaseFile struct {
	Release
	// Next is the one that an update has begun to change the disk to. The copy counts then.
	Next *Release     `json:"next,omitempty"`
	Held *domain.Held `json:"held,omitempty"`
}

func releaseIn(folder string) string { return filepath.Join(folder, "release.json") }

// before is the disk as it was before the last update.
func (s *Server) before() string { return filepath.Join(s.data(), "before.raw") }

func (s *Server) readRelease() (releaseFile, error) {
	is := releaseFile{Release: first}
	data, err := os.ReadFile(releaseIn(s.data()))
	if errors.Is(err, fs.ErrNotExist) {
		return is, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &is)
	}
	if err != nil {
		return is, fmt.Errorf("qbs cannot read %s: %w", releaseIn(s.data()), err)
	}
	return is, nil
}

// Release says what runs, or would.
func (s *Server) Release() (domain.Release, error) {
	is, err := s.readRelease()
	updating, _ := s.updating.Load().(string)
	return domain.Release{Version: is.Version, Updating: updating, Held: is.Held}, err
}

// startSaved starts Forgejo with what is saved, and with the newest release if that is due.
// Nothing runs yet. An update that fails leaves everything as it was, and the older release runs.
func (s *Server) startSaved(ctx context.Context, port int) error {
	is, err := s.readRelease()
	if err != nil {
		return err
	}
	if is.Next != nil { // an update was cut off
		if err := s.goBack(&is); err != nil {
			return err
		}
	}
	if to := s.newest(); domain.UpdateDue(is.Version, to.Version, is.Held, time.Now()) {
		s.updating.Store(to.Version)
		defer s.updating.Store("")
		failed := s.update(ctx, is, to, port)
		if failed == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err() // qbs ends, which says nothing about the update
		}
		if is, err = s.readRelease(); err != nil {
			return err
		}
		if is.Next != nil {
			return failed // it could not go back, so the next start does
		}
		is.Held = &domain.Held{Version: to.Version, Since: time.Now(), Why: failed.Error()}
		if err := keep(releaseIn(s.data()), is); err != nil {
			return err
		}
		s.updating.Store("")
	} else if info, err := os.Stat(s.before()); err == nil && time.Since(info.ModTime()) > domain.KeepsCopy {
		_ = os.Remove(s.before()) // the next start tries again
	}
	return s.start(ctx, s.data(), is.Image, port, safely, 90*time.Second)
}

// update has the newer release change a disk that it copied first.
func (s *Server) update(ctx context.Context, is releaseFile, to Release, port int) error {
	// First what can fail without the internet, while nothing has changed.
	if err := s.Sandboxes.Start(ctx, shared.Sandbox{Name: name, Image: to.Image, Size: size}); err != nil {
		return fmt.Errorf("it could not be downloaded: %w", err)
	}
	if err := s.stop(ctx); err != nil {
		return err
	}
	if err := copyDisk(ctx, disk(s.data()), s.before()); err != nil {
		return fmt.Errorf("what is saved in Forgejo could not be copied first: %w", err)
	}
	is.Next = &to
	if err := keep(releaseIn(s.data()), is); err != nil {
		return err
	}
	if err := s.start(ctx, s.data(), to.Image, port, safely, 10*time.Minute); err != nil {
		return errors.Join(err, s.goBack(&is))
	}
	return s.updated(is)
}

// updated writes down that the disk belongs to the newer release now.
func (s *Server) updated(is releaseFile) error {
	return keep(releaseIn(s.data()), releaseFile{Release: *is.Next})
}

// goBack puts the copy in place of a disk that an update has begun to change. Without a copy
// it did so already, and was cut off before it wrote that down.
func (s *Server) goBack(is *releaseFile) error {
	if _, err := os.Stat(s.before()); err == nil {
		if err := rename(s.before(), disk(s.data())); err != nil {
			return fmt.Errorf("go back to what was saved before the update: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	is.Next = nil
	return keep(releaseIn(s.data()), *is)
}

// copyDisk copies the disk from, or leaves nothing. Most of a disk was never written: that takes no space,
// and is not read either.
//
// ponytail: it finds out that there is no room for the copy when there is none left, and then
// gives all of it back. Ask the system first if that ever hurts.
func copyDisk(ctx context.Context, from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err = errors.Join(err, out.Close()); err == nil {
			err = rename(out.Name(), to)
		}
		if err != nil {
			_ = os.Remove(out.Name())
		}
	}()
	if err := errors.Join(sparse(out), out.Truncate(info.Size())); err != nil {
		return err
	}
	const most = 64 << 20 // at once, so that qbs can end
	for at := int64(0); at < info.Size(); {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		start, end, err := written(in, at, info.Size())
		if err != nil {
			return err
		}
		at = min(end, start+most)
		if _, err := io.Copy(io.NewOffsetWriter(out, start), io.NewSectionReader(in, start, at-start)); err != nil {
			return err
		}
	}
	return out.Sync()
}
