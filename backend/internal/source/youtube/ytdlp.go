package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultYTDLPBinary = "yt-dlp"
	ytdlpTimeout       = 45 * time.Second
	ytdlpUpdateTimeout = 2 * time.Minute
	ytdlpMaxOutput     = 8 * 1024 * 1024
)

// YTDLP runs the optional yt-dlp executable. The binary is deliberately
// configured by the process environment and every invocation receives a
// fixed argument list; the admin API never accepts a command or URL.
type YTDLP struct {
	Binary                 string
	Timeout, UpdateTimeout time.Duration
	MaxOutputBytes         int
	// Routes, when set, lists the ways a YouTube read starts yt-dlp, tried
	// in order: the YouTube proxy route. Version and update checks keep the
	// process's proxy variables.
	Routes func(context.Context) ([]ProcessRoute, error)

	mu      sync.Mutex
	runFunc func(ctx context.Context, env []string, args ...string) ([]byte, []byte, error)
}

// ProcessRoute is one way to start yt-dlp. Env replaces the process's proxy
// variables (nil keeps them as they are), so proxy credentials never appear
// in the argument list. Done receives whether the run reached YouTube.
type ProcessRoute struct {
	Env  []string
	Done func(connected bool)
}

// YTDLPStatus is the sanitized operator projection of the local executable.
type YTDLPStatus struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
}

// NewYTDLP creates a runner for binary. An empty path uses the executable
// named yt-dlp on PATH.
func NewYTDLP(binary string) *YTDLP {
	if strings.TrimSpace(binary) == "" {
		binary = defaultYTDLPBinary
	}
	return &YTDLP{Binary: binary, Timeout: ytdlpTimeout, UpdateTimeout: ytdlpUpdateTimeout, MaxOutputBytes: ytdlpMaxOutput}
}

// YTDLPBinaryFromEnv returns the configured executable path.
func YTDLPBinaryFromEnv() string { return strings.TrimSpace(os.Getenv("YTDLP_BINARY")) }

// Available reports whether the configured executable can be resolved.
func (y *YTDLP) Available() bool {
	if y == nil {
		return false
	}
	if y.runFunc != nil {
		return true
	}
	_, err := exec.LookPath(y.Binary)
	return err == nil
}

// Status reports availability and the executable's version without revealing
// the configured filesystem path or process output.
func (y *YTDLP) Status(ctx context.Context) YTDLPStatus {
	status := YTDLPStatus{Available: y != nil && y.Available()}
	if !status.Available {
		return status
	}
	if version, err := y.Version(ctx); err == nil {
		status.Version = version
	}
	return status
}

