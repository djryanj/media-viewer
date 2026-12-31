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

func TestRemuxToCache(t *testing.T) {
	ctx := context.Background()
	trans := New(t.TempDir(), "", true, "none")

	remux := func() string {
		path := filepath.Join(t.TempDir(), "same-name.mp4")
		createInterleaveVideo(ctx, t, path, true)
		info, err := trans.GetVideoInfo(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		cached, err := trans.GetOrStartTranscodeAndWait(ctx, path, 0, info)
		if err != nil {
			t.Fatal(err)
		}
		return cached
	}

	first, second := remux(), remux()
	if first == second {
		t.Error("files with the same name share a cache entry")
	}
	info, err := trans.GetVideoInfo(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if info.NeedsRemux {
		t.Error("the repackaged file is still badly interleaved")
	}
}

func TestRemuxProgress(t *testing.T) {
	trans := New(t.TempDir(), "", true, "none")
	source := filepath.Join(t.TempDir(), "a.mp4")
	if err := os.WriteFile(source, make([]byte, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	cached := filepath.Join(trans.cacheDir, cacheKey(source, 0, &VideoInfo{NeedsRemux: true}))

	check := func(when string, want int) {
		t.Helper()
		if got := trans.RemuxProgress(source); got != want {
			t.Errorf("%s: progress = %d, want %d", when, got, want)
		}
	}
	write := func(path string, size int) {
		t.Helper()
		if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	check("not started", 0)
	write(cached+".tmp", 250)
	check("a quarter written", 25)
	// Moving the index to the front takes a while after the data is written.
	write(cached+".tmp", 1010)
	check("finishing", 99)
	if err := os.Rename(cached+".tmp", cached); err != nil {
		t.Fatal(err)
	}
	check("done", 100)
}
