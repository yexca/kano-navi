package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yexca/kano-navi/backend/internal/adminapi"
	"github.com/yexca/kano-navi/backend/internal/adminauth"
	"github.com/yexca/kano-navi/backend/internal/adminauth/totpadmin"
	"github.com/yexca/kano-navi/backend/internal/config"
	"github.com/yexca/kano-navi/backend/internal/dotenv"
	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/httpapi"
	"github.com/yexca/kano-navi/backend/internal/jobs"
	"github.com/yexca/kano-navi/backend/internal/mediadownload"
	"github.com/yexca/kano-navi/backend/internal/oplog"
	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
	ytsource "github.com/yexca/kano-navi/backend/internal/source/youtube"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/workflow"
)

// usage lists the commands of the process that owns the site. Running the
// binary with flags only starts the read-only mode used by the container
// smoke.
const usage = `Usage: kano-go <command> [flags]

Commands:
  serve        Serve the public API, operator console, workflows, MCP and built frontend
  seed         Create the database if missing and add missing static records (-overwrite restores them)
  sync         Run one full synchronization and exit
  backup       Copy the database into a new file while the service runs, without media (-database <path> <output file>)
  responses    List or export captured source responses
  migrate-llm  Store OPENAI_API_KEY as the encrypted key of the openai-default provider (-force replaces)
  variants     Make the smaller copies of the LINE BLOG, Works and Journey images (-data, -out)
  x-archive    Review unlisted posts an earlier import added (check, apply), import archive self reposts (reposts; import is disabled)
  web-bot-auth-key  Print a new WEB_BOT_AUTH_KEY line and its keyid
  totp-secret  Print a new ADMIN_TOTP_SECRET line and its otpauth:// address
  totp-reset   Remove the one-time code bound in the console (-database <path>)
  healthcheck  Probe the local service and exit

Common flags: -database <path>  -static <directory>  -listen <address>`

