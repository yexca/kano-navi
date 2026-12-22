package fault

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"strings"
	"testing"
)

var errSentinel = errors.New("storage unavailable")

func TestWrapKeepsTheCauseOutOfTheMessageAndTheMatches(t *testing.T) {
	cause := fmt.Errorf("read page: %w", sql.ErrNoRows)
	err := fmt.Errorf("outer: %w", Wrap(errSentinel, "query failed", cause))
	if !errors.Is(err, errSentinel) || err.Error() != "outer: storage unavailable: query failed" {
		t.Fatalf("err=%v", err)
	}
	// The sentinel is all a caller sees: a cause never changes its branch.
	if errors.Is(err, sql.ErrNoRows) {
		t.Fatal("the cause takes part in errors.Is")
	}
	if got := Describe(err); got != "outer: storage unavailable: query failed: read page: sql: no rows in result set" {
		t.Fatalf("description=%q", got)
	}
	if Wrap(errSentinel, "", nil) != errSentinel {
		t.Fatal("wrapping nothing changed the sentinel")
	}
	if got := Describe(errors.Join(Wrap(errSentinel, "", errors.New("first")), errors.New("second"))); !strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Fatalf("joined description=%q", got)
	}
	if Describe(nil) != "" {
		t.Fatal("no error has a description")
	}
}

type coded int

func (c coded) Error() string { return "synthetic driver error" }
func (c coded) Code() int     { return int(c) }

func TestCancelledLooksIntoTheCauses(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"hidden cancellation":   {Wrap(errSentinel, "", context.Canceled), true},
		"interrupted statement": {Wrap(errSentinel, "", coded(9)), true},
		"passed deadline":       {Wrap(errSentinel, "", context.DeadlineExceeded), false},
		"driver failure":        {Wrap(errSentinel, "", coded(11)), false},
		"no error":              {nil, false},
	} {
		if got := Cancelled(tc.err); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if found, ok := As[coded](Wrap(errSentinel, "", coded(11))); !ok || found != 11 {
		t.Fatalf("found=%v ok=%v", found, ok)
	}
}

func TestDescribeRemovesCredentialsQueriesAndDirectories(t *testing.T) {
	const hidden = "synthetic-hidden"
	request := func(address string) error {
		return Wrap(errSentinel, "", &url.Error{Op: "Get", URL: address, Err: errors.New("connection refused")})
	}
	// withLogin is host's address with a synthetic login in it.
	withLogin := func(host, path string) string {
		return (&url.URL{Scheme: "http", User: url.UserPassword("operator", hidden), Host: host, Path: path}).String()
	}
	_, parseErr := url.Parse(withLogin("proxy.example.test", "") + ":" + hidden)
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"query string":     {request("https://api.example.test/2/items?key=" + hidden), "https://api.example.test"},
		"path credential":  {request("https://bot.example.test/bot" + hidden + "/send"), "https://bot.example.test"},
		"proxy credential": {request(withLogin("proxy.example.test:8080", "/")), "http://proxy.example.test:8080"},
		"quoted by a wrapper": {fmt.Errorf("listing: %w", &url.Error{Op: "Get", URL: "https://api.example.test/" + hidden + "?a=" + hidden,
			Err: errors.New("timeout")}), "listing: Get https://api.example.test: timeout"},
		"rejected address": {parseErr, "parse: invalid address"},
		"address in text":  {errors.New("proxy " + withLogin("proxy.example.test", "/"+hidden) + " refused"), "proxy http://proxy.example.test refused"},
		"cookie header":    {errors.New("Cookie: a=" + hidden + "; b=" + hidden), "Cookie: [redacted]"},
		"authorization":    {errors.New("sent Bearer " + hidden), "sent Bearer [redacted]"},
		"named value":      {errors.New(`{"access_token":"` + hidden + `"} rejected`), "rejected"},
		"relative query":   {errors.New("GET /items?signature=" + hidden + " failed"), "failed"},
		"directory":        {&fs.PathError{Op: "open", Path: "/srv/" + hidden + "/kano.sqlite", Err: fs.ErrPermission}, "open kano.sqlite: permission denied"},
		"path in text":     {errors.New(`cannot open C:\data\` + hidden + `\kano.sqlite now`), "cannot open kano.sqlite now"},
	} {
		got := Describe(tc.err)
		if strings.Contains(got, hidden) || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestDescribeIsOneBoundedLine(t *testing.T) {
	got := Describe(errors.New("first\nlevel=ERROR msg=forged " + strings.Repeat("x", 5000)))
	if strings.Contains(got, "\n") || len(got) > 700 {
		t.Fatalf("length=%d %q", len(got), got[:40])
	}
}
