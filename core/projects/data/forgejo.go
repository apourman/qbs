package data

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// Forgejo is the server at Git's forgejo.url. The token in TokenFile goes only
// there, and only when that is this computer or uses https.
type Forgejo struct {
	TokenFile string
	// Usual is where a Forgejo on this computer answers unless it was told otherwise.
	Usual string
	// SignsIn has a project reach its repository at the web address and sign in there
	// with the token, for a computer that may have no SSH key for Forgejo.
	SignsIn bool
	// WithoutSSH reports whether the one at address takes Git only at its web address, as the
	// one that comes with qbs does. It is nil where there is none.
	WithoutSSH func(address string) bool
	// Absent reports whether the one at address is the one that comes with qbs and does not
	// answer, when another program may be listening there. It is nil where there is none.
	Absent func(address string) bool
	// Program is where this qbs is, which Git asks for the key of the one that comes with
	// qbs, and Home the folder it was given as QBS_HOME, or "".
	Program, Home string
}

// noReply is the error of a server that cannot be reached now.
type noReply string

func (n noReply) Error() string { return string(n) }

func noForgejo(address string) error {
	return noReply(fmt.Sprintf("Forgejo does not answer at %s. Is it running?", address))
}

// client follows no redirect: it could carry the token somewhere else.
var client = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// together holds the address and the token that belong together: while Save changes them,
// nobody may read one of each.
var together sync.RWMutex

// address returns the server's address, without a slash at the end.
func (Forgejo) address() (string, error) {
	address, err := git("", nil, "config", "--global", "--default", "", "--get", "forgejo.url")
	if err != nil {
		// Without Git there is no address to have connected, so nothing is broken.
		return "", projects.NotConnected(err.Error())
	}
	if address = strings.TrimRight(address, "/"); address == "" {
		return "", projects.NotConnected("Forgejo is not connected.")
	}
	if refusal := projects.AddressRefusal(address); refusal != "" {
		return "", errors.New(refusal)
	}
	return address, nil
}

// Address returns the server's address, or "".
func (f Forgejo) Address() string {
	address, _ := f.address()
	return address
}

// ConnectedAddress returns the server's address while there is a token for it, or "".
func (f Forgejo) ConnectedAddress() string {
	together.RLock()
	defer together.RUnlock()
	if _, err := os.Stat(f.TokenFile); err != nil {
		return ""
	}
	return f.Address()
}

// direct returns where to connect for address. The name localhost also stands for ::1,
// where another user can listen while Forgejo has only 127.0.0.1, and be sent the token.
func direct(address string) string {
	at, err := url.Parse(address)
	if err != nil || at.Scheme != "http" || at.Hostname() != "localhost" {
		return address
	}
	at.Host = strings.Replace(at.Host, "localhost", "127.0.0.1", 1)
	return at.String()
}

// Nearby asks without the token, since any program may be the one that answers.
func (f Forgejo) Nearby() projects.Server {
	quick := *client
	quick.Timeout = 2 * time.Second
	res, err := quick.Get(direct(f.Usual) + "/api/forgejo/v1/version")
	if err != nil {
		return projects.Server{}
	}
	defer res.Body.Close()
	var said struct{ Version string }
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<10)).Decode(&said); err != nil || said.Version == "" {
		return projects.Server{}
	}
	version, _, _ := strings.Cut(said.Version, "+") // what follows is about Gitea
	return projects.Server{Address: f.Usual, Version: version}
}

// login returns the server's address and the token.
func (f Forgejo) login() (projects.Login, error) {
	together.RLock()
	defer together.RUnlock()
	info, err := os.Stat(f.TokenFile)
	if errors.Is(err, fs.ErrNotExist) {
		return projects.Login{}, projects.NotConnected("Forgejo is not connected.")
	}
	address, problem := f.address()
	if problem != nil {
		return projects.Login{}, problem
	}
	if f.Absent != nil && f.Absent(address) {
		return projects.Login{}, noForgejo(address)
	}
	// Windows keeps no such permissions; a user's folder is their own there.
	if err == nil && runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return projects.Login{}, projects.NeedsToken(fmt.Sprintf("Other users of this computer can read the Forgejo token. Make a new one, or run: chmod 600 %s", f.TokenFile))
	}
	data, err := shared.ReadFile(f.TokenFile)
	token := strings.TrimSpace(string(data))
	if err != nil || token == "" {
		return projects.Login{}, projects.NeedsToken("The saved Forgejo token cannot be read. Make a new one.")
	}
	return projects.Login{Address: address, Token: token}, nil
}

