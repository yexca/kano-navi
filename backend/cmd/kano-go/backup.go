package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yexca/kano-navi/backend/internal/config"
	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

const backupLimit = 15 * time.Minute

// runBackup copies the database into one new file while the service keeps
// running. It opens the database read-only and needs no other environment.
func runBackup(args []string, out io.Writer) int {
	flags := flag.NewFlagSet("kano-go backup", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	database := flags.String("database", config.DefaultDatabasePath, "path to the SQLite database")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		return fail("usage: kano-go backup [-database path] <output file>", 2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, backupLimit)
	defer cancel()
	target := flags.Arg(0)
	size, err := sqlite.Backup(ctx, *database, target)
	if err != nil {
		return fail(err.Error(), 1)
	}
	fmt.Fprintf(out, "Backed up %s to %s (%.1f MiB, verified).\n", *database, target, float64(size)/(1<<20))
	fmt.Fprintln(out, "Not included: the media and profile files under data/, and LLM_SECRETS_KEY, which the stored keys need. Back both up separately.")
	return 0
}

// databaseFailure names why the database could not be opened. A refused
// upgrade already says so in full.
func databaseFailure(err error) int {
	if errors.Is(err, sqlite.ErrUpgradeBackup) {
		return fail(fault.Describe(err), 1)
	}
	return failWith("database unavailable", err, 1)
}
