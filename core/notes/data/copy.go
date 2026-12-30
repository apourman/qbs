package data

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	cards "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// What may leave this computer has a history of its own beside that of all versions, in the
// same repository: copied is its latest commit, and seenUpTo the version that it was made of
// (docs/adr/0008-saving-notes.md). Only copied is ever sent.
const (
	copied   = "refs/qbs/copy"
	seenUpTo = "refs/qbs/copy-of"
)

// Copy implements notes.Copy with the versions of the notes.
type Copy struct {
	history *History
	name    string
	// cards are the files that may say whether the notes may be saved online.
	cards func() []string

	// building is held by each Build, and choosing by each change of what the user chose.
	building, choosing sync.Mutex

	mu    sync.Mutex
	left  []notes.LeftOut
	ready bool
	// looked has what was found in contents that were looked through.
	looked map[string][]notes.Finding
}

// Copies implements notes.Copies.
func (h *Histories) Copies() ([]notes.Copy, error) {
	var all []notes.Copy
	of := func(history *History, name string, cards func() []string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.copies == nil {
			h.copies = map[*History]*Copy{}
		}
		if h.copies[history] == nil {
			h.copies[history] = &Copy{history: history, name: name, cards: cards, looked: map[string][]notes.Finding{}}
		}
		all = append(all, h.copies[history])
	}
	err := h.each(func(name string, history *History, has bool) {
		if has || history.any() {
			of(history, name, func() []string { return h.cardsOf(name, history) })
		}
	})
	loose, failed := h.Loose()
	if failed == nil {
		of(loose, "", func() []string { return nil })
	}
	return all, errors.Join(err, failed)
}

// cardsOf returns where the card of the project called name can be. Each counts, since one that
// says no in a notes folder that the user has left still says no.
func (h *Histories) cardsOf(name string, history *History) []string {
	folders, _ := h.Disk.NotesFolders()
	homes := []string{}
	for _, folder := range folders {
		homes = append(homes, filepath.Join(folder, name))
	}
	if found, err := history.find(); err == nil && found.Dir != "" {
		homes = append(homes, found.Dir)
	}
	if of, ok := repositories(h.Dir).owner(filepath.Base(history.repository)); ok && of.Home != "" {
		homes = append(homes, of.Home)
	}
	slices.Sort(homes)
	var all []string
	for _, home := range slices.Compact(homes) {
		all = append(all, filepath.Join(home, shared.NotesCard))
	}
	return all
}

// Project implements notes.Copy.
func (c *Copy) Project() string { return c.name }

// Dir implements notes.Copy.
func (c *Copy) Dir() string { return c.history.repository }

// Folder implements notes.Copy.
func (c *Copy) Folder() string {
	if c.history.owner.Loose {
		return c.history.folder
	}
	found, _ := c.history.find()
	return found.Dir
}

// chosen is what the user chose for one project, and what was sent of it. It is a file in the
// repository's folder, which Git does not look at and does not push.
type chosen struct {
	Online notes.Choice `json:",omitempty"`
	// None are the marks of findings that are no secret, by the user's word.
	None []string `json:",omitempty"`
	// Here are the files that stay on this computer, by the user's word.
	Here []string                         `json:",omitempty"`
	Sent map[notes.SavingPlace]notes.Sent `json:",omitempty"`
}

const chosenFile = "qbs-saving.json"

func (c *Copy) chosen() (chosen, error) {
	var is chosen
	text, err := os.ReadFile(filepath.Join(c.Dir(), chosenFile))
	if errors.Is(err, fs.ErrNotExist) {
		return is, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &is)
	}
	if err != nil { // so nothing is sent, rather than what the user wanted to stay here
		err = fmt.Errorf("qbs cannot read what you chose about saving %s: %w", c.called(), err)
	}
	return is, err
}

func (c *Copy) called() string {
	if c.name == "" {
		return "your own notes"
	}
	return c.name
}