// Version returns yt-dlp's version string without exposing command output.
func (y *YTDLP) Version(ctx context.Context) (string, error) {
	if y == nil || !y.Available() {
		return "", &Error{"youtube_ytdlp_unavailable"}
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	out, _, err := y.run(ctx, y.timeout(), nil, "--version")
	if err != nil {
		return "", err
	}
	version := strings.TrimSpace(string(out))
	if version == "" || len(version) > 64 {
		return "", &Error{"youtube_ytdlp_invalid_version"}
	}
	return version, nil
}

// Update asks a release binary to update itself. The binary path and update
// channel are fixed by deployment configuration; no URL is accepted here.
func (y *YTDLP) Update(ctx context.Context) error {
	if y == nil || !y.Available() {
		return &Error{"youtube_ytdlp_unavailable"}
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	_, _, err := y.run(ctx, y.updateTimeout(), nil, "-U")
	return err
}

// ListUploads lists the newest channel entries without downloading media.
// yt-dlp returns a single playlist JSON document; flat extraction keeps this
// discovery step bounded and leaves detailed extraction to Inspect.
func (y *YTDLP) ListUploads(ctx context.Context, channel string, limit int) ([]Video, error) {
	if !channelID.MatchString(channel) {
		return nil, &Error{"youtube_invalid_channel"}
	}
	if limit < 1 || limit > MaxListLimit {
		return nil, &Error{"youtube_invalid_options"}
	}
	if y == nil || !y.Available() {
		return nil, &Error{"youtube_ytdlp_unavailable"}
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	out, err := y.read(ctx, "--flat-playlist", "--dump-single-json", "--skip-download", "--quiet", "--no-warnings", "--playlist-end", strconv.Itoa(limit), "https://www.youtube.com/channel/"+channel+"/videos")
	if err != nil {
		return nil, err
	}
	return parseYTDLPPlaylist(out, limit)
}

// Inspect extracts the full JSON information for one public YouTube URL and
// maps the fields used by the board. The raw object stays inside the backend.
func (y *YTDLP) Inspect(ctx context.Context, target string) (Video, map[string]any, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return Video{}, nil, &Error{"youtube_ytdlp_invalid_target"}
	}
	if y == nil || !y.Available() {
		return Video{}, nil, &Error{"youtube_ytdlp_unavailable"}
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	// "--" ends the options, so a target that begins with "-" is never read
	// as one.
	out, err := y.read(ctx, "--dump-single-json", "--skip-download", "--no-playlist", "--quiet", "--no-warnings", "--", target)
	if err != nil {
		return Video{}, nil, err
	}
	var raw map[string]any
	if json.Unmarshal(out, &raw) != nil || raw == nil {
		return Video{}, nil, &Error{"youtube_ytdlp_invalid_json"}
	}
	video, ok := videoFromYTDLP(raw)
	if !ok {
		return Video{}, nil, &Error{"youtube_ytdlp_invalid_video"}
	}
	return video, raw, nil
}

func (y *YTDLP) timeout() time.Duration {
	if y.Timeout > 0 {
		return y.Timeout
	}
	return ytdlpTimeout
}

func (y *YTDLP) updateTimeout() time.Duration {
	if y.UpdateTimeout > 0 {
		return y.UpdateTimeout
	}
	return ytdlpUpdateTimeout
}

// read runs a YouTube read through each route in turn. It moves to the next
// route only when the run could not connect: it timed out, or yt-dlp reported
// a proxy or transport failure. Any other outcome, such as an unavailable
// video, is the answer.
func (y *YTDLP) read(ctx context.Context, args ...string) ([]byte, error) {
	routes := []ProcessRoute{{}}
	if y.Routes != nil {
		var err error
		if routes, err = y.Routes(ctx); err != nil || len(routes) == 0 {
			return nil, &Error{"youtube_ytdlp_proxy_unavailable"}
		}
	}
	var lastErr error
	for _, route := range routes {
		out, stderr, err := y.run(ctx, y.timeout(), route.Env, args...)
		connected := err == nil || !connectionFailure(err, stderr)
		if route.Done != nil && ctx.Err() == nil {
			route.Done(connected)
		}
		if connected || ctx.Err() != nil {
			return out, err
		}
		lastErr = err
	}
	return nil, lastErr
}

// connectionFailure reports a run that never reached YouTube. yt-dlp names
// proxy and connection failures ProxyError and TransportError in its error
// line.
func connectionFailure(err error, stderr []byte) bool {
	var failure *Error
	if !errors.As(err, &failure) {
		return false
	}
	switch failure.Code {
	case "youtube_ytdlp_timeout":
		return true
	case "youtube_ytdlp_failed":
		return bytes.Contains(stderr, []byte("ProxyError")) || bytes.Contains(stderr, []byte("TransportError"))
	}
	return false
}

// proxyVariable reports an environment entry that sets a proxy, whatever its
// case, so a route's variables are the only ones yt-dlp sees.
func proxyVariable(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	return strings.HasSuffix(strings.ToUpper(name), "_PROXY")
}

// ytdlpVariables are the process variables yt-dlp and its JavaScript runtime
// need: finding programs, home, cache and temporary directories, the locale
// and time zone, extra CA certificates, and what Windows programs expect.
var ytdlpVariables = map[string]bool{
	"PATH": true, "HOME": true, "TMPDIR": true, "TMP": true, "TEMP": true,
	"XDG_CACHE_HOME": true, "XDG_CONFIG_HOME": true, "XDG_DATA_HOME": true,
	"LANG": true, "LANGUAGE": true, "TZ": true,
	"SSL_CERT_FILE": true, "SSL_CERT_DIR": true, "REQUESTS_CA_BUNDLE": true,
	"CURL_CA_BUNDLE": true, "NODE_EXTRA_CA_CERTS": true,
	"SYSTEMROOT": true, "SYSTEMDRIVE": true, "WINDIR": true, "COMSPEC": true,
	"PATHEXT": true, "USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true,
	"APPDATA": true, "LOCALAPPDATA": true, "PROGRAMDATA": true,
}

// ytdlpEnvironment is the whole environment yt-dlp starts with: the listed
// variables of environ and the route's proxy variables, or environ's own when
// route is nil. The server's passwords, keys and tokens, and any variable
// added later, stay out unless listed. The result is never nil, which
// os/exec would read as the full process environment.
func ytdlpEnvironment(environ, route []string) []string {
	out := []string{}
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		if ytdlpVariables[name] || strings.HasPrefix(name, "LC_") || route == nil && proxyVariable(entry) {
			out = append(out, entry)
		}
	}
	return append(out, route...)
}

func (y *YTDLP) run(parent context.Context, timeout time.Duration, env []string, args ...string) ([]byte, []byte, error) {
	if y.runFunc != nil {
		return y.runFunc(parent, env, args...)
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, y.Binary, args...)
	cmd.Env = ytdlpEnvironment(os.Environ(), env)
	var stdout, stderr limitedBuffer
	stdout.limit, stderr.limit = y.outputLimit(), y.outputLimit()
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, nil, &Error{"youtube_ytdlp_timeout"}
	}
	if stdout.exceeded || stderr.exceeded {
		return nil, nil, &Error{"youtube_ytdlp_output_oversized"}
	}
	if err != nil {
		return nil, stderr.Bytes(), &Error{"youtube_ytdlp_failed"}
	}
	return stdout.Bytes(), stderr.Bytes(), nil
}

func (y *YTDLP) outputLimit() int {
	if y.MaxOutputBytes > 0 {
		return y.MaxOutputBytes
	}
	return ytdlpMaxOutput
}

type limitedBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.limit > 0 && b.Len()+len(p) > b.limit {
		b.exceeded = true
		return len(p), errors.New("output limit")
	}
	return b.Buffer.Write(p)
}

