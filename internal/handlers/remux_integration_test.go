package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/mux"

	"media-viewer/internal/transcoder"
)

// A file that needs repackaging but cannot be repackaged still plays.
func TestStreamVideo_ServesOriginalWhenRemuxFails(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	mediaDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(mediaDir, "a.mp4"), []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Stand-ins that report a badly interleaved file and then fail to copy it.
	bin := t.TempDir()
	scripts := map[string]string{
		"ffprobe": `#!/bin/sh
case "$*" in
*v:0*) echo "30.0,100000" ;;
*a:0*) echo "30.0,1" ;;
*) echo '{"streams":[{"codec_name":"h264","width":640,"height":360}],"format":{"duration":"60.0","bit_rate":"1000"}}' ;;
esac
`,
		"ffmpeg": "#!/bin/sh\nexit 1\n",
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil { //nolint:gosec // must be executable
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	// The reported positions are far apart only relative to a tiny file.
	h := &Handlers{mediaDir: mediaDir, transcoder: transcoder.New(t.TempDir(), "", true, "none")}

	req := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/api/stream/a.mp4", http.NoBody), map[string]string{"path": "a.mp4"})
	w := httptest.NewRecorder()
	h.StreamVideo(w, req)

	if w.Code != http.StatusOK || w.Body.String() != "original" {
		t.Errorf("status %d, body %q; want 200 and the original", w.Code, w.Body.String())
	}
}

func TestGetStreamProgress(t *testing.T) {
	mediaDir := t.TempDir()
	h := &Handlers{mediaDir: mediaDir, transcoder: transcoder.New(t.TempDir(), "", true, "none")}

	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"a.mp4":            {http.StatusOK, `{"percent":0}`},
		"../../etc/passwd": {http.StatusBadRequest, "Invalid path"},
	} {
		req := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/api/stream-progress/x", http.NoBody), map[string]string{"path": path})
		w := httptest.NewRecorder()
		h.GetStreamProgress(w, req)

		if got := strings.TrimSpace(w.Body.String()); w.Code != want.status || got != want.body {
			t.Errorf("%s: status %d, body %q; want %d, %q", path, w.Code, got, want.status, want.body)
		}
	}
}

func TestGetStreamInfo_PlaybackDebugFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	mediaDir := t.TempDir()
	bin := t.TempDir()
	writeMockFFProbe(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(mediaDir, "a.mkv"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, enabled := range []bool{false, true} {
		h := &Handlers{mediaDir: mediaDir, transcoder: transcoder.New(t.TempDir(), "", true, "none"), playbackDebug: enabled}
		req := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/api/stream-info/a.mkv", http.NoBody), map[string]string{"path": "a.mkv"})
		w := httptest.NewRecorder()
		h.GetStreamInfo(w, req)

		body := w.Body.String()
		if !strings.Contains(body, `"needsTranscode"`) || strings.Contains(body, `"playbackDebug":true`) != enabled {
			t.Errorf("enabled=%v: body = %s", enabled, body)
		}
	}
}
