package data_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	files "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	names "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// secret is made up, as is every other key in these tests.
const secret = "Password: hunter2!\n"

// copyOf returns what may leave this computer of the project, or of none when it is "".
func (k kept) copyOf(of *files.Histories, project string) notes.Copy {
	k.Helper()
	copies, err := of.Copies()
	if err != nil {
		k.Fatal(err)
	}
	i := slices.IndexFunc(copies, func(c notes.Copy) bool { return c.Project() == project })
	if i < 0 {
		k.Fatalf("there is no copy of %q", project)
	}
	return copies[i]
}

// build makes what GitHub gets next, and remembers that it arrived.
func (k kept) build(c notes.Copy) string {
	k.Helper()
	return k.buildFor(c, notes.OnGitHub)
}

func (k kept) buildFor(c notes.Copy, place notes.SavingPlace) string {
	k.Helper()
	sent, err := c.Sent(place)
	if err != nil {
		k.Fatal(err)
	}
	made, err := c.Build(place, sent)
	if err != nil {
		k.Fatal(err)
	}
	sent.Commit, sent.Of = made.Commit, made.Of
	if err := c.Remember(place, sent); err != nil {
		k.Fatal(err)
	}
	return made.Commit
}

func (k kept) git(dir string, args ...string) string {
	k.Helper()
	out, err := exec.Command("git", append([]string{"--git-dir", dir}, args...)...).CombinedOutput()
	if err != nil {
		k.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// arrives sends commit of c as a server gets it, and returns everything the server then has:
// each content and each name that was ever in it.
func (k kept) arrives(c notes.Copy, commit string) (all string, paths []string) {
	k.Helper()
	there := filepath.Join(k.TempDir(), "there.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", there).CombinedOutput(); err != nil {
		k.Fatal(string(out))
	}
	k.git(c.Dir(), "push", "-q", there, commit+":refs/heads/"+notes.Branch(c.Dir()))
	for line := range strings.Lines(k.git(there, "cat-file", "--batch-all-objects", "--batch-check=%(objectname) %(objecttype)")) {
		id, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		all += k.git(there, "cat-file", "-p", id) + "\n"
	}
	list := k.git(there, "ls-tree", "-r", "-z", "--name-only", notes.Branch(c.Dir()))
	return all, strings.FieldsFunc(list, func(r rune) bool { return r == 0 })
}

func leftOut(c notes.Copy) (paths []string) {
	left := c.LeftOut()
	for _, l := range left {
		paths = append(paths, l.Path)
	}
	return paths
}

func TestAKeyIsInNoVersionThatLeaves(t *testing.T) {
	k := keeps(t)
	of := k.open()
	h := k.history(func() *files.Histories { k.write("research/router.md", "# Router\n\nBefore the key.\n"); return of }())
	k.all(h)
	k.write("research/router.md", "# Router\n\n"+secret)
	k.write("research/plan.md", "First plan.\n")
	k.write("research/gone.md", "Deleted before it was saved.\n")
	k.write("research/gone-key.md", "AKIA"+"Q3EGR7ZDN5TXWB2K and more\n")
	k.all(h)
	k.remove("research/gone.md")
	k.remove("research/gone-key.md")
	k.write("research/plan.md", "Second plan.\n")
	k.all(h)

	c := k.copyOf(of, "shop")
	first := k.build(c)
	all, paths := k.arrives(c, first)
	k.same("what is there", paths, "research/plan.md")
	k.same("left out", leftOut(c), "research/router.md")
	for _, no := range []string{"hunter2", "Before the key", "router.md", "AKIA", "gone.md", "Deleted before"} {
		if strings.Contains(all, no) {
			t.Errorf("%q left this computer", no)
		}
	}
	if !strings.Contains(all, "First plan.") || !strings.Contains(all, "Second plan.") {
		t.Error("the versions of a clean note did not go along")
	}
	if strings.Contains(all, k.dir) || strings.Contains(all, "author qbs <qbs@localhost>") == false {
		t.Errorf("a commit names the user or the folder:\n%s", all)
	}
	left := c.LeftOut()
	if found := left[0].Found; len(found) != 1 || found[0].Line != 3 || found[0].What != "a password" {
		t.Errorf("found %+v", found)
	}

	// Without the key it goes, from then on. The versions with it still do not.
	k.write("research/router.md", "# Router\n\nThe key is in my password manager.\n")
	second := k.build(c)
	all, paths = k.arrives(c, second)
	k.same("what is there then", paths, "research/plan.md", "research/router.md")
	k.same("nothing is left out", leftOut(c))
	if strings.Contains(all, "hunter2") || strings.Contains(all, "Before the key") {
		t.Error("a version with the key left this computer")
	}
	k.git(c.Dir(), "merge-base", "--is-ancestor", first, second)

	// A key that comes into a note that was saved takes the note out again.
	k.write("research/plan.md", "Third plan.\n\n"+secret)
	third := k.build(c)
	all, paths = k.arrives(c, third)
	k.same("the note with a new key", paths, "research/router.md")
	if strings.Contains(all, "hunter2") {
		t.Error("the new key left this computer")
	}
	k.git(c.Dir(), "merge-base", "--is-ancestor", second, third)

	// Here all versions are as they were, and another qbs comes to the same.
	k.same("versions", k.was(h, "research/router.md"), "# Router\n\nThe key is in my password manager.\n", "# Router\n\n"+secret, "# Router\n\nBefore the key.\n")
	if again := k.build(k.copyOf(k.open(), "shop")); again != third {
		t.Errorf("another qbs has %s, not %s", again, third)
	}
}

func TestTheUserSettlesWhatWasLeftOut(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "# A\n\n"+secret)
	k.write("research/b.md", "Fine.\n")
	of := k.open()
	c := k.copyOf(of, "shop")
	k.build(c)
	left := c.LeftOut()
	if len(left) != 1 || left[0].Path != "research/a.md" {
		t.Fatalf("left out %+v", left)
	}
	if err := c.Settle("research/a.md", strings.Repeat("0", 40), true); !errors.Is(err, notes.ErrChanged) {
		t.Errorf("another content was settled: %v", err)
	}
	if err := c.Settle("research/a.md", left[0].ID, true); err != nil {
		t.Fatal(err)
	}
	_, paths := k.arrives(c, k.build(c))
	k.same("once the user says it is no key", paths, "research/a.md", "research/b.md")
	k.write("research/a.md", "# More\n\n"+secret+"\nPassword: another1\n")
	k.build(c)
	k.same("another key in it", leftOut(c), "research/a.md")
	left = c.LeftOut()
	if len(left[0].Found) != 1 {
		t.Errorf("found %+v, not only the new one", left[0].Found)
	}

	// Kept here by choice, also by a qbs that starts anew.
	if err := c.Settle("research/a.md", left[0].ID, false); err != nil {
		t.Fatal(err)
	}
	k.write("research/a.md", "Clean now, and private.\n")
	c = k.copyOf(k.open(), "shop")
	all, paths := k.arrives(c, k.build(c))
	k.same("kept here", paths, "research/b.md")
	if left = c.LeftOut(); len(left) != 1 || !left[0].Chosen || strings.Contains(all, "and private") {
		t.Errorf("left out %+v", left)
	}
	if err := c.Settle("research/a.md", left[0].ID, true); err != nil {
		t.Fatal(err)
	}
	_, paths = k.arrives(c, k.build(c))
	k.same("saved after all", paths, "research/a.md", "research/b.md")
}

// What one place has says nothing about another, which may be on somebody else's computer.
func TestAPlaceGetsNothingThatWasMadeForAnother(t *testing.T) {
	k := keeps(t)
	k.write("research/gone.md", "Deleted since.\n")
	k.write("research/mine.md", "A clean draft.\n")
	k.write("research/b.md", "First.\n")
	c := k.copyOf(k.open(), "shop")
	_, paths := k.arrives(c, k.buildFor(c, notes.InForgejo))
	k.same("in Forgejo", paths, "research/b.md", "research/gone.md", "research/mine.md")
	k.remove("research/gone.md")
	k.write("research/mine.md", "Private now.\n\n"+secret)
	k.write("research/b.md", "Second.\n")
	k.buildFor(c, notes.InForgejo)
	if err := c.Settle("research/mine.md", c.LeftOut()[0].ID, false); err != nil {
		t.Fatal(err)
	}
	k.write("research/mine.md", "Clean, and kept here.\n")

	all, paths := k.arrives(c, k.build(c))
	k.same("on GitHub", paths, "research/b.md")
	for _, no := range []string{"gone.md", "Deleted since", "mine.md", "clean draft", "kept here"} {
		if strings.Contains(all, no) {
			t.Errorf("%q went from Forgejo to GitHub", no)
		}
	}
	if !strings.Contains(all, "First.") || !strings.Contains(all, "Second.") {
		t.Error("the versions of a note that is there did not go along")
	}

	// What was made and never arrived is no part of what goes later either.
	k.write("research/short.md", "Here for a moment.\n")
	sent, _ := c.Sent(notes.OnGitHub)
	if _, err := c.Build(notes.OnGitHub, sent); err != nil {
		t.Fatal(err)
	}
	k.remove("research/short.md")
	k.write("research/b.md", "Third.\n")
	all, _ = k.arrives(c, k.build(c))
	if strings.Contains(all, "short.md") || strings.Contains(all, "for a moment") || !strings.Contains(all, "Third.") {
		t.Error("a note that was deleted before it arrived went along")
	}
}

func TestALaterNoteOfANameTakesNothingOfTheEarlierAlong(t *testing.T) {
	k := keeps(t)
	of := k.open()
	k.write("research/todo.md", "Old and private.\n")
	h := k.history(of)
	k.all(h)
	k.remove("research/todo.md")
	k.write("research/draft.md", "The draft, which got another name.\n")
	k.all(h)
	k.remove("research/draft.md")
	k.write("research/final.md", "Final.\n")
	k.all(h)
	k.write("research/todo.md", "New.\n")
	k.write("research/draft.md", "Another.\n")
	c := k.copyOf(of, "shop")
	all, paths := k.arrives(c, k.build(c))
	k.same("what is there", paths, "research/draft.md", "research/final.md", "research/todo.md")
	for _, no := range []string{"Old and private", "got another name"} {
		if strings.Contains(all, no) {
			t.Errorf("%q left this computer", no)
		}
	}
}

func TestACardThatTurnsBackOrComesBackIsANo(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "one")
	card := filepath.Join(k.versions+"-of", "shop", "project.md")
	c := k.copyOf(k.open(), "shop")
	k.build(c)
	says := func(text string, at time.Time) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Dir(card), 0o755), os.WriteFile(card, []byte(text), 0o644), os.Chtimes(card, at, at)); err != nil {
			t.Fatal(err)
		}
	}
	want := func(when string, want notes.Choice) {
		t.Helper()
		if got, err := c.Choice(); err != nil || got != want {
			t.Errorf("%s it is %q, %v", when, got, err)
		}
	}
	// The user turns the first line of a new card to true, and later back.
	says("---\nsave-online: true\nsave-online-asked: false\n---\n", time.Now())
	want("turned on in the card", notes.Online)
	text, err := os.ReadFile(card)
	if err != nil || strings.Contains(string(text), "asked") {
		t.Fatalf("the card, %v:\n%s", err, text)
	}
	says(strings.Replace(string(text), "true", "false", 1), time.Now())
	want("turned off again", notes.OnlyHere)

	// The card is away while the user says no on the page.
	if err := os.Remove(card); err != nil {
		t.Fatal(err)
	}
	if err := c.Choose(notes.OnlyHere); err != nil {
		t.Fatal(err)
	}
	says("---\nsave-online: true\n---\n", time.Now().Add(-time.Hour))
	want("when an old card is back", notes.OnlyHere)
	if text, _ := os.ReadFile(card); !strings.Contains(string(text), "save-online: false") {
		t.Errorf("the old card:\n%s", text)
	}
	says("---\nsave-online: true\n---\n", time.Now().Add(time.Hour))
	want("when the card is changed afterwards", notes.Online)
}

