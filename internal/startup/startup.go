package startup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"media-viewer/internal/database"
	"media-viewer/internal/logging"

	"github.com/gorilla/mux"
)

// Build-time variables (injected via -ldflags)
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
	GoVersion = runtime.Version()
)

// BuildInfo contains version and build information
type BuildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"buildTime"`
	GoVersion string `json:"goVersion"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// GetBuildInfo returns the current build information
func GetBuildInfo() BuildInfo {
	return BuildInfo{
		Version:   Version,
		Commit:    Commit,
		BuildTime: BuildTime,
		GoVersion: GoVersion,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

// RouteInfo contains information about a registered route
type RouteInfo struct {
	Method string
	Path   string
	Name   string
}

// Config holds all application configuration
type Config struct {
	MediaDir          string
	CacheDir          string
	DatabaseDir       string
	Port              string
	MetricsPort       string
	IndexInterval     time.Duration
	ThumbnailInterval time.Duration
	ExifTagInterval   time.Duration
	PollInterval      time.Duration
	SessionDuration   time.Duration
	SessionCleanup    time.Duration
	LogStaticFiles    bool
	PlaybackDebug     bool
	LogHealthChecks   bool
	MetricsEnabled    bool

	// Derived paths
	DatabasePath     string
	ThumbnailDir     string
	TranscodeDir     string
	TranscoderLogDir string
	GPUAccel         string // GPU acceleration mode (auto/nvidia/vaapi/videotoolbox/none)

	// Feature flags based on directory availability
	ThumbnailsEnabled  bool
	TranscodingEnabled bool
	ExifTaggingEnabled bool

	// Database options
	DBMmapDisabled       bool    // Disable SQLite mmap for unreliable storage (Longhorn, NFS)
	SlowQueryThresholdMs float64 // Threshold (ms) above which queries are logged as slow

	// WebAuthn configuration
	WebAuthnEnabled       bool
	WebAuthnRPID          string   // Relying Party ID (domain, e.g., "media.example.com")
	WebAuthnRPDisplayName string   // Display name shown to user
	WebAuthnRPOrigins     []string // Allowed origins
}

// startup.go — LoadConfig refactored to reduce cognitive complexity

// rawConfig holds the raw string values from environment variables
// before parsing and validation.
type rawConfig struct {
	mediaDir              string
	cacheDir              string
	databaseDir           string
	transcoderLogDir      string
	gpuAccel              string
	port                  string
	metricsPort           string
	indexInterval         string
	thumbnailInterval     string
	exifTagInterval       string
	pollInterval          string
	sessionDuration       string
	sessionCleanup        string
	logStaticFiles        bool
	playbackDebug         bool
	logHealthChecks       bool
	metricsEnabled        bool
	dbMmapDisabled        bool
	dbMmapDisabledSet     bool
	slowQueryThresholdMs  string
	webAuthnRPID          string
	webAuthnRPDisplayName string
	webAuthnRPOrigins     string
}

// loadRawConfig reads all environment variables into a rawConfig struct.
func loadRawConfig() *rawConfig {
	dbMmapDisabled, dbMmapDisabledSet := getEnvBoolWithSet("DB_MMAP_DISABLED", false)

	return &rawConfig{
		mediaDir:              getEnv("MEDIA_DIR", "/media"),
		cacheDir:              getEnv("CACHE_DIR", "/cache"),
		databaseDir:           getEnv("DATABASE_DIR", "/database"),
		transcoderLogDir:      getEnv("TRANSCODER_LOG_DIR", ""),
		gpuAccel:              getEnv("GPU_ACCEL", "auto"),
		port:                  getEnv("PORT", "8080"),
		metricsPort:           getEnv("METRICS_PORT", "9090"),
		indexInterval:         getEnv("INDEX_INTERVAL", "30m"),
		thumbnailInterval:     getEnv("THUMBNAIL_INTERVAL", "6h"),
		exifTagInterval:       getEnv("EXIF_TAG_INTERVAL", "24h"),
		pollInterval:          getEnv("POLL_INTERVAL", "30s"),
		sessionDuration:       getEnv("SESSION_DURATION", "5m"),
		sessionCleanup:        getEnv("SESSION_CLEANUP_INTERVAL", "1m"),
		logStaticFiles:        getEnvBool("LOG_STATIC_FILES", false),
		playbackDebug:         getEnvBool("PLAYBACK_DEBUG", false),
		logHealthChecks:       getEnvBool("LOG_HEALTH_CHECKS", true),
		metricsEnabled:        getEnvBool("METRICS_ENABLED", true),
		dbMmapDisabled:        dbMmapDisabled,
		dbMmapDisabledSet:     dbMmapDisabledSet,
		slowQueryThresholdMs:  getEnv("SLOW_QUERY_THRESHOLD_MS", "100"),
		webAuthnRPID:          getEnv("WEBAUTHN_RP_ID", ""),
		webAuthnRPDisplayName: getEnv("WEBAUTHN_RP_DISPLAY_NAME", "Media Viewer"),
		webAuthnRPOrigins:     getEnv("WEBAUTHN_RP_ORIGINS", ""),
	}
}

// logRawConfig logs all configuration values.
func logRawConfig(rc *rawConfig) {
	logging.Info("  MEDIA_DIR:               %s", rc.mediaDir)
	logging.Info("  CACHE_DIR:               %s", rc.cacheDir)
	logging.Info("  DATABASE_DIR:            %s", rc.databaseDir)
	if rc.transcoderLogDir != "" {
		logging.Info("  TRANSCODER_LOG_DIR:      %s", rc.transcoderLogDir)
	} else {
		logging.Info("  TRANSCODER_LOG_DIR:      (not configured)")
	}
	logging.Info("  GPU_ACCEL:               %s (auto-detect: nvidia/vaapi/videotoolbox)", rc.gpuAccel)
	logging.Info("  PORT:                    %s", rc.port)
	logging.Info("  METRICS_PORT:            %s", rc.metricsPort)
	logging.Info("  METRICS_ENABLED:         %v", rc.metricsEnabled)
	logging.Info("  DB_MMAP_DISABLED:        %v", rc.dbMmapDisabled)
	if rc.dbMmapDisabled {
		logging.Info("    (SIGBUS protection enabled — recommended for Longhorn/NFS/network storage)")
	}
	logging.Info("  SLOW_QUERY_THRESHOLD_MS:         %sms", rc.slowQueryThresholdMs)
	logging.Info("  INDEX_INTERVAL:          %s", rc.indexInterval)
	logging.Info("  THUMBNAIL_INTERVAL:      %s", rc.thumbnailInterval)
	logging.Info("  EXIF_TAG_INTERVAL:       %s", rc.exifTagInterval)
	logging.Info("  POLL_INTERVAL:           %s", rc.pollInterval)
	logWorkerConfig("INDEX_WORKERS", getEnv("INDEX_WORKERS", ""), "3 (default for NFS safety)")
	logWorkerConfig("THUMBNAIL_WORKERS", getEnv("THUMBNAIL_WORKERS", ""), "(auto - CPU-based, max 6)")
	logging.Info("  SESSION_DURATION:        %s", rc.sessionDuration)
	logging.Info("  SESSION_CLEANUP_INTERVAL:%s", rc.sessionCleanup)
	logging.Info("  LOG_STATIC_FILES:        %v", rc.logStaticFiles)
	logging.Info("  PLAYBACK_DEBUG:          %v", rc.playbackDebug)
	logging.Info("  LOG_HEALTH_CHECKS:       %v", rc.logHealthChecks)
	logging.Info("  LOG_LEVEL:               %s", logging.GetLevel())
	logWebAuthnConfig(rc)
}

// logWorkerConfig logs a worker configuration line with override detection.
func logWorkerConfig(name, value, defaultDesc string) {
	if value != "" {
		logging.Info("  %-23s%s (override)", name+":", value)
	} else {
		logging.Info("  %-23s%s", name+":", defaultDesc)
	}
}

// logWebAuthnConfig logs WebAuthn-related configuration.
func logWebAuthnConfig(rc *rawConfig) {
	if rc.webAuthnRPID == "" {
		logging.Info("  WEBAUTHN_RP_ID:          (not configured)")
		return
	}
	logging.Info("  WEBAUTHN_RP_ID:          %s", rc.webAuthnRPID)
	logging.Info("  WEBAUTHN_RP_DISPLAY_NAME:%s", rc.webAuthnRPDisplayName)
	if rc.webAuthnRPOrigins != "" {
		logging.Info("  WEBAUTHN_RP_ORIGINS:     %s", rc.webAuthnRPOrigins)
	} else {
		logging.Info("  WEBAUTHN_RP_ORIGINS:     https://%s (default)", rc.webAuthnRPID)
	}
}

// parsedDurations holds all parsed time.Duration values.
type parsedDurations struct {
	indexInterval        time.Duration
	thumbnailInterval    time.Duration
	exifTagInterval      time.Duration
	pollInterval         time.Duration
	sessionDuration      time.Duration
	sessionCleanup       time.Duration
	slowQueryThresholdMs float64
}

// parseDurations parses all duration strings from the raw config.
func parseDurations(rc *rawConfig) parsedDurations {
	return parsedDurations{
		indexInterval:        parseDurationWithDefault(rc.indexInterval, "INDEX_INTERVAL", 30*time.Minute),
		thumbnailInterval:    parseDurationWithDefault(rc.thumbnailInterval, "THUMBNAIL_INTERVAL", 6*time.Hour),
		exifTagInterval:      parseDurationWithDefault(rc.exifTagInterval, "EXIF_TAG_INTERVAL", 24*time.Hour),
		pollInterval:         parseDurationWithDefault(rc.pollInterval, "POLL_INTERVAL", 30*time.Second),
		sessionDuration:      parseDurationWithDefault(rc.sessionDuration, "SESSION_DURATION", 5*time.Minute),
		sessionCleanup:       parseDurationWithDefault(rc.sessionCleanup, "SESSION_CLEANUP_INTERVAL", 1*time.Minute),
		slowQueryThresholdMs: parseFloatWithDefault(rc.slowQueryThresholdMs, "SLOW_QUERY_THRESHOLD_MS", 100),
	}
}

// parseDurationWithDefault parses a duration string, logging a warning and
// returning the default if parsing fails.
func parseDurationWithDefault(value, name string, defaultVal time.Duration) time.Duration {
	d, err := time.ParseDuration(value)
	if err != nil {
		logging.Warn("  Invalid %s, using default: %v", name, defaultVal)
		return defaultVal
	}
	return d
}

// parseFloatWithDefault parses a float string, logging a warning and returning
// the default if parsing fails. Zero is a valid value
// (e.g. SLOW_QUERY_THRESHOLD_MS=0 means log every query).
func parseFloatWithDefault(value, name string, defaultVal float64) float64 {
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		logging.Warn("  Invalid %s %q, using default: %v", name, value, defaultVal)
		return defaultVal
	}
	if f < 0 {
		return defaultVal
	}
	return f
}

// parseWebAuthnConfig parses and validates WebAuthn configuration.
func parseWebAuthnConfig(rc *rawConfig) (enabled bool, origins []string) {
	if rc.webAuthnRPID == "" {
		return false, nil
	}

	if rc.webAuthnRPOrigins != "" {
		parts := strings.Split(rc.webAuthnRPOrigins, ",")
		for _, origin := range parts {
			origins = append(origins, strings.TrimSpace(origin))
		}
	} else {
		origins = []string{"https://" + rc.webAuthnRPID}
	}

	return true, origins
}

func resolveDBMmapDisabled(explicitValue, explicitSet, storageUnsafe bool, storageName string) (disabled bool, notice string) {
	if explicitSet {
		if !explicitValue && storageUnsafe {
			return false, fmt.Sprintf(
				"Database directory is on %s storage but DB_MMAP_DISABLED=false was set explicitly; SQLite mmap remains enabled and may SIGBUS",
				storageName,
			)
		}
		return explicitValue, ""
	}

	if storageUnsafe {
		return true, fmt.Sprintf(
			"Database directory is on %s storage; automatically enabling DB_MMAP_DISABLED to avoid SQLite SIGBUS",
			storageName,
		)
	}

	return false, ""
}

// resolveDirectories resolves all directory paths to absolute paths and
// validates required directories. Returns the resolved paths or an error.
func resolveDirectories(rc *rawConfig) (mediaDir, cacheDir, databaseDir string, err error) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("DIRECTORY SETUP")
	logging.Info("------------------------------------------------------------")

	mediaDir, err = filepath.Abs(rc.mediaDir)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to resolve media directory path: %w", err)
	}
	logging.Info("  Media directory (absolute): %s", mediaDir)

	cacheDir, err = filepath.Abs(rc.cacheDir)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to resolve cache directory path: %w", err)
	}
	logging.Info("  Cache directory (absolute): %s", cacheDir)

	databaseDir, err = filepath.Abs(rc.databaseDir)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to resolve database directory path: %w", err)
	}
	logging.Info("  Database directory (absolute): %s", databaseDir)

	// Check/create media directory (warning only)
	if dirErr := ensureDirectory(mediaDir, "media"); dirErr != nil {
		logging.Warn("  Media directory issue: %v", dirErr)
	}

	// Ensure base database directory exists (required)
	if dirErr := ensureDirectory(databaseDir, "database"); dirErr != nil {
		return "", "", "", fmt.Errorf("database directory error: %w", dirErr)
	}

	// Test write access for database (required)
	logging.Debug("  Testing database directory write access...")
	if dirErr := testWriteAccess(databaseDir); dirErr != nil {
		return "", "", "", fmt.Errorf("database directory is not writable (required for database): %w", dirErr)
	}
	logging.Info("  [OK] Database directory is writable")

	return mediaDir, cacheDir, databaseDir, nil
}

