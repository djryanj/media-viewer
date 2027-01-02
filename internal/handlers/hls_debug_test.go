package handlers

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gorilla/mux"
)

func TestGetHLSSegment_LogsTimingWhenDebugging(t *testing.T) {
	h := setupLiteTest(t)
	_, id := createSession(t, h, `{"path":"test.mkv"}`)

	for _, enabled := range []bool{false, true} {
		h.playbackDebug = enabled
		var logged bytes.Buffer
		log.SetOutput(&logged)

		req := httptest.NewRequest(http.MethodGet, "/api/hls/"+id+"/seg0.ts", http.NoBody)
		req = mux.SetURLVars(req, map[string]string{"sessionId": id, "index": "0"})
		w := httptest.NewRecorder()
		h.GetHLSSegment(w, req)
		log.SetOutput(os.Stderr)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
		line := logged.String()
		got := strings.Contains(line, "Segment 0: ready after") && strings.Contains(line, "sent in")
		if got != enabled {
			t.Errorf("enabled=%v: log = %q", enabled, line)
		}
	}
}