func TestFoldersAndFilesThatTakeEachOthersNames(t *testing.T) {
	k := keeps(t)
	of := k.open()
	k.write("research/a", "a file")
	c := k.copyOf(of, "shop")
	k.build(c)
	k.remove("research/a")
	k.write("research/a/b.md", "in a folder")
	k.all(k.history(of))
	k.write("research/a/b.md", "in a folder, later")
	k.write("research/c.md", "more")
	_, paths := k.arrives(c, k.build(c))
	k.same("a folder in place of a file", paths, "research/a/b.md", "research/c.md")
	k.remove("research/a")
	k.write("research/a", "a file again")
	_, paths = k.arrives(c, k.build(c))
	k.same("a file in place of a folder", paths, "research/a", "research/c.md")
}

func TestLooseNotesThatBecameAProjectsStayHere(t *testing.T) {
	k := keeps(t)
	folder := k.versions + "-of"
	put := func(path, text string) {
		t.Helper()
		at := filepath.Join(folder, filepath.FromSlash(path))
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(k.dir), 0o755); err != nil {
		t.Fatal(err)
	}
	put("Loose notes/idea.md", "An idea.\n")
	put("client/first.md", "For the client only.\n")
	of := k.open()
	loose, err := of.Loose()
	if err != nil {
		t.Fatal(err)
	}
	k.all(loose)
	put("client/project.md", "---\nsave-online: false\n---\n")
	c := k.copyOf(of, "")
	all, paths := k.arrives(c, k.build(c))
	k.same("loose notes", paths, "loose/Loose notes/idea.md")
	if strings.Contains(all, "client") {
		t.Error("the client's notes or name left this computer")
	}

	// Its folder moved into another is still not theirs to send.
	put("Archive/client/first.md", "For the client only.\n")
	put("Archive/client/project.md", "---\nsave-online: false\n---\n")
	if err := os.RemoveAll(filepath.Join(folder, "client")); err != nil {
		t.Fatal(err)
	}
	all, paths = k.arrives(c, k.build(c))
	k.same("loose notes then", paths, "loose/Loose notes/idea.md")
	if strings.Contains(all, "client") {
		t.Error("the moved project's notes or name left this computer")
	}
}