func (c *Copy) choose(change func(*chosen)) error {
	c.choosing.Lock()
	defer c.choosing.Unlock()
	is, err := c.chosen()
	if err != nil {
		return err
	}
	change(&is)
	text, err := json.Marshal(is)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.Dir(), 0o700); err != nil {
		return err
	}
	return replaceFile(filepath.Join(c.Dir(), chosenFile), text)
}

// Choice implements notes.Copy. A card counts first, and one no among several is a no. What a
// card says is remembered, for when it is gone.
func (c *Copy) Choice() (notes.Choice, error) {
	is, err := c.chosen()
	if err != nil {
		return notes.NotAsked, err
	}
	says := notes.NotAsked
	for _, path := range c.cards() {
		text, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return notes.NotAsked, err
		}
		if online, asked := cards.SavedOnline(string(text)); asked && says != notes.OnlyHere {
			says = notes.ChoiceOf(online)
		}
	}
	if says == notes.NotAsked || says == is.Online {
		return is.Online, nil
	}
	return says, c.choose(func(is *chosen) { is.Online = says })
}

// Choose implements notes.Copy. The cards get it too, since a script of the user's own may go
// by them.
func (c *Copy) Choose(choice notes.Choice) error {
	for _, path := range c.cards() {
		root, err := os.OpenRoot(filepath.Dir(path))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		err = chooseOn(root, choice)
		root.Close()
		if err != nil {
			return err
		}
	}
	return c.choose(func(is *chosen) { is.Online = choice })
}

func chooseOn(root *os.Root, choice notes.Choice) error {
	text, err := read(root, shared.NotesCard)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	says := cards.WithOnline(string(text), choice == notes.Online)
	if says == string(text) {
		return nil
	}
	beside := notes.Unfinished + shared.NotesCard
	_ = root.Remove(beside) // one that was left by a crash
	if err := put(root, beside, []byte(says), 0o644); err != nil {
		return err
	}
	return root.Rename(beside, shared.NotesCard)
}

// Sent implements notes.Copy.
func (c *Copy) Sent(place notes.SavingPlace) (notes.Sent, error) {
	is, err := c.chosen()
	return is.Sent[place], err
}

// Remember implements notes.Copy.
func (c *Copy) Remember(place notes.SavingPlace, sent notes.Sent) error {
	return c.choose(func(is *chosen) {
		if is.Sent == nil {
			is.Sent = map[notes.SavingPlace]notes.Sent{}
		}
		is.Sent[place] = sent
	})
}

// LeftOut implements notes.Copy.
func (c *Copy) LeftOut() ([]notes.LeftOut, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.left), c.ready
}

// Large implements notes.Copy.
func (c *Copy) Large() []notes.Large { return c.history.large() }

// Settle implements notes.Copy.
func (c *Copy) Settle(path, id string, save bool) error {
	left, _ := c.LeftOut()
	i := slices.IndexFunc(left, func(l notes.LeftOut) bool { return l.Path == path })
	if i < 0 || left[i].ID != id {
		return notes.ErrChanged
	}
	return c.choose(func(is *chosen) {
		is.Here = slices.DeleteFunc(is.Here, func(at string) bool { return at == path })
		if !save {
			is.Here = append(is.Here, path)
			return
		}
		for _, found := range left[i].Found {
			if !slices.Contains(is.None, found.Mark) {
				is.None = append(is.None, found.Mark)
			}
		}
	})
}

// found returns what still speaks against sending the content called id of the file at path.
// Build has looked through it.
func (c *Copy) found(is chosen, path, id string) []notes.Finding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(c.looked[path+"\x00"+id]), func(f notes.Finding) bool { return slices.Contains(is.None, f.Mark) })
}

// step is one commit of the copy: what it puts at each path, or "" for nothing.
type step struct {
	// in is the version that it is made of, as record has it.
	in    int
	at    time.Time
	files map[string]string
}

