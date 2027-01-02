// Package data keeps lanes and what their workers made on this computer, and runs workers in
// sandboxes.
package data

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	files "github.com/apourman/qbs/core/shared/data"
)

// Folder is where qbs keeps lanes. Each has a folder in it:
//
//	lane.json         what qbs learned of the project
//	workers/<id>.json one for each worker
//	chat.json         the conversation with the user
//	tokens.json       what the chat and workers used today (numbers_file.go)
//	made.git          what they made (code.go)
//	copies/           what the user took a look at
//
// settings.json beside them holds for all.
type Folder struct {
	// Dir holds them, and beside them what is the user's own in every project (numbers_file.go).
	Dir string
	mu  sync.Mutex
}

type laneFile struct {
	Name    string   `json:"name"`
	Code    string   `json:"code"`
	Known   bool     `json:"known"`
	Limits  []string `json:"limits"`
	Missing string   `json:"missing"`
}

type workerFile struct {
	Item    string       `json:"item"`
	Title   string       `json:"title"`
	Task    string       `json:"task"`
	Agent   string       `json:"agent"`
	Model   string       `json:"model"`
	Session string       `json:"session"`
	ByChat  bool         `json:"byChat"`
	Unheard []string     `json:"unheard"`
	Handed  []string     `json:"handed"`
	State   lanes.State  `json:"state"`
	Waiting bool         `json:"waiting"`
	Sandbox string       `json:"sandbox"`
	Trouble troubleFile  `json:"trouble"`
	Started time.Time    `json:"started"`
	Ended   time.Time    `json:"ended"`
	Steps   []stepFile   `json:"steps"`
	From    startFile    `json:"from"`
	Made    string       `json:"made"`
	Changes []changeFile `json:"changes"`
	Report  reportFile   `json:"report"`
	Brought broughtFile  `json:"brought"`
	Tried   bool         `json:"tried"`
	Checked bool         `json:"checked"`
	Copy    string       `json:"copy"`
	Running runningFile  `json:"running"`
	Tokens  spentFile    `json:"tokens"`
}

type troubleFile struct {
	Text  string     `json:"text"`
	Help  lanes.Help `json:"help"`
	Until time.Time  `json:"until"`
}

type stepFile struct {
	At   time.Time `json:"at"`
	Said bool      `json:"said"`
	Text string    `json:"text"`
}

type startFile struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	Behind string `json:"behind"`
}

type changeFile struct {
	Path    string           `json:"path"`
	Kind    lanes.ChangeKind `json:"kind"`
	Added   int              `json:"added"`
	Removed int              `json:"removed"`
	Hook    bool             `json:"hook"`
}

type reportFile struct {
	Summary string   `json:"summary"`
	Checked []string `json:"checked"`
	Left    []string `json:"left"`
	Look    []string `json:"look"`
	Limits  []string `json:"limits"`
	Missing string   `json:"missing"`
	// Question waits for its answer, also after a restart.
	Question string `json:"question"`
}

type broughtFile struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	Large  int    `json:"large"`
}

func to[T, V any](list []T, change func(T) V) []V {
	out := make([]V, len(list))
	for i, one := range list {
		out[i] = change(one)
	}
	return out
}

func written(w lanes.Worker) workerFile {
	return workerFile{
		w.Item, w.Title, w.Task, w.Agent, w.Model, w.Session, w.ByChat, w.Unheard, w.Handed, w.State, w.Waiting, w.Sandbox, troubleFile(w.Trouble), w.Started, w.Ended, to(w.Steps, func(s lanes.Step) stepFile { return stepFile(s) }),
		startFile(w.From), w.Made, to(w.Changes, func(c lanes.Change) changeFile { return changeFile(c) }), reportFile(w.Report), broughtFile(w.Brought), w.Tried, w.Checked, w.Copy, runningOut(w.Running), spentOut(w.Tokens),
	}
}

