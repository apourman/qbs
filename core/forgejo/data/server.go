// Package data runs Forgejo in a sandbox, with all that is saved in it on a disk outside.
package data

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/apourman/qbs/core/forgejo/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

const (
	// Version is the release of Forgejo in image: its long-term version, unchanged, in the
	// variant that needs no root, for both processors. Raise both here: with a newer one, qbs
	// updates what users have saved when it next starts their Forgejo.
	Version = "15.0.15"
	image   = "codeberg.org/forgejo/forgejo@sha256:976f532ed1953db0464b45f7efacaf5a28da77b57cd2ce56fb5c00a4bc2d8507"

	// name is the sandbox's, user the account's, and inside where Forgejo keeps everything.
	name, user, inside = "forgejo", "me", "/var/lib/gitea"
	// diskGB is a ceiling that costs nothing. A disk that is there cannot be made larger yet.
	diskGB = 256
)

// size was enough for a push of 300 MB. Forgejo itself uses about 230 MB.
var size = shared.SandboxSize{Memory: 1, MostMemory: 1, Disk: shared.LeastSandboxDisk}

// safely mounts a disk that holds what users have saved. With commit=1 what nobody waits for,
// such as large files, is on it a second later.
const safely = "commit=1,barrier=1"

// Server implements domain.Server. Everything is below Dir: data/ is the Forgejo that was set
// up, whole, and new/ one that is being made.
type Server struct {
	Sandboxes shared.Sandboxes
	Dir       string
	// Newest is the release to run, or zero for the one that comes with qbs.
	Newest Release
	// updating is the version that Start updates to now, or "".
	updating atomic.Value
	mu       sync.Mutex
	// release lets go of what says that this qbs uses the Forgejo, or is nil.
	release func()
}

// accountFile is account.json, which only the user can read.
type accountFile struct {
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
}

func (s *Server) data() string       { return filepath.Join(s.Dir, "data") }
func disk(folder string) string      { return filepath.Join(folder, "disk.raw") }
func accountIn(folder string) string { return filepath.Join(folder, "account.json") }

// Account reads the file. A folder without one is no reason to make another Forgejo: it can
// hold everything the user has.
func (s *Server) Account() (domain.Account, error) {
	if _, err := os.Stat(s.data()); errors.Is(err, fs.ErrNotExist) {
		return domain.Account{}, domain.ErrNone
	}
	data, err := files.ReadFile(accountIn(s.data()))
	var file accountFile
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	if err == nil && (file.Port < 1 || file.Port > 65535 || file.User == "") {
		err = errors.New("it names no port and account")
	}
	if err != nil {
		return domain.Account{}, fmt.Errorf("qbs cannot read %s: %w", accountIn(s.data()), err)
	}
	return domain.Account(file), nil
}

