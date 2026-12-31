package transcoder

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeSeekableMockFFMpeg puts a mock ffmpeg in binDir that appends its
// arguments to argsLog, writes three segments from -start_number, and then
// stays alive like an encoder that is still working.
func writeSeekableMockFFMpeg(t *testing.T, binDir, argsLog string) {
	t.Helper()

	script := `#!/bin/sh
echo "$*" >> "` + argsLog + `"
start=0
prev=""
pattern=""
for arg in "$@"; do
    [ "$prev" = "-start_number" ] && start=$arg
    [ "$prev" = "-hls_segment_filename" ] && pattern=$arg
    prev=$arg
done
dir=$(dirname "$pattern")
for i in 0 1 2; do
    printf 'TS\n' > "$dir/seg$((start + i)).ts"
done
exec sleep 30
`
	if err := os.WriteFile(filepath.Join(binDir, "ffmpeg"), []byte(script), 0o755); err != nil {
		t.Fatalf("write mock ffmpeg: %v", err)
	}
}

func setupVOD(t *testing.T) (trans *Transcoder, src, argsLog string) {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping integration test")
	}

	tmpDir, binDir := t.TempDir(), t.TempDir()
	argsLog = filepath.Join(binDir, "args.log")
	writeSeekableMockFFMpeg(t, binDir, argsLog)
	patchPATH(t, binDir)

	src = filepath.Join(tmpDir, "video.mp4")
	if err := os.WriteFile(src, []byte("data"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}
	trans = New(t.TempDir(), "", true, "none")
	t.Cleanup(trans.Cleanup)
	return trans, src, argsLog
}

func ffmpegRuns(t *testing.T, argsLog string) []string {
	t.Helper()
	data, err := os.ReadFile(argsLog)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func segment(t *testing.T, s *HLSSession, index int) {
	t.Helper()
	if _, err := s.WaitForSegment(context.Background(), index, 5*time.Second); err != nil {
		t.Fatalf("segment %d: %v", index, err)
	}
}

var h264Info = VideoInfo{Codec: "h264", Width: 1080, Height: 1920, Duration: 601, BitRate: 20_000_000}

func TestGetVideoInfo_ReportsContainerBitRate(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	binDir := t.TempDir()
	script := "#!/bin/sh\n" +
		`printf '{"streams":[{"codec_name":"h264","width":640,"height":480,"bit_rate":"111"}],"format":{"duration":"10.0","bit_rate":"17000000"}}\n'` + "\n"
	if err := os.WriteFile(filepath.Join(binDir, "ffprobe"), []byte(script), 0o755); err != nil {
		t.Fatalf("write mock ffprobe: %v", err)
	}
	patchPATH(t, binDir)

	info, err := New(t.TempDir(), "", true, "none").GetVideoInfo(context.Background(), "/x/video.mp4")
	if err != nil {
		t.Fatalf("GetVideoInfo: %v", err)
	}
	if info.BitRate != 17_000_000 {
		t.Errorf("BitRate = %d, want 17000000", info.BitRate)
	}
}

func TestLiteHLSSession_ReencodesCappedAt720p(t *testing.T) {
	trans, src, argsLog := setupVOD(t)
	info := h264Info

	lite, err := trans.GetOrCreateLiteHLSSession(context.Background(), src, 0, &info)
	if err != nil {
		t.Fatalf("lite session: %v", err)
	}
	segment(t, lite, 0)

	args := ffmpegRuns(t, argsLog)[0]
	for _, want := range []string{"-c:v libx264", "-maxrate 4M", "-bufsize 8M", "scale=720:-2", "temp_file"} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q: %s", want, args)
		}
	}
	if lite.ID == hlsSessionKey(src, 0) {
		t.Error("lite session must not share the normal session's ID")
	}
}

