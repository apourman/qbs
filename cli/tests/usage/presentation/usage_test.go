package presentation_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/cli/usage/presentation"
	"github.com/apourman/qbs/core/usage/data"
	"github.com/apourman/qbs/core/usage/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// secret stands for a private conversation. It must never show.
const secret = "MARKER my private words"

// stamp is the time hours ago, as a log writes it.
func stamp(hours float64) string {
	return time.Now().Add(-time.Duration(hours * float64(time.Hour))).UTC().Format("2006-01-02T15:04:05.000Z")
}

// said is a line of a Claude Code log. Its tokens are input, output, cache read
// and cache write.
func said(hours float64, id, model, folder string, tokens [4]int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"cwd":%q,"message":{"id":%q,"model":%q,"content":[{"type":"text","text":%q}],"usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d}}}`,
		stamp(hours), folder, id, model, secret, tokens[0], tokens[1], tokens[2], tokens[3])
}

// opened is the first line of a Codex log.
func opened(hours float64, folder, forkedFrom string) string {
	return fmt.Sprintf(`{"type":"session_meta","timestamp":%q,"payload":{"id":"s","cwd":%q,"forked_from_id":%q,"base_instructions":%q}}`, stamp(hours), folder, forkedFrom, secret)
}

func turn(hours float64, folder, model string) string {
	return fmt.Sprintf(`{"type":"turn_context","timestamp":%q,"payload":{"cwd":%q,"model":%q,"summary":%q}}`, stamp(hours), folder, model, secret)
}

