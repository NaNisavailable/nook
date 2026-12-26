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

	hostPoller := host.NewDynamicPoller(func() config.HostConfig {
		return store.Snapshot().Config.Host
	})
	hostPoller.Start(ctx)

	dockerPoller := docker.NewDynamicPoller(func() config.DockerConfig {
		return store.Snapshot().Config.Docker
	})
	dockerPoller.Start(ctx)

	komariPoller := komari.NewPoller(func() config.KomariConfig {
		return store.Snapshot().Config.Komari
	})
	komariPoller.Start(ctx)

	staticFS, err := getFrontendFS()
	if err != nil {
		log.Fatalf("embedded frontend error: %v", err)
	}

	authKey := os.Getenv("NOOK_AUTH_KEY")
	if snap.Config.Docker.Enabled && authKey == "" {
		log.Printf("warning: Docker monitoring is enabled without NOOK_AUTH_KEY; anyone with HTTP access can view and control containers")
	}

	srvInstance := server.New(store, hostPoller, dockerPoller, komariPoller, staticFS, authKey)
	if err := srvInstance.EnableAssetCache(ctx); err != nil {
		log.Printf("warning: asset version cache watcher disabled: %v", err)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           srvInstance.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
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
		if err := srv.Shutdown(shutCtx); err != nil {
			log.Printf("warning: server shutdown error: %v", err)
		}
	}
}
