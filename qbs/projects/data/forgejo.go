package data

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// Forgejo is the server at Git's forgejo.url. The token in TokenFile goes only
// there, and only when that is this computer or uses https.
type Forgejo struct{ TokenFile string }

// client follows no redirect: it could carry the token somewhere else.
var client = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// address returns the server's address, without a slash at the end.
func (Forgejo) address() (string, error) {
	address, err := git("", nil, "config", "--global", "--default", "", "--get", "forgejo.url")
	if err != nil {
		// Without Git there is no address to have connected, so nothing is broken.
		return "", projects.NotConnected(err.Error())
	}
	if address = strings.TrimRight(address, "/"); address == "" {
		return "", projects.NotConnected("Forgejo is not set up on this computer.")
	}
	at, err := url.Parse(address)
	if err != nil || at.User != nil || at.Hostname() == "" {
		return "", errors.New("Git's forgejo.url is not a web address qbs can use.")
	}
	ip := net.ParseIP(at.Hostname())
	here := at.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	if at.Scheme != "https" && !(at.Scheme == "http" && here) {
		return "", errors.New("Forgejo's address must start with https, unless it is on this computer.")
	}
	return address, nil
}

// Address returns the server's address, or "".
func (f Forgejo) Address() string {
	address, _ := f.address()
	return address
}

// access returns the server's address and the token.
func (f Forgejo) access() (address, token string, err error) {
	if address, err = f.address(); err != nil {
		return "", "", err
	}
	info, err := os.Stat(f.TokenFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", projects.NotConnected("There is no saved Forgejo token on this computer.")
	}
	if err != nil {
		return "", "", errors.New("The saved Forgejo token cannot be read.")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", "", fmt.Errorf("Other users of this computer can read the Forgejo token. Run: chmod 600 %s", f.TokenFile)
	}
	data, err := os.ReadFile(f.TokenFile)
	if token = strings.TrimSpace(string(data)); err != nil || token == "" {
		return "", "", errors.New("The saved Forgejo token cannot be read.")
	}
	return address, token, nil
}

// call sends body to the API and reads the answer into reply; either may be nil.
func (f Forgejo) call(method, path string, body, reply any) error {
	address, token, err := f.access()
	if err != nil {
		return err
	}
	var data []byte
	if body != nil {
		if data, err = json.Marshal(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, address+"/api/v1"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Forgejo does not answer at %s. Is it running?", address)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	switch {
	case res.StatusCode == http.StatusNotFound:
		return fmt.Errorf("Forgejo has no %s: %w", path, fs.ErrNotExist)
	case res.StatusCode == http.StatusUnauthorized:
		return errors.New("Forgejo no longer accepts the saved token. Make a new one there.")
	case res.StatusCode == http.StatusForbidden:
		return errors.New("The saved Forgejo token may not do this. It needs to read and write both repositories and the user.")
	case res.StatusCode/100 != 2:
		var said struct{ Message string }
		_ = json.Unmarshal(answer, &said)
		// Forgejo can repeat what it was sent.
		return fmt.Errorf("Forgejo answered %d: %s", res.StatusCode, strings.ReplaceAll(said.Message, token, "(token)"))
	case reply == nil:
		return nil
	}
	return json.Unmarshal(answer, reply)
}

// Account returns the token's user.
func (f Forgejo) Account() (string, error) {
	var user struct{ Login string }
	err := f.call("GET", "/user", nil, &user)
	return user.Login, err
}

type repository struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Empty    bool   `json:"empty"`
	SSH      string `json:"ssh_url"`
}

func (r repository) domain() projects.Repository {
	return projects.Repository{Name: r.FullName, Private: r.Private, Empty: r.Empty, Address: r.SSH}
}

