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
	copyVideo bool
	start     int     // index of the first segment to write
	from      float64 // the time that segment starts at, in seconds
}

// hlsSegmentCount is the number of segments a re-encoded video of this length is
// cut into. A sliver at the end, shorter than a tenth of a second, gets none.
func hlsSegmentCount(duration float64) int {
	return max(1, int(math.Ceil((duration-0.1)/hlsSegmentDuration)))
}

// evenStarts is where the segments of a re-encoded video begin: keyframes are
// forced there.
func evenStarts(duration float64) []float64 {
	starts := make([]float64, hlsSegmentCount(duration))
	for i := range starts {
		starts[i] = float64(i * hlsSegmentDuration)
	}
	return starts
}

// keyframeStarts is where the segments of a copied video begin: it can only be
// cut at the keyframes it already has.
func keyframeStarts(path string, duration float64) ([]float64, error) {
	times, err := keyframeTimes(path)
	if err != nil {
		return nil, err
	}
	starts := slices.DeleteFunc(times, func(t float64) bool { return t >= duration-0.1 })
	if len(starts) == 0 {
		return nil, fmt.Errorf("no keyframes in %s", path)
	}
	return starts, nil
}

// vodPlaylist lists every segment of a video before any exists, so the player
// knows the full length and can seek anywhere in it.
func vodPlaylist(starts []float64, duration float64) []byte {
	lengths := make([]float64, len(starts))
	longest := 0.0
	for i := range starts {
		begin, end := starts[i], duration
		if i == 0 {
			begin = 0 // the first segment holds whatever precedes the keyframe
		}
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		lengths[i] = end - begin
		longest = max(longest, lengths[i])
	}

	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:6\n#EXT-X-TARGETDURATION:%.0f\n", max(1, math.Round(longest)))
	b.WriteString("#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	for i, length := range lengths {
		fmt.Fprintf(&b, "#EXTINF:%.6f,\nseg%d.ts\n", length, i)
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return []byte(b.String())
}

// Pacing of stream copies. A copy left to run flat out writes hundreds of
// megabytes at once, which can stall slow cache storage for everything reading
// from it.
const (
	// The player uses this stream up to 40 Mbit/s of playback (see the
	// lighter stream), so this keeps comfortably ahead of it.
	copyBitsPerSecond = 60_000_000
	// Bounds on the multiple of playback speed, and the value when the file's
	// bit rate is unknown.
	minCopyRate, maxCopyRate, unknownCopyRate = 2, 20, 10
	// seekWaitSeconds is how long a seek ahead may wait for a running copy to
	// arrive before it is quicker to start again from there.
	seekWaitSeconds = 3
)

// copyRate is how fast to copy a video, as a multiple of its playback speed.
func copyRate(bitRate int64) float64 {
	if bitRate <= 0 {
		return unknownCopyRate
	}
	return min(maxCopyRate, max(minCopyRate, copyBitsPerSecond/float64(bitRate)))
}

// reaches reports whether the running encoder, about to write segment
// s.nextSeg, will get to segment index soon enough to be worth waiting for.
func (s *HLSSession) reaches(index int) bool {
	if s.copyVideo {
		from := s.starts[min(s.nextSeg, len(s.starts)-1)]
		return s.starts[index]-from <= seekWaitSeconds*copyRate(s.info.BitRate)
	}
	return index <= s.nextSeg+hlsRestartDistance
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
	if index >= len(s.starts) {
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
	covered := index >= s.runStart && s.reaches(index)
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
// Growing stream-copy sessions are left to finish: they are quick, and cannot resume.
func (t *Transcoder) StopHLSSession(sessionID string) {
	if s := t.GetHLSSession(sessionID); s != nil && s.Segmented {
		s.restartMu.Lock()
		defer s.restartMu.Unlock()
		s.stop()
	}
}
