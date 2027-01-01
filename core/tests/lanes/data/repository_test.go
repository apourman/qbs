package data_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/core/lanes/usecases"
)

// TestNoFolderOfAWorkersIsARepository has workers make folders that Git takes for a repository
// without the name .git, and runs Git in each folder that the user then has.
func TestNoFolderOfAWorkersIsARepository(t *testing.T) {
	// repository has sh make one in the folder at, of parts and with settings that start a program.
	repository := func(at, parts string) string {
		return "mkdir -p '" + at + "'; cd '" + at + "'; " + parts + "; echo 'ref: refs/heads/main' >HEAD; " +
			`printf '[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tworktree = .\n\tfsmonitor = "echo ran >>\\"$RAN\\"; false"\n' >config`
	}
	const folders = "mkdir -p objects refs; echo a >objects/a; echo a >refs/a"
	there := map[string]string{"tests/it/HEAD": "ref: refs/heads/main\n", "tests/it/objects/a": "a\n", "tests/it/refs/a": "a\n"}
	for name, c := range map[string]struct {
		had     map[string]string // what the project has before
		does    string
		at      string // the folder to run Git in
		refused bool
	}{
		"a folder among the code":                 {nil, repository("src/deep", folders), "src/deep", true},
		"the top of the project":                  {nil, repository(".", folders), ".", true},
		"a folder whose name starts with a space": {nil, repository(" src", folders), " src", true},
		"programs in the place of folders":        {nil, repository("src", "echo a >objects; echo a >refs; chmod +x objects refs; git update-index --add --chmod=+x objects refs"), "src", true},
		"a folder that says where the rest is":    {nil, repository("src", "mkdir -p ../rest/objects ../rest/refs; echo a >../rest/objects/a; echo a >../rest/refs/a; echo ../rest >commondir") + "; mv config ../rest", "src", true},
		"the last part of one":                    {map[string]string{"src/objects/a": "a\n", "src/refs/a": "a\n"}, repository("src", ":"), "src", true},
		"the settings of one that was there":      {there, repository("tests/it", ":"), "tests/it", true},
		"work beside one that was there":          {there, "echo b >tests/b.txt", "tests/it", false},
		"one that was there is taken away":        {there, "rm -r tests/it; echo b >tests/b.txt", "tests", false},
		"only some of one":                        {nil, repository("src", folders) + "; rm HEAD", "src", false},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLane(t)
			if c.had != nil {
				l.commit(c.had)
			}
			id := l.start("012-crane", "!run "+c.does, allChecked)
			if worker, _ := l.run(id); worker.Made == "" {
				t.Fatalf("it made nothing: %+v", worker)
			}
			refusal, err := usecases.NewCopyWorkUseCase(l.kept, l.code).Execute(t.Context(), usecases.CopyWorkInput{Project: l.project, ID: id})
			folder := l.worker(id).Copy
			if err != nil || (refusal != "") != c.refused || (folder == "") != c.refused {
				t.Errorf("the copy is at %q: %q, %v", folder, refusal, err)
			}
			before := l.git(l.project.Code, "rev-parse", "next")
			merged := l.bringIn(id).Merged
			if brought := l.git(l.project.Code, "rev-parse", "next") != before; brought == c.refused || (merged.Refusal != "") != c.refused {
				t.Errorf("brought in: %v, %+v", brought, merged)
			}
			ran := filepath.Join(l.home, "ran")
			for _, folder := range []string{folder, l.project.Code} {
				at := filepath.Join(folder, c.at)
				if folder == "" || !exists(at) {
					continue
				}
				status := exec.Command("git", "status")
				status.Dir, status.Env = at, append(os.Environ(), "RAN="+filepath.ToSlash(ran))
				said, _ := status.CombinedOutput()
				if os.Remove(ran) == nil {
					t.Errorf("Git ran a program of the worker's in %s: %s", at, said)
				}
			}
		})
	}
}

// TestNoRepositoryComesTogetherInTheProject has work that is a repository only with what is in the
// project's folder when it is brought in.
func TestNoRepositoryComesTogetherInTheProject(t *testing.T) {
	const head = "echo 'ref: refs/heads/main' >"
	for name, c := range map[string]struct {
		does    string
		user    func(l lane) // what the user does meanwhile
		refused bool
	}{
		"the rest is among the notes":       {"mkdir -p ~/qbs-notes/project/research/objects ~/qbs-notes/project/research/refs; mkdir -p .research; " + head + ".research/HEAD; git add -f .research/HEAD", nil, true},
		"the rest is ignored":               {"mkdir built; " + head + "built/HEAD; git add -f built/HEAD", func(l lane) { l.write("built/objects/a", ""); l.write("built/refs/a", "") }, true},
		"all of one is ignored":             {"mkdir -p built/it/hooks; echo a >built/it/hooks/post-commit; git add -f built", func(l lane) { l.git(l.project.Code, "init", "-q", "--bare", "--template=", "built/it") }, true},
		"the user added the rest":           {"mkdir src; " + head + "src/HEAD", func(l lane) { l.commit(map[string]string{"src/objects/a": "a\n", "src/refs/a": "a\n"}) }, true},
		"a file beside one that is ignored": {"mkdir built; echo a >built/a; git add -f built", func(l lane) { l.git(l.project.Code, "init", "-q", "--bare", "--template=", "built/it") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLane(t)
			l.commit(map[string]string{".gitignore": "built/\n.research/\n"})
			l.write(".research/a.md", "a\n") // a project without notes shares none
			id := l.start("012-crane", "!run "+c.does, allChecked)
			if worker, _ := l.run(id); worker.Made == "" {
				t.Fatalf("it made nothing: %+v", worker)
			}
			if c.user != nil {
				c.user(l)
			}
			before := l.git(l.project.Code, "rev-parse", "next")
			merged := l.bringIn(id).Merged
			if brought := l.git(l.project.Code, "rev-parse", "next") != before; brought == c.refused || (merged.Refusal != "") != c.refused {
				t.Errorf("brought in: %v, %+v", brought, merged)
			}
		})
	}
}

// A worker can take the HEAD out of one that the project had, and a project can itself be in the
// folder of a repository, beside its other worktrees.
func TestARepositoryOfTheUsersHoldsNothingUp(t *testing.T) {
	l := newLane(t)
	l.commit(map[string]string{"tests/it/HEAD": "ref: refs/heads/main\n", "tests/it/objects/a": "a\n", "tests/it/refs/a": "a\n"})
	around := filepath.Join(l.home, "around.git")
	l.git(l.home, "clone", "-q", "--bare", l.server, around)
	l.git(around, "worktree", "add", "-q", "code", "next")
	l.project.Code = filepath.Join(around, "code")
	id := l.start("012-crane", "!run mv tests/it/HEAD tests/it/HEAD.txt; echo b >b.txt", allChecked)
	l.run(id)
	if merged := l.bringIn(id).Merged; merged.Brought.Commit == "" {
		t.Errorf("it is not brought in: %+v", merged)
	}
}
