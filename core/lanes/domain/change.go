package domain

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// ChangeKind is what happened to a file.
type ChangeKind string

const (
	Added   ChangeKind = "added"
	Changed ChangeKind = "changed"
	Deleted ChangeKind = "deleted"
)

// Change is a file that a worker changed.
type Change struct {
	Path string
	Kind ChangeKind
	// Added and Removed count its lines, and are both 0 for one without lines.
	Added, Removed int
	// Hook says that it is in the folder that the project's Git takes its hooks from.
	Hook bool
}

var (
	testName = regexp.MustCompile(`(^|[._-])(tests?|specs?|conftest)([._-]|$)|[a-z0-9]Tests?\.[a-z]+$`)
	// buildNames are those that programs which build, test or install look for.
	buildNames = []string{
		"makefile", "gnumakefile", "justfile", "taskfile.yml", "dockerfile", "rakefile", "gemfile", "procfile",
		"package.json", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", ".npmrc", "setup.py", "setup.cfg", "pyproject.toml", "requirements.txt", "tox.ini",
		"build.rs", "cargo.toml", "cmakelists.txt", "meson.build", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts", "pom.xml",
		"directory.build.props", "directory.build.targets", "nuget.config", "global.json", "go.mod", "gradlew", "mvnw", ".gitattributes", ".gitmodules",
	}
	buildEndings = []string{".sh", ".bash", ".ps1", ".bat", ".cmd", ".mk", ".cmake", ".csproj", ".fsproj", ".vbproj", ".vcxproj", ".sln", ".slnx", ".targets", ".props", ".gradle"}
	buildFolders = []string{".github", ".forgejo", ".gitea", ".husky", ".githooks", ".vscode", ".idea"}
	testFolders  = []string{"test", "tests", "__tests__", "spec", "specs", "e2e"}
	configured   = regexp.MustCompile(`\.config\.[cm]?[jt]s$`)
)

// RunsInCheck reports whether c is named like a test or a build script, which run as soon as
// somebody builds or tests the project. Any other file can run then too.
func (c Change) RunsInCheck() bool {
	parts := strings.Split(strings.ToLower(c.Path), "/")
	name, folders := parts[len(parts)-1], parts[:len(parts)-1]
	in := func(list []string) bool {
		return slices.ContainsFunc(folders, func(folder string) bool { return slices.Contains(list, folder) })
	}
	return slices.Contains(buildNames, name) || slices.Contains(buildEndings, path.Ext(name)) || configured.MatchString(name) ||
		in(buildFolders) || in(testFolders) || testName.MatchString(path.Base(c.Path)) || testName.MatchString(name)
}
