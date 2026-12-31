package transcoder

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// probedKeyframes reads the keyframe times the slow way, packet by packet.
func probedKeyframes(ctx context.Context, t *testing.T, path string) []float64 {
	t.Helper()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	var times []float64
	for _, line := range strings.Fields(string(out)) {
		if pts, flags, _ := strings.Cut(line, ","); strings.HasPrefix(flags, "K") {
			value, err := strconv.ParseFloat(pts, 64)
			if err != nil {
				t.Fatal(err)
			}
			times = append(times, value)
		}
	}
	return times
}

func TestKeyframeTimes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	ctx := context.Background()

	for name, args := range map[string][]string{
		"index at the end, b-frames":  {"-bf", "3"},
		"index at the start":          {"-movflags", "+faststart"},
		"no edit list":                {"-bf", "3", "-use_editlist", "0"},
		"uneven spacing, 29.97 fps":   {"-r", "30000/1001", "-force_key_frames", "0,1.5,7,8"},
		"every frame a keyframe":      {"-g", "1"},
		"with audio before the video": {"-map", "1:a", "-map", "0:v"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "v.mp4")
			cmd := []string{"-v", "error", "-y",
				"-f", "lavfi", "-i", "testsrc2=duration=10:size=320x240:rate=30",
				"-f", "lavfi", "-i", "sine=duration=10",
				"-c:v", "libx264", "-preset", "veryfast", "-g", "45", "-pix_fmt", "yuv420p", "-c:a", "aac"}
			cmd = append(append(cmd, args...), path)
			if out, err := exec.CommandContext(ctx, "ffmpeg", cmd...).CombinedOutput(); err != nil {
				t.Fatalf("create video: %v\n%s", err, out)
			}

			got, err := keyframeTimes(path)
			if err != nil {
				t.Fatal(err)
			}
			want := probedKeyframes(ctx, t, path)
			if len(got) != len(want) {
				t.Fatalf("%d keyframes, want %d: %v vs %v", len(got), len(want), got, want)
			}
			for i := range want {
				if math.Abs(got[i]-want[i]) > 0.001 {
					t.Errorf("keyframe %d at %v, want %v", i, got[i], want[i])
				}
			}
		})
	}
}

func TestKeyframeTimes_NotAnMP4(t *testing.T) {
	for name, content := range map[string]string{
		"text":      "not a video",
		"empty":     "",
		"huge size": "\x7f\xff\xff\xffmoov",
		"zero size": "\x00\x00\x00\x00mdat",
		"tiny size": "\x00\x00\x00\x02moov",
	} {
		path := filepath.Join(t.TempDir(), "v.mp4")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if times, err := keyframeTimes(path); err == nil {
			t.Errorf("%s: got %v, want an error", name, times)
		}
	}
}