func (f workerFile) worker(id string) lanes.Worker {
	return lanes.Worker{
		ID: id, Item: f.Item, Title: f.Title, Task: f.Task, Agent: f.Agent, Model: f.Model, Session: f.Session, ByChat: f.ByChat, Unheard: f.Unheard, Handed: f.Handed, State: f.State, Waiting: f.Waiting, Sandbox: f.Sandbox, Trouble: lanes.Trouble(f.Trouble), Started: f.Started, Ended: f.Ended,
		Steps: to(f.Steps, func(s stepFile) lanes.Step { return lanes.Step(s) }), From: lanes.Start(f.From), Made: f.Made,
		Changes: to(f.Changes, func(c changeFile) lanes.Change { return lanes.Change(c) }), Report: lanes.Report(f.Report), Brought: lanes.Brought(f.Brought), Tried: f.Tried, Checked: f.Checked, Copy: f.Copy,
		Running: runningIn(f.Running), Tokens: spentIn(f.Tokens),
	}
}

type servedFile struct {
	Command string `json:"command"`
	Listens int    `json:"listens"`
	Port    int    `json:"port"`
	Why     string `json:"why"`
}

// Served implements lanes.Lanes.
func (f *Folder) Served(project lanes.Project) (lanes.Served, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var file servedFile
	err := read(filepath.Join(f.of(project), "served.json"), &file)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return lanes.Served(file), err
}

// SaveServed implements lanes.Lanes.
func (f *Folder) SaveServed(project lanes.Project, served lanes.Served) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.listed(project); err != nil {
		return err
	}
	return write(filepath.Join(f.of(project), "served.json"), servedFile(served))
}

// of is the folder of project's lane.
func (f *Folder) of(project lanes.Project) string {
	hash := sha256.Sum256([]byte(project.Code))
	name := []rune(filepath.Base(project.Code))
	return filepath.Join(f.Dir, string(name[:min(len(name), 60)])+"-"+hex.EncodeToString(hash[:6]))
}

// Every file is read and written in turn, since Windows does not replace one that is being read.

// Lane implements lanes.Lanes.
func (f *Folder) Lane(project lanes.Project) (lanes.Lane, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lane(project)
}

func (f *Folder) lane(project lanes.Project) (lanes.Lane, error) {
	var file laneFile
	err := read(filepath.Join(f.of(project), "lane.json"), &file)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return lanes.Lane{Known: file.Known, Limits: file.Limits, Missing: file.Missing}, err
}

// SaveLane implements lanes.Lanes.
func (f *Folder) SaveLane(project lanes.Project, lane lanes.Lane) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.saveLane(project, lane)
}

func (f *Folder) saveLane(project lanes.Project, lane lanes.Lane) error {
	return write(filepath.Join(f.of(project), "lane.json"), laneFile{project.Name, project.Code, lane.Known, lane.Limits, lane.Missing})
}

func (f *Folder) worker(project lanes.Project, id string) string {
	return filepath.Join(f.of(project), "workers", id+".json")
}

// Workers implements lanes.Lanes.
func (f *Folder) Workers(project lanes.Project) ([]lanes.Worker, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.workers(project)
}

