package transcoder

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// createInterleaveVideo writes a 60 s MP4. When bad, the audio for time T is
// stored beside the video for time T/10, so the two drift apart. FFmpeg always
// interleaves by timestamp, so the audio is muxed with its timestamps shrunk
// tenfold and its track's time scale is then reduced to match.
func createInterleaveVideo(ctx context.Context, t *testing.T, path string, bad bool) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	args := []string{"-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=duration=60:size=640x360:rate=30"}
	if bad {
		args = append(args, "-itsscale", "0.1")
	}
	args = append(args,
		"-f", "lavfi", "-i", "sine=duration=60:sample_rate=44100",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "30", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "64k",
		// An edit list would cut the audio off at its shrunken length.
		"-use_editlist", "0", path)
	if out, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("create video: %v\n%s", err, out)
	}
	if !bad {
		return
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The second mdhd box is the audio track's; its time scale follows the
	// version, flags and two timestamps.
	offset := bytes.LastIndex(data, []byte("mdhd")) + 16
	binary.BigEndian.PutUint32(data[offset:], binary.BigEndian.Uint32(data[offset:])/10)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGetVideoInfo_NeedsRemux(t *testing.T) {
	trans := New(t.TempDir(), "", true, "none")

	for name, bad := range map[string]bool{"well interleaved": false, "badly interleaved": true} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "video.mp4")
			createInterleaveVideo(context.Background(), t, path, bad)

			info, err := trans.GetVideoInfo(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			if info.NeedsRemux != bad {
				t.Errorf("NeedsRemux = %v, want %v", info.NeedsRemux, bad)
			}
		})
	}
}

// Only H.264 can be carried unchanged in the segmented stream.
func TestGetVideoInfo_NeedsRemuxOnlyForH264(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	bin := t.TempDir()
	script := `#!/bin/sh
case "$*" in
*v:0*) echo "30.0,100000" ;;
*a:0*) echo "30.0,1" ;;
*) echo '{"streams":[{"codec_name":"vp9","width":640,"height":360}],"format":{"duration":"60.0"}}' ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "ffprobe"), []byte(script), 0o700); err != nil { //nolint:gosec // must be executable
		t.Fatal(err)
	}
	patchPATH(t, bin)
	path := filepath.Join(t.TempDir(), "a.mp4")
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := New(t.TempDir(), "", true, "none").GetVideoInfo(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if info.NeedsRemux {
		t.Error("NeedsRemux set for a VP9 file")
	}
}