func TestReencodedHLSSession_PublishesWholePlaylist(t *testing.T) {
	trans, src, _ := setupVOD(t)
	info := h264Info

	s, err := trans.GetOrCreateLiteHLSSession(context.Background(), src, 0, &info)
	if err != nil {
		t.Fatalf("session: %v", err)
	}

	data, err := os.ReadFile(s.PlaylistPath())
	if err != nil {
		t.Fatalf("playlist must exist as soon as the session does: %v", err)
	}
	playlist := string(data)
	if got := strings.Count(playlist, "#EXTINF:"); got != 301 {
		t.Errorf("segments = %d, want 301", got)
	}
	for _, want := range []string{"#EXT-X-PLAYLIST-TYPE:VOD", "#EXTINF:1.000000,\nseg300.ts", "#EXT-X-ENDLIST"} {
		if !strings.Contains(playlist, want) {
			t.Errorf("playlist missing %q", want)
		}
	}
}

func TestReencodedHLSSession_SeekRestartsEncoderThere(t *testing.T) {
	trans, src, argsLog := setupVOD(t)
	info := h264Info

	s, err := trans.GetOrCreateLiteHLSSession(context.Background(), src, 0, &info)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	segment(t, s, 0)
	segment(t, s, 200)

	runs := ffmpegRuns(t, argsLog)
	if len(runs) != 2 {
		t.Fatalf("ffmpeg runs = %d, want 2", len(runs))
	}
	for _, want := range []string{"-ss 400 ", "-output_ts_offset 410", "-start_number 200"} {
		if !strings.Contains(runs[1], want) {
			t.Errorf("args missing %q: %s", want, runs[1])
		}
	}

	// Already on disk: no further encoder restart.
	segment(t, s, 1)
	if got := len(ffmpegRuns(t, argsLog)); got != 2 {
		t.Errorf("ffmpeg runs = %d, want 2", got)
	}
}

func TestStopHLSSession_StopsEncoderAndALaterRequestRestartsIt(t *testing.T) {
	trans, src, argsLog := setupVOD(t)
	info := h264Info

	s, err := trans.GetOrCreateLiteHLSSession(context.Background(), src, 0, &info)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	segment(t, s, 0)

	trans.StopHLSSession(s.ID)
	if !s.IsDone() {
		t.Fatal("encoder still running after stop")
	}

	segment(t, s, 3)
	runs := ffmpegRuns(t, argsLog)
	if len(runs) != 2 || !strings.Contains(runs[1], "-start_number 3") {
		t.Errorf("want a restart at segment 3, got %q", runs)
	}
}

func TestCleanIdleHLSSessions_StopsRestartableEncoderAfterAMinute(t *testing.T) {
	trans, src, _ := setupVOD(t)
	info := h264Info

	s, err := trans.GetOrCreateLiteHLSSession(context.Background(), src, 0, &info)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	segment(t, s, 0)

	s.mu.Lock()
	s.lastAccess = time.Now().Add(-90 * time.Second)
	s.mu.Unlock()
	trans.cleanIdleHLSSessions()

	select {
	case <-s.doneChan():
	case <-time.After(5 * time.Second):
		t.Fatal("idle encoder was not stopped")
	}
}

func TestStreamCopyHLSSession_KeepsFFmpegsOwnPlaylist(t *testing.T) {
	trans, src, argsLog := setupVOD(t)

	s, err := trans.GetOrCreateHLSSession(context.Background(), src, 0, &VideoInfo{Codec: "h264", Width: 640, Height: 480, Duration: 60})
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	segment(t, s, 0)

	if _, err := os.Stat(s.PlaylistPath()); err == nil {
		t.Error("a stream copy cannot know its segment boundaries in advance")
	}
	if args := ffmpegRuns(t, argsLog)[0]; !strings.Contains(args, "-c:v copy") {
		t.Errorf("want stream copy: %s", args)
	}
}

// NVENC makes forced keyframes plain I-frames by default, which the HLS muxer
// cannot cut at, so segments would not match the published playlist.
// NVENC's B-frames are also off: ffmpeg 5.1 (the NVIDIA image) stamps them with
// wrong times on 29.97 fps sources.
func TestBuildHLSFFmpegArgs_NVENCForcesIDRAtSegmentBoundaries(t *testing.T) {
	trans, src, _ := setupVOD(t)
	trans.gpuAvailable, trans.gpuEncoder, trans.gpuAccel = true, "h264_nvenc", GPUAccelNVIDIA
	info := h264Info

	args, err := trans.buildHLSFFmpegArgs(src, t.TempDir(), 0, &info, true, false)
	if err != nil {
		t.Fatalf("args: %v", err)
	}
	for _, want := range []string{"-forced-idr 1", "-bf 0"} {
		if !strings.Contains(strings.Join(args, " "), want) {
			t.Errorf("missing %s: %v", want, args)
		}
	}
}

