package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"milo/server/internal/api"
	"milo/server/internal/auth"
	"milo/server/internal/certs"
	"milo/server/internal/config"
	"milo/server/internal/metrics"
	"milo/server/internal/supervisor"
	"milo/server/internal/tinkcrypto"
)

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatalf("getwd: %v", err)
	}
	defaultRoot := detectRepoRoot(cwd)
	defaultData := filepath.Join(defaultRoot, "milo", ".milo-data")

	listenFlag := flag.String("listen", "", "HTTP listen address (overrides milo.json, default 127.0.0.1:8080)")
	rootFlag := flag.String("root-dir", defaultRoot, "Workspace root directory (used to auto-discover binaries and web UIs)")
	dataFlag := flag.String("data-dir", defaultData, "Directory for milo.json, Mononoke configs, SQLite/blob storage, certs, and logs")
	autoStart := flag.Bool("auto-start", false, "Automatically start enabled services (slapi, scs, git, lfs, admin, forge) on boot")
	flag.Parse()

	cfg, err := config.LoadOrInit(*rootFlag, *dataFlag)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *listenFlag != "" {
		cfg.ListenAddr = *listenFlag
	}

	// Initialize Google Tink keyring (AEAD for secrets at rest + ES256 JWT for stateless sessions).
	kr, err := tinkcrypto.LoadOrInit(cfg.KeysDir())
	if err != nil {
		log.Fatalf("init tink keyring: %v", err)
	}

	// Ensure Mononoke config directory, user/ACL store & dev TLS certs exist immediately on startup.
	if err := config.GenerateMononokeConfig(cfg); err != nil {
		log.Fatalf("generate mononoke config: %v", err)
	}
	if err := certs.EnsureDevCerts(kr, cfg.EffectiveTLSCA(), cfg.EffectiveTLSCAKey(), cfg.EffectiveTLSCert(), cfg.EffectiveTLSKey()); err != nil {
		log.Fatalf("ensure dev TLS certs: %v", err)
	}
	authStore, err := auth.LoadOrInit(cfg.DataDir, kr)
	if err != nil {
		log.Fatalf("load auth store: %v", err)
	}
	if bootUser, bootPass, created, err := authStore.EnsureBootstrapAdmin(); err != nil {
		log.Fatalf("bootstrap admin: %v", err)
	} else if created {
		log.Println("============================================================")
		log.Println("MILO FIRST-RUN ADMIN CREDENTIALS (reset required on login)")
		log.Printf("  Username: %s", bootUser)
		log.Printf("  Password: %s", bootPass)
		log.Println("============================================================")
	}
	if err := auth.GenerateACLFile(cfg, authStore.AllUsers()); err != nil {
		log.Fatalf("generate acl file: %v", err)
	}

	sup := supervisor.New(cfg, kr)
	if *autoStart {
		if errs := sup.StartEnabled(); len(errs) > 0 {
			for name, serr := range errs {
				log.Printf("auto-start %s failed: %v", name, serr)
			}
		}
	}

	collector := metrics.NewCollector(cfg.DataDir, func() map[string]int {
		pids := make(map[string]int)
		for _, svc := range sup.List() {
			if svc.PID > 0 {
				pids[svc.Name] = svc.PID
			}
		}
		return pids
	}, 60)
	collector.Start(2 * time.Second)
	defer collector.Stop()

	apiSrv := api.New(cfg, sup, authStore, kr, collector)
	apiSrv.StartBookmarkSyncLoop()
	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigCh
		log.Printf("received %s, shutting down...", sig)
		sup.StopAll()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()

	log.Printf("milo-server listening on http://%s (data_dir=%s)", cfg.ListenAddr, cfg.DataDir)
	log.Printf("  mononoke binary: %s", cfg.Binaries.Mononoke)
	log.Printf("  scs_server binary: %s", cfg.Binaries.SCSServer)
	log.Printf("  scsc binary: %s", cfg.Binaries.SCSC)
	log.Printf("  git_server binary: %s", cfg.Binaries.GitServer)
	log.Printf("  lfs_server binary: %s", cfg.Binaries.LFSServer)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("http server: %v", err)
	}
}

// detectRepoRoot walks upward looking for a directory containing "milo".
func detectRepoRoot(start string) string {
	dir := start
	for {
		if st, err := os.Stat(filepath.Join(dir, "milo")); err == nil && st.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return start
		}
		dir = parent
	}
}
