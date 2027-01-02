package transcoder

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// remuxSession starts a session for a badly interleaved 60 s video with a
// keyframe every second.
func remuxSession(t *testing.T) (*Transcoder, *HLSSession) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "video.mp4")
	createInterleaveVideo(ctx, t, path, true)

	trans := New(t.TempDir(), "", true, "none")
	t.Cleanup(trans.Cleanup)
	info, err := trans.GetVideoInfo(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := trans.GetOrCreateHLSSession(ctx, path, 0, info)
	if err != nil {
		t.Fatal(err)
	}
	return trans, s
}

func segmentBytes(t *testing.T, s *HLSSession, index int) []byte {
	t.Helper()
	path, err := s.WaitForSegment(context.Background(), index, 20*time.Second)
	if err != nil {
		t.Fatalf("segment %d: %v", index, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRemuxHLSSession_PublishesEveryKeyframeInterval(t *testing.T) {
	_, s := remuxSession(t)

	data, err := os.ReadFile(s.PlaylistPath())
	if err != nil {
		t.Fatalf("playlist must exist as soon as the session does: %v", err)
	}
	playlist := string(data)
	if !s.Segmented {
		t.Error("session cannot be sought: not segmented")
	}
	if got := strings.Count(playlist, "#EXTINF:"); got != 60 {
		t.Errorf("segments = %d, want one for each of the 60 keyframes", got)
	}
	// The first segment also covers what precedes the first keyframe.
	if got := strings.Count(playlist, "#EXTINF:1.000000,"); got != 59 {
		t.Errorf("one-second segments = %d, want 59", got)
	}
	for _, want := range []string{"#EXT-X-PLAYLIST-TYPE:VOD", "#EXT-X-TARGETDURATION:1\n", "seg59.ts", "#EXT-X-ENDLIST"} {
		if !strings.Contains(playlist, want) {
			t.Errorf("playlist missing %q", want)
		}
	}
}

func TestRemuxHLSSession_SeekingAheadMatchesPlayingThrough(t *testing.T) {
	trans, s := remuxSession(t)

	// Let the first run reach the end.
	segmentBytes(t, s, 59)
	through := segmentBytes(t, s, 40)

	// Discard its work, so the same segment has to be made by a restart.
	trans.StopHLSSession(s.ID)
	for i := range 60 {
		_ = os.Remove(s.SegmentPath(i))
	}
	sought := segmentBytes(t, s, 40)

	want, ok := firstVideoPTS(through)
	got, ok2 := firstVideoPTS(sought)
	if !ok || !ok2 {
		t.Fatal("segment has no video timestamp")
	}
	// 90 kHz units: allow 2 ms.
	if diff := got - want; diff < -180 || diff > 180 {
		t.Errorf("first video time = %d after seeking, %d playing through", got, want)
	}
	// The same second of video, give or take the neighboring audio.
	if ratio := float64(len(sought)) / float64(len(through)); ratio < 0.8 || ratio > 1.2 {
		t.Errorf("segment is %d bytes after seeking, %d playing through", len(sought), len(through))
	}
}

// A copy left to run flat out floods slow cache storage and stalls everything
// reading from it, so it is paced at a data rate comfortably above what the
// player can ask of this stream.
func TestBuildHLSFFmpegArgs_PacesCopies(t *testing.T) {
	trans := New(t.TempDir(), "", true, "none")
	src := filepath.Join(t.TempDir(), "a.mp4")
	if err := os.WriteFile(src, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}

	for bitRate, want := range map[int64]string{
		9_600_000:   "6.25",
		1_000_000:   "20", // no point going faster
		100_000_000: "2",  // never so slow that playback could catch up
		0:           "10", // unknown
	} {
		info := VideoInfo{Codec: "h264", Width: 640, Height: 360, Duration: 60, BitRate: bitRate}
		args, err := trans.buildHLSFFmpegArgs(src, t.TempDir(), 0, &info, false, false, hlsRun{segmented: true, copyVideo: true})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(args, " "); !strings.Contains(got, "-readrate "+want+" -i ") {
			t.Errorf("bit rate %d: want -readrate %s before the input: %s", bitRate, want, got)
		}
	}

	args, err := trans.buildHLSFFmpegArgs(src, t.TempDir(), 0, &h264Info, true, false, hlsRun{segmented: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(args, " "), "-readrate") {
		t.Error("re-encoding is paced by the encoder, not by -readrate")
	}
}

// A paced copy takes a while to get anywhere, so a seek further off than a few
// seconds' work starts again from there.
func TestRemuxHLSSession_RestartsForASeekItWouldBeSlowToReach(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "video.mp4")
	createInterleaveVideo(ctx, t, src, true) // before ffmpeg is mocked

	binDir := t.TempDir()
	argsLog := filepath.Join(binDir, "args.log")
	writeSeekableMockFFMpeg(t, binDir, argsLog)
	patchPATH(t, binDir)
	trans := New(t.TempDir(), "", true, "none")
	t.Cleanup(trans.Cleanup)

	// Paced at 2x, three seconds' work is six of the one-second segments.
	info := VideoInfo{Codec: "h264", Width: 640, Height: 360, Duration: 60, BitRate: 100_000_000, NeedsRemux: true}
	s, err := trans.GetOrCreateHLSSession(ctx, src, 0, &info)
	if err != nil {
		t.Fatal(err)
	}
	segment(t, s, 2)

	if err := s.ensure(7); err != nil {
		t.Fatal(err)
	}
	if runs := ffmpegRuns(t, argsLog); len(runs) != 1 {
		t.Fatalf("a segment nearly due restarted the copy: %d runs", len(runs))
	}
	segment(t, s, 12)
	if runs := ffmpegRuns(t, argsLog); len(runs) != 2 || !strings.Contains(runs[1], "-start_number 12") {
		t.Errorf("want a restart at segment 12, got %v", runs)
	}
}