// keep writes what as the file at path, which only the user can read.
func keep(path string, what any) error {
	data, err := json.Marshal(what)
	if err != nil {
		return err
	}
	next := path + ".new" // a crash leaves the old one
	file, err := os.OpenFile(next, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	// On the disk before it takes the place, or a power cut can leave it empty or old.
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return files.Rename(next, path)
}

// turn waits until no other qbs starts or stops the Forgejo.
func (s *Server) turn(ctx context.Context) (release func(), err error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return nil, err
	}
	for {
		release, ok, err := lock(filepath.Join(s.Dir, "turn.lock"), true)
		if ok || err != nil {
			return release, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (s *Server) users() string { return filepath.Join(s.Dir, "users.lock") }

// Make gives the new one its place only when it is whole, so one that was cut off is begun
// anew, and nothing that was saved is ever touched.
func (s *Server) Make(ctx context.Context) (account domain.Account, err error) {
	release, err := s.turn(ctx)
	if err != nil {
		return account, err
	}
	defer release()
	if first, err := s.Account(); !errors.Is(err, domain.ErrNone) {
		return first, err // another qbs was first
	}
	folder := filepath.Join(s.Dir, "new")
	if err := s.stop(ctx); err != nil { // one that was cut off may run
		return account, err
	}
	if err := errors.Join(os.RemoveAll(folder), os.Mkdir(folder, 0o700)); err != nil {
		return account, err
	}
	defer func() {
		if err != nil {
			_ = s.stop(context.WithoutCancel(ctx))
			_ = os.RemoveAll(folder)
		}
	}()
	account.User = user
	if account.Port, err = freePort(); err != nil {
		return account, err
	}
	// Made without waiting for the disk, its tables take 3 seconds in place of 30. stop has all
	// of it written.
	if err := keep(releaseIn(folder), releaseFile{Release: s.newest()}); err != nil {
		return account, err
	}
	if err := s.start(ctx, folder, s.newest().Image, account.Port, "commit=30,barrier=0", 90*time.Second); err != nil {
		return account, err
	}
	// The password that Forgejo makes up here is seen by nobody, and gives way to one from qbs.
	soon, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := s.run(soon, false, nil, nil, "forgejo admin user create --username "+user+" --email "+user+"@qbs.invalid --admin --random-password --must-change-password=false >/dev/null"); err != nil {
		return account, fmt.Errorf("make the account: %w", err)
	}
	if account, err = s.setPassword(ctx, folder, account, crand.Text()[:20]); err != nil {
		return account, err
	}
	if err := s.stop(ctx); err != nil {
		return account, err
	}
	return account, rename(folder, s.data())
}

// rename tries for a while, since Windows lets go of a disk a moment after its sandbox ended.
func rename(from, to string) (err error) {
	for range 20 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// freePort picks one that systems do not give to other programs by themselves. Among so many,
// a qbs in WSL and one in Windows hardly pick the same.
func freePort() (int, error) {
	var err error
	for range 50 {
		port := 20000 + rand.IntN(12000)
		if err = free(port); err == nil {
			return port, nil
		}
	}
	return 0, err
}

func free(port int) error {
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	return listener.Close()
}

// Start takes over one that runs already, such as after a qbs that crashed.
func (s *Server) Start(ctx context.Context) error {
	account, err := s.Account()
	if err != nil {
		return err
	}
	release, err := s.turn(ctx)
	if err != nil {
		return err
	}
	defer release()
	// Where the sandboxes cannot be asked, a Forgejo that is well must not be stopped.
	made, err := s.made(ctx)
	if err != nil {
		return err
	}
	if !answering(ctx, made, account.Port) {
		// Start of a sandbox would make a new disk, with nothing in it.
		if _, err := os.Stat(disk(s.data())); err != nil {
			return fmt.Errorf("what was saved in Forgejo is not there: %w", err)
		}
		if err := s.stop(ctx); err != nil {
			return err
		}
		if err := s.startSaved(ctx, account.Port); err != nil {
			return err
		}
	} else if err := s.noteUpdate(ctx); err != nil {
		return err
	}
	s.dropCopy()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.release == nil {
		s.release, _, err = lock(s.users(), false)
	}
	return err
}

// settings are Forgejo's own, as its image takes them. By themselves SQLite and Git leave the
// last seconds of what was saved in memory: when a sandbox was ended hard, pushes were gone and
// Git's files were empty. With the database's journal and Git told to wait for the disk,
// nothing was lost.
func settings(port int) map[string]string {
	return map[string]string{
		"FORGEJO__database__SQLITE_JOURNAL_MODE":          "DELETE",
		"FORGEJO__git_0X2E_config__core_0X2E_fsync":       "all",
		"FORGEJO__security__INSTALL_LOCK":                 "true",
		"FORGEJO__server__ROOT_URL":                       domain.Account{Port: port}.Address() + "/",
		"FORGEJO__server__DISABLE_SSH":                    "true",
		"FORGEJO__server__LFS_START_SERVER":               "true", // off unless it is said
		"FORGEJO__server__START_SSH_SERVER":               "false",
		"FORGEJO__service__DISABLE_REGISTRATION":          "true",
		"FORGEJO__service__REQUIRE_SIGNIN_VIEW":           "true",
		"FORGEJO__actions__ENABLED":                       "false",
		"FORGEJO__cron_0X2E_update_0X5F_checker__ENABLED": "false",
	}
}

// start runs Forgejo from image with the disk in folder, mounted with options, and waits until
// it answers, up to patience.
func (s *Server) start(ctx context.Context, folder, image string, port int, options string, patience time.Duration) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute+patience) // the first time it downloads the image
	defer cancel()
	if err := s.boot(ctx, image, port, shared.SandboxDisk{Here: disk(folder), Inside: inside, GB: diskGB}); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = s.stop(context.WithoutCancel(ctx))
		}
	}()
	if err := s.run(ctx, true, nil, nil, `set -e; mount -o remount,`+options+` `+inside+`; chown 1000:1000 `+inside+`
		echo 100 >/proc/sys/vm/dirty_expire_centisecs; echo 100 >/proc/sys/vm/dirty_writeback_centisecs`); err != nil {
		return fmt.Errorf("prepare Forgejo's disk: %w", err)
	}
	if err := s.run(ctx, false, settings(port), nil, `setsid nohup sh -c '/usr/bin/dumb-init -- /usr/local/bin/docker-entrypoint.sh; touch /tmp/ended' >/tmp/said 2>&1 </dev/null &`); err != nil {
		return fmt.Errorf("start Forgejo: %w", err)
	}
	began := time.Now()
	for try := 1; time.Since(began) < patience && ctx.Err() == nil; try++ {
		if healthy(ctx, port) {
			return nil
		}
		if try%20 == 0 && s.run(ctx, false, nil, nil, "test -e /tmp/ended") == nil {
			break // it gave up, such as on a disk of a newer release
		}
		time.Sleep(100 * time.Millisecond)
	}
	var said bytes.Buffer
	_ = s.run(context.WithoutCancel(ctx), false, nil, &said, "tail -c 600 /tmp/said")
	return silent(strings.ToValidUTF8(strings.TrimSpace(said.String()), ""))
}

