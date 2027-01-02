package data

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

type tokensFile struct {
	In           int `json:"in"`
	Out          int `json:"out"`
	CacheRead    int `json:"cacheRead"`
	CacheWritten int `json:"cacheWritten"`
}

type spentFile map[string]tokensFile

func spentIn(file spentFile) (spent lanes.Spent) {
	for model, t := range file {
		if spent == nil {
			spent = lanes.Spent{}
		}
		spent[model] = lanes.Tokens(t)
	}
	return spent
}

func spentOut(spent lanes.Spent) spentFile {
	file := spentFile{}
	for model, t := range spent {
		file[model] = tokensFile(t)
	}
	return file
}

type runningFile struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
	Used   int    `json:"used"`
	Window int    `json:"window"`
}

func runningIn(f runningFile) lanes.Running {
	return lanes.Running{Model: f.Model, Effort: f.Effort, Context: lanes.Context{Used: f.Used, Window: f.Window}}
}

func runningOut(r lanes.Running) runningFile {
	return runningFile{r.Model, r.Effort, r.Context.Used, r.Context.Window}
}

type countsFile struct {
	Day   string    `json:"day"`
	Spent spentFile `json:"spent"`
}

// Counted implements lanes.Lanes.
func (f *Folder) Counted(project lanes.Project) (lanes.Counts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counted(project)
}

func (f *Folder) counted(project lanes.Project) (lanes.Counts, error) {
	var file countsFile
	err := read(filepath.Join(f.of(project), "tokens.json"), &file)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return lanes.Counts{Day: file.Day, Spent: spentIn(file.Spent)}, err
}

// Count implements lanes.Lanes.
func (f *Folder) Count(project lanes.Project, change func(*lanes.Counts)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	counts, err := f.counted(project)
	if err != nil {
		return err
	}
	change(&counts)
	return write(filepath.Join(f.of(project), "tokens.json"), countsFile{counts.Day, spentOut(counts.Spent)})
}

type accountFile struct {
	Plan     planFile    `json:"plan"`
	Offers   []offerFile `json:"offers"`
	SignedIn time.Time   `json:"signedIn,omitzero"`
}

type planFile struct {
	State  lanes.PlanState `json:"state"`
	Name   string          `json:"name"`
	Limits []limitFile     `json:"limits"`
	At     time.Time       `json:"at"`
}

type limitFile struct {
	Window lanes.Window `json:"window"`
	For    string       `json:"for"`
	Used   float64      `json:"used"`
	Resets time.Time    `json:"resets"`
}

type offerFile struct {
	Value   string   `json:"value"`
	Model   string   `json:"model"`
	Efforts []string `json:"efforts"`
}

// account is the file of what holds for the user in every project, beside the lanes.
func (f *Folder) account(name string) string {
	return filepath.Join(f.Dir, "account-"+strings.ToLower(name)+".json")
}

// Account implements lanes.Lanes.
func (f *Folder) Account(name string) (lanes.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readAccount(name)
}

func (f *Folder) readAccount(name string) (lanes.Account, error) {
	var file accountFile
	err := read(f.account(name), &file)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return lanes.Account{
		Plan:   lanes.Plan{State: file.Plan.State, Name: file.Plan.Name, Limits: to(file.Plan.Limits, func(l limitFile) lanes.Limit { return lanes.Limit(l) }), At: file.Plan.At},
		Offers: to(file.Offers, func(o offerFile) lanes.Offer { return lanes.Offer(o) }), SignedIn: file.SignedIn,
	}, err
}

// UpdateAccount implements lanes.Lanes.
func (f *Folder) UpdateAccount(name string, change func(*lanes.Account)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	account, err := f.readAccount(name)
	if err != nil {
		return err
	}
	change(&account)
	plan := account.Plan
	return write(f.account(name), accountFile{
		planFile{plan.State, plan.Name, to(plan.Limits, func(l lanes.Limit) limitFile { return limitFile(l) }), plan.At},
		to(account.Offers, func(o lanes.Offer) offerFile { return offerFile(o) }), account.SignedIn,
	})
}
