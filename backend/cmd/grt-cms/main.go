// Command grt-cms runs the Green Ridge Technics CMS.
//
//	grt-cms                      start the server (default)
//	grt-cms serve                start the server
//	grt-cms user create -email a@b.c -name "Nama" -role admin
//	                             create a user; the password is read from CMS_NEW_PASSWORD or stdin
//	grt-cms seed [-assets ../compro/public] [-file seed.json] [-force]
//	                             import the landing page's current content and publish it
//	grt-cms import -dir import/company-profile-2026 [-dry-run] [-force]
//	                             add prepared content (import.json and files/) to an existing CMS
//	grt-cms backup /data/backups/cms-2026-12-14.db
//	                             write a consistent copy of the database (safe while running)
//	grt-cms media-rebase -from https://1.2.3.4/files -to https://cms.example.com/files
//	                             rewrite stored image URLs after the media address changes
//	grt-cms healthcheck          exit 0 when the local server is healthy (for Docker)
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gr-tech/grt-cms/internal/api"
	"github.com/gr-tech/grt-cms/internal/auth"
	"github.com/gr-tech/grt-cms/internal/config"
	"github.com/gr-tech/grt-cms/internal/db"
	"github.com/gr-tech/grt-cms/internal/revalidate"
	"github.com/gr-tech/grt-cms/internal/seed"
	"github.com/gr-tech/grt-cms/internal/storage"
	"github.com/gr-tech/grt-cms/internal/store"
	"github.com/gr-tech/grt-cms/web"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

type app struct {
	cfg       config.Config
	store     *store.Store
	storage   storage.Storage
	notify    *revalidate.Notifier
	notifyDev *revalidate.Notifier
	server    *api.Server
}

func setup(ctx context.Context) (*app, func(), error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	database, err := db.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return nil, nil, fmt.Errorf("open database: %w", err)
	}
	sto, err := storage.New(cfg)
	if err != nil {
		database.Close()
		return nil, nil, err
	}
	st := store.New(database)
	n := revalidate.New("production", cfg.RevalidateURL, cfg.RevalidateSecret)
	dev := revalidate.New("development", cfg.DevRevalidateURL, cfg.DevToken)
	return &app{cfg: cfg, store: st, storage: sto, notify: n, notifyDev: dev, server: api.New(cfg, st, sto, n, dev, web.Admin())},
		func() { database.Close() }, nil
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		return serve()
	case "user":
		return userCmd(args)
	case "seed":
		return seedCmd(args)
	case "import":
		return importCmd(args)
	case "backup":
		return backupCmd(args)
	case "media-rebase":
		return mediaRebaseCmd(args)
	case "healthcheck":
		return healthcheck()
	case "-h", "--help", "help":
		fmt.Println("usage: grt-cms [serve | user create | seed | import | backup FILE | media-rebase | healthcheck]")
		return nil
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a, closeDB, err := setup(ctx)
	if err != nil {
		return err
	}
	defer closeDB()
	if err := bootstrapAdmin(ctx, a); err != nil {
		return err
	}
	go a.notify.Run(ctx)
	go a.notifyDev.Run(ctx)
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = a.store.PurgeExpiredSessions(ctx, a.cfg.IdleTimeout)
			}
		}
	}()

	srv := &http.Server{
		Addr:              a.cfg.Addr,
		Handler:           a.server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute, // uploads
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("CMS listening", "addr", a.cfg.Addr, "storage", a.cfg.StorageDriver, "public_url", a.cfg.PublicURL)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// bootstrapAdmin creates the first admin from ADMIN_EMAIL / ADMIN_PASSWORD when there are no users.
func bootstrapAdmin(ctx context.Context, a *app) error {
	n, err := a.store.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	if a.cfg.BootstrapAdminEmail == "" || a.cfg.BootstrapAdminPassword == "" {
		slog.Warn("no users yet: set ADMIN_EMAIL and ADMIN_PASSWORD, or run `grt-cms user create`")
		return nil
	}
	if msg := auth.CheckPasswordPolicy(a.cfg.BootstrapAdminPassword); msg != "" {
		return fmt.Errorf("ADMIN_PASSWORD: %s", msg)
	}
	hash, err := auth.HashPassword(a.cfg.BootstrapAdminPassword)
	if err != nil {
		return err
	}
	u, err := a.store.CreateUser(ctx, strings.ToLower(a.cfg.BootstrapAdminEmail), a.cfg.BootstrapAdminName, "admin", hash)
	if err != nil {
		return err
	}
	a.store.Audit(ctx, nil, "user.bootstrap", u.Email, "admin")
	slog.Info("created first admin", "email", u.Email)
	return nil
}

func userCmd(args []string) error {
	if len(args) == 0 || args[0] != "create" {
		return errors.New("usage: grt-cms user create -email EMAIL -name NAME -role admin|editor")
	}
	fs := flag.NewFlagSet("user create", flag.ExitOnError)
	email := fs.String("email", "", "email address")
	name := fs.String("name", "", "display name")
	role := fs.String("role", "admin", "admin or editor")
	_ = fs.Parse(args[1:])
	if *email == "" || *name == "" || (*role != "admin" && *role != "editor") {
		fs.Usage()
		return errors.New("email, name and a valid role are required")
	}
	password := os.Getenv("CMS_NEW_PASSWORD")
	if password == "" {
		fmt.Fprint(os.Stderr, "Password: ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return err
		}
		password = strings.TrimRight(line, "\r\n")
	}
	if msg := auth.CheckPasswordPolicy(password); msg != "" {
		return errors.New(msg)
	}
	ctx := context.Background()
	a, closeDB, err := setup(ctx)
	if err != nil {
		return err
	}
	defer closeDB()
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	u, err := a.store.CreateUser(ctx, strings.ToLower(strings.TrimSpace(*email)), strings.TrimSpace(*name), *role, hash)
	if errors.Is(err, store.ErrConflict) {
		return errors.New("email already exists")
	}
	if err != nil {
		return err
	}
	a.store.Audit(ctx, nil, "user.create", u.Email, u.Role+" (CLI)")
	fmt.Printf("Created %s (%s)\n", u.Email, u.Role)
	return nil
}

func seedCmd(args []string) error {
	fs := flag.NewFlagSet("seed", flag.ExitOnError)
	assets := fs.String("assets", "", "landing page public/ folder; images found there are uploaded to the media storage")
	file := fs.String("file", "", "seed JSON (default: embedded content)")
	force := fs.Bool("force", false, "seed even if the database has content")
	_ = fs.Parse(args)
	ctx := context.Background()
	a, closeDB, err := setup(ctx)
	if err != nil {
		return err
	}
	defer closeDB()
	n, err := seed.Run(ctx, a.store, a.saveFile, seed.Options{File: *file, AssetsDir: *assets, Force: *force})
	if err != nil {
		return err
	}
	fmt.Printf("Seeded and published %d entries.\n", n)
	if a.cfg.RevalidateURL != "" {
		if err := a.notify.SendNow(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "warning: landing page revalidation failed:", err)
		}
	}
	return nil
}