// boot makes Forgejo's sandbox. Each one holds the port, since a running one is what says that
// Forgejo, and no other program, answers there.
func (s *Server) boot(ctx context.Context, image string, port int, disks ...shared.SandboxDisk) error {
	if free(port) != nil {
		return fmt.Errorf("another program uses port %d, where Forgejo always answers. End that program, or restart the computer", port)
	}
	return s.Sandboxes.Start(ctx, shared.Sandbox{
		Name: name, Image: image, Size: size, Disks: disks,
		Ports: []shared.SandboxPort{{Here: port, Inside: 3000}},
	})
}

// silent is a Forgejo that started and does not answer. It holds what that one last said.
type silent string

const noAnswer = "Forgejo does not answer"

func (s silent) Error() string { return noAnswer + ". It last said:\n" + string(s) }

func (s *Server) run(ctx context.Context, administrator bool, env map[string]string, out *bytes.Buffer, script string) error {
	if out == nil {
		out = &bytes.Buffer{}
	}
	err := s.Sandboxes.Run(ctx, name, shared.SandboxCommand{Args: []string{"sh", "-c", script}, Env: env, Administrator: administrator, Out: out, Err: out})
	if err != nil && out.Len() > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(out.String()))
	}
	return err
}

// Leave ends it, unless another qbs uses it. It does so also for a qbs that never came to use
// it, such as one that was stopped before its first look: one that ran already, as an update
// or a qbs that crashed leaves it, ends with that one.
func (s *Server) Leave(ctx context.Context) error {
	// Without one that was set up there is nothing to end, and nothing to make a folder for.
	if _, err := os.Stat(s.data()); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	release, err := s.turn(ctx)
	if err != nil {
		return err
	}
	defer release()
	s.HandOver()
	last, ok, err := lock(s.users(), true)
	if !ok || err != nil {
		return err
	}
	defer last()
	return errors.Join(s.noteUpdate(ctx), s.stop(ctx))
}

// HandOver lets go of what says that this qbs uses it.
func (s *Server) HandOver() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.release != nil {
		s.release()
		s.release = nil
	}
}

// Stop ends it.
func (s *Server) Stop(ctx context.Context) error {
	release, err := s.turn(ctx)
	if err != nil {
		return err
	}
	defer release()
	s.HandOver()
	return errors.Join(s.noteUpdate(ctx), s.stop(ctx))
}