func parseYTDLPPlaylist(body []byte, limit int) ([]Video, error) {
	var document map[string]any
	if json.Unmarshal(body, &document) != nil || document == nil {
		return nil, &Error{"youtube_ytdlp_invalid_json"}
	}
	entries, _ := document["entries"].([]any)
	out := make([]Video, 0, min(len(entries), limit))
	seen := map[string]bool{}
	for _, item := range entries {
		object, _ := item.(map[string]any)
		video, ok := videoFromYTDLP(object)
		if !ok || seen[video.ID] {
			continue
		}
		seen[video.ID] = true
		out = append(out, video)
		if len(out) == limit {
			break
		}
	}
	if len(out) == 0 {
		return nil, &Error{"youtube_ytdlp_empty"}
	}
	return out, nil
}

func videoFromYTDLP(raw map[string]any) (Video, bool) {
	id, _ := raw["id"].(string)
	if !videoID.MatchString(id) {
		return Video{}, false
	}
	title, _ := raw["title"].(string)
	title = strings.TrimSpace(title)
	if title == "" {
		title = "YouTube 更新"
	}
	published := ytdlpTime(raw["timestamp"])
	if published == "" {
		published = ytdlpDate(raw["upload_date"])
	}
	// release_date names only the day: it fills ScheduledOn, never an
	// instant.
	scheduled, scheduledOn := ytdlpTime(raw["release_timestamp"]), ""
	if scheduled == "" {
		scheduledOn = ytdlpDay(raw["release_date"])
	}
	thumbnail, _ := raw["thumbnail"].(string)
	if thumbnail == "" {
		if thumbs, ok := raw["thumbnails"].([]any); ok && len(thumbs) > 0 {
			if last, ok := thumbs[len(thumbs)-1].(map[string]any); ok {
				thumbnail, _ = last["url"].(string)
			}
		}
	}
	if thumbnail == "" {
		thumbnail = "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
	}
	url, _ := raw["webpage_url"].(string)
	if url == "" {
		url = "https://www.youtube.com/watch?v=" + id
	}
	liveStatus, _ := raw["live_status"].(string)
	video := Video{ID: id, Title: title, PublishedAt: published, ScheduledAt: scheduled, ScheduledOn: scheduledOn, URL: url, ThumbnailURL: thumbnail, Kind: KindUnknown, DurationSeconds: intValue(raw["duration"])}
	switch liveStatus {
	case "is_upcoming", "upcoming":
		video.IsUpcoming, video.LiveStatus = true, LiveStatusUpcoming
	case "is_live", "live":
		video.LiveNow, video.LiveStatus = true, LiveStatusLive
	case "post_live", "was_live", "ended":
		video.LiveStatus = LiveStatusEnded
	}
	if short, ok := raw["categories"].([]any); ok {
		_ = short
	}
	return video, true
}

func ytdlpTime(value any) string {
	var seconds int64
	switch value := value.(type) {
	case float64:
		seconds = int64(value)
	case int64:
		seconds = value
	case json.Number:
		seconds, _ = value.Int64()
	}
	if seconds <= 0 {
		return ""
	}
	return time.Unix(seconds, 0).UTC().Format(time.RFC3339Nano)
}

func ytdlpDate(value any) string {
	date, _ := value.(string)
	if len(date) != 8 {
		return ""
	}
	parsed, err := time.ParseInLocation("20060102", date, time.UTC)
	if err != nil {
		return ""
	}
	return parsed.Format(time.RFC3339Nano)
}

// ytdlpDay reads a YYYYMMDD date as YYYY-MM-DD, or "" for anything else.
func ytdlpDay(value any) string {
	date, _ := value.(string)
	if len(date) != 8 {
		return ""
	}
	parsed, err := time.Parse("20060102", date)
	if err != nil {
		return ""
	}
	return parsed.Format("2006-01-02")
}

func intValue(value any) int {
	switch value := value.(type) {
	case float64:
		return max(0, int(value))
	case int:
		return max(0, value)
	case json.Number:
		n, _ := strconv.Atoi(string(value))
		return max(0, n)
	default:
		return 0
	}
}
