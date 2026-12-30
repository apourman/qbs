package domain

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Source is where a project to bring in is: in a folder, or only on a code server.
type Source struct {
	Place shared.Place
	// Address is that of its repository, or "" for a folder.
	Address string
}

// scp is an address as Git also takes it, such as git@example.com:me/recipe-box.git.
var scp = regexp.MustCompile(`^[\w.-]+@[\w.-]+:[^\s]+$`)

// SourceAt reads what the user wrote: a folder of this computer, one in WSL, or the address of a
// repository.
func SourceAt(typed string, windows bool) (source Source, refusal string) {
	typed = strings.Trim(strings.TrimSpace(typed), `"`) // Windows copies a path with quotes
	place, inWSL := shared.InWSL(typed)
	scheme, _, address := strings.Cut(typed, "://")
	switch {
	case typed == "" || strings.ContainsFunc(typed, unicode.IsControl):
	case inWSL && !windows:
		return source, "Only qbs on Windows reaches a folder of WSL by this name. Write it as it is in this Linux, starting with /."
	case inWSL:
		return Source{Place: place}, ""
	case address && slices.Contains([]string{"https", "http", "ssh"}, strings.ToLower(scheme)), scp.MatchString(typed):
		return Source{Address: typed}, ""
	case windows && strings.HasPrefix(typed, "/"):
		return Source{Place: shared.Place{WSL: true, Folder: path.Clean(typed)}}, ""
	case filepath.IsAbs(typed):
		return Source{Place: shared.Place{Folder: filepath.Clean(typed)}}, ""
	}
	return source, "Write the whole path of the project's folder, or the address of its repository."
}

// String names s for people. It never has a password in it.
func (s Source) String() string {
	if s.Address != "" {
		return WithoutPassword(s.Address)
	}
	return s.Place.String()
}

var password = regexp.MustCompile(`^(\w+://)[^/@]*@`)

// WithoutPassword returns address without who signs in, when that can hold a password.
func WithoutPassword(address string) string {
	if strings.HasPrefix(address, "ssh:") {
		return address
	}
	return password.ReplaceAllString(address, "$1")
}

// Owned returns the owner and name of the repository at address, such as me/recipe-box, and the
// computer it is on.
func Owned(address string) (host, name string) {
	rest := address
	if _, after, ok := strings.Cut(rest, "://"); ok {
		rest = after
		host, rest, _ = strings.Cut(rest, "/")
	} else {
		host, rest, _ = strings.Cut(rest, ":")
	}
	host = host[strings.LastIndex(host, "@")+1:]
	host, _, _ = strings.Cut(host, ":")
	return strings.ToLower(host), strings.TrimSuffix(strings.Trim(rest, "/"), ".git")
}

// Original is a project as it is where it was until now. Reading it changed nothing there.
type Original struct {
	// Name is that of its folder or repository.
	Name string
	// Branch is the one it is on, or "" when it is on none.
	Branch string
	// Branches is how each of its branches is to the same one on the code server.
	Branches []Branch
	// Server is its code server.
	Server OriginalServer
	// What stays behind.
	Behind StaysBehind
	// Ignored is what Git leaves out of the project. The user picks what comes along.
	Ignored []Ignored
	// Links counts the links among its files. Modules are the folders of other repositories
	// in it, and LargeFiles says that it keeps files with Git LFS.
	Links      int
	Modules    []string
	LargeFiles bool
	// Unfit are names of files and branches that this computer cannot have.
	Unfit []string
}

// OriginalServer is the code server of an original.
type OriginalServer struct {
	// Address is "" for a project that has none, and never holds a password.
	Address string
	// Problem says why it did not answer, or "".
	Problem string
}

// StaysBehind is what stays in the original's folder.
type StaysBehind struct {
	// Unsaved are files with changes that no commit has.
	Unsaved []string
	Stashes int
	// Loose counts the commits that the folder is on and no branch has.
	Loose int
	Trees []Tree
	// Hooks are programs of its own that Git runs there, and Settings the names of its own
	// settings for Git, without those that come along.
	Hooks, Settings []string
}