// LoadConfig loads and validates configuration from environment variables
func LoadConfig() (*Config, error) {
	printBanner()
	logSystemInfo()

	logging.Info("------------------------------------------------------------")
	logging.Info("CONFIGURATION")
	logging.Info("------------------------------------------------------------")

	rc := loadRawConfig()
	logRawConfig(rc)

	durations := parseDurations(rc)
	webAuthnEnabled, webAuthnOrigins := parseWebAuthnConfig(rc)

	mediaDir, cacheDir, databaseDir, err := resolveDirectories(rc)
	if err != nil {
		return nil, err
	}

	storageUnsafe, storageName := detectUnsafeDBStorage(databaseDir)
	dbMmapDisabled, dbMmapNotice := resolveDBMmapDisabled(
		rc.dbMmapDisabled,
		rc.dbMmapDisabledSet,
		storageUnsafe,
		storageName,
	)
	if dbMmapNotice != "" {
		logging.Warn("  %s", dbMmapNotice)
	}
	if dbMmapDisabled != rc.dbMmapDisabled {
		logging.Info("  Effective DB_MMAP_DISABLED: %v", dbMmapDisabled)
	}

	config := &Config{
		MediaDir:              mediaDir,
		CacheDir:              cacheDir,
		DatabaseDir:           databaseDir,
		Port:                  rc.port,
		MetricsPort:           rc.metricsPort,
		IndexInterval:         durations.indexInterval,
		ThumbnailInterval:     durations.thumbnailInterval,
		ExifTagInterval:       durations.exifTagInterval,
		PollInterval:          durations.pollInterval,
		SessionDuration:       durations.sessionDuration,
		SessionCleanup:        durations.sessionCleanup,
		LogStaticFiles:        rc.logStaticFiles,
		PlaybackDebug:         rc.playbackDebug,
		LogHealthChecks:       rc.logHealthChecks,
		MetricsEnabled:        rc.metricsEnabled,
		DatabasePath:          filepath.Join(databaseDir, "media.db"),
		ThumbnailDir:          filepath.Join(cacheDir, "thumbnails"),
		TranscodeDir:          filepath.Join(cacheDir, "transcoded"),
		TranscoderLogDir:      rc.transcoderLogDir,
		GPUAccel:              rc.gpuAccel,
		DBMmapDisabled:        dbMmapDisabled,
		SlowQueryThresholdMs:  durations.slowQueryThresholdMs,
		WebAuthnEnabled:       webAuthnEnabled,
		WebAuthnRPID:          rc.webAuthnRPID,
		WebAuthnRPDisplayName: rc.webAuthnRPDisplayName,
		WebAuthnRPOrigins:     webAuthnOrigins,
	}

	// Setup optional directories
	config.ThumbnailsEnabled = setupOptionalDir(config.ThumbnailDir, "thumbnails")
	config.TranscodingEnabled = setupOptionalDir(config.TranscodeDir, "transcoding")
	config.ExifTaggingEnabled = getEnvBool("EXIF_TAGGING_ENABLED", true)

	// Summary
	logging.Info("")
	logging.Info("  Feature availability:")
	logging.Info("    Database:     ENABLED (required)")
	logging.Info("    Thumbnails:   %s", enabledString(config.ThumbnailsEnabled))
	logging.Info("    Transcoding:  %s", enabledString(config.TranscodingEnabled))
	logging.Info("    EXIF tagging: %s", enabledString(config.ExifTaggingEnabled))
	logging.Info("    Metrics:      %s", enabledString(config.MetricsEnabled))
	logging.Info("    WebAuthn:     %s", enabledString(config.WebAuthnEnabled))

	return config, nil
}

