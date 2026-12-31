package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"media-viewer/internal/autotagger"
	"media-viewer/internal/database"
	"media-viewer/internal/filesystem"
	"media-viewer/internal/handlers"
	"media-viewer/internal/indexer"
	"media-viewer/internal/logging"
	"media-viewer/internal/media"
	"media-viewer/internal/memory"
	"media-viewer/internal/metrics"
	"media-viewer/internal/middleware"
	"media-viewer/internal/startup"
	"media-viewer/internal/transcoder"

	"github.com/gorilla/mux"
)

// dbStatsAdapter adapts database.Database to metrics.StatsProvider
type dbStatsAdapter struct {
	db *database.Database
}

// GetStats converts database.IndexStats to metrics.Stats
func (a *dbStatsAdapter) GetStats() metrics.Stats {
	dbStats := a.db.GetStats()
	return metrics.Stats{
		TotalFiles:     dbStats.TotalFiles,
		TotalFolders:   dbStats.TotalFolders,
		TotalImages:    dbStats.TotalImages,
		TotalVideos:    dbStats.TotalVideos,
		TotalPlaylists: dbStats.TotalPlaylists,
		TotalFavorites: dbStats.TotalFavorites,
		TotalTags:      dbStats.TotalTags,
	}
}

func main() {
	// Configure memory limit from environment FIRST, before any significant allocations
	memResult := memory.ConfigureFromEnv()

	startTime := time.Now()

	// Create a context for background operations that cancels on shutdown
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()

	// Load configuration
	config, err := startup.LoadConfig()
	if err != nil {
		startup.LogFatal("Configuration error: %v", err)
	}
	// Initialize filesystem volume resolver for per-mount metrics
	filesystem.SetDefaultVolumeResolver(filesystem.NewVolumeResolver(map[string]string{
		"media":    config.MediaDir,
		"cache":    config.CacheDir,
		"database": config.DatabaseDir,
	}))

	// Wire up filesystem metrics observer
	filesystem.SetObserver(metrics.NewFilesystemObserver())

	// Pre-populate all metric label combinations so Grafana panels show 0 instead of "No Data"
	metrics.InitializeMetrics()

	// Configure session duration
	database.SetSessionDuration(config.SessionDuration)

	// Log memory configuration
	startup.LogMemoryConfig(startup.MemoryConfig{
		Configured:     memResult.Configured,
		Source:         memResult.Source,
		ContainerLimit: memResult.ContainerLimit,
		GoMemLimit:     memResult.GoMemLimit,
		Ratio:          memResult.Ratio,
	})

	// Set application info metric
	metrics.SetAppInfo(startup.Version, startup.Commit, runtime.Version())

	memConfig := memory.DefaultConfig()
	memMonitor := memory.NewMonitor(memConfig)
	memMonitor.Start()
	logging.Info("Memory monitor started")

	// Initialize database
	dbStart := time.Now()
	dbOpts := &database.Options{
		MmapDisabled:         config.DBMmapDisabled,
		SlowQueryThresholdMs: config.SlowQueryThresholdMs,
	}
	db, dbInfo, err := database.New(bgCtx, config.DatabasePath, dbOpts)
	if err != nil {
		startup.LogFatal("Failed to initialize database: %v", err)
	}
	startup.LogDatabaseInit(time.Since(dbStart), dbInfo)

	// Clean up expired sessions periodically (use configured interval)
	go func() {
		ticker := time.NewTicker(config.SessionCleanup)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(bgCtx, 30*time.Second)
				if err := db.CleanExpiredSessions(ctx); err != nil {
					logging.Error("failed to clean expired sessions: %v", err)
				}
				cancel()
			case <-bgCtx.Done():
				return
			}
		}
	}()

	// Initialize transcoder
	startup.LogTranscoderInit(config.TranscodingEnabled)
	trans := transcoder.New(config.TranscodeDir, config.TranscoderLogDir, config.TranscodingEnabled, config.GPUAccel)

	// Initialize thumbnail generator
	startup.LogThumbnailInit(config.ThumbnailsEnabled)
	thumbGen := media.NewThumbnailGenerator(
		config.ThumbnailDir,
		config.MediaDir,
		config.ThumbnailsEnabled,
		db,
		config.ThumbnailInterval,
		memMonitor,
	)

	// Initialize indexer
	startup.LogIndexerInit(config.IndexInterval, config.PollInterval)
	idx := indexer.New(db, config.MediaDir, config.IndexInterval)
	idx.SetPollInterval(config.PollInterval)

	// Initialize EXIF auto-tagger
	startup.LogAutoTaggerInit(config.ExifTaggingEnabled, config.ExifTagInterval)
	autoTagger := autotagger.New(db, config.MediaDir, config.ExifTagInterval, config.ExifTaggingEnabled)

	idx.SetOnIndexComplete(func() {
		thumbGen.NotifyIndexComplete()
		autoTagger.NotifyIndexComplete()
	})

	// Start indexer in background
	go func() {
		if err := idx.Start(); err != nil {
			logging.Error("Failed to start indexer: %v", err)
		}
	}()
	startup.LogIndexerStarted()

	// Start thumbnail generator in background
	thumbGen.Start()
	logging.Info("Thumbnail generator started")

	// Start EXIF auto-tagger in background
	autoTagger.Start()
	if config.ExifTaggingEnabled {
		startup.LogAutoTaggerStarted()
	}

	// Start metrics collector
	metricsCollector := metrics.NewCollector(&dbStatsAdapter{db: db}, config.DatabasePath, 1*time.Minute)
	metricsCollector.SetTranscoderCacheDir(config.TranscodeDir)
	metricsCollector.SetStorageHealthChecker(db)
	metricsCollector.Start()
	logging.Info("Metrics collector started")

	// Initialize handlers
	h := handlers.New(db, idx, trans, thumbGen, config, autoTagger)

	// Start metrics server if enabled
	var metricsSrv *http.Server
	if config.MetricsEnabled {
		metricsSrv = startMetricsServer(h, config.MetricsPort)
	}

	// Initialize WebAuthn
	if err := handlers.InitWebAuthn(config, db); err != nil {
		// Error is already logged, WebAuthn will be disabled
		logging.Warn("WebAuthn initialization failed, passkey authentication disabled")
	}

	// Start periodic WebAuthn session cleanup (only if enabled)
	if config.WebAuthnEnabled {
		go func() {
			ticker := time.NewTicker(5 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					ctx, cancel := context.WithTimeout(bgCtx, 30*time.Second)
					if err := db.CleanExpiredWebAuthnSessions(ctx); err != nil {
						logging.Error("Failed to clean expired WebAuthn sessions: %v", err)
					}
					cancel()
				case <-bgCtx.Done():
					return
				}
			}
		}()
	}

	// Setup router
	router := setupRouter(h)

	// Log routes dynamically
	startup.LogHTTPRoutes(router, config.LogStaticFiles, config.LogHealthChecks)

	// Apply authentication middleware
	authedRouter := h.AuthMiddleware(router)

	// Apply metrics middleware
	metricsConfig := middleware.DefaultMetricsConfig()
	metricsHandler := middleware.Metrics(metricsConfig)(authedRouter)

	// Apply logging middleware
	loggingConfig := middleware.DefaultLoggingConfig()
	loggingConfig.LogStaticFiles = config.LogStaticFiles
	loggingConfig.LogHealthChecks = config.LogHealthChecks
	loggedHandler := middleware.Logger(loggingConfig)(metricsHandler)

	// Apply compression middleware
	compressionConfig := middleware.DefaultCompressionConfig()
	handler := middleware.Compression(compressionConfig)(loggedHandler)

	// Create server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}

	// Channel to signal shutdown completion
	shutdownComplete := make(chan struct{})

	// Start graceful shutdown handler
	go handleShutdown(srv, metricsSrv, db, idx, trans, thumbGen, metricsCollector, memMonitor, config.WebAuthnEnabled, shutdownComplete)

	// Start server
	startup.LogServerStarted(startup.ServerConfig{
		Port:            config.Port,
		MetricsPort:     config.MetricsPort,
		MetricsEnabled:  config.MetricsEnabled,
		StartupDuration: time.Since(startTime),
	})

	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		startup.LogFatal("Server error: %v", err)
	}

	// Wait for shutdown to complete
	<-shutdownComplete
}