// stop lets Forgejo finish and has everything written before the sandbox goes. Nothing in the
// sandbox itself is worth keeping, so each start is a new one.
func (s *Server) stop(ctx context.Context) error {
	made, err := s.made(ctx)
	if made == nil || err != nil {
		return err
	}
	if made.Running {
		// Ended hard it loses nothing either, so what goes wrong here is no reason to stay.
		_ = s.run(ctx, true, nil, nil, `kill -TERM $(pidof gitea); for i in $(seq 100); do pidof gitea >/dev/null || break; sleep 0.1; done; sync`)
		_ = s.Sandboxes.Stop(ctx, name)
	}
	// One that ended by itself a moment ago is still taken for running.
	for try := 0; ; try++ {
		if err = s.Sandboxes.Remove(ctx, name); err == nil || try == 20 || ctx.Err() != nil {
			return err
		}
		if made, listed := s.made(ctx); made == nil && listed == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// made returns the sandbox, or nil when there is none.
func (s *Server) made(ctx context.Context) (*shared.MadeSandbox, error) {
	all, err := s.Sandboxes.List(ctx)
	for _, sandbox := range all {
		if sandbox.Name == name {
			return &sandbox, err
		}
	}
	return nil, err
}

// Answers asks it.
func (s *Server) Answers(ctx context.Context) bool {
	account, err := s.Account()
	return err == nil && s.answers(ctx, account.Port)
}

// answers takes what answers at port for this Forgejo only while its sandbox runs: any program,
// of another user too, can answer there while it is off, and would be sent the secrets.
func (s *Server) answers(ctx context.Context, port int) bool {
	made, err := s.made(ctx)
	return err == nil && answering(ctx, made, port)
}

func answering(ctx context.Context, made *shared.MadeSandbox, port int) bool {
	return made != nil && made.Running && healthy(ctx, port)
}

// At reports whether address is where this Forgejo answers.
func (s *Server) At(address string) bool {
	account, err := s.Account()
	return err == nil && address == account.Address()
}

// Absent reports whether address is this Forgejo's and it does not answer, so that no secret
// may be sent there.
func (s *Server) Absent(ctx context.Context, address string) bool {
	return s.At(address) && !s.Answers(ctx)
}

var errSilent = errors.New("Forgejo does not answer. It starts with qbs, so wait a moment, or press Check again")

// Use asks the sandbox for what it uses, since what it was given says nothing.
func (s *Server) Use(ctx context.Context) (domain.Use, error) {
	var use domain.Use
	var err error
	if use.Disk, err = files.Taken(disk(s.data())); err != nil {
		return use, err
	}
	copied, _ := files.Taken(s.before()) // there is one for a week after an update
	use.Disk += copied
	made, err := s.made(ctx)
	if made == nil || !made.Running || err != nil {
		return use, err
	}
	use.MostMemoryMB = made.MemoryMB
	var said bytes.Buffer
	if err := s.run(ctx, false, nil, &said, `awk '/^MemTotal/{all=$2} /^MemFree/{free=$2} END{print int((all-free)/1024)}' /proc/meminfo`); err != nil {
		return use, err
	}
	_, err = fmt.Sscan(said.String(), &use.MemoryMB)
	return use, err
}

// Key makes one with the rights that Setup asks of a user's own Forgejo.
func (s *Server) Key(ctx context.Context) (string, error) {
	key, _, err := s.key(ctx, "qbs, "+time.Now().UTC().Format("2006-01-02 15:04:05.000"), "write:repository,write:user")
	return key, err
}

// hide runs a command and prints the 40 digits that are a line of what it printed, each mixed
// with one that it read before. microsandbox keeps a log of what commands print, but not of what
// they read. A busy Forgejo prints warnings beside the key.
const hide = `read -r pad && [ ${#pad} = 40 ] || exit 1
said=$("$@" | grep -xE '[0-9a-f]{40}'); [ ${#said} = 40 ] || { echo "Forgejo gave none" >&2; exit 1; }
i=0; while [ $i -lt 40 ]; do printf %x $((0x${said:$i:1} ^ 0x${pad:$i:1})); i=$((i+1)); done`

// key tries again for a while: Forgejo's command opens the database beside the server, and finds
// it locked while that one is busy. It returns the name the key got: a try that lost what it made
// has taken the one before.
func (s *Server) key(ctx context.Context, called, scopes string) (key, as string, err error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for try := 1; ; try++ {
		as = called
		if try > 1 {
			as = fmt.Sprintf("%s, try %d", called, try)
		}
		if key, err = s.keyOnce(ctx, as, scopes); err == nil {
			return key, as, nil
		}
		if try < 10 {
			select {
			case <-time.After(time.Second):
				continue
			case <-ctx.Done():
			}
		}
		return "", "", fmt.Errorf("make a key for qbs: %w", err)
	}
}

func (s *Server) keyOnce(ctx context.Context, called, scopes string) (string, error) {
	pad := make([]byte, 20)
	_, _ = crand.Read(pad) // it never fails
	var said, wrong bytes.Buffer
	if err := s.Sandboxes.Run(ctx, name, shared.SandboxCommand{
		Args: []string{"sh", "-c", hide, "sh", "forgejo", "admin", "user", "generate-access-token", "--username", user, "--token-name", called, "--scopes", scopes, "--raw"},
		In:   strings.NewReader(hex.EncodeToString(pad) + "\n"), Out: &said, Err: &wrong,
	}); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(wrong.String()))
	}
	key, err := hex.DecodeString(said.String())
	if err != nil || len(key) != len(pad) {
		return "", errors.New("Forgejo gave none")
	}
	subtle.XORBytes(key, key, pad)
	return hex.EncodeToString(key), nil
}