func setupOptionalDir(path, name string) bool {
	logging.Debug("  Setting up %s directory: %s", name, path)

	if err := os.MkdirAll(path, 0o755); err != nil {
		logging.Warn("    Failed to create %s directory: %v", name, err)
		logging.Warn("    %s will be disabled", name)
		return false
	}

	testFile := filepath.Join(path, ".write-test")
	if err := os.WriteFile(testFile, []byte("test"), 0o644); err != nil {
		logging.Warn("    %s directory is not writable: %v", name, err)
		logging.Warn("    %s will be disabled", name)
		return false
	}
	if err := os.Remove(testFile); err != nil {
		logging.Warn("    failed to remove test file %s: %v", testFile, err)
		// Still return true since write succeeded
	}

	logging.Debug("    [OK] %s directory ready", name)
	return true
}

func enabledString(enabled bool) string {
	if enabled {
		return "ENABLED"
	}
	return "DISABLED"
}

// LogDatabaseInit logs database initialization and diagnostics
func LogDatabaseInit(duration time.Duration, dbInfo *database.Info) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("DATABASE INITIALIZATION")
	logging.Info("------------------------------------------------------------")
	logging.Info("  [OK] Database initialized in %v", duration)
	if dbInfo != nil {
		logging.Info("    Database path: %s", dbInfo.Path)
		if dbInfo.PermissionWarning != "" {
			logging.Warn("    Database permission diagnostics: %s", dbInfo.PermissionWarning)
		}
		logging.Info("    SQLite version: %s", dbInfo.SQLiteVersion)
		if dbInfo.MmapWarning != "" {
			logging.Warn("    %s", dbInfo.MmapWarning)
		}
		logging.Info("    %s", dbInfo.MmapStatus)
	}
}

