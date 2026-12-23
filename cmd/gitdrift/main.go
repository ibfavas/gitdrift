package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gitdrift/internal/auth"
	"gitdrift/internal/server"
	"gitdrift/internal/service"
	"gitdrift/internal/store"
	"gitdrift/web"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		cmd = os.Args[1]
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}
	switch cmd {
	case "serve":
		if err := serve(); err != nil {
			log.Fatal(err)
		}
	case "install-service":
		if err := installService(); err != nil {
			log.Fatal(err)
		}
	case "uninstall-service":
		if err := uninstallService(); err != nil {
			log.Fatal(err)
		}
	case "status":
		if err := status(); err != nil {
			log.Fatal(err)
		}
	case "version":
		fmt.Println("gitdrift", service.Version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `gitdrift - self-hosted GitHub and local git control room

Usage:
  gitdrift [serve] [flags]       start the web UI (default)
  gitdrift install-service       install and start a systemd user unit
  gitdrift uninstall-service     stop and remove the systemd user unit
  gitdrift status                show service state and local dashboard URL
  gitdrift version               print version

Environment:
  GITHUB_CLIENT_ID      public OAuth App client id (Device Flow, no secret)
  GITHUB_TOKEN          personal access token fallback for headless use
  GITDRIFT_ADDR         listen address (default %s)
  GITDRIFT_DATA_DIR     data directory (default ~/.local/share/gitdrift)
  GITDRIFT_SCAN_DIRS    comma-separated scan directories (default ~/Github)
  GITDRIFT_SECRET       32-byte hex/base64 token encryption key
`, service.DefaultAddr)
}

func dataDir() string { return service.DefaultDataDir() }

func listenAddr(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if v := strings.TrimSpace(os.Getenv("GITDRIFT_ADDR")); v != "" {
		return v
	}
	return service.DefaultAddr
}

func serve() error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "", "listen address")
	ddir := fs.String("data-dir", "", "data directory")
	_ = fs.Parse(os.Args[1:])

	dir := *ddir
	if dir == "" {
		dir = dataDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(dir, 0o700)
	// Remove askpass helpers left behind by a previous unclean exit.
	if stale, gerr := filepath.Glob(filepath.Join(dir, ".askpass-*")); gerr == nil {
		for _, f := range stale {
			_ = os.Remove(f)
		}
	}
	st, err := store.Open(filepath.Join(dir, "gitdrift.db"))
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()
	_ = st.PruneSessions()

	sealer, err := auth.LoadOrCreateSealer(dir)
	if err != nil {
		return fmt.Errorf("token cipher: %w", err)
	}
	svc := service.New(st, sealer, dir, "")
	defer svc.Close()

	// Initial local scan in the background so first paint gets data fast.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := svc.ScanLocal(ctx); err != nil {
			log.Printf("gitdrift: initial scan: %v", err)
		}
	}()

	addrStr := listenAddr(*addr)
	handler := server.LogRequests(server.New(svc, web.Dist(), allowedHosts(addrStr)...))
	httpSrv := &http.Server{
		Addr:              addrStr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go svc.UpdateLoop(ctx)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	log.Printf("gitdrift %s listening on http://%s (data: %s)", service.Version, httpSrv.Addr, dir)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func installService() error {
	fs := flag.NewFlagSet("install-service", flag.ExitOnError)
	addr := fs.String("addr", "", "listen address")
	ddir := fs.String("data-dir", "", "data directory")
	scan := fs.String("scan-dirs", "", "comma-separated scan directories")
	bin := fs.String("binary", "", "path to gitdrift binary (default: current executable)")
	_ = fs.Parse(os.Args[1:])

	dir := *ddir
	if dir == "" {
		dir = dataDir()
	}
	if *scan == "" {
		*scan = strings.TrimSpace(os.Getenv("GITDRIFT_SCAN_DIRS"))
	}
	path, err := service.InstallService(*bin, listenAddr(*addr), dir, *scan)
	if path != "" {
		fmt.Println("unit:", path)
	}
	if err != nil {
		return err
	}
	fmt.Println("gitdrift service installed and started")
	return nil
}

func uninstallService() error {
	path, err := service.UninstallService()
	if path != "" {
		fmt.Println("removed:", path)
	}
	if err != nil {
		return err
	}
	fmt.Println("gitdrift service uninstalled")
	return nil
}

func status() error {
	st := service.CheckService()
	switch {
	case !st.Installed:
		fmt.Printf("service: not installed (unit %s missing)\n", service.UnitName)
	case st.Active == "active":
		fmt.Printf("service: running (%s)\n", service.UnitName)
	default:
		fmt.Printf("service: %s (%s)\n", st.Active, service.UnitName)
	}
	fmt.Printf("dashboard: http://%s\n", displayAddr(listenAddr("")))
	if !st.Installed {
		fmt.Println("install with: gitdrift install-service")
	}
	return nil
}

// displayAddr turns wildcard listen addresses into a browsable loopback URL.
func displayAddr(addr string) string {
	if addr == "" {
		return service.DefaultAddr
	}
	switch {
	case strings.HasPrefix(addr, ":"):
		return "127.0.0.1" + addr
	case strings.HasPrefix(addr, "0.0.0.0:"):
		return "127.0.0.1:" + strings.TrimPrefix(addr, "0.0.0.0:")
	case strings.HasPrefix(addr, "[::]:"):
		return "127.0.0.1:" + strings.TrimPrefix(addr, "[::]:")
	}
	return addr
}

// allowedHosts restricts Host headers when bound to a loopback address,
// blocking DNS-rebinding requests. Wildcard/LAN binds allow any host unless
// GITDRIFT_ALLOWED_HOSTS lists specific names.
func allowedHosts(addr string) []string {
	if env := strings.TrimSpace(os.Getenv("GITDRIFT_ALLOWED_HOSTS")); env != "" {
		parts := strings.Split(env, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(strings.ToLower(p)); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if host == "localhost" || (ip != nil && ip.IsLoopback()) {
		return []string{"localhost", "127.0.0.1", "::1"}
	}
	return nil
}