// VA-API ignores a bit-rate ceiling in constant-QP mode.
func TestBuildHLSFFmpegArgs_VAAPILiteUsesVariableBitRate(t *testing.T) {
	trans, src, _ := setupVOD(t)
	trans.gpuAvailable, trans.gpuEncoder, trans.gpuAccel = true, "h264_vaapi", GPUAccelVAAPI
	info := h264Info

	args, err := trans.buildHLSFFmpegArgs(src, t.TempDir(), 0, &info, true, false, hlsRun{lite: true, segmented: true})
	if err != nil {
		t.Fatalf("args: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"-c:v h264_vaapi", "-rc_mode VBR", "-b:v 3M", "-maxrate 4M", "scale_vaapi=w=720:h=-2"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s: %v", want, args)
		}
	}
	if strings.Contains(joined, "-qp ") {
		t.Errorf("constant QP left in: %v", args)
	}
}

// firstVideoPTS returns the first video timestamp (90 kHz) in an MPEG-TS
// segment. Parsed here because the static ffprobe CI installs crashes on TS.
func firstVideoPTS(ts []byte) (int64, bool) {
	const packetSize = 188
	for ; len(ts) >= packetSize; ts = ts[packetSize:] {
		// Only packets that start a PES packet and carry a payload.
		if ts[0] != 0x47 || ts[1]&0x40 == 0 || ts[3]&0x10 == 0 {
			continue
		}
		payload := ts[4:packetSize]
		if ts[3]&0x20 != 0 { // skip the adaptation field
			if n := int(payload[0]) + 1; n < len(payload) {
				payload = payload[n:]
			} else {
				continue
			}
		}
		// PES start code, a video stream ID, and the PTS flag.
		if len(payload) < 14 || string(payload[:3]) != "\x00\x00\x01" ||
			payload[3]&0xf0 != 0xe0 || payload[7]&0x80 == 0 {
			continue
		}
		p := payload[9:14]
		return int64(p[0]&0x0e)<<29 | int64(p[1])<<22 | int64(p[2]&0xfe)<<14 |
			int64(p[3])<<7 | int64(p[4])>>1, true
	}
	return 0, false
}

// Segments from different encoder runs are played back to back, so a segment
// must carry the same timestamps whichever run wrote it. Uses the real ffmpeg.
func TestHLSRuns_ProduceMatchingTimestamps(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}

	src := filepath.Join(t.TempDir(), "src.mp4")
	gen := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:rate=30",
		"-f", "lavfi", "-i", "sine", "-t", "8", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", src)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot generate a sample video: %v: %s", err, out)
	}

	trans := New(t.TempDir(), "", true, "none")
	info := &VideoInfo{Codec: "h264", Width: 320, Height: 240, Duration: 8}

	firstPTS := func(start int) int64 {
		dir := t.TempDir()
		run := hlsRun{lite: true, segmented: true, start: start}
		args, err := trans.buildHLSFFmpegArgs(src, dir, 0, info, true, true, run)
		if err != nil {
			t.Fatalf("args: %v", err)
		}
		if out, err := exec.Command("ffmpeg", append([]string{"-v", "error"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v: %s", err, out)
		}
		segment, err := os.ReadFile(filepath.Join(dir, "seg2.ts"))
		if err != nil {
			t.Fatalf("read segment: %v", err)
		}
		pts, ok := firstVideoPTS(segment)
		if !ok {
			t.Fatal("no video timestamp in segment")
		}
		return pts
	}

	if whole, resumed := firstPTS(0), firstPTS(2); whole != resumed {
		t.Errorf("segment 2 starts at %d when encoded from the start, %d after a restart", whole, resumed)
	}
}