// LogTranscoderInit logs transcoder initialization and checks FFmpeg
func LogTranscoderInit(enabled bool) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("TRANSCODER INITIALIZATION")
	logging.Info("------------------------------------------------------------")

	if !enabled {
		logging.Warn("  Transcoding disabled (cache directory not writable)")
		logging.Warn("  Videos requiring transcoding will not play")
		return
	}

	if err := checkFFmpeg(); err != nil {
		logging.Warn("  FFmpeg check failed: %v", err)
		logging.Warn("  Video transcoding may not work correctly")
	} else {
		logging.Info("  [OK] FFmpeg is available")
	}
}

// LogThumbnailInit logs thumbnail generator initialization
func LogThumbnailInit(enabled bool) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("THUMBNAIL GENERATOR INITIALIZATION")
	logging.Info("------------------------------------------------------------")

	if !enabled {
		logging.Warn("  Thumbnails disabled (cache directory not writable)")
		logging.Warn("  Default icons will be shown instead")
		return
	}

	logging.Info("  Initializing thumbnail generator...")
	logging.Info("  libvips will be initialized for memory-efficient image processing")
}

// LogAutoTaggerInit logs auto-tagger initialization and required metadata tools.
func LogAutoTaggerInit(enabled bool, interval time.Duration) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("AUTO-TAGGER INITIALIZATION")
	logging.Info("------------------------------------------------------------")

	if !enabled {
		logging.Info("  EXIF auto-tagging disabled")
		return
	}

	logging.Info("  Auto-tag interval: %v", interval)

	if err := checkExiftool(); err != nil {
		logging.Warn("  exiftool check failed: %v", err)
		logging.Warn("  Still-image metadata extraction will fall back to ffprobe only")
	} else {
		logging.Info("  [OK] exiftool is available")
	}

	if err := checkFFprobe(); err != nil {
		logging.Warn("  ffprobe check failed: %v", err)
		logging.Warn("  Video metadata extraction will fail and still-image fallback will be unavailable")
	} else {
		logging.Info("  [OK] ffprobe is available")
	}
}

