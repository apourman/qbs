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

// madeFor is the latest commit that was made for a place, in the same repository as the
// versions. Only what is made so is ever sent (docs/adr/0008-saving-notes.md).
func madeFor(place notes.SavingPlace) string { return "refs/qbs/" + string(place) }

// Copy implements notes.Copy with the versions of the notes.
type Copy struct {
	history *History
	name    string
	// cards are the files that may say whether the notes may be saved online.
	cards func() []string

	// building is held by each Build, and choosing by each change of what the user chose.
	building, choosing sync.Mutex

	mu   sync.Mutex
	left []notes.LeftOut
	// built says what the last Build for a place went by, when it had nothing new.
	built map[notes.SavingPlace]string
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
			h.copies[history] = &Copy{history: history, name: name, cards: cards, built: map[notes.SavingPlace]string{}, looked: map[string][]notes.Finding{}}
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
// says no in a notes folder that the user has left still says no. A file of that name beside the
// code is no card: it can come with a repository that somebody else made.
func (h *Histories) cardsOf(name string, history *History) []string {
	folders, _ := h.Disk.NotesFolders()
	homes := []string{}
	for _, folder := range folders {
		homes = append(homes, filepath.Join(folder, name))
	}
	if found, err := history.find(); err == nil && found.Apart {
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

// FolderOf implements notes.Copy.
func (c *Copy) FolderOf(path string) string {
	kind, _, _ := strings.Cut(path, "/")
	found, _ := c.history.find()
	return found.Folders[kind].Path
}

// chosen is what the user chose for one project, and what was sent of it. It is a file in the
// repository's folder, which Git does not look at and does not push.
type chosen struct {
	Online notes.Choice `json:",omitempty"`
	// None are the marks of findings that are no secret, by the user's word.
	None []string `json:",omitempty"`
	// Here are the files that stay on this computer, by the user's word.
	Here []string                   `json:",omitempty"`
	Sent map[notes.SavingPlace]sent `json:",omitempty"`
}

// sent is a notes.Sent in that file.
type sent struct {
	Server, Repository, Branch string
	Commit, Of                 string
	At                         time.Time
	Trying                     notes.Made
	Stuck                      shared.WhyNotSent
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
	// Another qbs may do so too, and no "no" of the user's may be lost.
	defer cards.Hold(filepath.Join(c.Dir(), chosenFile))()
	is, err := c.chosen()
	if err != nil {
		return err
	}
	change(&is)
	text, err := json.Marshal(is)
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(c.Dir(), chosenFile), text)
}

// Choice implements notes.Copy. What a card says is remembered, for when it is gone.
func (c *Copy) Choice() (notes.Choice, error) {
	is, err := c.chosen()
	if err != nil {
		return notes.NotAsked, err
	}
	var says []notes.Choice
	for _, path := range c.cards() {
		text, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return notes.NotAsked, err
		}
		if online, asked := cards.SavedOnline(string(text)); asked {
			says = append(says, notes.ChoiceOf(online))
		}
	}
	choice := notes.Decide(says, is.Online)
	if choice == is.Online {
		return choice, nil
	}
	return choice, c.choose(func(is *chosen) { is.Online = choice })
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
	return notes.Sent(is.Sent[place]), err
}

// Remember implements notes.Copy.
func (c *Copy) Remember(place notes.SavingPlace, now notes.Sent) error {
	return c.choose(func(is *chosen) {
		if is.Sent == nil {
			is.Sent = map[notes.SavingPlace]sent{}
		}
		is.Sent[place] = sent(now)
	})
}

// Hold implements notes.Copy.
func (c *Copy) Hold() (release func()) { return cards.Hold(filepath.Join(c.Dir(), "qbs-sending")) }

// LeftOut implements notes.Copy.
func (c *Copy) LeftOut() []notes.LeftOut {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.left)
}

// Large implements notes.Copy.
func (c *Copy) Large() []notes.Large { return c.history.large() }