// Build implements notes.Copy.
//
// The copy ends with the files that are there now, except those that something was found in and
// those that the user keeps here. Earlier versions go along only when they are of a file that
// is there now, and came after the last version of it that something was found in. So a key that
// was taken out again is in none of them, nor is a file that was deleted before it was saved.
func (c *Copy) Build() (string, error) {
	c.building.Lock()
	defer c.building.Unlock()
	h := c.history
	if _, err := h.KeepAll(); err != nil {
		return "", err
	}
	is, err := c.chosen()
	if err != nil {
		return "", err
	}
	heads, err := h.heads()
	if err != nil || heads[main] == "" {
		return "", err
	}
	now, err := h.tree(heads[main])
	if err != nil {
		return "", err
	}
	// The versions keep a loose note whose folder became a project's. It is that one's now,
	// which may be to stay here.
	maps.DeleteFunc(now, func(path, _ string) bool { return !h.mine(path) })
	on, err := h.tree(heads[copied])
	if err != nil {
		return "", err
	}

	stays := func(path string) bool { return slices.Contains(is.Here, path) }
	var since []record
	if heads[seenUpTo] != heads[main] {
		args := []string{"--reverse", "--no-renames"}
		if heads[seenUpTo] != "" {
			args = append(args, "^"+heads[seenUpTo])
		}
		if since, err = h.logOf(heads[main], args...); err != nil {
			return "", err
		}
	}
	since = slices.DeleteFunc(since, func(r record) bool { return r.did == 'D' || now[r.now] == "" || stays(r.now) })
	look := map[string]string{}
	for _, r := range since {
		look[r.now+"\x00"+r.is] = r.is
	}
	for path, id := range now {
		if on[path] != id {
			look[path+"\x00"+id] = id
		}
	}
	if err := c.lookThrough(look); err != nil {
		return "", err
	}

	// dirty is the last version of a file that something was found in, by its place in since.
	dirty := map[string]int{}
	for i, r := range since {
		if len(c.found(is, r.now, r.is)) > 0 {
			dirty[r.now] = i + 1
		}
	}
	var steps []step
	state := maps.Clone(on)
	for i, r := range since {
		if i < dirty[r.now] || state[r.now] == r.is || len(c.found(is, r.now, now[r.now])) > 0 {
			continue
		}
		if last := len(steps) - 1; last < 0 || steps[last].in != r.in {
			steps = append(steps, step{r.in, r.at, map[string]string{}})
		}
		steps[len(steps)-1].files[r.now] = r.is
		maps.DeleteFunc(state, func(path, _ string) bool { // a file and a folder cannot have one name
			return strings.HasPrefix(path, r.now+"/") || strings.HasPrefix(r.now, path+"/")
		})
		state[r.now] = r.is
	}
	left := []notes.LeftOut{}
	end := map[string]string{} // what the steps do not come to by themselves
	for _, path := range slices.Sorted(maps.Keys(now)) {
		id := now[path]
		one := notes.LeftOut{Path: path, ID: id, Chosen: stays(path)}
		if on[path] != id || one.Chosen {
			one.Found = c.found(is, path, id)
		}
		if one.Chosen || len(one.Found) > 0 {
			left = append(left, one)
			id = ""
		}
		if state[path] != id {
			end[path] = id
		}
	}
	for path := range state {
		if now[path] == "" {
			end[path] = ""
		}
	}
	if len(end) > 0 {
		if len(steps) == 0 {
			steps = append(steps, step{0, time.Now(), map[string]string{}})
		}
		maps.Copy(steps[len(steps)-1].files, end)
	}
	commit, err := h.write(steps, heads)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.left, c.ready = left, true
	// What is not left out needs no second look.
	maps.DeleteFunc(c.looked, func(at string, found []notes.Finding) bool {
		return !slices.ContainsFunc(left, func(l notes.LeftOut) bool { return l.Path+"\x00"+l.ID == at })
	})
	return commit, nil
}

// lookThrough looks for keys and passwords in the contents that at names, by path and ID.
func (c *Copy) lookThrough(at map[string]string) error {
	c.mu.Lock()
	new := slices.DeleteFunc(slices.Sorted(maps.Keys(at)), func(key string) bool { _, known := c.looked[key]; return known })
	c.mu.Unlock()
	if len(new) == 0 {
		return nil
	}
	ids := make([]string, len(new))
	for i, key := range new {
		ids[i] = at[key]
	}
	return c.history.contents(ids, func(i int, content []byte) {
		path, _, _ := strings.Cut(new[i], "\x00")
		found := secretsIn(path, content)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.looked[new[i]] = found
	})
}

