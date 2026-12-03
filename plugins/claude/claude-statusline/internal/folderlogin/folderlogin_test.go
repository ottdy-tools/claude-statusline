package folderlogin

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func writeState(t *testing.T, path, body string, mtime time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestStateFileIsInTheConfigFolderOrInHome(t *testing.T) {
	if got := StateFile("/cfg/account", "/home/u"); got != "/cfg/account/.claude.json" {
		t.Errorf("CLAUDE_CONFIG_DIR: %q", got)
	}
	if got := StateFile("", "/home/u"); got != "/home/u/.claude.json" {
		t.Errorf("CLAUDE_CONFIG_DIR 없음: %q", got)
	}
}

func TestEmailIsTheOAuthAccountEmailAddressOnly(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, ".claude.json")
	cases := map[string]string{
		`{"numStartups":3,"oauthAccount":{"accountUuid":"u","emailAddress":" a@example.com ","organizationName":"Example"},"userID":"x"}`: "a@example.com",
		`{"numStartups":3}`:                  "",
		`{"oauthAccount":null}`:              "",
		`{"emailAddress":"top@example.com"}`: "",
		`not json`:                           "",
	}
	i := 0
	for body, want := range cases {
		i++
		writeState(t, state, body, time.Unix(1_700_000_000+int64(i), 0))
		if got := Email(state, filepath.Join(dir, "cache")); got != want {
			t.Errorf("%s: got %q, want %q", body, got, want)
		}
	}
}

// The state file grows with the projects Claude Code remembers; the login is read wherever
// it sits, past statefile's maxRead too.
func TestEmailReadsALoginBehindAStateFileLargerThanAMebibyte(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, ".claude.json")
	big := `{"projects":{"/p":{"history":"` + strings.Repeat("x", 2<<20) + `"}},"oauthAccount":{"emailAddress":"late@example.com"}}`
	writeState(t, state, big, time.Now())
	if got := Email(state, filepath.Join(dir, "cache")); got != "late@example.com" {
		t.Errorf("got %q", got)
	}
}

func TestEmailOfAMissingFileOrAFIFOIsEmptyWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	if got := Email(filepath.Join(dir, "missing.json"), filepath.Join(dir, "cache")); got != "" {
		t.Errorf("없는 파일: %q", got)
	}
	fifo := filepath.Join(dir, ".claude.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { done <- Email(fifo, filepath.Join(dir, "cache")) }()
	select {
	case got := <-done:
		if got != "" {
			t.Errorf("FIFO: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FIFO 에서 멈췄다")
	}
}

// The cache answers while the file's modification time and size stay, and a change of either
// reads the file again.
func TestEmailIsCachedAgainstModificationTimeAndSize(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, ".claude.json")
	cache := CacheFile(dir, state)
	mtime := time.Unix(1_700_000_000, 0)
	writeState(t, state, `{"oauthAccount":{"emailAddress":"a@example.com"}}`, mtime)
	if got := Email(state, cache); got != "a@example.com" {
		t.Fatalf("첫 읽기: %q", got)
	}
	writeState(t, state, `{"oauthAccount":{"emailAddress":"b@example.com"}}`, mtime)
	if got := Email(state, cache); got != "a@example.com" {
		t.Errorf("시각과 크기가 같으면 캐시의 답: %q", got)
	}
	writeState(t, state, `{"oauthAccount":{"emailAddress":"b@example.com"}}`, mtime.Add(time.Second))
	if got := Email(state, cache); got != "b@example.com" {
		t.Errorf("시각이 바뀌면 다시 읽음: %q", got)
	}
	writeState(t, state, `{"oauthAccount":{"emailAddress":"cc@example.com"}}`, mtime.Add(time.Second))
	if got := Email(state, cache); got != "cc@example.com" {
		t.Errorf("크기가 바뀌면 다시 읽음: %q", got)
	}
	info, err := os.Stat(cache)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("캐시 권한 %v", info.Mode().Perm())
	}
}

func TestCacheFileDiffersPerStateFile(t *testing.T) {
	if CacheFile("/c", "/a/.claude.json") == CacheFile("/c", "/b/.claude.json") {
		t.Error("설정 폴더마다 캐시가 달라야 한다")
	}
}