func (f *Folder) workers(project lanes.Project) ([]lanes.Worker, error) {
	entries, err := os.ReadDir(filepath.Join(f.of(project), "workers"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var numbers []int
	for _, entry := range entries {
		if n, err := strconv.Atoi(strings.TrimSuffix(entry.Name(), ".json")); err == nil {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	workers := make([]lanes.Worker, len(numbers))
	for i, n := range numbers {
		id := strconv.Itoa(n)
		var file workerFile
		if err := read(f.worker(project, id), &file); err != nil {
			return nil, err
		}
		workers[i] = file.worker(id)
	}
	return workers, nil
}

// listed makes sure that project has the file by which Projects finds it.
func (f *Folder) listed(project lanes.Project) error {
	lane, err := f.lane(project)
	if err != nil {
		return err
	}
	return f.saveLane(project, lane)
}

// Worker implements lanes.Lanes.
func (f *Folder) Worker(project lanes.Project, id string) (lanes.Worker, error) {
	return f.Update(project, id, func(*lanes.Worker) bool { return false })
}

// Add implements lanes.Lanes.
func (f *Folder) Add(project lanes.Project, worker lanes.Worker) (lanes.Worker, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	workers, err := f.workers(project)
	if err != nil {
		return worker, err
	}
	n := 1
	if len(workers) > 0 {
		last, _ := strconv.Atoi(workers[len(workers)-1].ID)
		n = last + 1
	} else if err := f.listed(project); err != nil {
		return worker, err
	}
	worker.ID = strconv.Itoa(n)
	return worker, write(f.worker(project, worker.ID), written(worker))
}

// Update implements lanes.Lanes.
func (f *Folder) Update(project lanes.Project, id string, change func(*lanes.Worker) bool) (lanes.Worker, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n, err := strconv.Atoi(id); err != nil || strconv.Itoa(n) != id { // it may come from the page
		return lanes.Worker{}, fmt.Errorf("worker %q: %w", id, fs.ErrNotExist)
	}
	var file workerFile
	if err := read(f.worker(project, id), &file); err != nil {
		return lanes.Worker{}, err
	}
	worker := file.worker(id)
	if !change(&worker) {
		return file.worker(id), nil
	}
	return worker, write(f.worker(project, id), written(worker))
}

type settingsFile struct {
	AtOnce int `json:"atOnce"`
}

func (f *Folder) settings() string { return filepath.Join(f.Dir, "settings.json") }

// AtOnce implements lanes.Lanes.
func (f *Folder) AtOnce() (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	file := settingsFile{lanes.UsualAtOnce}
	err := read(f.settings(), &file)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return min(max(file.AtOnce, 1), lanes.MostAtOnce), err
}

// free is where the user's yes to free models is: a word that qbs makes up, in a file of its own beside
// the lane, which workers that end write. The same word is in the project's Git folder. That goes with
// the project and comes with no clone, so neither another project at its place has the yes, nor one that
// somebody else made.
func (f *Folder) free(project lanes.Project) (here, there string) {
	return filepath.Join(f.of(project), "free-models.json"), filepath.Join(project.Code, ".git", "qbs-free-models")
}

// FreeModels implements lanes.Lanes.
func (f *Folder) FreeModels(project lanes.Project) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var yes string
	here, there := f.free(project)
	if err := read(here, &yes); err != nil || yes == "" {
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return false, err
	}
	if info, err := os.Lstat(there); err != nil || !info.Mode().IsRegular() { // a link could lead to anything
		return false, nil
	}
	its, err := os.ReadFile(there)
	return err == nil && string(its) == yes, nil
}

// SaveFreeModels implements lanes.Lanes.
func (f *Folder) SaveFreeModels(project lanes.Project, allowed bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	here, there := f.free(project)
	if !allowed {
		return write(here, "")
	}
	if info, err := os.Lstat(filepath.Dir(there)); err != nil || !info.IsDir() {
		return errors.New("only a project with a Git folder of its own can allow free models")
	}
	if err := os.Remove(there); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	yes := rand.Text()
	file, err := os.OpenFile(there, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // never through a link that somebody put there
	if err != nil {
		return err
	}
	_, err = file.WriteString(yes)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return write(here, yes)
}

// SaveAtOnce implements lanes.Lanes.
func (f *Folder) SaveAtOnce(n int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return write(f.settings(), settingsFile{n})
}

// Projects implements lanes.Lanes.
func (f *Folder) Projects() ([]lanes.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	files, err := filepath.Glob(filepath.Join(f.Dir, "*", "lane.json"))
	var projects []lanes.Project
	for _, path := range files {
		var file laneFile
		if problem := read(path, &file); problem != nil {
			err = errors.Join(err, problem)
			continue
		}
		projects = append(projects, lanes.Project{Name: file.Name, Code: file.Code})
	}
	return projects, err
}

// Gone implements lanes.Lanes.
func (f *Folder) Gone(project lanes.Project) bool {
	_, err := os.Stat(project.Code)
	return errors.Is(err, fs.ErrNotExist)
}

func (f *Folder) copies(project lanes.Project) string { return filepath.Join(f.of(project), "copies") }

// Forget implements lanes.Lanes.
func (f *Folder) Forget(project lanes.Project) error { return os.RemoveAll(f.copies(project)) }

func read(path string, file any) error {
	data, err := files.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, file); err != nil {
		return fmt.Errorf("qbs cannot read %s: %w", path, err)
	}
	return nil
}

// write writes file whole and then gives it its name, so a crash leaves the old one.
func write(path string, file any) error {
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	next := path + ".new"
	if err := os.WriteFile(next, data, 0o600); err != nil {
		return err
	}
	return files.Rename(next, path)
}
