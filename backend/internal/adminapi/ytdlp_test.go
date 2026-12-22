package adminapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	ytsource "github.com/yexca/kano-navi/backend/internal/source/youtube"
)

// fakeYTDLPDir, when set in the environment, makes the test binary act as a
// yt-dlp executable that records its update in that directory. yt-dlp gets
// only listed variables and *_PROXY ones, so the name ends like the latter.
const fakeYTDLPDir = "KANO_NAVI_FAKE_YTDLP_PROXY"

func TestMain(m *testing.M) {
	if dir := os.Getenv(fakeYTDLPDir); dir != "" {
		os.Exit(fakeYTDLP(dir, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeYTDLP answers --version, and -U records its run, takes a moment and
// marks its end, so a test can act while it runs.
func fakeYTDLP(dir string, args []string) int {
	switch {
	case slices.Contains(args, "--version"):
		fmt.Println("2026.12.01")
	case slices.Contains(args, "-U"):
		runs, err := os.OpenFile(filepath.Join(dir, "updates"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return 1
		}
		_, err = runs.WriteString("-U\n")
		if runs.Close() != nil || err != nil {
			return 1
		}
		time.Sleep(500 * time.Millisecond)
		if os.WriteFile(filepath.Join(dir, "done"), nil, 0o600) != nil {
			return 1
		}
	default:
		return 2
	}
	return 0
}

// fakeYTDLPAPI is an admin API whose yt-dlp is the fake above, recording in
// a directory of its own.
func fakeYTDLPAPI(t *testing.T) (*api, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(fakeYTDLPDir, dir)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := &api{Options: Options{YoutubeYTDLP: ytsource.NewYTDLP(binary)}}
	// The update ends before the directory is removed.
	t.Cleanup(func() { waitFor(t, func() bool { return !a.ytdlpUpdating() }) })
	return a, dir
}

func (a *api) ytdlpUpdating() bool {
	a.ytdlp.mu.Lock()
	defer a.ytdlp.mu.Unlock()
	return a.ytdlp.current != nil
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func updateRuns(t *testing.T, dir string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "updates"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "-U")
}

func postYTDLPUpdate(a *api, ctx context.Context) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	a.updateYTDLP(w, httptest.NewRequest(http.MethodPost, "/api/admin/sources/youtube/ytdlp/update", nil).WithContext(ctx))
	return w
}

func assertUpdated(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	var status ytsource.YTDLPStatus
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &status) != nil || !status.Available || status.Version != "2026.12.01" {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestYTDLPUpdateFinishesWhenTheBrowserStopsWaiting(t *testing.T) {
	a, dir := fakeYTDLPAPI(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The browser gives up once the update has started.
	go func() {
		for ctx.Err() == nil && !exists(filepath.Join(dir, "updates")) {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	postYTDLPUpdate(a, ctx)
	waitFor(t, func() bool { return !a.ytdlpUpdating() })
	if !exists(filepath.Join(dir, "done")) || updateRuns(t, dir) != 1 {
		t.Fatal("the update was stopped")
	}
}

func TestYTDLPUpdateRequestedDuringOneJoinsIt(t *testing.T) {
	a, dir := fakeYTDLPAPI(t)
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- postYTDLPUpdate(a, context.Background()) }()
	waitFor(t, func() bool { return exists(filepath.Join(dir, "updates")) })

	second := postYTDLPUpdate(a, context.Background())
	// The second request answers only once the running update has ended,
	// and starts no update of its own.
	if !exists(filepath.Join(dir, "done")) {
		t.Fatal("answered before the running update ended")
	}
	assertUpdated(t, second)
	assertUpdated(t, <-first)
	if runs := updateRuns(t, dir); runs != 1 {
		t.Fatalf("updates=%d", runs)
	}
}