// LogAutoTaggerStarted logs successful auto-tagger startup.
func LogAutoTaggerStarted() {
	logging.Info("  [OK] EXIF auto-tagger started")
}

// LogIndexerInit logs indexer initialization
func LogIndexerInit(indexInterval, pollInterval time.Duration) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("INDEXER INITIALIZATION")
	logging.Info("------------------------------------------------------------")
	logging.Info("  Index interval: %v", indexInterval)
	logging.Info("  Poll interval:  %v", pollInterval)
	logging.Info("  Starting indexer...")
}

// LogIndexerStarted logs successful indexer start
func LogIndexerStarted() {
	logging.Info("  [OK] Indexer started")
}

// GetRoutes extracts all registered routes from a mux.Router
func GetRoutes(router *mux.Router) ([]RouteInfo, error) {
	var routes []RouteInfo

	err := router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		pathTemplate, err := route.GetPathTemplate()
		if err != nil {
			return err
		}

		methods, err := route.GetMethods()
		if err != nil {
			// Route might not have methods specified (e.g., static file server)
			methods = []string{"*"}
		}

		name := route.GetName()

		for _, method := range methods {
			routes = append(routes, RouteInfo{
				Method: method,
				Path:   pathTemplate,
				Name:   name,
			})
		}

		return nil
	})

	return routes, err
}

