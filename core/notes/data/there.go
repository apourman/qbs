package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	projects "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

// There is the system that the project in place is on.
type There struct {
	From projects.Original
	// WSL says that its paths have slashes, whatever this computer writes.
	WSL bool
	// NotesFolders returns the notes folders of the qbs there.
	NotesFolders func(projects.Original) ([]string, error)
}

// at is path as that system writes it, since the rules that this computer shares with it join
// paths in its own way.
func (t There) at(path string) string {
	if t.WSL {
		return strings.ReplaceAll(path, `\`, "/")
	}
	return path
}

func (t There) real(path string) projects.Real {
	found, err := t.From.Real(t.at(path))
	if err != nil {
		return projects.Real{}
	}
	return found[0]
}

// Real implements notes.There.
func (t There) Real(path string) string { return t.real(path).Path }

// Name implements notes.There.
func (t There) Name(path string) string { return t.From.Base(t.at(path)) }

// HasNotes implements notes.Disk.
func (t There) HasNotes(path, project string) bool {
	found, err := t.From.Real(t.at(path), t.at(project))
	return err == nil && found[0].Dir && found[1].Dir && !within(found[1].Path, found[0].Path)
}

// within reports whether path is the folder dir or in it, both without links.
func within(path, dir string) bool {
	slashed := func(p string) string { return strings.TrimSuffix(strings.ReplaceAll(p, `\`, "/"), "/") + "/" }
	return strings.HasPrefix(slashed(path), slashed(dir))
}

// IsRepository implements notes.Disk.
func (t There) IsRepository(project string) bool {
	return t.Real(t.From.Join(t.at(project), ".git")) != ""
}

// Parent implements notes.Disk.
func (t There) Parent(path string) string { return t.From.Dir(t.Real(path)) }

// Homes implements notes.Disk.
func (t There) Homes(name string) ([]notes.Home, error) {
	folders, err := t.NotesFolders(t.From)
	if err != nil {
		return nil, err
	}
	user, err := t.From.Home()
	var homes []notes.Home
	for _, folder := range folders {
		home := t.From.Join(t.at(folder), name)
		if text := t.Card(home); text != "" {
			card := projects.CardIn([]byte(text), user, t.From.Join)
			homes = append(homes, notes.Home{Dir: home, Code: card.Code, NotesHere: card.NotesHere})
		}
	}
	return homes, err
}

// Card implements notes.There.
func (t There) Card(home string) string {
	text, _ := t.From.Read(t.From.Join(t.at(home), names.NotesCard), names.MaxFile)
	return string(text)
}

// Last implements notes.Disk. What the qbs there remembers of a deleted folder is not looked at.
func (There) Last(string) []notes.Home { return nil }

// Same implements notes.Disk.
func (t There) Same(path, project string) bool {
	at, err := t.From.Real(t.at(path), t.at(project))
	return err == nil && at[0].Dir && at[0].Path == at[1].Path
}

// Another implements notes.Disk.
func (t There) Another(path, project string) bool {
	at, err := t.From.Real(t.at(path), t.at(project))
	return err == nil && at[0].Dir && at[0].Path != at[1].Path
}

// ClaudeMemory implements notes.Disk.
func (t There) ClaudeMemory(project string) string { return t.Memories(project).Dir }

// Memories implements notes.There, as Disk.keeps does here.
func (t There) Memories(project string) notes.Kept {
	user, err := t.From.Home()
	if err != nil {
		return notes.Kept{Unseen: true}
	}
	named := func(parts ...string) string {
		text, err := t.From.Read(t.From.Join(parts...), names.MaxFile)
		var settings map[string]json.RawMessage
		var dir string
		if err != nil || json.Unmarshal([]byte(strings.TrimPrefix(string(text), string(byteOrder))), &settings) != nil || json.Unmarshal(settings[names.MemorySetting], &dir) != nil {
			return ""
		}
		if rest, ok := strings.CutPrefix(dir, "~/"); ok {
			dir = t.From.Join(user, rest)
		}
		if !strings.HasPrefix(dir, "/") && !filepath.IsAbs(dir) {
			return ""
		}
		return dir
	}
	project = t.at(project)
	if local := named(project, ".claude", "settings.local.json"); local != "" {
		return notes.Kept{Dir: local, Named: true}
	}
	unseen := named(project, ".claude", "settings.json") != ""
	if all := named(user, ".claude", "settings.json"); all != "" {
		return notes.Kept{Dir: all, ForAll: true, Unseen: unseen}
	}
	return notes.Kept{Dir: t.From.Join(user, ".claude", "projects", claudeName(project), "memory"), Unseen: unseen, Others: t.others(user, project)}
}

// others returns the other folders there that Claude remembers it ran in and names as it names
// project, as Disk.withOthers does here.
func (t There) others(user, project string) (others []string) {
	name := claudeName(project)
	claude := t.From.Join(user, ".claude", "projects")
	logs, _ := t.From.List(claude, []string{name}, nil) // none when Claude never ran there
	logs = slices.DeleteFunc(logs, func(log projects.Entry) bool {
		// Those deeper down are of helpers of a session, which would crowd out other sessions.
		return log.Dir || strings.Count(log.Path, "/") != 1 || !strings.HasSuffix(log.Path, ".jsonl")
	})
	slices.SortFunc(logs, func(a, b projects.Entry) int { return b.Changed.Compare(a.Changed) })
	list, _ := t.From.Read(t.From.Join(user, ".claude.json"), 64<<20)
	dirs := listedIn(list)
	// ponytail: each log is a call to the other system, so only the newest are read. The list
	// of projects names the older ones.
	for _, log := range logs[:min(len(logs), 20)] {
		head, _ := t.From.Read(t.From.Join(claude, log.Path), 1<<20)
		dirs = append(dirs, startedIn(bytes.NewReader(head)))
	}
	for _, dir := range dirs {
		if at := t.at(dir); dir != "" && claudeName(at) == name && at != project && !t.Same(dir, project) {
			others = append(others, dir)
		}
	}
	slices.Sort(others)
	return slices.Compact(others)
}

// Holds implements notes.There.
func (t There) Holds(part notes.Part) (notes.Holding, error) {
	var holds notes.Holding
	list, err := t.From.List(part.Folder, nil, part.Skip)
	var all []string
	for _, entry := range list {
		all = append(all, entry.Path)
		switch at := path.Join(part.Kind, entry.Path); {
		case entry.Closed:
			holds.Closed = append(holds.Closed, at)
		case entry.Dir:
		case entry.Link != "":
			if !projects.Inside(entry.Path, entry.Link) {
				holds.LeadOut = append(holds.LeadOut, at+", a link to "+entry.Link)
			}
		default:
			holds.Files++
			holds.Bytes += entry.Size
		}
	}
	if runtime.GOOS == "windows" {
		holds.Unfit = names.Unfit(all)
	}
	return holds, err
}

// Worked implements notes.There, as Moves.Worked does here.
func (t There) Worked(project string) time.Time {
	var last time.Time
	user, err := t.From.Home()
	if err != nil {
		return last
	}
	note := func(at time.Time) {
		if at.After(last) {
			last = at
		}
	}
	claude := t.From.Join(user, ".claude", "projects")
	name := claudeName(t.at(project))
	logs, _ := t.From.List(claude, nil, nil)
	for _, log := range logs {
		if folder, _, _ := strings.Cut(log.Path, "/"); strings.HasSuffix(log.Path, ".jsonl") && (folder == name || strings.HasPrefix(folder, name+"--claude-worktrees-")) {
			note(log.Changed)
		}
	}
	codex := t.From.Join(user, ".codex", "sessions")
	var days, there []string
	for ago := range 3 {
		days = append(days, time.Now().AddDate(0, 0, -ago).Format("2006/01/02"))
		there = append(there, t.From.Join(codex, days[ago]))
	}
	found, err := t.From.Real(append(there, t.at(project))...)
	if err != nil {
		return last
	}
	days = slices.DeleteFunc(days, func(day string) bool { return !found[slices.Index(there, t.From.Join(codex, day))].Dir })
	if len(days) == 0 {
		return last
	}
	logs, _ = t.From.List(codex, days, nil)
	for _, log := range logs {
		// Reading one that ended long ago would tell nothing new.
		if log.Dir || !notes.Working(log.Changed, time.Now()) || !log.Changed.After(last) {
			continue
		}
		if head, err := t.From.Read(t.From.Join(codex, log.Path), 1<<20); err == nil && within(cwdIn(head), found[3].Path) {
			note(log.Changed)
		}
	}
	return last
}

// cwdIn returns the folder that a Codex session works in, which the first line of its log says.
func cwdIn(log []byte) string {
	var line struct{ Payload struct{ Cwd string } }
	_ = json.NewDecoder(strings.NewReader(string(log))).Decode(&line)
	return line.Payload.Cwd
}

// Brought implements notes.BroughtNotes.
type Brought struct{ Moves }

// Home implements notes.BroughtNotes.
func (b Brought) Home(name, project string) (string, bool, error) {
	places, err := b.Places(name)
	if err != nil {
		return "", false, err
	}
	card, ok := projects.ReadCard(filepath.Join(places[0], names.NotesCard), b.Disk.Home)
	return places[0], ok && card.NotesHere && projects.SameFolder(card.Code, project), nil
}

// Begin implements notes.BroughtNotes.
func (Brought) Begin(home string) (string, error) {
	building := filepath.Join(filepath.Dir(home), ".qbs-new-"+filepath.Base(home))
	return building, errors.Join(os.RemoveAll(building), os.MkdirAll(building, 0o755))
}

// Copy implements notes.BroughtNotes.
func (Brought) Copy(place names.Place, part notes.Part, building string, links notes.Links, report func(int)) (int, []string, error) {
	from := projects.OpenOriginal(place)
	to := filepath.Join(building, part.Kind)
	if err := os.MkdirAll(to, 0o755); err != nil {
		return 0, nil, err
	}
	done, err := projects.Bringing{From: from, Dir: part.Folder, To: to, Report: report,
		Changes: func(at string) bool { return part.Kind != "" && notes.Linking(at) },
		Change:  func(at string, content []byte) []byte { return links.Change(path.Join(part.Kind, at), content) },
	}.Bring(func() ([]projects.Entry, error) { return from.List(part.Folder, nil, part.Skip) })
	return done.Files, done.Links, err
}

// Settle implements notes.BroughtNotes.
func (b Brought) Settle(building, home, project, card string) error {
	for _, kind := range names.NoteFolders {
		if err := os.MkdirAll(filepath.Join(building, kind), 0o755); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(building, "backlog", "items"), 0o755); err != nil {
		return err
	}
	if card != "" {
		if err := os.WriteFile(filepath.Join(building, names.NotesCard), []byte(card), 0o644); err != nil {
			return err
		}
	}
	if err := b.PutHere(building, project, true); err != nil {
		return err
	}
	if bare(home) {
		if err := os.RemoveAll(home); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(home); err == nil {
		return notes.Refused("Your notes already have a folder " + home + ", with something in it.")
	}
	return projects.Rename(building, home)
}

// bare reports whether the folder home holds no file but a card.
func bare(home string) bool {
	return filepath.WalkDir(home, func(at string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && at != filepath.Join(home, names.NotesCard) {
			err = fs.ErrExist
		}
		return err
	}) == nil
}

// Unpoint implements notes.BroughtNotes.
func (Brought) Unpoint(project string) error {
	file := localSettings(project)
	text, err := settingsText(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	members, err := membersOf(text)
	i := setting(members)
	if err != nil || i < 0 {
		return nil // Claude makes nothing of the one, and the other names no folder
	}
	return replace(file, cut(text, members, i), 0o644)
}
