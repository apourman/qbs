package domain_test

import (
	"runtime"
	"slices"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestWhereAProjectIsAsPeopleWriteIt(t *testing.T) {
	here := machine.Rooted("/home/sam/box")
	for typed, want := range map[string]projects.Source{
		`\\wsl.localhost\Ubuntu\home\sam\box`:    {Place: shared.Place{WSL: true, Distro: "Ubuntu", Folder: "/home/sam/box"}},
		`"\\wsl$\Ubuntu-24.04\home\sam\box\"`:    {Place: shared.Place{WSL: true, Distro: "Ubuntu-24.04", Folder: "/home/sam/box"}},
		"//wsl.localhost/Ubuntu/home/sam/box":    {Place: shared.Place{WSL: true, Distro: "Ubuntu", Folder: "/home/sam/box"}},
		"/home/sam/box/":                         {Place: shared.Place{WSL: true, Folder: "/home/sam/box"}},
		"https://git.example.com/sam/box.git":    {Address: "https://git.example.com/sam/box.git"},
		"git@github.com:sam/box.git":             {Address: "git@github.com:sam/box.git"},
		"ssh://git@git.example.com:2222/sam/box": {Address: "ssh://git@git.example.com:2222/sam/box"},
	} {
		if got, refusal := projects.SourceAt(typed, true); got != want || refusal != "" {
			t.Errorf("%s: %+v, %q", typed, got, refusal)
		}
	}
	if got, refusal := projects.SourceAt(here, runtime.GOOS == "windows"); got.Place != (shared.Place{Folder: here}) || refusal != "" {
		t.Errorf("%+v, %q", got, refusal)
	}
	for _, typed := range []string{"", "box", "ext::sh -c touch", "file:///home/sam/box", "a\nb", "-u"} {
		if got, refusal := projects.SourceAt(typed, false); refusal == "" {
			t.Errorf("%q was taken for %+v", typed, got)
		}
	}
	if got := (projects.Source{Address: "https://sam:secret@git.example.com/sam/box"}).String(); got != "https://git.example.com/sam/box" {
		t.Errorf("shown as %s", got)
	}
}

func TestKindsOfWhatGitLeavesOut(t *testing.T) {
	for path, want := range map[string]projects.IgnoredKind{
		".env": projects.IsSettings, "app/.env.local": projects.IsSettings, "src/appsettings.Development.json": projects.IsSettings, "certs/dev.pem": projects.IsSettings, "local.properties": projects.IsSettings,
		"node_modules/": projects.IsMade, "web/dist/": projects.IsMade, "bin/": projects.IsMade, "a.log": projects.IsMade, ".pytest_cache/": projects.IsMade, ".venv/": projects.IsMade,
		"data/": projects.IsOther, "assets/raw/": projects.IsOther, "saves.db": projects.IsOther, "secrets/": projects.IsOther,
	} {
		if got := projects.KindOf(path); got != want {
			t.Errorf("%s is %s, want %s", path, got, want)
		}
	}
}

func TestOnlyKnownSettingsComeAlong(t *testing.T) {
	config := projects.Config{
		"user.name": {"Sam"}, "remote.origin.url": {"git@example.com:a/b"}, "remote.origin.fetch": {"+x:y"}, "branch.main.merge": {"refs/heads/main"}, "forgejo.mirror": {"no"},
		"core.fsmonitor": {"/spy"}, "core.sshcommand": {"/spy"}, "core.bare": {"false"}, "alias.st": {"!spy"}, "remote.origin.uploadpack": {"/spy"}, "branch.main.description": {"x"},
	}
	var comes []string
	for name := range config.Comes() {
		comes = append(comes, name)
	}
	slices.Sort(comes)
	if want := []string{"branch.main.merge", "forgejo.mirror", "remote.origin.url", "user.name"}; !slices.Equal(comes, want) {
		t.Errorf("come along: %v", comes)
	}
	if got, want := config.Stays(), []string{"alias.st", "core.fsmonitor", "core.sshcommand", "remote.origin.uploadpack"}; !slices.Equal(got, want) {
		t.Errorf("stay: %v", got)
	}
}

func TestTheNewerSideOfABranchCounts(t *testing.T) {
	for _, c := range []struct {
		branch        projects.Branch
		server, apart bool
	}{
		{projects.Branch{Behind: 2}, true, false}, {projects.Branch{Newer: true}, true, false}, {projects.Branch{Ahead: 1}, false, false},
		{projects.Branch{Ahead: 1, Behind: 1}, false, true}, {projects.Branch{Ahead: 1, Newer: true}, false, true}, {projects.Branch{New: true}, false, false}, {projects.Branch{}, false, false},
	} {
		if c.branch.FromServer() != c.server || c.branch.Apart() != c.apart {
			t.Errorf("%+v: from the server %v, apart %v", c.branch, c.branch.FromServer(), c.branch.Apart())
		}
	}
}

func TestWhereGitMayGo(t *testing.T) {
	for _, address := range []string{"https://example.com/me/box.git", "ssh://git@[::1]:2222/me/box", "git@github.com:me/box.git", "/home/sam/box.git", `C:\git\box.git`, "../box.git"} {
		if !projects.Reachable(address) {
			t.Errorf("%q is refused", address)
		}
	}
	for _, address := range []string{"", "--upload-pack=touch x;", "-oProxyCommand=x@host:box", `\\attacker\share\box`, "//attacker/share/box", `/\attacker\share`, "file://attacker/share/box", "ext::sh -c x", "hg::https://example.com/box"} {
		if projects.Reachable(address) {
			t.Errorf("%q is allowed", address)
		}
	}
	config := projects.Config{"remote.origin.url": {"--upload-pack=x"}, "remote.other.url": {"https://example.com/b"}, "branch.main.remote": {"//attacker/share"}, "branch.next.remote": {"origin"}}
	comes := config.Comes()
	if len(comes) != 2 || comes.One("remote.other.url") == "" || comes.One("branch.next.remote") != "origin" {
		t.Errorf("come along: %v", comes)
	}
	if got := config.Stays(); !slices.Equal(got, []string{"remote.origin.url"}) {
		t.Errorf("stay: %v", got)
	}
}