// startMetricsServer starts a separate HTTP server for Prometheus metrics
func startMetricsServer(h *handlers.Handlers, port string) *http.Server {
	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", h.MetricsHandler())

	metricsMux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      metricsMux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  30 * time.Second,
	}

	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			logging.Error("Metrics server error: %v", err)
		}
	}()

	return srv
}

func setupRouter(h *handlers.Handlers) *mux.Router {
	r := mux.NewRouter()

	// Health check and version routes (no auth required)
	// Note: both /health and /healthz are supported for compatibility with different platforms
	r.HandleFunc("/health", h.HealthCheck).Methods("GET", "HEAD")
	r.HandleFunc("/healthz", h.HealthCheck).Methods("GET", "HEAD")
	r.HandleFunc("/livez", h.LivenessCheck).Methods("GET", "HEAD")
	r.HandleFunc("/readyz", h.ReadinessCheck).Methods("GET", "HEAD")
	r.HandleFunc("/version", h.GetVersion).Methods("GET")

	// PWA assets (must be accessible without auth for install prompts)
	// These are served from the SvelteKit build output.
	r.HandleFunc("/manifest.json", serveStaticFile("./frontend/build/manifest.json", "application/manifest+json")).Methods("GET")
	r.HandleFunc("/favicon.ico", serveStaticFile("./frontend/build/favicon.ico", "image/x-icon")).Methods("GET")
	r.PathPrefix("/icons/").Handler(http.StripPrefix("/icons/", http.FileServer(http.Dir("./frontend/build/icons"))))
	r.HandleFunc("/sw.js", serveStaticFile("./frontend/build/sw.js", "application/javascript")).Methods("GET")

	// Auth routes
	auth := r.PathPrefix("/api/auth").Subrouter()
	auth.HandleFunc("/setup", h.Setup).Methods("POST")
	auth.HandleFunc("/login", h.Login).Methods("POST")
	auth.HandleFunc("/logout", h.Logout).Methods("POST")
	auth.HandleFunc("/check", h.CheckAuth).Methods("GET")
	auth.HandleFunc("/password", h.ChangePassword).Methods("PUT")
	auth.HandleFunc("/keepalive", h.Keepalive).Methods("PUT")

	// WebAuthn/Passkey routes
	auth.HandleFunc("/webauthn/available", h.WebAuthnAvailable).Methods("GET")
	auth.HandleFunc("/webauthn/register/begin", h.BeginWebAuthnRegistration).Methods("POST")
	auth.HandleFunc("/webauthn/register/finish", h.FinishWebAuthnRegistration).Methods("POST")
	auth.HandleFunc("/webauthn/login/begin", h.BeginWebAuthnLogin).Methods("POST")
	auth.HandleFunc("/webauthn/login/finish", h.FinishWebAuthnLogin).Methods("POST")
	auth.HandleFunc("/webauthn/passkeys", h.ListPasskeys).Methods("GET")
	auth.HandleFunc("/webauthn/passkeys", h.DeletePasskey).Methods("DELETE")
	auth.HandleFunc("/webauthn/passkeys/rename", h.RenamePasskey).Methods("PATCH")

	// Protected API routes
	api := r.PathPrefix("/api").Subrouter()
	api.Use(handlers.ShowHiddenMiddleware)
	api.HandleFunc("/hidden", h.HideItems).Methods("POST")
	api.HandleFunc("/hidden", h.UnhideItems).Methods("DELETE")
	api.HandleFunc("/files", h.ListFiles).Methods("GET")
	api.HandleFunc("/files/paths", h.ListFilePaths).Methods("GET")
	api.HandleFunc("/files/summary", h.GetDirectorySummary).Methods("GET")
	api.HandleFunc("/files/{path:.*}", h.GetFile).Methods("GET")
	api.HandleFunc("/media", h.GetMediaFiles).Methods("GET")
	api.HandleFunc("/playlists", h.ListPlaylists).Methods("GET")
	api.HandleFunc("/playlists/{name}", h.GetPlaylist).Methods("GET")
	api.HandleFunc("/stream/{path:.*}", h.StreamVideo).Methods("GET", "HEAD")
	api.HandleFunc("/playback-debug", h.ReportPlayback).Methods("GET")
	api.HandleFunc("/stream-info/{path:.*}", h.GetStreamInfo).Methods("GET")
	api.HandleFunc("/stream-progress/{path:.*}", h.GetStreamProgress).Methods("GET")

	// HLS streaming routes (for videos requiring transcoding; served via hls.js on the frontend)
	api.HandleFunc("/hls/session", h.CreateHLSSession).Methods("POST")
	api.HandleFunc("/hls/{sessionId:[0-9a-f]+}", h.StopHLSSession).Methods("DELETE")
	api.HandleFunc("/hls/{sessionId:[0-9a-f]+}/playlist.m3u8", h.GetHLSPlaylist).Methods("GET")
	api.HandleFunc("/hls/{sessionId:[0-9a-f]+}/seg{index:[0-9]+}.ts", h.GetHLSSegment).Methods("GET")
	api.HandleFunc("/search", h.Search).Methods("GET")
	api.HandleFunc("/search/suggestions", h.SearchSuggestions).Methods("GET")
	api.HandleFunc("/reindex", h.TriggerReindex).Methods("POST")

	// Favorites
	api.HandleFunc("/favorites", h.GetFavorites).Methods("GET")
	api.HandleFunc("/favorites", h.AddFavorite).Methods("POST")
	api.HandleFunc("/favorites", h.RemoveFavorite).Methods("DELETE")
	api.HandleFunc("/favorites/bulk", h.BulkAddFavorites).Methods("POST")
	api.HandleFunc("/favorites/bulk", h.BulkRemoveFavorites).Methods("DELETE")
	api.HandleFunc("/favorites/order", h.ReorderFavorites).Methods("PUT")

	// Collections
	api.HandleFunc("/collections", h.GetCollections).Methods("GET")
	api.HandleFunc("/collections", h.CreateCollection).Methods("POST")
	api.HandleFunc("/collections/memberships", h.GetCollectionMemberships).Methods("POST")
	api.HandleFunc("/collections/{id:[0-9]+}", h.GetCollection).Methods("GET")
	api.HandleFunc("/collections/{id:[0-9]+}", h.UpdateCollection).Methods("PUT")
	api.HandleFunc("/collections/{id:[0-9]+}", h.DeleteCollection).Methods("DELETE")
	api.HandleFunc("/collections/{id:[0-9]+}/items", h.AddCollectionItems).Methods("POST")
	api.HandleFunc("/collections/{id:[0-9]+}/items", h.RemoveCollectionItems).Methods("DELETE")
	api.HandleFunc("/collections/{id:[0-9]+}/order", h.ReorderCollectionItems).Methods("PUT")

	// Tags
	api.HandleFunc("/tags", h.GetAllTags).Methods("GET")
	api.HandleFunc("/tags/stats", h.GetAllTagsWithCounts).Methods("GET")
	api.HandleFunc("/tags/unused", h.GetUnusedTags).Methods("GET")
	api.HandleFunc("/tags/file", h.GetFileTags).Methods("GET")
	api.HandleFunc("/tags/file", h.AddTagToFile).Methods("POST")
	api.HandleFunc("/tags/file", h.RemoveTagFromFile).Methods("DELETE")
	api.HandleFunc("/tags/file", h.SetFileTags).Methods("PUT")
	api.HandleFunc("/tags/query", h.GetBatchFileTags).Methods("POST")
	api.HandleFunc("/tags/suggestions", h.GetRelatedTagSuggestions).Methods("POST")
	api.HandleFunc("/tags/bulk", h.BulkAddTag).Methods("POST")
	api.HandleFunc("/tags/bulk", h.BulkRemoveTag).Methods("DELETE")
	api.HandleFunc("/tags/{tag}", h.GetFilesByTag).Methods("GET")
	api.HandleFunc("/tags/{tag}", h.DeleteTagEverywhere).Methods("DELETE")
	api.HandleFunc("/tags/{tag}", h.RenameTagEverywhere).Methods("PUT")

	// Thumbnails
	// Note: database queries emit /api/thumbnail/ (singular); both forms are supported.
	api.HandleFunc("/thumbnails/{path:.*}", h.GetThumbnail).Methods("GET")
	api.HandleFunc("/thumbnail/{path:.*}", h.GetThumbnail).Methods("GET")
	api.HandleFunc("/thumbnails/{path:.*}", h.InvalidateThumbnail).Methods("DELETE")
	api.HandleFunc("/thumbnails/invalidate", h.InvalidateAllThumbnails).Methods("POST")
	api.HandleFunc("/thumbnails/rebuild", h.RebuildAllThumbnails).Methods("POST")

	// Cache management
	api.HandleFunc("/transcode/clear", h.ClearTranscodeCache).Methods("POST")
	api.HandleFunc("/autotagger/run", h.RunAutoTagger).Methods("POST")
	api.HandleFunc("/system/status", h.GetSystemStatus).Methods("GET")

	// Static files — SvelteKit build output with SPA fallback
	r.PathPrefix("/").Handler(spaFileServer("./frontend/build"))

	return r
}