// Repository returns the user's repository called slug.
func (f Forgejo) Repository(slug string) (projects.Repository, error) {
	owner, err := f.Account()
	if err != nil {
		return projects.Repository{}, err
	}
	var found repository
	err = f.call("GET", "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(slug), nil, &found)
	return found.domain(), err
}

// Create makes a private repository.
func (f Forgejo) Create(slug, about string) (projects.Repository, error) {
	var made repository
	err := f.call("POST", "/user/repos", map[string]any{"name": slug, "description": about, "private": true, "default_branch": "main"}, &made)
	return made.domain(), err
}

// Push signs in with the token over the web address, since the user's SSH key
// may be locked while qbs runs in the background. Git gets the token through its
// environment, for that address alone, and keeps none of it.
func (f Forgejo) Push(dir string, to projects.Repository) error {
	address, token, err := f.access()
	if err != nil {
		return err
	}
	owner, _, _ := strings.Cut(to.Name, "/")
	sign := base64.StdEncoding.EncodeToString([]byte(owner + ":" + token))
	env := []string{
		"GIT_CONFIG_COUNT=3",
		"GIT_CONFIG_KEY_0=http." + address + "/.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + sign,
		"GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false",
		"GIT_CONFIG_KEY_2=credential.helper", "GIT_CONFIG_VALUE_2=",
	}
	send := func(args ...string) error {
		_, err := git(dir, env, args...)
		if err != nil { // what Git repeats from the server could hold them
			err = errors.New(strings.NewReplacer(sign, "(token)", token, "(token)").Replace(err.Error()))
		}
		return err
	}
	push := []string{"-c", "remote.origin.pushurl=" + address + "/" + to.Name + ".git", "push", "-q"}
	if err := send(append(push, "-u", "origin", "main")...); err != nil {
		return err
	}
	return send(append(push, "origin", "main:next")...)
}

type mirror struct {
	Address string `json:"remote_address"`
	Key     string `json:"public_key"`
	Problem string `json:"last_error"`
	Name    string `json:"remote_name"`
}

// github reports whether m is a copy on GitHub at path, signing in with a key.
func (m mirror) github(path string) bool {
	// Forgejo may write the same address another way, such as ssh://git@host/x.
	return m.Key != "" && strings.Contains(m.Address, "github.com") && strings.HasSuffix(strings.ReplaceAll(m.Address, ":", "/"), "/"+path)
}

// domain keeps the first line of the problem that says anything. Git repeats it
// for every try, after a remark that it had not met the host before.
func (m mirror) domain() projects.Copy {
	for line := range strings.Lines(m.Problem) {
		line = strings.TrimSpace(strings.TrimPrefix(line, "push failed: "))
		if line != "" && !strings.Contains(line, "Warning: Permanently added") {
			return projects.Copy{Key: m.Key, Problem: line}
		}
	}
	return projects.Copy{Key: m.Key}
}

// Copy finds the push mirror to address, or adds one that signs in with a key
// Forgejo makes for it.
func (f Forgejo) Copy(of projects.Repository, address string) (projects.Copy, error) {
	var mirrors []mirror
	if err := f.call("GET", "/repos/"+of.Name+"/push_mirrors", nil, &mirrors); err != nil {
		return projects.Copy{}, err
	}
	_, path, _ := strings.Cut(address, ":")
	for _, m := range mirrors {
		if m.github(path) {
			return m.domain(), nil
		}
	}
	var made mirror
	// "*" sends branches and tags but not refs/pull/*, which GitHub refuses.
	err := f.call("POST", "/repos/"+of.Name+"/push_mirrors", map[string]any{
		"remote_address": address, "use_ssh": true, "sync_on_commit": true, "interval": "8h0m0s", "branch_filter": "*",
	}, &made)
	if err == nil && made.Key == "" {
		err = errors.New("Forgejo made no key for the GitHub copy.")
	}
	return made.domain(), err
}

// Uncopy removes of's push mirrors to a GitHub repository of the same name.
func (f Forgejo) Uncopy(of projects.Repository) error {
	var mirrors []mirror
	if err := f.call("GET", "/repos/"+of.Name+"/push_mirrors", nil, &mirrors); err != nil {
		return err
	}
	_, slug, _ := strings.Cut(of.Name, "/")
	for _, m := range mirrors {
		if m.github(slug + ".git") {
			if err := f.call("DELETE", "/repos/"+of.Name+"/push_mirrors/"+url.PathEscape(m.Name), nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// Update has Forgejo push to the copies now. It answers when that is done, or with
// an error that says nothing when it failed.
func (f Forgejo) Update(of projects.Repository) error {
	return f.call("POST", "/repos/"+of.Name+"/push_mirrors-sync", nil, nil)
}