// heads returns the latest commit of each history that is there.
func (h *History) heads() (map[string]string, error) {
	heads := map[string]string{}
	if !h.exists() {
		return heads, nil
	}
	out, err := h.git(nil, "for-each-ref", "--format=%(refname) %(objectname)", main, copied, seenUpTo)
	for line := range strings.Lines(string(out)) {
		name, commit, _ := strings.Cut(strings.TrimSpace(line), " ")
		heads[name] = commit
	}
	return heads, err
}

// contents calls do with the content of each of ids, in their order. They are not read at once,
// since all notes of a project can take hundreds of megabytes.
func (h *History) contents(ids []string, do func(i int, content []byte)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	cmd := h.command(ctx, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(strings.Join(ids, "\n") + "\n")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	read := func() error {
		from := bufio.NewReader(out)
		for i, id := range ids {
			about, err := from.ReadString('\n') // <id> blob <size>
			fields := strings.Fields(about)
			if err != nil || len(fields) != 3 || fields[0] != id || fields[1] != "blob" {
				return fmt.Errorf("versions of notes: %q in place of the content %s: %w", strings.TrimSpace(about), id, errors.Join(err, fs.ErrInvalid))
			}
			size, err := strconv.Atoi(fields[2])
			if err != nil {
				return err
			}
			content := make([]byte, size+1)
			if _, err := io.ReadFull(from, content); err != nil {
				return err
			}
			do(i, content[:size])
		}
		return nil
	}
	err = read()
	if err != nil {
		cancel()
	}
	return errors.Join(err, cmd.Wait())
}

// write adds steps to the copy, notes that it is made of all versions there were, and returns
// its latest commit. Git refuses when another qbs added something meanwhile.
func (h *History) write(steps []step, heads map[string]string) (string, error) {
	if len(steps) == 0 && heads[seenUpTo] == heads[main] {
		return heads[copied], nil
	}
	var in bytes.Buffer
	from := heads[copied]
	for i, step := range steps {
		fmt.Fprintf(&in, "commit %s\nmark :%d\ncommitter qbs <qbs@localhost> %d +0000\ndata 0\n", copied, i+1, step.at.Unix())
		if from != "" {
			fmt.Fprintf(&in, "from %s\n", from)
		}
		from = fmt.Sprintf(":%d", i+1)
		paths := slices.Sorted(maps.Keys(step.files))
		for _, path := range paths { // first, or one would take a folder with it that has its name now
			if step.files[path] == "" {
				fmt.Fprintf(&in, "D \"%s\"\n", quoted.Replace(path))
			}
		}
		for _, path := range paths {
			if id := step.files[path]; id != "" {
				fmt.Fprintf(&in, "M 100644 %s \"%s\"\n", id, quoted.Replace(path))
			}
		}
		in.WriteString("\n")
	}
	fmt.Fprintf(&in, "reset %s\nfrom %s\n\n", seenUpTo, heads[main])
	if len(steps) > 0 {
		fmt.Fprintf(&in, "get-mark :%d\n", len(steps))
	}
	in.WriteString("done\n")
	out, err := h.git(&in, "fast-import", "--quiet", "--done")
	if err != nil || len(steps) == 0 {
		return heads[copied], err
	}
	return strings.TrimSpace(string(out)), nil
}

// command is Git on the repository, without any setting of the user's.
func (h *History) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir", h.repository, "--literal-pathspecs"}, args...)...)
	// Git for Windows knows /dev/null too. GitHub takes no other hash than sha1.
	cmd.Env = append(cards.GitEnviron(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_COUNT=0",
		"GIT_CONFIG_PARAMETERS=", "GIT_DEFAULT_HASH=sha1", "GIT_DEFAULT_REF_FORMAT=files", "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = time.Second
	return cmd
}
