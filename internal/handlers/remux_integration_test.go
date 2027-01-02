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

// The direct URL serves the original whatever its layout: the player asks for
// the segmented stream instead, and preloading must not start any work.
func TestStreamVideo_ServesBadlyInterleavedOriginal(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	mediaDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(mediaDir, "a.mp4"), []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Stand-ins that report a badly interleaved file and record any copying.
	bin := t.TempDir()
	ran := filepath.Join(bin, "ran")
	scripts := map[string]string{
		"ffprobe": `#!/bin/sh
case "$*" in
*v:0*) echo "30.0,100000" ;;
*a:0*) echo "30.0,1" ;;
*) echo '{"streams":[{"codec_name":"h264","width":640,"height":360}],"format":{"duration":"60.0"}}' ;;
esac
`,
		"ffmpeg": "#!/bin/sh\ntouch " + ran + "\nexit 1\n",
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
	if _, err := os.Stat(ran); err == nil {
		t.Error("ffmpeg was run")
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