// still fails when login is not to be used any more: its Forgejo is gone, so that another program can
// have its place, or the user connected another one or none.
func (f Forgejo) still(login projects.Login) error {
	now, err := f.login()
	if err == nil && now.Address != login.Address {
		err = errors.New("Another Forgejo was connected meanwhile, so not all of it was sent.")
	}
	return err
}

// Save changes nothing but the token when login is for the same server.
func (f Forgejo) Save(login projects.Login) error {
	together.Lock()
	defer together.Unlock()
	if address, err := f.address(); err != nil || address != login.Address {
		// The old token goes first: if what follows fails, it must not end up beside
		// the new address.
		if err := f.forget(); err != nil {
			return err
		}
		if _, err := git("", nil, "config", "--global", "--replace-all", "forgejo.url", login.Address); err != nil {
			return err
		}
	}
	return keep(f.TokenFile, login.Token)
}

// Forget keeps the address, which is no secret and is there again to connect to.
func (f Forgejo) Forget() error {
	together.Lock()
	defer together.Unlock()
	return f.forget()
}

func (f Forgejo) forget() error {
	if err := os.Remove(f.TokenFile); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Try asks who the token's user is.
func (Forgejo) Try(login projects.Login) error {
	_, err := account(login)
	var refused projects.NeedsToken
	if errors.As(err, &refused) {
		return errors.New("Forgejo does not accept this token. Copy it again, or make a new one with both rights.")
	}
	return err
}

func account(login projects.Login) (string, error) {
	var user struct{ Login string }
	err := ask(login, "GET", "/user", nil, &user)
	if errors.Is(err, fs.ErrNotExist) || err == nil && user.Login == "" {
		err = notForgejo(login.Address)
	}
	return user.Login, err
}

func notForgejo(address string) error {
	return fmt.Errorf("What answers at %s is not Forgejo. Is the address right?", address)
}

// call asks the server that is connected.
func (f Forgejo) call(method, path string, body, reply any) error {
	login, err := f.login()
	if err != nil {
		return err
	}
	return ask(login, method, path, body, reply)
}

// ask sends body to the API and reads the answer into reply; either may be nil.
func ask(login projects.Login, method, path string, body, reply any) error {
	var data []byte
	var err error
	if body != nil {
		if data, err = json.Marshal(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, direct(login.Address)+"/api/v1"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+login.Token)
	req.Header.Set("Content-Type", "application/json")
	answer, err := exchange(client, login, req, path)
	if err == nil && reply != nil && json.Unmarshal(answer, reply) != nil {
		return notForgejo(login.Address)
	}
	return err
}

// exchange sends req, which is about what, to the server of login and returns its answer.
func exchange(client *http.Client, login projects.Login, req *http.Request, what string) ([]byte, error) {
	res, err := client.Do(req)
	if untrusted := (*tls.CertificateVerificationError)(nil); errors.As(err, &untrusted) {
		return nil, fmt.Errorf("This computer does not trust the certificate of %s.", login.Address)
	}
	if err != nil {
		return nil, noForgejo(login.Address)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case res.StatusCode == http.StatusNotFound,
		// Forgejo sends a name a repository had before it was renamed or moved on to
		// where it is now. Nothing has the name asked for, so it is free.
		res.StatusCode/100 == 3 && strings.Contains(res.Header.Get("Location"), "/api/v1/repos/"):
		return nil, fmt.Errorf("Forgejo has no %s: %w", what, fs.ErrNotExist)
	case res.StatusCode == http.StatusUnauthorized:
		return nil, projects.NeedsToken("Forgejo no longer accepts the saved token. Make a new one.")
	case res.StatusCode == http.StatusForbidden:
		return nil, projects.NeedsToken("The saved Forgejo token may not do this. Make one that can read and write both repositories and the user.")
	case res.StatusCode/100 == 3:
		return nil, notForgejo(login.Address)
	case res.StatusCode/100 != 2:
		var said struct{ Message string }
		_ = json.NewDecoder(bytes.NewReader(answer)).Decode(&said) // it can say more than one thing
		return nil, fmt.Errorf("Forgejo answered %d: %s", res.StatusCode, unsigned(req, login, said.Message))
	}
	return answer, nil
}

// unsigned is words of the server's without what req was signed in with, which it can repeat.
func unsigned(req *http.Request, login projects.Login, words string) string {
	_, sign, _ := strings.Cut(req.Header.Get("Authorization"), " ")
	return strings.NewReplacer(sign, "(token)", login.Token, "(token)").Replace(words)
}

// Account returns the token's user.
func (f Forgejo) Account() (string, error) {
	login, err := f.login()
	if err != nil {
		return "", err
	}
	return account(login)
}

type repository struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Empty    bool   `json:"empty"`
	SSH      string `json:"ssh_url"`
	// Description tells the repository that qbs saves notes in.
	Description string `json:"description"`
}

// withoutSSH reports whether the Forgejo at address is the one that comes with qbs.
func (f Forgejo) withoutSSH(address string) bool {
	return f.WithoutSSH != nil && f.WithoutSSH(address)
}

// repository is r as the projects on this computer reach it.
func (f Forgejo) repository(r repository) projects.Repository {
	address, at := r.SSH, f.Address()
	if f.SignsIn || f.withoutSSH(at) { // at the address that the project's sign-in is set for
		address = at + "/" + r.FullName + ".git"
	}
	// The one for the notes is never empty, also before they arrive: a project that took it
	// could send them on, with its copy.
	return projects.Repository{Name: r.FullName, Private: r.Private, Empty: r.Empty && r.Description != aboutNotes, Address: address}
}

// Repository returns the user's repository called slug.
func (f Forgejo) Repository(slug string) (projects.Repository, error) {
	owner, err := f.Account()
	if err != nil {
		return projects.Repository{}, err
	}
	var found repository
	err = f.call("GET", "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(slug), nil, &found)
	return f.repository(found), err
}

// Repositories returns the user's own, but for forks.
func (f Forgejo) Repositories() ([]projects.Repository, error) {
	const each = 50 // Forgejo gives no more at once
	var all []projects.Repository
	for page := 1; ; page++ {
		var found []struct {
			repository
			Fork bool `json:"fork"`
		}
		if err := f.call("GET", fmt.Sprintf("/user/repos?limit=%d&page=%d", each, page), nil, &found); err != nil {
			return nil, err
		}
		for _, one := range found {
			if !one.Fork {
				all = append(all, f.repository(one.repository))
			}
		}
		if len(found) < each {
			return all, nil
		}
	}
}

// Create makes a private repository.
func (f Forgejo) Create(slug, about string) (projects.Repository, error) {
	var made repository
	err := f.call("POST", "/user/repos", map[string]any{"name": slug, "description": about, "private": true, "default_branch": "main"}, &made)
	return f.repository(made), err
}

// Head returns the latest commit of branch.
func (f Forgejo) Head(of projects.Repository, branch string) (string, error) {
	var found struct{ Commit struct{ ID string } }
	err := f.call("GET", "/repos/"+of.Name+"/branches/"+url.PathEscape(branch), nil, &found)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return found.Commit.ID, err
}

// Push signs in with the token over the web address, since the user's SSH key
// may be locked while qbs runs in the background. Git gets the token through its
// environment, for that address alone, and keeps none of it. Git in dir may sign in
// by itself from then on, as signIn says.
func (f Forgejo) Push(dir string, to projects.Repository) error {
	login, err := f.login()
	if err != nil {
		return err
	}
	env, clean := signing(login, to.Name)
	if err := publish(dir, env, to.Address, direct(login.Address)+"/"+to.Name+".git"); err != nil {
		return errors.New(clean.Replace(err.Error()))
	}
	return f.signIn(dir, login.Address, to)
}

// signing returns the environment in which Git signs in with login for the repository name,
// and what takes the token out of words that Git repeats from the server.
func signing(login projects.Login, name string) (env []string, clean *strings.Replacer) {
	address, token := direct(login.Address), login.Token
	owner, _, _ := strings.Cut(name, "/")
	sign := base64.StdEncoding.EncodeToString([]byte(owner + ":" + token))
	env = []string{
		"GIT_CONFIG_COUNT=3",
		"GIT_CONFIG_KEY_0=http." + address + "/.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + sign,
		"GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false",
		"GIT_CONFIG_KEY_2=credential.helper", "GIT_CONFIG_VALUE_2=",
	}
	if !strings.HasPrefix(strings.ToLower(address), "https:") {
		// A proxy could read the token. Go uses none for this computer, but Git does.
		env = append(env, "GIT_CONFIG_COUNT=4", "GIT_CONFIG_KEY_3=http."+address+"/.proxy", "GIT_CONFIG_VALUE_3=")
	}
	return env, strings.NewReplacer(sign, "(token)", token, "(token)")
}

// way is how Git goes to address: signed in where that is in this Forgejo, and else as the user's
// settings have it.
func (f Forgejo) way(address string) (to route, ours bool, err error) {
	to = route{url: address, clean: func(err error) error { return err }}
	there, ours := f.Named(address)
	if !ours {
		return to, false, nil
	}
	login, err := f.login()
	if err != nil {
		return to, true, err
	}
	return signedInAt(login, there.Name), true, nil
}

// signedInAt is the way to the repository called name of the Forgejo of login.
func signedInAt(login projects.Login, name string) route {
	env, clean := signing(login, name)
	return route{server: "Forgejo", url: direct(login.Address) + "/" + name + ".git", env: env, clean: func(err error) error { return errors.New(clean.Replace(err.Error())) }}
}

// partialOf is partialOf for a project that may get the others from this Forgejo, and how Git goes there.
func (f Forgejo) partialOf(config projects.Config) (partial, route, error) {
	rest := partialOf(config)
	if rest.name == "" {
		return rest, route{}, nil
	}
	to, _, err := f.way(rest.address)
	rest.address = to.url
	return rest, to, err
}

// Fetch implements lanes.CodeServer.
func (f Forgejo) Fetch(ctx context.Context, dir string) error {
	return f.atOrigin(ctx, dir, nil, io.Discard, "fetch", "--quiet", "--no-recurse-submodules", "origin")
}

// Pack implements lanes.CodeServer.
func (f Forgejo) Pack(ctx context.Context, dir, commit string, pack io.Writer) error {
	return f.atOrigin(ctx, dir, strings.NewReader(commit+"\n"), pack, "pack-objects", "--quiet", "--stdout", "--revs", "--delta-base-offset")
}

// atOrigin runs Git for the project in dir where it may go to origin. When that is in this Forgejo, Git
// signs in there as for Send. Anywhere else it works as the project has it, and does not sign in here.
func (f Forgejo) atOrigin(ctx context.Context, dir string, in io.Reader, out io.Writer, args ...string) error {
	said, _ := git(dir, nil, "remote", "get-url", "--all", "origin") // as the settings lead there
	first, _, _ := strings.Cut(said, "\n")                           // where Git fetches from, when there are several
	to, ours, err := f.way(first)
	if err != nil {
		return err
	}
	if !ours {
		hooks, err := shared.Off(ctx, dir, `^hook\..*\.event$`, "enabled=false")
		if err != nil {
			return err
		}
		settings := slices.Concat(shared.Still, hooks)
		if at := f.ConnectedAddress(); at != "" {
			settings = append(settings, "-c", "credential."+at+".helper=")
		}
		return runTo(ctx, in, out, io.Discard, dir, []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C"}, "git", append(settings, args...)...)
	}
	said, err = git(dir, nil, "config", "--null", "--list")
	if err != nil {
		return err
	}
	config := configIn(said)
	rest, _, err := f.partialOf(config)
	if err != nil {
		return err
	}
	between, err := standBetween(dir, rest)
	if err != nil {
		return err
	}
	defer between.drop()
	settings := []string{"-c", "remote.origin.url=" + to.url}
	for _, what := range []string{"fetch", "tagopt", "prune"} { // which names the project wants from there
		for _, value := range config["remote.origin."+what] {
			settings = append(settings, "-c", "remote.origin."+what+"="+value)
		}
	}
	return errors.Join(between.run(ctx, to, in, out, append(settings, args...)...), between.tell())
}

// reaches returns the route to the repository at address, when that is on the user's Forgejo.
func (f Forgejo) reaches(address string) (to route, ours bool, err error) {
	host, name := projects.Owned(address)
	mine, _ := projects.Owned(f.Address() + "/")
	login, err := f.login()
	if err != nil {
		if mine != host || errors.As(err, new(projects.NotConnected)) {
			return to, false, nil
		}
		return to, true, err
	}
	owner, slug, ok := strings.Cut(name, "/")
	if !ok || strings.Contains(slug, "/") {
		return to, false, nil
	}
	var found repository
	err = f.call("GET", "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(slug), nil, &found)
	byKey, _ := projects.Owned(found.SSH)
	switch {
	case err != nil && host != mine:
		return to, false, nil // it is on another server, whatever is wrong with this one
	case errors.Is(err, fs.ErrNotExist):
		return to, true, fmt.Errorf("Forgejo has no repository %s, or you may not see it.", name)
	case err != nil:
		return to, true, err
	case host != mine && host != byKey:
		return to, false, nil
	}
	to = signedInAt(login, found.FullName)
	to.webOnly = f.withoutSSH(login.Address)
	to.keep = func(dir string) error {
		here := f.repository(found)
		return errors.Join(setOrigin(dir, here.Address), f.signIn(dir, login.Address, here))
	}
	return to, true, nil
}

// signIn has Git in dir sign in by itself from then on: to the Forgejo that comes with qbs
// by asking qbs for the key, which gives it only while that one runs, and to another one with
// the token's file where the computer may have no SSH key for it.
func (f Forgejo) signIn(dir, web string, to projects.Repository) error {
	switch {
	case f.withoutSSH(web):
		if f.Program == "" {
			return nil
		}
		home := ""
		if f.Home != "" {
			home = "QBS_HOME=" + quoted(filepath.ToSlash(f.Home)) + " "
		}
		// Git adds what it wants, such as get, as the last word.
		return keepSignedIn(dir, web, fmt.Sprintf(`!p=%s; [ -x "$p" ] || p=qbs; %s"$p" git-credential`, quoted(filepath.ToSlash(f.Program)), home), to.Address)
	case !f.SignsIn:
		return nil
	}
	// The project's settings name the token's file and never hold the token, and the user's
	// own settings stay as they are. Git sends it only while web is the Forgejo that is
	// connected, since the file holds that one's token. Without a token, after Disconnect,
	// it answers nothing, so that Git asks.
	owner, _, _ := strings.Cut(to.Name, "/")
	helper := fmt.Sprintf(`!f() { test "$1" = get || return 0; u=$(git config --global --get forgejo.url); test "${u%%/}" = %s || return 0; `+
		`t=$(tr -d '[:space:]' < %s) && test -n "$t" || return 0; printf 'username=%%s\npassword=%%s\n' %s "$t"; }; f`,
		quoted(web), quoted(filepath.ToSlash(f.TokenFile)), quoted(owner))
	return keepSignedIn(dir, web, helper, to.Address)
}

// keepSignedIn has Git in dir send what helper gives by itself to the Forgejo at web, and
// reach the repository at address as it is written.
func keepSignedIn(dir, web, helper, address string) error {
	if err := signsIn(dir, web, helper, address); err != nil {
		return err
	}
	at, err := url.Parse(web)
	if err != nil || at.Scheme != "http" {
		return err
	}
	// The same as for Push: no proxy may read the token, and localhost is 127.0.0.1.
	if _, err := git(dir, nil, "config", "http."+web+"/.proxy", ""); err != nil {
		return err
	}
	if at.Hostname() != "localhost" {
		return nil
	}
	port := cmp.Or(at.Port(), "80")
	_, err = git(dir, nil, "config", "--replace-all", "http.curloptResolve", "localhost:"+port+":127.0.0.1", "^localhost:"+port+":")
	return err
}

// quoted is word as one word of a shell.
func quoted(word string) string { return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'" }

// Named returns the repository of this Forgejo that the remote at address leads to.
func (f Forgejo) Named(address string) (projects.Repository, bool) {
	at := f.ConnectedAddress()
	if at == "" {
		return projects.Repository{}, false
	}
	name, ok := pathAt(address, at, f.withoutSSH(at))
	return projects.Repository{Name: name, Private: true, Address: address}, ok
}

// pathAt returns the owner and name in remote, when it leads to a repository of the Forgejo
// at forge. webOnly says that that one takes Git only at its web address.
func pathAt(remote, forge string, webOnly bool) (string, bool) {
	to, err := url.Parse(forge)
	if err != nil {
		return "", false
	}
	path := ""
	switch from, err := url.Parse(remote); {
	case strings.HasPrefix(remote, "http://") || strings.HasPrefix(remote, "https://"):
		if err != nil || from.Scheme != to.Scheme || !sameServer(from.Host, to.Host) {
			return "", false
		}
		path = strings.TrimPrefix(from.Path, to.Path+"/")
	case webOnly:
		return "", false
	case strings.HasPrefix(remote, "ssh://"):
		// Its port for SSH is another one than the web's.
		if err != nil || !sameServer(from.Hostname(), to.Hostname()) {
			return "", false
		}
		path = from.Path
	default: // git@host:owner/name
		host, rest, ok := strings.Cut(remote, ":")
		if !ok || strings.ContainsAny(host, `/\`) || !sameServer(host[strings.LastIndex(host, "@")+1:], to.Hostname()) {
			return "", false
		}
		path = rest
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	owner, name, ok := strings.Cut(path, "/")
	return path, ok && owner != "" && name != "" && !strings.Contains(name, "/")
}

// sameServer reports whether a and b are one server, where localhost is 127.0.0.1.
func sameServer(a, b string) bool {
	here := func(host string) string {
		return strings.ToLower(strings.Replace(host, "localhost", "127.0.0.1", 1))
	}
	return here(a) == here(b)
}

// Branches returns each branch of of with its latest commit.
func (f Forgejo) Branches(of projects.Repository) (map[string]string, error) {
	const each = 50 // Forgejo gives no more at once
	branches := map[string]string{}
	for page := 1; ; page++ {
		var found []struct {
			Name   string
			Commit struct{ ID string }
		}
		if err := f.call("GET", fmt.Sprintf("/repos/%s/branches?limit=%d&page=%d", of.Name, each, page), nil, &found); err != nil {
			return nil, err
		}
		for _, branch := range found {
			branches[branch.Name] = branch.Commit.ID
		}
		if len(found) < each {
			return branches, nil
		}
	}
}

// Tags returns each tag of of with its commit.
func (f Forgejo) Tags(of projects.Repository) (map[string]string, error) {
	const each = 50 // Forgejo gives no more at once
	tags := map[string]string{}
	for page := 1; ; page++ {
		var found []struct {
			Name   string
			Commit struct{ SHA string }
		}
		if err := f.call("GET", fmt.Sprintf("/repos/%s/tags?limit=%d&page=%d", of.Name, each, page), nil, &found); err != nil {
			return nil, err
		}
		for _, tag := range found {
			tags[tag.Name] = tag.Commit.SHA
		}
		if len(found) < each {
			return tags, nil
		}
	}
}

// Has reports whether of has commit.
func (f Forgejo) Has(of projects.Repository, commit string) (bool, error) {
	err := f.call("GET", "/repos/"+of.Name+"/git/commits/"+url.PathEscape(commit), nil, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Send pushes branches of dir to to, which dir then knows as origin, and has Git there sign
// in by itself from then on. Nothing of the project's runs while it does.
func (f Forgejo) Send(dir string, to projects.Repository, branches []string, tags projects.Tags, going func(projects.Sending) bool) (projects.LargeLeft, error) {
	login, err := f.login()
	if err != nil {
		return projects.LargeLeft{}, err
	}
	refs := slices.Clone(sent)
	for _, branch := range branches {
		refs = append(refs, "refs/heads/"+branch)
	}
	// They go first, so that nobody finds a history there without them that is only on its way.
	left, err := f.sendLarge(dir, login, to, refs, going)
	if err == nil {
		err = f.still(login) // they can have taken hours
	}
	if err != nil {
		return left, err
	}
	if len(branches) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), sending)
		defer cancel()
		between, err := standBetween(dir, partial{}) // sendLarge got all that the project lacked
		if err != nil {
			return left, err
		}
		defer between.drop()
		env, clean := signing(login, to.Name)
		follow := "--no-follow-tags" // whatever the user's settings say
		if tags == projects.ReachedTags {
			follow = "--follow-tags"
		}
		// A server that stops answering must not hold up the end of qbs, which waits for this.
		args := slices.Concat(between.still, []string{"-c", "http.lowSpeedLimit=1", "-c", "http.lowSpeedTime=120"},
			asOrigin(to.Address, direct(login.Address)+"/"+to.Name+".git"),
			[]string{"push", "-q", "-u", follow, "--recurse-submodules=no", "origin"})
		for _, branch := range branches {
			args = append(args, "refs/heads/"+branch+":refs/heads/"+branch)
		}
		if tags == projects.AllTags {
			args = append(args, "refs/tags/*:refs/tags/*")
		}
		_, err = runUntil(ctx, io.Discard, dir, slices.Concat(env, between.env, []string{"GIT_TERMINAL_PROMPT=0"}), "git", args...)
		_ = between.tell() // as publish does
		if err != nil {
			return left, errors.New(clean.Replace(err.Error()))
		}
	}
	return left, f.signIn(dir, login.Address, to)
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

// Copies returns every sending of of to GitHub, however it was set up.
func (f Forgejo) Copies(of projects.Repository) ([]projects.Copy, error) {
	var mirrors []mirror
	err := f.call("GET", "/repos/"+of.Name+"/push_mirrors", nil, &mirrors)
	if err != nil && strings.Contains(err.Error(), "Mirror feature is disabled") {
		return nil, nil
	}
	var copies []projects.Copy
	for _, m := range mirrors {
		_, to, ok := strings.Cut(m.Address, "github.com")
		if !ok {
			continue
		}
		one := m.domain()
		one.To, one.ID = strings.TrimSuffix(strings.Trim(to, ":/"), ".git"), m.Name
		copies = append(copies, one)
	}
	return copies, err
}

// StopCopy ends one of them.
func (f Forgejo) StopCopy(of projects.Repository, copied projects.Copy) error {
	return f.call("DELETE", "/repos/"+of.Name+"/push_mirrors/"+url.PathEscape(copied.ID), nil, nil)
}

// ConnectedKey returns the token of the Forgejo that is connected.
func (f Forgejo) ConnectedKey() (string, error) {
	login, err := f.login()
	return login.Token, err
}

// Update has Forgejo push to the copies now. It answers when that is done, or with
// an error that says nothing when it failed.
func (f Forgejo) Update(of projects.Repository) error {
	return f.call("POST", "/repos/"+of.Name+"/push_mirrors-sync", nil, nil)
}