// LogHTTPRoutes logs all registered HTTP routes dynamically
func LogHTTPRoutes(router *mux.Router, logStaticFiles, logHealthChecks bool) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("HTTP SERVER SETUP")
	logging.Info("------------------------------------------------------------")

	if logging.IsDebugEnabled() {
		routes, err := GetRoutes(router)
		if err != nil {
			logging.Warn("error walking routes: %v", err)
		}

		logging.Debug("  Registered routes (%d total):", len(routes))
		logging.Debug("")

		// Group routes by prefix for cleaner output
		groups := make(map[string][]RouteInfo)
		for _, route := range routes {
			prefix := getRouteGroup(route.Path)
			groups[prefix] = append(groups[prefix], route)
		}

		// Sort group keys
		groupKeys := make([]string, 0, len(groups))
		for k := range groups {
			groupKeys = append(groupKeys, k)
		}
		sort.Strings(groupKeys)

		// Print routes by group
		for _, group := range groupKeys {
			groupRoutes := groups[group]
			if group != "" {
				logging.Debug("  [%s]", group)
			} else {
				logging.Debug("  [root]")
			}

			for _, route := range groupRoutes {
				methodPadded := fmt.Sprintf("%-6s", route.Method)
				logging.Debug("    %s %s", methodPadded, route.Path)
			}
			logging.Debug("")
		}
	}

	logging.Info("  HTTP logging enabled")
	if logStaticFiles {
		logging.Info("    Static file logging: ON")
	} else {
		logging.Info("    Static file logging: OFF (set LOG_STATIC_FILES=true to enable)")
	}
	if logHealthChecks {
		logging.Info("    Health check logging: ON")
	} else {
		logging.Info("    Health check logging: OFF (set LOG_HEALTH_CHECKS=true to enable)")
	}
}

// getRouteGroup extracts a group name from a route path
func getRouteGroup(path string) string {
	// Remove leading slash
	path = strings.TrimPrefix(path, "/")

	// Get first segment
	parts := strings.SplitN(path, "/", 2)
	if len(parts) == 0 {
		return ""
	}

	first := parts[0]

	// Special handling for API routes
	if first == "api" && len(parts) > 1 {
		subParts := strings.SplitN(parts[1], "/", 2)
		return "api/" + subParts[0]
	}

	return first
}

// ServerConfig holds configuration for the server startup log
type ServerConfig struct {
	Port            string
	MetricsPort     string
	MetricsEnabled  bool
	StartupDuration time.Duration
}

// LogServerStarted logs successful server start with all endpoint information
func LogServerStarted(config ServerConfig) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("SERVER STARTED")
	logging.Info("------------------------------------------------------------")
	logging.Info("  Startup time:    %v", config.StartupDuration)
	logging.Info("")
	logging.Info("  Endpoints:")
	logging.Info("    Application:   http://0.0.0.0:%s", config.Port)
	if config.MetricsEnabled {
		logging.Info("    Metrics:       http://0.0.0.0:%s/metrics", config.MetricsPort)
	} else {
		logging.Info("    Metrics:       DISABLED")
	}
	logging.Info("")
	logging.Info("  Local access:")
	logging.Info("    Application:   http://localhost:%s", config.Port)
	if config.MetricsEnabled {
		logging.Info("    Metrics:       http://localhost:%s/metrics", config.MetricsPort)
	}
	logging.Info("")
	logging.Info("  Press Ctrl+C to stop the server")
	logging.Info("------------------------------------------------------------")
	logging.Info("")
}

// LogShutdownInitiated logs shutdown start
func LogShutdownInitiated(signal string) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("SHUTDOWN INITIATED (received %s)", signal)
	logging.Info("------------------------------------------------------------")
}

// LogShutdownStep logs a shutdown step
func LogShutdownStep(step string) {
	logging.Debug("  %s...", step)
}