// Settle implements notes.Copy. LeftOut has it at once.
func (c *Copy) Settle(path, id string, save bool) error {
	c.building.Lock()
	defer c.building.Unlock()
	left := c.LeftOut()
	i := slices.IndexFunc(left, func(l notes.LeftOut) bool { return l.Path == path })
	if i < 0 || left[i].ID != id {
		return notes.ErrChanged
	}
	err := c.choose(func(is *chosen) {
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
	if err != nil {
		return err
	}
	if left[i].Chosen = true; save {
		left = slices.Delete(left, i, i+1)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.left = left
	return nil
}

// Build implements notes.Copy.
func (c *Copy) Build(place notes.SavingPlace, arrived notes.Sent) (notes.Made, error) {
	c.building.Lock()
	defer c.building.Unlock()
	h, none := c.history, notes.Made{}
	if _, err := h.KeepAll(); err != nil {
		return none, err
	}
	is, err := c.chosen()
	if err != nil || !h.exists() {
		return none, err
	}
	head, err := h.latest()
	if err != nil || head == "" {
		return none, err
	}
	same := notes.Made{Commit: arrived.Commit, Of: head}
	by := fmt.Sprintf("%s %s %q %q", head, arrived.Commit, is.None, is.Here)
	c.mu.Lock()
	known := c.built[place] == by
	c.mu.Unlock()
	if known {
		return same, nil
	}
	copying := notes.Copying{Here: is.Here, Found: func(path, id string) []notes.Finding { return c.found(is, path, id) }}
	if copying.Now, err = h.tree(head); err != nil {
		return none, err
	}
	// The versions keep a loose note whose folder became a project's. It is that one's now,
	// which may be to stay here.
	maps.DeleteFunc(copying.Now, func(path, _ string) bool { return !h.mine(path) })
	if copying.There, err = h.tree(arrived.Commit); err != nil {
		return none, err
	}
	if copying.At, copying.Since, err = h.versionsSince(arrived.Of, head); err != nil {
		return none, err
	}
	if err := c.lookThrough(copying.News()); err != nil {
		return none, err
	}
	steps, left := copying.Steps()
	made := same
	if len(steps) > 0 {
		if made.Commit, err = h.write(madeFor(place), arrived.Commit, steps); err != nil {
			return none, err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.left = left; len(steps) == 0 {
		c.built[place] = by
	}
	return made, nil
}

// versionsSince returns the versions after since, or all when that is "", up to head, and when
// head was made.
func (h *History) versionsSince(since, head string) (time.Time, []notes.CopyVersion, error) {
	made, err := h.git(nil, "log", "-1", "--format=%ct", head)
	if err != nil {
		return time.Time{}, nil, err
	}
	seconds, _ := strconv.ParseInt(strings.TrimSpace(string(made)), 10, 64)
	args := []string{"--reverse", "--no-renames"}
	if since != "" {
		args = append(args, "^"+since)
	}
	records, err := h.logOf(head, args...)
	var all []notes.CopyVersion
	for _, r := range records {
		if r.did != 'D' {
			all = append(all, notes.CopyVersion{In: r.in, At: r.at, Path: r.now, ID: r.is})
		}
	}
	return time.Unix(seconds, 0), all, err
}

// found returns what still speaks against sending the content called id of the file at path.
// lookThrough has looked through it.
func (c *Copy) found(is chosen, path, id string) []notes.Finding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(c.looked[path+"\x00"+id]), func(f notes.Finding) bool { return slices.Contains(is.None, f.Mark) })
}

// lookThrough looks for keys and passwords in the contents of versions, once in each.
func (c *Copy) lookThrough(versions []notes.CopyVersion) error {
	new := map[string]string{}
	c.mu.Lock()
	for _, v := range versions {
		if _, known := c.looked[v.Path+"\x00"+v.ID]; !known {
			new[v.Path+"\x00"+v.ID] = v.ID
		}
	}
	c.mu.Unlock()
	if len(new) == 0 {
		return nil
	}
	keys := slices.Sorted(maps.Keys(new))
	ids := make([]string, len(keys))
	for i, key := range keys {
		ids[i] = new[key]
	}
	return c.history.contents(ids, func(i int, content []byte) {
		path, _, _ := strings.Cut(keys[i], "\x00")
		found := secretsIn(path, content)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.looked[keys[i]] = found
	})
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

// write makes a commit of each step after the commit from, or after none when that is "", has
// ref lead to the last, and returns it. What ref led to before, which never arrived, goes.
func (h *History) write(ref, from string, steps []notes.CopyStep) (string, error) {
	var in bytes.Buffer
	for i, step := range steps {
		fmt.Fprintf(&in, "commit %s\nmark :%d\ncommitter qbs <qbs@localhost> %d +0000\ndata 0\n", ref, i+1, step.At.Unix())
		if from != "" {
			fmt.Fprintf(&in, "from %s\n", from)
		}
		from = fmt.Sprintf(":%d", i+1)
		paths := slices.Sorted(maps.Keys(step.Files))
		for _, path := range paths { // first, or one would take a folder with it that has its name now
			if step.Files[path] == "" {
				fmt.Fprintf(&in, "D \"%s\"\n", quoted.Replace(path))
			}
		}
		for _, path := range paths {
			if id := step.Files[path]; id != "" {
				fmt.Fprintf(&in, "M 100644 %s \"%s\"\n", id, quoted.Replace(path))
			}
		}
		in.WriteString("\n")
	}
	fmt.Fprintf(&in, "get-mark :%d\ndone\n", len(steps))
	out, err := h.git(&in, "fast-import", "--quiet", "--done", "--force")
	return strings.TrimSpace(string(out)), err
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