// counted is Codex's running total and its last request, both input, cached
// input, cache write and output.
func counted(hours float64, total, last [4]int) string {
	use := func(t [4]int) string {
		return fmt.Sprintf(`{"input_tokens":%d,"cached_input_tokens":%d,"cache_write_input_tokens":%d,"output_tokens":%d,"total_tokens":%d}`, t[0], t[1], t[2], t[3], t[0]+t[3])
	}
	return fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"token_count","info":{"total_token_usage":%s,"last_token_usage":%s}}}`, stamp(hours), use(total), use(last))
}

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// home returns a home folder without logs, and the folder below it where each
// agent keeps them.
func home(t *testing.T) (dir, claude, codex string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	machine.Home(t, dir)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	return dir, filepath.Join(dir, ".claude", "projects"), filepath.Join(dir, ".codex", "sessions")
}

// report runs qbs usage args and returns the first line and the table's rows,
// each with single spaces.
func report(t *testing.T, args ...string) (first string, rows []string) {
	t.Helper()
	var out, errs bytes.Buffer
	commands := presentation.Commands{ReportUsage: usecases.NewReportUsageUseCase(data.Logs{})}
	if err := commands.Usage(args, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if text := out.String() + errs.String(); strings.Contains(text, "MARKER") || strings.Contains(text, "private") {
		t.Errorf("a message shows:\n%s", text)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	for _, line := range lines[2:] {
		rows = append(rows, strings.Join(strings.Fields(line), " "))
	}
	return lines[0], rows
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

const header = "PROJECT AGENT MODEL INPUT OUTPUT CACHE READ CACHE WRITE"

func TestUsageAddsUpTheLogsOfBothAgents(t *testing.T) {
	dir, claude, codex := home(t)
	shop, blog := filepath.Join(dir, "shop"), filepath.Join(dir, "blog")
	tree, removed := filepath.Join(dir, "tree"), filepath.Join(shop, ".claude", "worktrees", "gone")
	git(t, "init", "-q", shop)
	git(t, "-C", shop, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start")
	git(t, "-C", shop, "worktree", "add", "-q", tree)

	reply := said(1, "a", "opus", shop, [4]int{10, 200, 3000, 400})
	write(t, filepath.Join(claude, "shop", "one.jsonl"),
		said(200, "old", "opus", shop, [4]int{9, 9, 9, 9}), // before the window
		reply, reply, reply, // one reply on three lines
		`{"type":"user","message":{"content":"`+strings.Repeat(secret, 100_000)+`"}}`, // a line longer than any buffer
		said(1, "b", "opus", tree, [4]int{1, 0, 0, 0}),
		said(1, "c", "opus", removed, [4]int{2, 0, 0, 0}),
		said(1, "d", "<synthetic>", shop, [4]int{5, 5, 5, 5}),
		`{"type":"assistant","message":{"usage":{"input_tokens":"`+secret, // cut off
	)
	write(t, filepath.Join(claude, "shop", "one", "subagents", "two.jsonl"),
		reply, // the same reply in another file
		said(1, "e", "haiku", shop, [4]int{1, 1, 1, 1}))
	write(t, filepath.Join(codex, "2026", "12", "28", "rollout.jsonl"),
		opened(200, blog, ""),
		turn(200, blog, "gpt-old"),
		counted(200, [4]int{1000, 600, 100, 50}, [4]int{1000, 600, 100, 50}), // before the window
		turn(2, blog, "gpt-new"),
		counted(2, [4]int{1500, 900, 150, 80}, [4]int{500, 300, 50, 30}),
		counted(2, [4]int{1500, 900, 150, 80}, [4]int{500, 300, 50, 30}), // the same total again
		counted(1, [4]int{1600, 900, 150, 90}, [4]int{100, 0, 0, 10}))

	first, rows := report(t)
	if want := "Last 7 days, from the Claude Code and Codex logs on this computer. Chats and sessions run on the Windows side are not counted."; first != want {
		t.Errorf("first line: %s", first)
	}
	// blog: input 500+100, less 300 read from and 50 written to the cache.
	expect(t, rows, header,
		shop+" Claude opus 13 200 3,000 400",
		blog+" Codex gpt-new 250 40 300 50",
		shop+" Claude haiku 1 1 1 1",
		"Total 264 241 3,301 451")

	first, rows = report(t, "--days", "30")
	if !strings.HasPrefix(first, "Last 30 days, ") {
		t.Errorf("first line: %s", first)
	}
	expect(t, rows, header,
		shop+" Claude opus 22 209 3,009 409",
		blog+" Codex gpt-old 300 50 600 100",
		blog+" Codex gpt-new 250 40 300 50",
		shop+" Claude haiku 1 1 1 1",
		"Total 573 300 3,910 560")
}

func TestUsageCountsAForkedCodexSessionOnce(t *testing.T) {
	_, _, codex := home(t)
	parent := counted(300, [4]int{1000, 0, 0, 0}, [4]int{1000, 0, 0, 0})
	write(t, filepath.Join(codex, "parent.jsonl"), opened(300, "/gone", ""), turn(300, "/gone", "gpt"), parent)
	long := time.Now().Add(-300 * time.Hour)
	if err := os.Chtimes(filepath.Join(codex, "parent.jsonl"), long, long); err != nil {
		t.Fatal(err)
	}
	// This fork holds the parent's lines, stamped with the time of the fork.
	write(t, filepath.Join(codex, "copied.jsonl"), opened(2, "/gone", "s"), opened(2, "/gone", ""), turn(2, "/gone", "gpt"),
		counted(2, [4]int{1000, 0, 0, 0}, [4]int{1000, 0, 0, 0}),
		counted(1, [4]int{1000, 0, 0, 0}, [4]int{1000, 0, 0, 0}), // the parent's total again
		counted(1, [4]int{1007, 0, 0, 0}, [4]int{7, 0, 0, 0}))
	// This one only goes on from the parent's total.
	write(t, filepath.Join(codex, "referenced.jsonl"), opened(2, "/gone", "s"), turn(2, "/gone", "gpt"),
		counted(1, [4]int{1020, 0, 0, 0}, [4]int{20, 0, 0, 0}),
		counted(1, [4]int{1050, 0, 0, 0}, [4]int{30, 0, 0, 0}))
	_, rows := report(t)
	expect(t, rows, header, "/gone Codex gpt 57 0 0 0", "Total 57 0 0 0")
}

func TestUsageShowsASubmoduleAndABareRepositoryAsTheirFolders(t *testing.T) {
	dir, claude, _ := home(t)
	part, shop := filepath.Join(dir, "part"), filepath.Join(dir, "shop")
	bare, module := filepath.Join(dir, "shop.git"), filepath.Join(shop, "module")
	commit := []string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start"}
	git(t, "init", "-q", part)
	git(t, append([]string{"-C", part}, commit...)...)
	git(t, "init", "-q", shop)
	git(t, "-C", shop, "-c", "protocol.file.allow=always", "submodule", "add", "-q", part, "module")
	git(t, "init", "-q", "--bare", bare)
	write(t, filepath.Join(claude, "p", "one.jsonl"),
		said(1, "a", "opus", module, [4]int{2, 0, 0, 0}),
		said(1, "b", "opus", bare, [4]int{1, 0, 0, 0}))
	_, rows := report(t)
	expect(t, rows, header, module+" Claude opus 2 0 0 0", bare+" Claude opus 1 0 0 0", "Total 3 0 0 0")
}

func TestUsageReadsTheFoldersTheAgentsAreSetTo(t *testing.T) {
	dir, _, _ := home(t)
	_, rows := report(t)
	expect(t, rows, "No tokens used.")

	// Projects that are a link, as a dotfiles manager makes them.
	write(t, filepath.Join(dir, "elsewhere", "p", "one.jsonl"), said(1, "a", "opus\u009b2J", "/gone", [4]int{1, 0, 0, 0}))
	if err := os.Mkdir(filepath.Join(dir, "claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "elsewhere"), filepath.Join(dir, "claude", "projects")); err != nil {
		t.Skip(err)
	}
	write(t, filepath.Join(dir, "codex", "sessions", "two.jsonl"), opened(1, "/gone", ""), turn(1, "/gone", "gpt"), counted(1, [4]int{0, 0, 0, 2}, [4]int{0, 0, 0, 2}))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude"))
	t.Setenv("CODEX_HOME", filepath.Join(dir, "codex"))
	_, rows = report(t)
	expect(t, rows, header, "/gone Codex gpt 0 2 0 0", "/gone Claude opus?2J 1 0 0 0", "Total 1 2 0 0")
}

func TestUsageRefusesOtherArguments(t *testing.T) {
	for _, args := range [][]string{{"7"}, {"--days"}, {"--days", "0"}, {"--days", "x"}, {"--days", "99999"}, {"--days", "7", "more"}} {
		if err := (presentation.Commands{}).Usage(args, nil, nil); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
