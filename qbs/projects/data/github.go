package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// GitHub is reached through the gh program, as the account it is signed in to.
type GitHub struct{}

func gh(args ...string) (string, error) {
	return run("", []string{"GH_PROMPT_DISABLED=1", "NO_COLOR=1"}, "gh", args...)
}

// Account returns the account gh uses.
func (GitHub) Account() (string, error) {
	if _, err := exec.LookPath("gh"); err != nil {
		return "", projects.NotConnected("GitHub's own program, gh, is not installed on this computer.")
	}
	account, err := gh("api", "user", "--jq", ".login")
	switch exit := (*exec.ExitError)(nil); {
	case errors.As(err, &exit) && exit.ExitCode() == 4: // gh's own code for this
		return "", projects.NotConnected("Not signed in to GitHub. Run gh auth login in a terminal.")
	case err != nil && strings.Contains(err.Error(), "HTTP 401"):
		return "", errors.New("GitHub no longer accepts the sign-in. Run gh auth login in a terminal.")
	case err != nil && strings.Contains(err.Error(), "error connecting"):
		return "", errors.New("GitHub does not answer. Is this computer online?")
	}
	return account, err
}

// Repository returns the account's repository called slug.
func (g GitHub) Repository(slug string) (projects.Repository, error) {
	owner, err := g.Account()
	if err != nil {
		return projects.Repository{}, err
	}
	found := named(owner, slug)
	out, err := gh("repo", "view", found.Name, "--json", "isPrivate,isEmpty")
	if err != nil {
		if strings.Contains(err.Error(), "Could not resolve to a Repository") {
			err = fmt.Errorf("GitHub has no %s: %w", found.Name, fs.ErrNotExist)
		}
		return found, err
	}
	var is struct{ IsPrivate, IsEmpty bool }
	err = json.Unmarshal([]byte(out), &is)
	found.Private, found.Empty = is.IsPrivate, is.IsEmpty
	return found, err
}

// Create makes a private repository.
func (g GitHub) Create(slug, about string) (projects.Repository, error) {
	owner, err := g.Account()
	if err != nil {
		return projects.Repository{}, err
	}
	made := named(owner, slug)
	made.Private, made.Empty = true, true
	// GitHub takes a description of one line.
	_, err = gh("repo", "create", made.Name, "--private", "--description", strings.Join(strings.Fields(about), " "))
	return made, err
}

func named(owner, slug string) projects.Repository {
	name := owner + "/" + slug
	return projects.Repository{Name: name, Address: "https://github.com/" + name + ".git"}
}

// Allow adds key to the repository as a deploy key that may write to it.
func (GitHub) Allow(to projects.Repository, key string) error {
	keys := "repos/" + to.Name + "/keys"
	known, err := gh("api", keys, "--jq", ".[].key")
	if err != nil {
		return err
	}
	// GitHub drops the comment after a key's type and value.
	if parts := strings.Fields(key); len(parts) >= 2 {
		key = parts[0] + " " + parts[1]
	}
	for _, line := range strings.Split(known, "\n") {
		if line == key {
			return nil
		}
	}
	_, err = gh("api", keys, "-f", "title=Forgejo, to keep this copy up to date", "-f", "key="+key, "-F", "read_only=false")
	return err
}

// Head returns the latest commit of branch.
func (GitHub) Head(of projects.Repository, branch string) (string, error) {
	head, err := gh("api", "repos/"+of.Name+"/commits/"+branch, "--jq", ".sha")
	// GitHub answers 409 while the repository is empty and 422 or 404 without
	// the branch.
	if err != nil && (strings.Contains(err.Error(), "HTTP 409") || strings.Contains(err.Error(), "HTTP 422") || strings.Contains(err.Error(), "HTTP 404")) {
		return "", nil
	}
	return head, err
}
