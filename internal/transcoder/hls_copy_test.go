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