func TestACardDecidesWhetherNotesLeave(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "one")
	card := filepath.Join(k.versions+"-of", "shop", "project.md")
	c := k.copyOf(k.open(), "shop")
	k.build(c)
	want := func(when string, want notes.Choice) {
		t.Helper()
		if got, err := k.copyOf(k.open(), "shop").Choice(); err != nil || got != want {
			t.Errorf("%s it is %q, %v", when, got, err)
		}
	}
	says := func(text string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Dir(card), 0o755), os.WriteFile(card, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	want("without a card", notes.NotAsked)
	// A repository of somebody else's can hold a file of that name.
	if err := os.WriteFile(filepath.Join(k.dir, "project.md"), []byte("---\nsave-online: true\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want("with such a file beside the code", notes.NotAsked)
	says("---\nname: \"Shop\"\nsave-online: false\nsave-online-asked: false\n---\n\nText.\n")
	want("before anybody was asked", notes.NotAsked)
	says("---\nname: \"Shop\"\n---\n")
	want("with a card that says nothing", notes.NotAsked)
	for _, no := range []string{"save-online: false", `Save-Online: "no"`, "save-online: off # for a client", "save-online: maybe", "save-online:", "save-online: true\nsave-online: false"} {
		says("---\nsave-online: true\n---\n")
		want("with a yes", notes.Online)
		says("---\n" + no + "\n---\n")
		want("with "+no, notes.OnlyHere)
	}
	if err := os.Remove(card); err != nil {
		t.Fatal(err)
	}
	want("when the card is gone", notes.OnlyHere)

	// What the user chooses on the page goes into the card, and nothing else changes there.
	says("---\nname: \"Shop\"\nsave-online: false\nsave-online-asked: false\nnotes: beside\n---\n\nText.\n")
	if err := c.Choose(notes.Online); err != nil {
		t.Fatal(err)
	}
	want("once chosen", notes.Online)
	if text, _ := os.ReadFile(card); string(text) != "---\nname: \"Shop\"\nsave-online: true\nnotes: beside\n---\n\nText.\n" {
		t.Errorf("the card:\n%s", text)
	}
	says("---\nname: \"Shop\"\n---\n\nText.\n")
	if err := c.Choose(notes.OnlyHere); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(card); string(text) != "---\nname: \"Shop\"\nsave-online: false\n---\n\nText.\n" {
		t.Errorf("the card:\n%s", text)
	}
	if err := os.WriteFile(filepath.Join(c.Dir(), "qbs-saving.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Choice(); err == nil || got == notes.Online {
		t.Errorf("choices that cannot be read: %q, %v", got, err)
	}
	if _, err := c.Build(notes.OnGitHub, notes.Sent{}); err == nil {
		t.Error("a copy was made without knowing what stays here")
	}
}

func TestTheRulesFindKnownKeys(t *testing.T) {
	k := keeps(t)
	// In two parts, so that nobody's search for keys stops at this file.
	keys := map[string]string{
		"aws.md":     "AKIA" + "Q3EGR7ZDN5TXWB2K",
		"github.md":  "ghp_" + "x7Kq2ZpLw9RtVb4NcMd8YfGh3JsEa6Uu1TiO",
		"stripe.md":  "sk_live_" + "4eC39HqLyjWDarjtT1zdp7dc",
		"generic.md": `api_key = "` + "9fK2xQ7bLm4Zt8Wc1Rv6" + `"`,
		"slack.md":   "https://hooks.slack.com/services/" + "T0A1B2C3D/B0E1F2G3H/aB3dE5gH7jK9mN1pQ3sT5vX7",
	}
	for name, key := range keys {
		k.write("research/"+name, "# Note\n\nIt is "+key+" here.\n")
	}
	k.write("research/plain.md", "# Keys\n\nPress a key. The API key goes in $API_KEY, as `api_key: ${API_KEY}`.\nCommit 9fceb02d0ae598e95dc970b74767f19372d61af8.\n")
	c := k.copyOf(k.open(), "shop")
	began := time.Now()
	all, paths := k.arrives(c, k.build(c))
	t.Logf("it took %v", time.Since(began))
	k.same("what is clean", paths, "research/plain.md")
	for name, key := range keys {
		if strings.Contains(all, key) {
			t.Errorf("the key in %s left this computer", name)
		}
	}
	left := c.LeftOut()
	said, _ := json.Marshal(left)
	for _, key := range keys {
		if strings.Contains(string(said), key) {
			t.Errorf("what was found says the key: %s", said)
		}
	}
}

// Such a link can come with the code, from somebody else or a worker.
func TestALinkToAnotherProjectsNotesTakesNoneAlong(t *testing.T) {
	k := keeps(t)
	other := filepath.Join(filepath.Dir(k.dir), "client", ".research")
	home := filepath.Join(k.versions+"-of", "shop", "specs")
	for _, dir := range []string{other, home, filepath.Join(k.dir, ".backlog")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for at, text := range map[string]string{filepath.Join(other, "plan.md"): "For the client only.\n", filepath.Join(home, "a.md"): "The shop's own.\n"} {
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	machine.Link(t, other, filepath.Join(k.dir, ".research"))
	machine.Link(t, home, filepath.Join(k.dir, ".specs")) // its own folder in the notes folder
	k.write("backlog/items/001-a.md", "One.\n")
	c := k.copyOf(k.open(), "shop")
	all, paths := k.arrives(c, k.build(c))
	k.same("what goes", paths, "backlog/items/001-a.md", "specs/a.md")
	if strings.Contains(all, "client") || strings.Contains(all, "plan.md") {
		t.Error("the client's notes went along")
	}
	left := c.LeftOut()
	if len(left) != 1 || left[0].Path != "research/plan.md" || left[0].Found[0].What != notes.Away {
		t.Fatalf("left out %+v", left)
	}
	// The answer counts for all in that folder, those that come later too.
	if err := c.Settle("research/plan.md", left[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "later.md"), []byte("Later.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	k.build(c)
	if left = c.LeftOut(); len(left) != 2 || !left[0].Chosen || !left[1].Chosen {
		t.Errorf("kept here: %+v", left)
	}
	if err := c.Settle("research/plan.md", left[1].ID, true); err != nil {
		t.Fatal(err)
	}
	_, paths = k.arrives(c, k.build(c))
	k.same("once the user says so", paths, "backlog/items/001-a.md", "research/later.md", "research/plan.md", "specs/a.md")
	if err := os.WriteFile(filepath.Join(other, "keys.md"), []byte(secret), 0o644); err != nil {
		t.Fatal(err)
	}
	all, _ = k.arrives(c, k.build(c))
	if left = c.LeftOut(); len(left) != 1 || left[0].Path != "research/keys.md" || strings.Contains(all, "hunter2") {
		t.Errorf("a password in that folder: %+v", left)
	}
}

// Claude's settings can name one folder for the memories of all projects, which has those of
// projects that are to stay here too.
func TestMemoriesOfAllProjectsInOneFolderStayHere(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "One.\n")
	home := t.TempDir()
	shared := filepath.Join(home, "memories")
	project, err := filepath.EvalSymlinks(k.dir)
	if err != nil {
		t.Fatal(err)
	}
	disk := k.disk()
	disk.Home = home
	usual := disk.ClaudeMemory(project)
	for _, at := range []string{usual, shared} {
		if err := errors.Join(os.MkdirAll(at, 0o755), os.WriteFile(filepath.Join(at, "client.md"), []byte("The client pays late.\n"), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		at   string
		want []string
	}{{shared, []string{"research/a.md"}}, {usual, []string{"memory/client.md", "research/a.md"}}} {
		of := &files.Histories{Dir: t.TempDir(), Folder: filepath.Dir(project), Disk: disk, FindNotes: finder(func(project string) (names.Notes, error) {
			found, err := k.find(project)
			found.Folders[names.Memory] = names.NoteFolder{Path: c.at, There: true}
			return found, err
		})}
		copied := k.copyOf(of, "shop")
		all, paths := k.arrives(copied, k.build(copied))
		k.same("with memories in "+c.at, paths, c.want...)
		if strings.Contains(all, "pays late") != (c.at == usual) {
			t.Errorf("with memories in %s they went, or did not", c.at)
		}
	}
}

func TestAFolderThatBecomesTheProjectsOwnTakesNothingOldAlong(t *testing.T) {
	k := keeps(t)
	other, link := filepath.Join(filepath.Dir(k.dir), "client", ".research"), filepath.Join(k.dir, ".research")
	k.write("backlog/items/001-a.md", "One.\n")
	put := func(dir string, files map[string]string) {
		t.Helper()
		for name, text := range files {
			if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)); err != nil {
				t.Fatal(err)
			}
		}
	}
	put(other, map[string]string{"a.md": "The client's.\n", "b.md": "The client's too.\n", "keys.md": "Of the client. " + secret})
	machine.Link(t, other, link)
	c := k.copyOf(k.open(), "shop")
	k.build(c)
	left := c.LeftOut()
	if len(left) != 3 {
		t.Fatalf("left out %+v", left)
	}
	// A yes for the folder says nothing of the password in one of its files.
	if marks := left[2].Allows(); len(left[2].Found) != 2 || len(marks) != 1 {
		t.Errorf("a yes about %+v allows %d", left[2], len(marks))
	}
	if err := c.Settle("research/a.md", left[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	put(link, map[string]string{"a.md": "The shop's.\n", "b.md": "The shop's too.\n"})
	k.build(c)
	if left = c.LeftOut(); len(left) != 2 || !left[0].Chosen {
		t.Fatalf("what was kept here still is: %+v", left)
	}
	if err := c.Settle("research/a.md", left[0].ID, true); err != nil {
		t.Fatal(err)
	}
	all, paths := k.arrives(c, k.build(c))
	k.same("a yes for one file", paths, "backlog/items/001-a.md", "research/a.md")
	if strings.Contains(all, "client") || !strings.Contains(all, "The shop's.") {
		t.Error("what was kept while it was the client's folder went along")
	}
}

// Versions are kept every minute, whether or not notes are saved elsewhere.
func TestVersionsOfAnothersFolderNeverGo(t *testing.T) {
	put := func(dir, name, text string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	starts := func() (k kept, of *files.Histories, link string) {
		k = keeps(t)
		client := filepath.Join(filepath.Dir(k.dir), "client", ".research")
		put(client, "a.md", "The client's.\n")
		put(client, "b.md", "The client's too.\n")
		link = filepath.Join(k.dir, ".research")
		k.write("backlog/items/001-a.md", "One.\n")
		machine.Link(t, client, link)
		of = k.open()
		k.all(k.history(of))
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		return k, of, link
	}

	k, of, link := starts()
	put(link, "a.md", strings.Repeat("Too big for a version. ", 230_000))
	put(link, "b.md", "The shop's.\n")
	c := k.copyOf(of, "shop")
	all, paths := k.arrives(c, k.build(c))
	k.same("in a folder of its own since", paths, "backlog/items/001-a.md", "research/b.md")
	if strings.Contains(all, "client") {
		t.Error("the client's notes went along")
	}
	// A file that is there and cannot be kept is not deleted elsewhere.
	put(link, "b.md", strings.Repeat("Grown too big. ", 330_000))
	_, paths = k.arrives(c, k.build(c))
	k.same("with a file that grew", paths, "backlog/items/001-a.md", "research/b.md")
	put(link, "b.md", "The shop's, small again.\n")
	all, _ = k.arrives(c, k.build(c))
	if !strings.Contains(all, "small again") {
		t.Error("a file that is small again did not go")
	}
	if err := os.WriteFile(filepath.Join(c.Dir(), "qbs.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	put(link, "b.md", "Later.\n")
	all, paths = k.arrives(c, k.buildFor(c, notes.InForgejo))
	k.same("without knowing whose the versions are", paths, "backlog/items/001-a.md", "research/b.md")
	if strings.Contains(all, "client") || strings.Contains(all, "small again") || !strings.Contains(all, "Later.") {
		t.Error("versions went that may be of anybody's notes")
	}

	k, of, link = starts()
	partner := filepath.Join(filepath.Dir(k.dir), "partner")
	put(partner, "a.md", "The partner's.\n")
	machine.Link(t, partner, link)
	c = k.copyOf(of, "shop")
	k.build(c)
	left := c.LeftOut()
	if len(left) != 1 || left[0].Path != "research/a.md" {
		t.Fatalf("left out %+v", left)
	}
	if err := c.Settle("research/a.md", left[0].ID, true); err != nil {
		t.Fatal(err)
	}
	all, paths = k.arrives(c, k.build(c))
	k.same("behind another link, with a yes for that", paths, "backlog/items/001-a.md", "research/a.md")
	if strings.Contains(all, "client") || !strings.Contains(all, "The partner's.") {
		t.Error("the client's notes went along, or not the partner's")
	}
}
