package transcoder

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"media-viewer/internal/logging"
)

// hlsRun describes one run of a session's encoder.
type hlsRun struct {
	lite      bool
	segmented bool
	start     int // index of the first segment to write
}

// hlsSegmentCount is the number of segments a video of this length is cut into.
// A sliver at the end, shorter than a tenth of a second, gets no segment.
func hlsSegmentCount(duration float64) int {
	return max(1, int(math.Ceil((duration-0.1)/hlsSegmentDuration)))
}

// vodPlaylist lists every segment of a re-encoded video before any exists, so
// the player knows the full length and can seek anywhere in it. Keyframes are
// forced at each boundary, which makes the durations predictable.
func vodPlaylist(duration float64) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:6\n#EXT-X-TARGETDURATION:%d\n", hlsSegmentDuration)
	b.WriteString("#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	count := hlsSegmentCount(duration)
	for i := range count {
		length := min(float64(hlsSegmentDuration), duration-float64(i*hlsSegmentDuration))
		fmt.Fprintf(&b, "#EXTINF:%.6f,\nseg%d.ts\n", length, i)
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return []byte(b.String())
}

// liteWidth is the width that brings the short side down to 720, or 0 if the
// video is already that small.
func liteWidth(info *VideoInfo) int {
	short := min(info.Width, info.Height)
	if short <= hlsLiteShortSide {
		return 0
	}
	width := info.Width * hlsLiteShortSide / short
	return width + width%2
}

// capBitrate turns the encoder arguments' constant-quality settings into ones
// with a bit-rate ceiling.
func capBitrate(args []string) []string {
	// VA-API ignores a ceiling in constant-QP mode.
	if i := slices.Index(args, "-qp"); i >= 0 {
		args = slices.Replace(args, i, i+2, "-rc_mode", "VBR", "-b:v", hlsLiteBitrate)
	}
	if slices.Contains(args, "libx264") {
		// Speed matters more than compression: 10x playback waits on this.
		args = append(args, "-preset", "veryfast")
	}
	return append(args, "-maxrate", hlsLiteMaxrate, "-bufsize", hlsLiteBufsize)
}

// ensureHLSEncoder makes sure segment index is on disk or about to be written,
// restarting the encoder there if it is elsewhere or stopped.
func (t *Transcoder) ensureHLSEncoder(s *HLSSession, index int) error {
	s.restartMu.Lock()
	defer s.restartMu.Unlock()

	if _, err := os.Stat(s.SegmentPath(index)); err == nil {
		return nil
	}
	if index >= hlsSegmentCount(s.info.Duration) {
		return fmt.Errorf("segment %d is past the end of the video", index)
	}

	running := !s.IsDone()

	s.mu.Lock()
	for s.nextSeg < index {
		if _, err := os.Stat(s.SegmentPath(s.nextSeg)); err != nil {
			break
		}
		s.nextSeg++
	}
	covered := index >= s.runStart && index <= s.nextSeg+hlsRestartDistance
	// A failed run is not retried; WaitForSegment reports its error.
	wait := (running && covered) || (!running && s.err != nil)
	s.mu.Unlock()

	if wait {
		return nil
	}
	if t.shuttingDown.Load() {
		return fmt.Errorf("shutting down")
	}

	s.stop()

	s.mu.Lock()
	s.done = make(chan struct{})
	s.stopped = false
	s.err = nil
	s.runStart, s.nextSeg = index, index
	done := s.done
	s.mu.Unlock()

	logging.Debug("HLS: restarting session %s at segment %d", s.ID, index)
	info := s.info
	if err := t.startHLSTranscode(s, &info); err != nil {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		close(done)
		return err
	}
	return nil
}

// StopHLSSession stops a session's encoder when the player is done with it.
// Stream-copy sessions are left to finish: they are quick, and cannot resume.
func (t *Transcoder) StopHLSSession(sessionID string) {
	if s := t.GetHLSSession(sessionID); s != nil && s.Segmented {
		s.restartMu.Lock()
		defer s.restartMu.Unlock()
		s.stop()
	}
}
