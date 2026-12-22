package adminapi

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bilisource "github.com/yexca/kano-navi/backend/internal/source/bilibili"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

func TestAPanickedYTDLPUpdateFailsAndAllowsTheNext(t *testing.T) {
	log := testutil.CaptureLog(t)
	var updates ytdlpUpdates
	run := updates.join(func(context.Context) error { panic("synthetic update") })
	select {
	case <-run.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the update never ended")
	}
	if run.err == nil {
		t.Fatal("a panicked update reported success")
	}
	next := updates.join(func(context.Context) error { return nil })
	<-next.done
	if next == run || next.err != nil {
		t.Fatalf("next=%v", next.err)
	}
	if text := log.String(); strings.Count(text, "yt-dlp update failed") != 1 || !strings.Contains(text, "synthetic update") {
		t.Fatal(text)
	}
}

func TestAPanickedBilibiliSignInPollEndsTheSignIn(t *testing.T) {
	log := testutil.CaptureLog(t)
	store, err := sqlite.OpenInitialized(filepath.Join(t.TempDir(), "database", "kano.sqlite"), true, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	interval := qrPollInterval
	qrPollInterval = 5 * time.Millisecond
	t.Cleanup(func() { qrPollInterval = interval })
	client := bilisource.NewClient(&http.Client{Transport: bilibiliTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":-400}`
		switch r.URL.Path {
		case "/x/frontend/finger/spi":
			body = `{"code":0,"data":{"b_3":"0A1B2C3D-0A1B-0A1B-0A1B-0A1B2C3D4E5F12345infoc","b_4":"synthetic-buvid4=="}}`
		case "/x/passport-login/web/qrcode/generate":
			body = `{"code":0,"data":{"url":"https://passport.bilibili.com/h5-app/passport/login/scan?navhide=1&qrcode_key=8587cf8106a0b863c46d6bab913537f6&from=","qrcode_key":"8587cf8106a0b863c46d6bab913537f6"}}`
		case "/x/passport-login/web/qrcode/poll":
			panic("synthetic poll")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	adapter := bilisource.NewAdapter(client, bilisource.Options{Account: "316381099", MinInterval: 3 * time.Hour, PageSize: 20})
	adapter.Logins = &bilisource.Logins{Records: store, Key: "synthetic-secrets-key-for-tests-only"}
	c := &console{store: store, handler: New(Options{Store: store, Auth: newAuth(t, "development", ""), Bilibili: adapter})}
	if code, payload := c.call(t, "POST", "/api/admin/sources/bilibili/login/qr", ""); code != 200 {
		t.Fatalf("start=%d %v", code, payload)
	}
	var payload map[string]any
	waitFor(t, func() bool {
		_, payload = c.call(t, "GET", "/api/admin/sources/bilibili/login/qr", "")
		return payload["state"] == bilisource.QRFailed
	})
	if payload["error"] != "internal" || payload["qr"] != nil {
		t.Fatalf("payload=%v", payload)
	}
	if text := log.String(); !strings.Contains(text, "bilibili sign-in poll failed") || !strings.Contains(text, "synthetic poll") {
		t.Fatal(text)
	}
}
