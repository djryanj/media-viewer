package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReportPlayback(t *testing.T) {
	for enabled, want := range map[bool]int{false: http.StatusNotFound, true: http.StatusNoContent} {
		h := &Handlers{playbackDebug: enabled}
		w := httptest.NewRecorder()
		h.ReportPlayback(w, httptest.NewRequest(http.MethodGet, "/api/playback-debug?ev=tick", http.NoBody))
		if w.Code != want {
			t.Errorf("enabled=%v: status = %d, want %d", enabled, w.Code, want)
		}
	}
}

func TestDebugStream_Throttle(t *testing.T) {
	t.Setenv("PLAYBACK_DEBUG_THROTTLE_MBPS", "1")

	for enabled, slowed := range map[bool]bool{false: false, true: true} {
		h := &Handlers{playbackDebug: enabled}
		w := h.debugStream(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/stream/a.mp4", http.NoBody))

		start := time.Now()
		if n, err := w.Write(make([]byte, 200_000)); n != 200_000 || err != nil {
			t.Fatalf("write: %d, %v", n, err)
		}
		if got := time.Since(start) > 150*time.Millisecond; got != slowed {
			t.Errorf("enabled=%v: slowed = %v, want %v", enabled, got, slowed)
		}
	}
}