// LogShutdownStepComplete logs a completed shutdown step
func LogShutdownStepComplete(step string) {
	logging.Info("  [OK] %s", step)
}

// LogShutdownComplete logs shutdown completion
func LogShutdownComplete() {
	logging.Info("  [OK] Shutdown complete")
}

// LogFatal logs a fatal error and exits
func LogFatal(format string, args ...interface{}) {
	logging.Fatal(format, args...)
}

// Helper functions

func printBanner() {
	banner := `
------------------------------------------------------------
    __  ___         ___         _    ___
   /  |/  /__  ____/ (_)___ _  | |  / (_)__ _      _____  ___
  / /|_/ / _ \/ __  / / __ '/  | | / / / _ \ | /| / / _ \/ __|
 / /  / /  __/ /_/ / / /_/ /   | |/ / /  __/ |/ |/ /  __/ |
/_/  /_/\___/\__,_/_/\__,_/    |___/_/\___/|__/|__/\___/|_|

------------------------------------------------------------`
	fmt.Println(banner)
	logging.Info("  Version:    %s", Version)
	logging.Info("  Commit:     %s", Commit)
	logging.Info("  Build Time: %s", BuildTime)
	logging.Info("  Started:    %s", time.Now().Format(time.RFC1123))
	logging.Info("")
}

func logSystemInfo() {
	logging.Info("------------------------------------------------------------")
	logging.Info("SYSTEM INFORMATION")
	logging.Info("------------------------------------------------------------")
	logging.Info("  Go version:      %s", runtime.Version())
	logging.Info("  OS/Arch:         %s/%s", runtime.GOOS, runtime.GOARCH)
	logging.Info("  CPUs available:  %d", runtime.NumCPU())
	logging.Info("  GOMAXPROCS:      %d", runtime.GOMAXPROCS(0))

	if runtime.GOMAXPROCS(0) < runtime.NumCPU() {
		logging.Info("  (Container CPU limit detected)")
	}

	if logging.IsDebugEnabled() {
		logging.Debug("  Goroutines:      %d", runtime.NumGoroutine())

		if wd, err := os.Getwd(); err == nil {
			logging.Debug("  Working dir:     %s", wd)
		}

		if hostname, err := os.Hostname(); err == nil {
			logging.Debug("  Hostname:        %s", hostname)
		}
	}

	logging.Info("")
}

func ensureDirectory(path, name string) error {
	logging.Debug("  Checking %s directory: %s", name, path)

	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		logging.Debug("    Directory does not exist, creating...")
		if err := os.MkdirAll(path, 0o755); err != nil {
			return fmt.Errorf("failed to create directory: %w", err)
		}
		logging.Debug("    [OK] Created directory: %s", path)
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to stat directory: %w", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("path exists but is not a directory")
	}

	logging.Debug("    [OK] Directory exists")

	if name == "media" && logging.IsDebugEnabled() {
		entries, err := os.ReadDir(path)
		if err == nil {
			fileCount := 0
			dirCount := 0
			for _, e := range entries {
				if e.IsDir() {
					dirCount++
				} else {
					fileCount++
				}
			}
			logging.Debug("    Contents: %d files, %d directories (top level)", fileCount, dirCount)
		}
	}

	return nil
}

func testWriteAccess(dir string) error {
	testFile := filepath.Join(dir, ".write-test")
	if err := os.WriteFile(testFile, []byte("test"), 0o644); err != nil {
		return err
	}
	if err := os.Remove(testFile); err != nil {
		logging.Warn("failed to remove write test file %s: %v", testFile, err)
		// Don't return error since write access was confirmed
	}
	return nil
}

func checkFFmpeg() error {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("ffmpeg not found in PATH")
	}
	logging.Debug("  ffmpeg path: %s", path)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffmpeg", "-version")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("failed to get ffmpeg version: %w", err)
	}

	logToolVersionLine("ffmpeg", output)
	return nil
}

func checkFFprobe() error {
	path, err := exec.LookPath("ffprobe")
	if err != nil {
		return fmt.Errorf("ffprobe not found in PATH")
	}
	logging.Debug("  ffprobe path: %s", path)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffprobe", "-version")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("failed to get ffprobe version: %w", err)
	}

	logToolVersionLine("ffprobe", output)
	return nil
}

