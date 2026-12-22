package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/yexca/kano-navi/backend/internal/config"
	"github.com/yexca/kano-navi/backend/internal/dotenv"
	"github.com/yexca/kano-navi/backend/internal/fault"
	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

const xArchiveUsage = `Usage: kano-go x-archive <import|check|apply> [flags]

  import  -from <directory> [-keep-stored] [-dry-run]
          Imports the reference archive in the directory (posts.sqlite and
          media/): the own accounts' posts, their media files, quotes and
          reply targets, the reposts, the earlier versions of edited posts,
          which it retires, and the machine translations the board lacks.
          -keep-stored adds only the posts and reposts the board lacks.
  check   -out <decisions.jsonl> [-capture <directory>] [-limit <n>] [-interval <d>] [-min-interval <d>] [-max-interval <d>]
          Reads each unlisted post once from the X detail source and appends
          what it is; run it against a copy of the database. The earlier
          import's capture decides its marked reposts without a request.
  apply   -in <decisions.jsonl> [-dry-run]
          Records each decision as the post's upstream kind, or as deleted
          upstream for a gone status, so own posts and thread replies show again.

Common flag: -database <path>`

// runXArchive runs one x-archive subcommand.
func runXArchive(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, xArchiveUsage)
		return 2
	}
	if err := dotenv.Load(".env"); err != nil {
		return failWith("environment file could not be read", err, 2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch args[0] {
	case "import":
		return runXArchiveImport(ctx, args[1:])
	case "check":
		return runXArchiveCheck(ctx, args[1:])
	case "apply":
		return runXArchiveApply(ctx, args[1:])
	}
	fmt.Fprintln(os.Stderr, xArchiveUsage)
	return 2
}

// runXArchiveImport imports the reference archive.
func runXArchiveImport(ctx context.Context, args []string) int {
	flags := flag.NewFlagSet("kano-go x-archive import", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	database := flags.String("database", config.DefaultDatabasePath, "path to the SQLite snapshot")
	from := flags.String("from", "", "the reference archive's directory, holding posts.sqlite and media/")
	dryRun := flags.Bool("dry-run", false, "count what importing would do and write nothing")
	keepStored := flags.Bool("keep-stored", false, "leave the stored posts and reposts as they are")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *from == "" {
		return fail("invalid arguments for x-archive import", 2)
	}
	archive, err := sqlite.ReadXArchive(ctx, *from)
	if err != nil {
		return failWith("archive could not be read", err, 1)
	}
	store, err := sqlite.OpenStandalone(*database)
	if err != nil {
		return databaseFailure(err)
	}
	defer store.Close()
	result, err := store.ImportXArchive(ctx, archive, sqlite.XArchiveOptions{DryRun: *dryRun, KeepStored: *keepStored})
	if err != nil {
		return failWith("archive could not be imported", err, 1)
	}
	fmt.Printf("%d posts read: %d added, %d updated (%d moved to their account), %d kept as stored, %d newly marked deleted upstream\n",
		len(archive.Posts), result.Added, result.Updated, result.Reassigned, result.Kept, result.MarkedDeleted)
	fmt.Printf("%d reposts read: %d added, %d already known, %d newly marked deleted upstream; %d earlier versions of edited posts retired\n",
		len(archive.Reposts), result.RepostsAdded, result.RepostsKnown, result.RepostsMarkedDeleted, result.Retired)
	fmt.Printf("%d translations read: %d added, %d kept (the board has one), %d of other wording, %d of posts or statuses the board lacks\n",
		len(archive.Translations), result.TranslationsAdded, result.TranslationsKept, result.TranslationsStale, result.TranslationsOrphaned)
	if len(result.ArchiveAccounts) > 0 {
		fmt.Printf("archive-only accounts added: %s\n", strings.Join(result.ArchiveAccounts, ", "))
	}
	if len(result.Skipped) > 0 {
		fmt.Printf("skipped %v\n", result.Skipped)
	}
	if *dryRun {
		fmt.Printf("%d media assets wait for a file the archive holds\n", result.Files)
		fmt.Println("Dry run: nothing was written.")
		return 0
	}
	copied, unusable, err := store.CopyXArchiveFiles(ctx, archive)
	fmt.Printf("%d media files copied of %d waiting, %d unusable\n", copied, result.Files, unusable)
	if err != nil {
		return failWith("media files could not all be copied; run the import again to resume", err, 1)
	}
	return 0
}

// pace spaces detail requests: a random spread around the interval, which
// shortens slowly after a run of answers and doubles after a refusal or
// failure, honouring a requested wait.
type pace struct {
	interval, min, max time.Duration
	streak             int
}

const paceStreak = 25

func (p *pace) next() time.Duration {
	spread := 0.7 + 0.6*rand.Float64()
	return time.Duration(float64(p.interval) * spread)
}

func (p *pace) success() {
	p.streak++
	if p.streak >= paceStreak {
		p.streak = 0
		p.interval = max(p.min, p.interval*9/10)
	}
}

func (p *pace) backoff(wait time.Duration) time.Duration {
	p.streak = 0
	p.interval = min(p.max, max(p.interval*2, p.min))
	return max(wait, p.interval)
}

func runXArchiveCheck(ctx context.Context, args []string) int {
	flags := flag.NewFlagSet("kano-go x-archive check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	database := flags.String("database", config.DefaultDatabasePath, "path to a copy of the SQLite snapshot")
	outPath := flags.String("out", "", "decisions file to append to")
	limit := flags.Int("limit", 0, "read at most this many statuses (0 reads all)")
	interval := flags.Duration("interval", 6*time.Second, "starting time between requests")
	minInterval := flags.Duration("min-interval", 4*time.Second, "shortest time between requests")
	maxInterval := flags.Duration("max-interval", 10*time.Minute, "longest wait after failures")
	capture := flags.String("capture", "", "the earlier import's capture directory, whose reposts need no request")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *outPath == "" || *limit < 0 ||
		*minInterval < time.Second || *interval < *minInterval || *maxInterval < *interval {
		return fail("invalid arguments for x-archive check", 2)
	}
	decided, err := readDecisions(*outPath)
	if err != nil {
		return failWith("decisions file could not be read", err, 1)
	}
	store, err := sqlite.OpenStandalone(*database)
	if err != nil {
		return databaseFailure(err)
	}
	candidates, err := store.XReconcileCandidates(ctx)
	control, controlErr := store.XArchiveControl(ctx)
	store.Close()
	if err != nil || controlErr != nil {
		return failWith("unlisted posts could not be listed", errors.Join(err, controlErr), 1)
	}
	out, err := os.OpenFile(*outPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return failWith("decisions file could not be opened", err, 1)
	}
	defer out.Close()
	// The earlier import's capture marks the other authors' statuses it
	// wrote as reposts; those are decided without a request.
	reposted := map[string]bool{}
	if *capture != "" {
		if reposted, err = captureReposts(*capture); err != nil {
			return failWith("capture could not be read", err, 1)
		}
	}
	queue := []sqlite.XReconcileCandidate{}
	settled := []sqlite.XReconcileOutcome{}
	for _, c := range candidates {
		if _, done := decided[c.ID]; done {
			continue
		}
		if reposted[c.ID] {
			settled = append(settled, sqlite.XReconcileOutcome{ID: c.ID, Account: c.Account, Outcome: xsource.StatusForeign, CheckedAt: time.Now().UTC().Format(time.RFC3339)})
			continue
		}
		queue = append(queue, c)
	}
	if err = writeDecisions(out, settled); err != nil {
		return failWith("decisions file could not be written", err, 1)
	}
	if len(settled) > 0 {
		fmt.Printf("%d unlisted posts are reposts in the capture\n", len(settled))
	}
	waiting := len(queue)
	if *limit > 0 && len(queue) > *limit {
		queue = queue[:*limit]
	}
	fmt.Printf("%d unlisted posts to read of %d undecided, %d already decided\n", len(queue), waiting, len(candidates)-waiting-len(settled))
	client := xsource.NewClient(nil)
	p := &pace{interval: *interval, min: *minInterval, max: *maxInterval}
	counts := map[string]int{}
	// A status that keeps failing is left for the next run; failures across
	// statuses in a row mean the source itself is refusing, which stops it.
	failures, attempts, skipped := 0, 0, 0
	gone := []sqlite.XReconcileOutcome{}
	for i := 0; i < len(queue); {
		c := queue[i]
		body, requestErr := client.Detail(ctx, c.Account, c.ID)
		if ctx.Err() != nil {
			break
		}
		outcome, classifyErr := xsource.ClassifyDetail(body, requestErr, c.Account, c.ID)
		wait := p.next()
		if classifyErr != nil {
			failures++
			if failures >= 8 {
				fmt.Printf("stopped after %d failures in a row; run again to resume\n", failures)
				break
			}
			wait = p.backoff(retryAfter(classifyErr))
			fmt.Printf("%s: %s, waiting %s\n", c.ID, failureCode(classifyErr), wait.Round(time.Second))
			if attempts++; attempts >= 3 {
				attempts, skipped = 0, skipped+1
				i++
			}
		} else {
			failures, attempts = 0, 0
			p.success()
			decision := sqlite.XReconcileOutcome{ID: c.ID, Account: c.Account, Outcome: outcome, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
			// The page vxtwitter shows a deleted status also stands in for
			// its own failures, so gone answers wait for a readable one: a
			// long run of them stops the check and keeps them undecided.
			if outcome == xsource.StatusGone {
				gone = append(gone, decision)
				if len(gone) >= goneLimit {
					// A post known to exist tells whether the source is
					// failing or the statuses are really gone.
					if !sourceReads(ctx, client, control) {
						fmt.Printf("stopped after %d unreadable statuses in a row; the source may be failing, run again later\n", len(gone))
						gone = nil
						break
					}
					if err = writeDecisions(out, gone); err != nil {
						return failWith("decisions file could not be written", err, 1)
					}
					counts[xsource.StatusGone] += len(gone)
					gone = gone[:0]
				}
			} else {
				if err = writeDecisions(out, append(gone, decision)); err != nil {
					return failWith("decisions file could not be written", err, 1)
				}
				for range gone {
					counts[xsource.StatusGone]++
				}
				gone = gone[:0]
				counts[outcome]++
			}
			i++
			if i%50 == 0 {
				fmt.Printf("%d/%d read %v\n", i, len(queue), counts)
			}
		}
		if i < len(queue) {
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	// Gone answers at the end of the queue, after the last readable one,
	// are kept only when the run finished the queue.
	if len(gone) > 0 && ctx.Err() == nil && failures < 8 {
		if err = writeDecisions(out, gone); err != nil {
			return failWith("decisions file could not be written", err, 1)
		}
		counts[xsource.StatusGone] += len(gone)
	}
	fmt.Printf("read %v, %d left for the next run after failing\n", counts, skipped)
	if ctx.Err() != nil || failures >= 8 {
		return 1
	}
	return 0
}

// captureReposts reads the third-party capture's archive pages
// (responses/posts/**/*.json, each {"items": [...]}) and lists the posts it
// marks as reposts: the reposted status written under its own ID.
func captureReposts(dir string) (map[string]bool, error) {
	out := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(dir, "responses", "posts"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		var page struct {
			Items []struct {
				ID     string `json:"id"`
				Repost *struct {
					ID string `json:"id"`
				} `json:"repost"`
			} `json:"items"`
		}
		if err = json.NewDecoder(io.LimitReader(file, 64<<20)).Decode(&page); err != nil {
			return err
		}
		for _, item := range page.Items {
			if item.Repost != nil && item.ID != "" {
				out[item.ID] = true
			}
		}
		return nil
	})
	return out, err
}

// sourceReads reports whether the detail source reads a post known to
// exist; without one it cannot tell, and reports false.
func sourceReads(ctx context.Context, client *xsource.Client, control sqlite.XReconcileCandidate) bool {
	if control.ID == "" {
		return false
	}
	body, err := client.Detail(ctx, control.Account, control.ID)
	outcome, err := xsource.ClassifyDetail(body, err, control.Account, control.ID)
	return err == nil && outcome != xsource.StatusGone
}

// goneLimit is how many unreadable statuses in a row make a check read a
// post known to exist before it goes on.
const goneLimit = 30

func writeDecisions(out io.Writer, decisions []sqlite.XReconcileOutcome) error {
	for _, decision := range decisions {
		line, _ := json.Marshal(decision)
		if _, err := out.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return nil
}

// retryAfter is the wait a refusal asks for; the source's controlled error
// carries none, so a rate limit waits a minute at least.
func retryAfter(err error) time.Duration {
	var e *xsource.Error
	if errors.As(err, &e) && e.Code == xsource.ErrRateLimited {
		return time.Minute
	}
	return 0
}

func failureCode(err error) string {
	var e *xsource.Error
	if errors.As(err, &e) {
		if e.Status != 0 {
			return string(e.Code) + " " + strconv.Itoa(e.Status)
		}
		return string(e.Code)
	}
	return fault.Describe(err)
}

// readDecisions reads a decisions file into its latest outcome per post; a
// missing file has none.
func readDecisions(path string) (map[string]sqlite.XReconcileOutcome, error) {
	out := map[string]sqlite.XReconcileOutcome{}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var decision sqlite.XReconcileOutcome
		if json.Unmarshal(scanner.Bytes(), &decision) == nil && decision.ID != "" && decision.Outcome != "" {
			out[decision.ID] = decision
		}
	}
	return out, scanner.Err()
}

func runXArchiveApply(ctx context.Context, args []string) int {
	flags := flag.NewFlagSet("kano-go x-archive apply", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	database := flags.String("database", config.DefaultDatabasePath, "path to the SQLite snapshot")
	inPath := flags.String("in", "", "decisions file written by check")
	dryRun := flags.Bool("dry-run", false, "count what applying would do and write nothing")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *inPath == "" {
		return fail("invalid arguments for x-archive apply", 2)
	}
	decided, err := readDecisions(*inPath)
	if err != nil {
		return failWith("decisions file could not be read", err, 1)
	}
	outcomes := make([]sqlite.XReconcileOutcome, 0, len(decided))
	counts := map[string]int{}
	for _, decision := range decided {
		outcomes = append(outcomes, decision)
		counts[decision.Outcome]++
	}
	slices.SortFunc(outcomes, func(a, b sqlite.XReconcileOutcome) int { return strings.Compare(a.ID, b.ID) })
	store, err := sqlite.OpenStandalone(*database)
	if err != nil {
		return databaseFailure(err)
	}
	defer store.Close()
	applied, err := store.ApplyXReconcile(ctx, outcomes, *dryRun)
	if err != nil {
		return failWith("decisions could not be applied", err, 1)
	}
	fmt.Printf("decisions %v\n", counts)
	fmt.Printf("%d shown again, %d kept off the public pages, %d without an unlisted mark to settle\n", applied.Shown, applied.Kept, applied.Unknown)
	if *dryRun {
		fmt.Println("Dry run: nothing was written.")
	}
	return 0
}