func main() {
	oplog.Setup()
	args := os.Args[1:]
	command := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	switch command {
	case "":
	case "serve":
		args = append([]string{"-standalone"}, args...)
	case "healthcheck":
		args = append([]string{"-healthcheck"}, args...)
	case "seed", "sync", "migrate-llm":
		os.Exit(runCommand(command, args))
	case "backup":
		os.Exit(runBackup(args, os.Stdout))
	case "responses":
		os.Exit(runResponses(args))
	case "variants":
		os.Exit(runVariants(args))
	case "x-archive":
		os.Exit(runXArchive(args))
	case "web-bot-auth-key":
		os.Exit(runWebBotAuthKey(args, os.Stdout))
	case "totp-secret":
		os.Exit(runTOTPSecret(args, os.Stdout))
	case "totp-reset":
		os.Exit(runTOTPReset(args, os.Stdout))
	case "help":
		fmt.Println(usage)
		return
	default:
		fmt.Fprintln(os.Stderr, "kano-go: unknown command")
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	// The owning process reads .env before its flags so PORT applies. Existing
	// environment variables always win.
	for _, arg := range args {
		if name := strings.TrimLeft(arg, "-"); name == "standalone" || name == "healthcheck" {
			if err := dotenv.Load(".env"); err != nil {
				os.Exit(failWith("environment file could not be read", err, 2))
			}
			break
		}
	}
	cfg, err := config.Parse(args)
	if err != nil {
		os.Exit(failWith("invalid configuration", err, 2))
	}
	if cfg.HealthCheck {
		os.Exit(runHealthCheck(cfg))
	}
	if cfg.Standalone {
		os.Exit(runStandalone(cfg))
	}
	if cfg.EnableAdminWrites && os.Getenv("APP_MODE") != "development" {
		os.Exit(fail("admin writes require APP_MODE=development", 2))
	}
	enableSources := cfg.EnableXSync || cfg.EnableYoutubeSync || cfg.EnableMediaDownloads || cfg.EnableScheduler
	if (enableSources || cfg.Initialize) && os.Getenv("APP_MODE") != "development" {
		os.Exit(fail("source and workflow writes require APP_MODE=development", 2))
	}
	if cfg.Initialize && strings.TrimSpace(os.Getenv("LLM_SECRETS_KEY")) == "" {
		os.Exit(fail("initialization requires LLM_SECRETS_KEY", 2))
	}
	var admin *adminauth.Auth
	// Without any admin environment, read-only mode serves public reads only.
	// Supplying any admin setting opts into the production default and
	// validates it before the admin router is attached.
	if os.Getenv("APP_MODE") != "" || os.Getenv("ADMIN_PASSWORD") != "" || os.Getenv("ADMIN_ORIGIN") != "" || os.Getenv("ADMIN_TOTP_SECRET") != "" || os.Getenv("ADMIN_TRUSTED_PROXIES") != "" {
		adminConfig, configErr := adminauth.ResolveEnv()
		if configErr != nil {
			os.Exit(failWith("invalid admin configuration", configErr, 2))
		}
		admin, err = adminauth.New(adminConfig)
		if err != nil {
			os.Exit(failWith("invalid admin configuration", err, 2))
		}
	}
	var store *sqlite.Store
	if cfg.Initialize {
		store, err = sqlite.OpenInitialized(cfg.DatabasePath, cfg.EnableAdminWrites, enableSources || cfg.EnableAdminWrites)
	} else if cfg.EnableAdminWrites {
		store, err = sqlite.OpenAdminWrites(cfg.DatabasePath)
	} else if enableSources {
		store, err = sqlite.OpenWorkflowCore(cfg.DatabasePath, true)
	} else {
		store, err = sqlite.OpenReadOnly(cfg.DatabasePath)
	}
	if err != nil {
		os.Exit(failWith("database unavailable", err, 1))
	}
	defer store.Close()
	// A one-time code bound in the console applies here too; one that cannot
	// be opened refuses startup.
	if admin != nil {
		if _, _, err = totpadmin.Load(context.Background(), store.DB(), strings.TrimSpace(os.Getenv("LLM_SECRETS_KEY")), admin); err != nil {
			os.Exit(fail(fault.Describe(err), 2))
		}
	}

	var queue *workflow.Queue
	if enableSources {
		if err = store.ImportSyncSettings(context.Background(), os.Getenv); err != nil {
			os.Exit(failWith("sync settings unavailable", err, 1))
		}
		if cfg.EnableXSync || cfg.EnableMediaDownloads {
			if err = store.RepairLegacyXMedia(context.Background()); err != nil {
				os.Exit(failWith("workflow unavailable", err, 1))
			}
		}
		steps := &workflow.SourceSteps{Store: store}
		capabilities := map[string]bool{"reconcile": false}
		if cfg.EnableXSync {
			opts := xsource.OptionsFromEnv()
			steps.X = &workflow.XRecentExecutor{Store: store, Adapter: xsource.NewAdapter(xsource.NewClient(&http.Client{Timeout: 10 * time.Second}), opts), Options: opts}
			capabilities["x"], capabilities[sqlite.XRelatedStep] = false, false
		}
		if cfg.EnableYoutubeSync {
			steps.Youtube = ytsource.NewAdapter(nil, ytsource.OptionsFromEnv())
			capabilities["youtube"] = false
		}
		if cfg.EnableMediaDownloads {
			steps.Media = mediadownload.NewClient(nil)
			capabilities["media"] = false
		}
		executor := &workflow.Executor{Store: store, Steps: steps, SyntheticSteps: capabilities}
		queue = &workflow.Queue{Store: store, Executor: executor}
		defer queue.Close()
		if err = queue.Recover(context.Background()); err != nil {
			os.Exit(failWith("workflow recovery unavailable", err, 1))
		}
		queue.StartRecovery()
	}
	scheduler := &workflow.Scheduler{Store: store, Queue: queue, Enabled: cfg.EnableScheduler}
	scheduler.Start()
	defer scheduler.Stop()
	// Read-only mode attaches the operator API only with a valid admin
	// configuration; run routes need the development source queue.
	var adminHandler http.Handler
	if admin != nil {
		options := adminapi.Options{Store: store, Auth: admin, Scheduler: scheduler.Status}
		if queue != nil {
			options.Runs = &jobs.QueueManager{Store: store, Queue: queue}
		}
		adminHandler = adminapi.New(options)
	}
	handler := httpapi.NewHandlerWithAdmin(store, nil, adminHandler).WithCDNBase(cfg.CDNPublicBase)
	server := httpapi.NewServer(httpapi.RequestLog(handler, os.Stdout), cfg)
	server.RegisterOnShutdown(handler.CloseStreams)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		scheduler.Stop()
		if queue != nil {
			queue.Close()
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := httpapi.Shutdown(shutdownCtx, server); err != nil {
			os.Exit(failWith("graceful shutdown failed", err, 1))
		}
	case err := <-errCh:
		os.Exit(failWith("HTTP server stopped unexpectedly", err, 1))
	}
}
