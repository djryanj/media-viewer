package handlers

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"media-viewer/internal/logging"
)

// Tools for investigating playback problems, all off unless PLAYBACK_DEBUG is
// true. With it on:
//   - the video player shows playback statistics and reports them here
//   - each stream request logs the byte range it asked for
//   - PLAYBACK_DEBUG_THROTTLE_MBPS (megabytes a second, shared by all stream
//     responses) and PLAYBACK_DEBUG_LATENCY_MS imitate a slow path to the media

// maxReportLength bounds what a player report can add to the log.
const maxReportLength = 1000

// throttle paces all slowed responses as if they shared one link.
var throttle struct {
	sync.Mutex
	next time.Time
}

type throttledWriter struct {
	http.ResponseWriter
	bytesPerSecond float64
}

func (t throttledWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		n := min(len(p), 64<<10)
		throttle.Lock()
		if now := time.Now(); throttle.next.Before(now) {
			throttle.next = now
		}
		throttle.next = throttle.next.Add(time.Duration(float64(n) / t.bytesPerSecond * float64(time.Second)))
		until := throttle.next
		throttle.Unlock()
		time.Sleep(time.Until(until))

		m, err := t.ResponseWriter.Write(p[:n])
		written += m
		if err != nil {
			return written, err
		}
		p = p[n:]
	}
	return written, nil
}

// ReportPlayback logs what a player says about how playback is going.
func (h *Handlers) ReportPlayback(w http.ResponseWriter, r *http.Request) {
	if !h.playbackDebug {
		http.NotFound(w, r)
		return
	}
	// The query stays URL-encoded, so it cannot forge further log lines.
	report := r.URL.RawQuery
	report = report[:min(len(report), maxReportLength)]
	report = strings.NewReplacer("\n", "", "\r", "").Replace(report)
	logging.Info("Playback report: %s", report) //nolint:gosec // G706: line breaks removed above
	w.WriteHeader(http.StatusNoContent)
}

// debugStream applies the playback debugging tools to a stream response.
func (h *Handlers) debugStream(w http.ResponseWriter, r *http.Request) http.ResponseWriter {
	if !h.playbackDebug {
		return w
	}
	logging.Info("Stream request: path=%q range=%q", r.URL.Path, r.Header.Get("Range")) //nolint:gosec // G706: %q escapes control characters
	if ms, err := strconv.Atoi(os.Getenv("PLAYBACK_DEBUG_LATENCY_MS")); err == nil {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
	if mb, err := strconv.ParseFloat(os.Getenv("PLAYBACK_DEBUG_THROTTLE_MBPS"), 64); err == nil && mb > 0 {
		return throttledWriter{w, mb * 1e6}
	}
	return w
}