// client follows no redirect, which could carry a secret somewhere else.
var client = &http.Client{
	Timeout:       20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// healthy asks where nobody has to sign in, and Forgejo looks at its database.
func healthy(ctx context.Context, port int) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, domain.Account{Port: port}.Address()+"/api/healthz", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// ask sends body to Forgejo, signed in by sign.
func ask(ctx context.Context, account domain.Account, sign func(*http.Request), method, path string, body any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, account.Address()+"/api/v1"+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	sign(req)
	resp, err := client.Do(req)
	if err != nil {
		return nil, errSilent
	}
	resp.Body.Close()
	return resp, nil
}

func with(account domain.Account) func(*http.Request) {
	return func(req *http.Request) { req.SetBasicAuth(account.User, account.Password) }
}

// Knows signs in with it.
func (s *Server) Knows(ctx context.Context) (bool, error) {
	account, err := s.Account()
	if err != nil {
		return false, err
	}
	if !s.answers(ctx, account.Port) {
		return false, errSilent
	}
	resp, err := ask(ctx, account, with(account), http.MethodGet, "/user", nil)
	if err != nil {
		return false, err
	}
	// It asks for the code of a user's second factor only after the right password.
	return resp.StatusCode == http.StatusOK || resp.Header.Get("X-Forgejo-OTP") != "" || resp.Header.Get("X-Gitea-OTP") != "", nil
}

// ChangePassword gives the account that is set up another one.
func (s *Server) ChangePassword(ctx context.Context, password string) error {
	account, err := s.Account()
	if err == nil {
		_, err = s.setPassword(ctx, s.data(), account, password)
	}
	return err
}

// setPassword changes the password of account, and the file in folder with it. It needs an
// administrator's key, for a moment: Forgejo's command for it would take the password as an
// argument, which other programs can read.
func (s *Server) setPassword(ctx context.Context, folder string, account domain.Account, password string) (domain.Account, error) {
	called := "qbs changes the password, " + time.Now().UTC().Format("2006-01-02 15:04:05.000")
	key, called, err := s.key(ctx, called, "write:admin")
	if err != nil {
		return account, err
	}
	// Nobody has the key afterwards. This takes it off the user's list, too, unless they have a
	// second factor. account then has the password that is right.
	defer func() {
		_, _ = ask(context.WithoutCancel(ctx), account, with(account), http.MethodDelete, "/users/"+account.User+"/tokens/"+url.PathEscape(called), nil)
	}()
	resp, err := ask(ctx, account, func(req *http.Request) { req.Header.Set("Authorization", "token "+key) }, http.MethodPatch, "/admin/users/"+account.User,
		map[string]any{"login_name": account.User, "source_id": 0, "password": password, "must_change_password": false})
	if err != nil {
		return account, err
	}
	if resp.StatusCode != http.StatusOK {
		return account, fmt.Errorf("Forgejo did not take this password (%s)", resp.Status)
	}
	account.Password = password
	return account, keep(accountIn(folder), accountFile(account))
}