// Tree is an open worktree of the original.
type Tree struct {
	Folder string
	// Branch is "" when it is on none. The branch comes along.
	Branch string
	// Unsaved counts its files with changes that no commit has, and Loose its commits that no
	// branch has.
	Unsaved, Loose int
}

// Branch compares a branch of the original with the one of that name on the code server.
type Branch struct {
	Name string
	// Ahead counts the commits that only the folder has, and Behind those that only the server
	// has.
	Ahead, Behind int
	// Newer says that the server has commits that are not in the folder, so nobody counted them
	// yet.
	Newer bool
	// New says that the server has no such branch.
	New bool
}

// FromServer reports whether the lane takes b from the code server, which has all that the
// folder has, and more.
func (b Branch) FromServer() bool { return b.Ahead == 0 && (b.Behind > 0 || b.Newer) }

// Apart reports whether both have commits that the other lacks. The lane keeps the folder's.
func (b Branch) Apart() bool { return b.Ahead > 0 && (b.Behind > 0 || b.Newer) }

// ShownBranch returns the branch whose files a project shows: the one that it is on or, when that is "" or
// gone, its usual one.
func ShownBranch(on string, branches []Branch) string {
	has := func(name string) bool {
		return slices.ContainsFunc(branches, func(b Branch) bool { return b.Name == name })
	}
	for _, name := range []string{on, "main", "master"} {
		if name != "" && has(name) {
			return name
		}
	}
	names := make([]string, len(branches))
	for i, branch := range branches {
		names[i] = branch.Name
	}
	return slices.Min(names)
}

// Ignored is a file or folder that Git leaves out of a project.
type Ignored struct {
	// Path has a slash at its end for a folder.
	Path  string
	Files int
	Bytes int64
	Kind  IgnoredKind
	// Refusal says why it cannot come, or "".
	Refusal string
}

// IgnoredKind says what is likely in it.
type IgnoredKind string

const (
	// IsSettings are files such as .env, which a project needs and which can hold a password.
	IsSettings IgnoredKind = "settings"
	// IsMade is what a build or a tool makes again.
	IsMade IgnoredKind = "made"
	// IsOther may be needed, such as a game's data.
	IsOther IgnoredKind = "other"
)

var (
	settingNames = regexp.MustCompile(`(?i)^(\.env($|\..*)|.*\.env|.*\.local(\..+)?|local\.properties|.*secret.*|.*credential.*|\.npmrc|\.netrc|.*\.(pem|key|pfx|p12|keystore|jks)|appsettings\..+\.json|.*\.tfvars)$`)
	// built are the names of what builds, package managers and editors make.
	built = []string{
		"node_modules", "bower_components", "bin", "obj", "target", "dist", "build", "out", "coverage", "temp", "tmp", "logs",
		"venv", ".venv", "env", "__pycache__", ".tox", ".nox", ".eggs", ".gradle", ".next", ".nuxt", ".svelte-kit", ".turbo", ".parcel-cache", ".cache", ".vs", ".angular",
		".godot", ".import", "library", "intermediate", "deriveddatacache", ".dart_tool", ".terraform", "test-results", "playwright-report", ".ds_store", "thumbs.db",
		".lavish", ".playwright-mcp",
	}
	builtNames = regexp.MustCompile(`(?i)(^\..*_cache$|\.egg-info$|\.(log|pyc|pyo|o|class|tsbuildinfo|swp|tmp)$|^\.eslintcache$)`)
)

// KindOf says what is likely in the ignored file or folder at path.
func KindOf(at string) IgnoredKind {
	name := path.Base(at)
	switch {
	case slices.Contains(built, strings.ToLower(name)), builtNames.MatchString(name):
		return IsMade
	case !strings.HasSuffix(at, "/") && settingNames.MatchString(name):
		return IsSettings
	}
	return IsOther
}

