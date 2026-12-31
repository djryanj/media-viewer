package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorilla/mux"
)

func createSession(t *testing.T, h *Handlers, body string) (status int, id string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/hls/session", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()
	h.CreateHLSSession(w, req)

	var resp map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp["sessionId"]
}

func setupLiteTest(t *testing.T) *Handlers {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	h, mediaDir, _ := setupHLSIntegrationTest(t)
	if err := os.WriteFile(filepath.Join(mediaDir, "test.mkv"), []byte("data"), 0o600); err != nil {
		t.Fatalf("create video file: %v", err)
	}
	binDir := t.TempDir()
	writeMockFFProbe(t, binDir)
	writeMockFFMpegHLS(t, binDir)
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	return h
}

func TestCreateHLSSession_LiteQualityIsItsOwnSession(t *testing.T) {
	h := setupLiteTest(t)

	_, normal := createSession(t, h, `{"path":"test.mkv"}`)
	status, lite := createSession(t, h, `{"path":"test.mkv","quality":"lite"}`)

	if status != http.StatusOK || lite == "" {
		t.Fatalf("lite session: status %d, id %q", status, lite)
	}
	if lite == normal {
		t.Error("lite and normal requests returned the same session")
	}
}

func TestCreateHLSSession_UnknownQualityRejected(t *testing.T) {
	h := setupLiteTest(t)

	if status, _ := createSession(t, h, `{"path":"test.mkv","quality":"potato"}`); status != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", status)
	}
}

func TestStopHLSSession_NoContentEvenIfUnknown(t *testing.T) {
	h := setupLiteTest(t)
	_, id := createSession(t, h, `{"path":"test.mkv","quality":"lite"}`)

	for _, sessionID := range []string{id, "0000000000000000"} {
		req := httptest.NewRequest(http.MethodDelete, "/api/hls/"+sessionID, http.NoBody)
		req = mux.SetURLVars(req, map[string]string{"sessionId": sessionID})
		w := httptest.NewRecorder()
		h.StopHLSSession(w, req)
		if w.Code != http.StatusNoContent {
			t.Errorf("DELETE %s: status = %d, want 204", sessionID, w.Code)
		}
	}
}