func checkExiftool() error {
	path, err := exec.LookPath("exiftool")
	if err != nil {
		return fmt.Errorf("exiftool not found in PATH")
	}
	logging.Debug("  exiftool path: %s", path)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "exiftool", "-ver")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("failed to get exiftool version: %w", err)
	}

	logToolVersionLine("exiftool", output)
	return nil
}

func logToolVersionLine(tool string, output []byte) {
	lines := strings.Split(string(output), "\n")
	if len(lines) > 0 {
		logging.Debug("  %s version: %s", tool, strings.TrimSpace(lines[0]))
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		logging.Warn("Invalid boolean value for %s: %q, using default: %v", key, value, defaultValue)
		return defaultValue
	}
	return parsed
}

func getEnvBoolWithSet(key string, defaultValue bool) (parsedValue, explicitlySet bool) {
	envValue, exists := os.LookupEnv(key)
	if !exists || envValue == "" {
		return defaultValue, false
	}

	parsed, err := strconv.ParseBool(envValue)
	if err != nil {
		logging.Warn("Invalid boolean value for %s: %q, using default: %v", key, envValue, defaultValue)
		return defaultValue, false
	}

	return parsed, true
}

// LogMemoryConfig logs the memory configuration
func LogMemoryConfig(memConfig MemoryConfig) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("MEMORY CONFIGURATION")
	logging.Info("------------------------------------------------------------")

	if !memConfig.Configured {
		logging.Info("  GOMEMLIMIT:          not configured")
		logging.Info("  (Set MEMORY_LIMIT or GOMEMLIMIT to enable memory limits)")
		return
	}

	switch memConfig.Source {
	case "GOMEMLIMIT":
		logging.Info("  Source:              GOMEMLIMIT environment variable")
		logging.Info("  GOMEMLIMIT:          %s", formatBytesStartup(memConfig.GoMemLimit))
	case memoryLimitSource:
		logging.Info("  Source:              MEMORY_LIMIT (Kubernetes Downward API)")
		logging.Info("  Container Limit:     %s", formatBytesStartup(memConfig.ContainerLimit))
		logging.Info("  Memory Ratio:        %.1f%%", memConfig.Ratio*100)
		logging.Info("  GOMEMLIMIT:          %s", formatBytesStartup(memConfig.GoMemLimit))
		logging.Info("  Reserved for OS/FFmpeg: %s", formatBytesStartup(memConfig.ContainerLimit-memConfig.GoMemLimit))
	}
}

// MemoryConfig holds memory configuration for logging
type MemoryConfig struct {
	Configured     bool
	Source         string
	ContainerLimit int64
	GoMemLimit     int64
	Ratio          float64
}

const memoryLimitSource = "MEMORY_LIMIT"

// formatBytesStartup formats bytes into human-readable string
func formatBytesStartup(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

// LogWebAuthnInit logs WebAuthn initialization status
func LogWebAuthnInit(enabled bool, rpID string) {
	logging.Info("")
	logging.Info("------------------------------------------------------------")
	logging.Info("WEBAUTHN INITIALIZATION")
	logging.Info("------------------------------------------------------------")

	if !enabled {
		logging.Info("  WebAuthn/Passkeys: DISABLED")
		logging.Info("  (Set WEBAUTHN_RP_ID to enable passkey authentication)")
		return
	}

	logging.Info("  Relying Party ID:   %s", rpID)
	logging.Info("  Initializing WebAuthn...")
}

// LogWebAuthnInitComplete logs successful WebAuthn initialization
func LogWebAuthnInitComplete(credentialCount int) {
	logging.Info("  [OK] WebAuthn initialized")
	if credentialCount > 0 {
		logging.Info("  Registered passkeys: %d", credentialCount)
	} else {
		logging.Info("  No passkeys registered yet")
	}
}

// LogWebAuthnInitError logs WebAuthn initialization failure
func LogWebAuthnInitError(err error) {
	logging.Warn("  WebAuthn initialization failed: %v", err)
	logging.Warn("  Passkey authentication will be unavailable")
}

// LogWebAuthnRegistration logs a new passkey registration
func LogWebAuthnRegistration(name string) {
	logging.Info("New passkey registered: %s", name)
}

// LogWebAuthnLogin logs a successful passkey authentication
func LogWebAuthnLogin() {
	logging.Info("User authenticated via passkey")
}

// LogWebAuthnLoginFailure logs a failed passkey authentication attempt
func LogWebAuthnLoginFailure(reason string) {
	logging.Warn("Passkey authentication failed: %s", reason)
}
