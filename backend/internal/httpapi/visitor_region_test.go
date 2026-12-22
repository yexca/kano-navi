package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

func TestVisitorRegionUsesCountryHeadersWithoutExposingThem(t *testing.T) {
	handler := &Handler{}

	for _, test := range []struct {
		name   string
		header string
		value  string
		wantCN string
	}{
		{name: "cloudflare", header: "CF-IPCountry", value: "CN", wantCN: "true"},
		{name: "case insensitive", header: "X-Country-Code", value: "cn", wantCN: "true"},
		{name: "unknown", header: "X-Geo-Country", value: "US", wantCN: "false"},
		{name: "missing", wantCN: "false"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/visitor-region", nil)
			if test.header != "" {
				request.Header.Set(test.header, test.value)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			var response map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || recorder.Code != http.StatusOK || response["enabled"] != false || response["mainlandChina"] != false || len(response) != 2 {
				t.Fatalf("response status=%d body=%q", recorder.Code, recorder.Body.String())
			}
			payload := visitorRegionPayload(request, visitorRegionConfig{enabled: true, providerName: "Provider", providerURL: "https://provider.example.test", mirrorURL: "https://mirror.example.test"})
			if payload["mainlandChina"] != (test.wantCN == "true") {
				t.Fatalf("enabled payload=%v", payload)
			}
			if recorder.Header().Get("Cache-Control") != "no-store, no-transform" {
				t.Fatalf("cache-control=%q", recorder.Header().Get("Cache-Control"))
			}
			if recorder.Header().Get("Vary") == "" || recorder.Header().Get("Vary") == "Accept-Encoding" {
				t.Fatalf("vary=%q", recorder.Header().Get("Vary"))
			}
			if recorder.Header().Get("CF-IPCountry") != "" {
				t.Fatal("response reflected a request header")
			}
		})
	}
}

func TestVisitorRegionPayloadHonorsTheSetting(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/visitor-region", nil)
	request.Header.Set("CF-IPCountry", "CN")
	config := visitorRegionConfig{enabled: true, providerName: "Provider", providerURL: "https://provider.example.test", mirrorURL: "https://mirror.example.test"}
	if payload := visitorRegionPayload(request, config); payload["mainlandChina"] != true || payload["enabled"] != true || payload["mirrorUrl"] != config.mirrorURL {
		t.Fatalf("enabled CN payload=%v", payload)
	}
	config.enabled = false
	if payload := visitorRegionPayload(request, config); payload["mainlandChina"] != false || payload["enabled"] != false || len(payload) != 2 {
		t.Fatalf("disabled CN payload=%v", payload)
	}
}

func TestVisitorRegionMethod(t *testing.T) {
	handler := &Handler{}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/visitor-region", nil))
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("status=%d allow=%q", recorder.Code, recorder.Header().Get("Allow"))
	}
}

func TestVisitorRegionReadsPersistedSettingsForMainlandRequests(t *testing.T) {
	store, path := openFixture(t)
	testutil.Exec(t, path, `INSERT INTO app_settings(key,value,updated_at) VALUES
		('visitor_region_enabled','1','2026-10-11T00:00:00.000Z'),
		('visitor_region_provider_name','Synthetic provider','2026-10-11T00:00:00.000Z'),
		('visitor_region_provider_url','https://provider.example.test','2026-10-11T00:00:00.000Z'),
		('visitor_region_mirror_url','https://mirror.example.test','2026-10-11T00:00:00.000Z')`)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	request := httptest.NewRequest(http.MethodGet, "/api/visitor-region", nil)
	request.Header.Set("CF-IPCountry", "CN")
	recorder := httptest.NewRecorder()
	NewHandler(store).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body)
	}
	payload := decodeObject(t, recorder)
	if payload["enabled"] != true || payload["mainlandChina"] != true || payload["providerName"] != "Synthetic provider" || payload["mirrorUrl"] != "https://mirror.example.test" {
		t.Fatalf("payload=%v", payload)
	}
}

// Every page load asks for the settings, so the read must not wait for a
// transaction that holds the only writer connection.
func TestVisitorRegionReadsWhileTheWriterIsHeld(t *testing.T) {
	store, err := sqlite.OpenStandalone(filepath.Join(t.TempDir(), "database", "kano.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if _, err = store.DB().Exec(`INSERT INTO app_settings(key,value,updated_at) VALUES
		('visitor_region_enabled','1','2026-10-11T00:00:00.000Z'),
		('visitor_region_provider_name','Synthetic provider','2026-10-11T00:00:00.000Z'),
		('visitor_region_provider_url','https://provider.example.test','2026-10-11T00:00:00.000Z'),
		('visitor_region_mirror_url','https://mirror.example.test','2026-10-11T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	tx, err := store.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE app_settings SET value='0' WHERE key='visitor_region_enabled'`); err != nil {
		t.Fatal(err)
	}
	// The bound is for a blocked read, not a timing: a failed setting read
	// answers as disabled.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	recorder := httptest.NewRecorder()
	NewHandler(store).ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/visitor-region", nil))
	if payload := decodeObject(t, recorder); recorder.Code != http.StatusOK || payload["enabled"] != true || payload["providerName"] != "Synthetic provider" {
		t.Fatalf("status=%d payload=%v", recorder.Code, payload)
	}
}