func (a *app) saveFile(ctx context.Context, data []byte, filename string, alt map[string]string) (string, error) {
	m, err := a.server.SaveMedia(ctx, data, filename, alt, 0)
	return m.URL, err
}

func importCmd(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	dir := fs.String("dir", "", "folder with import.json and its files")
	dry := fs.Bool("dry-run", false, "check everything and print the plan without changing anything")
	force := fs.Bool("force", false, "run again even if this import was already done")
	dev := fs.Bool("development", false, "change the development site only; production stays as it is")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return errors.New("usage: grt-cms import -dir FOLDER [-development] [-dry-run] [-force]")
	}
	ctx := context.Background()
	a, closeDB, err := setup(ctx)
	if err != nil {
		return err
	}
	defer closeDB()
	log := func(format string, v ...any) { fmt.Printf(format+"\n", v...) }
	if err := seed.Import(ctx, a.store, a.saveFile, seed.ImportOptions{Dir: *dir, DryRun: *dry, Force: *force, Dev: *dev, Log: log}); err != nil {
		return err
	}
	if *dry {
		return nil
	}
	if err := a.notifyDev.SendNow(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "warning: development site revalidation failed:", err)
	}
	if !*dev {
		if err := a.notify.SendNow(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "warning: landing page revalidation failed:", err)
		}
	}
	return nil
}

func backupCmd(args []string) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New("usage: grt-cms backup FILE")
	}
	if _, err := os.Stat(args[0]); err == nil {
		return fmt.Errorf("%s already exists", args[0])
	}
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	database, err := db.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	if _, err := database.ExecContext(ctx, `VACUUM INTO ?`, args[0]); err != nil {
		return err
	}
	fmt.Println("Backup written to", args[0])
	return nil
}

func mediaRebaseCmd(args []string) error {
	fs := flag.NewFlagSet("media-rebase", flag.ContinueOnError)
	from := fs.String("from", "", "old image base URL, e.g. https://1.2.3.4/files")
	to := fs.String("to", "", "new image base URL, e.g. https://cms.example.com/files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	clean := func(u string) string { return strings.TrimRight(strings.TrimSpace(u), "/") + "/" }
	f, t := clean(*from), clean(*to)
	for _, u := range []string{f, t} {
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			return errors.New("usage: grt-cms media-rebase -from https://OLD/files -to https://NEW/files")
		}
	}
	if f == t {
		return errors.New("-from and -to are the same")
	}
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	database, err := db.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	media, entries, err := store.New(database).RebaseMediaURL(ctx, f, t)
	if err != nil {
		return err
	}
	fmt.Printf("Updated %d media and %d entries from %s to %s\n", media, entries, f, t)
	fmt.Println("Restart the server so the public content is rebuilt.")
	return nil
}

func healthcheck() error {
	addr := os.Getenv("CMS_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %s", resp.Status)
	}
	return nil
}
