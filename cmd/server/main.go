package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/arkan/pacman-cache/pkg/config"
	"github.com/arkan/pacman-cache/pkg/db"
	"github.com/arkan/pacman-cache/pkg/proxy"
	"github.com/arkan/pacman-cache/pkg/storage"
	"github.com/arkan/pacman-cache/pkg/sync"
)

func main() {
	cfg := config.Load()

	log.Printf("Starting Pacman Cache/Proxy on port %s", cfg.Port)

	// Initialize SQLite Database
	database, err := db.Init(cfg.DataDir)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer database.Close()

	// Initialize CAS Storage
	store := storage.NewStore(cfg.DataDir)

	// Initialize Mirror Manager
	mirrorManager := proxy.NewMirrorManager(cfg)

	// Initialize Proxy Handler
	proxyHandler := proxy.NewHandler(cfg, database, store, mirrorManager)

	// Initialize Cron Scheduler
	scheduler, err := sync.NewScheduler(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize scheduler: %v", err)
	}
	scheduler.Start()
	defer scheduler.Stop()

	// Setup Router
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Metrics and Health endpoints
	r.Get("/metrics", promhttp.Handler().ServeHTTP)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Core Proxy Route
	r.Get("/{arch}/{repo}/{filename}", proxyHandler.ServeHTTP)

	// Start HTTP Server
	err = http.ListenAndServe(":"+cfg.Port, r)
	if err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
