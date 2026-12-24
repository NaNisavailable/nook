package main

import (
	"bufio"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"nook/internal/config"
	"nook/internal/docker"
	"nook/internal/host"
	"nook/internal/komari"
	"nook/internal/server"
)

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && ((v[0] == '\'' && v[len(v)-1] == '\'') || (v[0] == '"' && v[len(v)-1] == '"')) {
			v = v[1 : len(v)-1]
		}
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func main() {
	start := time.Now()
	loadDotEnv(".env")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	configDir := os.Getenv("CONFIG_DIR")
	if configDir == "" {
		configDir = "./config"
	}

	store, err := config.NewStore(configDir)
	if err != nil {
		log.Fatalf("load config from %s: %v", configDir, err)
	}
	defer store.Close()

	if err := store.Watch(); err != nil {
		log.Printf("warning: config hot-reload watcher disabled: %v", err)
	}

	snap := store.Snapshot()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hostPoller := host.NewPoller(
		snap.Config.Host.DiskPath,
		time.Duration(snap.Config.Host.PollIntervalSeconds)*time.Second,
	)
	hostPoller.Start(ctx)

	dockerPoller := docker.NewPoller(
		snap.Config.Docker.Enabled,
		snap.Config.Docker.Socket,
		time.Duration(snap.Config.Docker.PollIntervalSeconds)*time.Second,
	)
	dockerPoller.Start(ctx)

	komariPoller := komari.NewPoller(configDir, func() config.KomariConfig {
		return store.Snapshot().Config.Komari
	})
	komariPoller.Start(ctx)

	staticFS, err := getFrontendFS()
	if err != nil {
		log.Fatalf("embedded frontend error: %v", err)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.New(store, hostPoller, dockerPoller, komariPoller, staticFS, os.Getenv("NOOK_AUTH_KEY")).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("nook ready on http://0.0.0.0:%s (started in %dms)", port, time.Since(start).Milliseconds())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("server error: %v", err)
	case sig := <-sigCh:
		log.Printf("shutting down on signal %s", sig)
		cancel()
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
	}
}