func handleShutdown(srv, metricsSrv *http.Server, db *database.Database, idx *indexer.Indexer, trans *transcoder.Transcoder, thumbGen *media.ThumbnailGenerator, metricsCollector *metrics.Collector, memMonitor *memory.Monitor, webAuthnEnabled bool, done chan struct{}) {
	defer close(done)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigChan

	startup.LogShutdownInitiated(sig.String())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	startup.LogShutdownStep("Stopping metrics collector")
	metricsCollector.Stop()
	startup.LogShutdownStepComplete("Metrics collector stopped")

	startup.LogShutdownStep("Stopping thumbnail generator")
	thumbGen.Stop()
	startup.LogShutdownStepComplete("Thumbnail generator stopped")

	startup.LogShutdownStep("Stopping indexer")
	idx.Stop()
	startup.LogShutdownStepComplete("Indexer stopped")

	startup.LogShutdownStep("Cleaning up transcoder")
	trans.Cleanup()
	startup.LogShutdownStepComplete("Transcoder cleanup complete")

	startup.LogShutdownStep("Stopping memory monitor")
	memMonitor.Stop()
	startup.LogShutdownStepComplete("Memory monitor stopped")

	// Shutdown metrics server if running
	if metricsSrv != nil {
		startup.LogShutdownStep("Shutting down metrics server")
		if err := metricsSrv.Shutdown(ctx); err != nil {
			logging.Warn("Metrics server shutdown error: %v", err)
		} else {
			startup.LogShutdownStepComplete("Metrics server stopped")
		}
	}
	if webAuthnEnabled {
		startup.LogShutdownStep("Cleaning up WebAuthn sessions")
		if err := db.CleanExpiredWebAuthnSessions(ctx); err != nil {
			logging.Warn("WebAuthn session cleanup error: %v", err)
		} else {
			startup.LogShutdownStepComplete("WebAuthn sessions cleaned")
		}
	}

	startup.LogShutdownStep("Shutting down HTTP server")
	if err := srv.Shutdown(ctx); err != nil {
		logging.Warn("Server shutdown error: %v", err)
	} else {
		startup.LogShutdownStepComplete("HTTP server stopped")
	}

	startup.LogShutdownStep("Closing database")
	// Final WAL checkpoint before closing so the WAL is compacted into the main file.
	if _, _, cerr := db.Checkpoint(ctx); cerr != nil {
		logging.Warn("Final WAL checkpoint failed: %v", cerr)
	}
	if err := db.Close(); err != nil {
		logging.Warn("Database close error: %v", err)
	} else {
		startup.LogShutdownStepComplete("Database closed")
	}

	startup.LogShutdownComplete()
}

// serveStaticFile returns a handler that serves a specific static file with the given content type
func serveStaticFile(filepath, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		http.ServeFile(w, r, filepath)
	}
}

// spaFileServer serves static files from dir, falling back to index.html for
// unknown paths so that the SvelteKit SPA can handle client-side routing.
func spaFileServer(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Attempt to stat the requested file.
		// r.URL.Path is cleaned by net/http before reaching handlers, so traversal is not possible.
		path := dir + r.URL.Path
		if _, err := os.Stat(path); os.IsNotExist(err) { //nolint:gosec // G703: path is net/http-cleaned, not raw user input
			// Serve index.html so the SPA router handles the path
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			http.ServeFile(w, r, dir+"/index.html")
			return
		}
		fs.ServeHTTP(w, r)
	})
}