// folderName is what a project's folder may be called, so that Forgejo and GitHub take it too.
var folderName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// NameFor returns a name for the project in a folder, or a repository, that is called name.
func NameFor(name string) string {
	return strings.Trim(regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(name, "-"), "-._")
}

// BringRefusal says why a project cannot be brought in as name to a computer that has found, or
// "". Mine says that found is from an earlier try to bring in the same one.
func BringRefusal(name string, found Found, mine bool) string {
	switch {
	case !folderName.MatchString(name) || strings.HasSuffix(name, ".") || len(shared.Unfit([]string{name})) > 0:
		return "Give it a name of letters from a to z, numbers, dots and dashes, which starts with a letter or number."
	case mine:
		return ""
	case found.Folder != "":
		return fmt.Sprintf("There is already a project called %s. Give this one another name.", found.Folder)
	case found.Others || found.Notes:
		return fmt.Sprintf("Your notes already have a folder called %s. Give this project another name.", name)
	}
	return ""
}

// Config is the settings of a repository, each with all its values.
type Config map[string][]string

// One returns the value of name that counts, or "".
func (c Config) One(name string) string {
	if all := c[name]; len(all) > 0 {
		return all[len(all)-1]
	}
	return ""
}

var (
	// comes are the settings that a project keeps in its new place. None of them names a program.
	comes = regexp.MustCompile(`^(user\.(name|email)|forgejo\.mirror|remote\..+\.url|branch\..+\.(remote|merge))$`)
	// usual are those that every repository has, or that Git or qbs makes anew.
	usual = regexp.MustCompile(`^(core\.(repositoryformatversion|filemode|bare|logallrefupdates|ignorecase|precomposeunicode|symlinks|autocrlf|eol|longpaths)|extensions\..+|remote\..+\.fetch|branch\..+\..+|lfs\..+|credential\..+|http\..+|url\..+|submodule\..+|gc\..+|maintenance\..+)$`)
)

// transport is the name of a program that Git is to run, written before an address.
var transport = regexp.MustCompile(`^[\w+.-]+::`)

// Reachable reports whether Git may go to address, which a project's own settings can name. It
// may not be read as a choice of Git's, run a program, or lead to a shared folder of another
// computer, where Windows would sign the user in.
func Reachable(address string) bool {
	if scheme, _, ok := strings.Cut(address, "://"); ok && !slices.Contains([]string{"https", "http", "ssh", "git", "git+ssh", "ssh+git"}, strings.ToLower(scheme)) {
		return false
	}
	return address != "" && !strings.HasPrefix(address, "-") && !strings.HasPrefix(strings.ReplaceAll(address, `\`, "/"), "//") && !transport.MatchString(address)
}

// Comes returns the settings of c that the project keeps. A setting can name a program, so qbs
// takes only those that it knows, and no address that Git may not go to.
func (c Config) Comes() Config {
	kept := Config{}
	for name, values := range c {
		if !comes.MatchString(name) {
			continue
		}
		values = slices.DeleteFunc(slices.Clone(values), func(value string) bool {
			switch {
			case strings.HasPrefix(name, "remote."):
				return !Reachable(value)
			case strings.HasPrefix(name, "branch.") && strings.HasSuffix(name, ".remote"):
				// The name of a remote, never an address.
				return value != "." && (strings.ContainsAny(value, `/\:`) || strings.HasPrefix(value, "-"))
			}
			return false
		})
		if len(values) > 0 {
			kept[name] = values
		}
	}
	return kept
}

// Stays returns the names of the settings that stay behind, but for the usual ones.
func (c Config) Stays() []string {
	var names []string
	kept := c.Comes()
	for name := range c {
		if _, ok := kept[name]; !ok && !usual.MatchString(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
