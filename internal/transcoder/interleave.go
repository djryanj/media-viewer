package transcoder

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"media-viewer/internal/logging"
)

// maxInterleaveGapSeconds is how far apart, measured in seconds of the file's
// data, audio and video for the same moment may be stored. Normal files are
// well under a second.
const maxInterleaveGapSeconds = 10

// badlyInterleaved reports whether a file's audio and video for the same moment
// are stored so far apart that a browser struggles to read both at once. The
// answer is remembered until the file changes. Any doubt counts as no.
func (t *Transcoder) badlyInterleaved(ctx context.Context, filePath string, duration float64) bool {
	stat, err := os.Stat(filePath)
	if err != nil || duration <= maxInterleaveGapSeconds {
		return false
	}
	key := fmt.Sprintf("%s|%d|%d", filePath, stat.Size(), stat.ModTime().UnixNano())
	if known, ok := t.interleave.Load(key); ok {
		return known == true
	}

	bytesPerSecond := float64(stat.Size()) / duration
	bad := false
	// The drift usually grows along the file, so look late as well as midway.
	for _, fraction := range []float64{0.5, 0.9} {
		videoPos, videoTime, err := packetAt(ctx, filePath, "v:0", duration*fraction)
		if err != nil {
			return false
		}
		// Ask for the audio at the video packet's own time: seeking lands on a
		// keyframe, which may be well before the time asked for.
		audioPos, _, err := packetAt(ctx, filePath, "a:0", videoTime)
		if err != nil {
			return false // including files with no audio
		}
		gap := float64(max(videoPos-audioPos, audioPos-videoPos)) / bytesPerSecond
		if gap > maxInterleaveGapSeconds {
			logging.Info("Audio and video are stored %.0f s apart, will repackage: %s", gap, filePath)
			bad = true
			break
		}
	}

	t.interleave.Store(key, bad)
	return bad
}

// packetAt returns the byte position and time of a stream's packet near seconds.
func packetAt(ctx context.Context, filePath, stream string, seconds float64) (pos int64, pts float64, err error) {
	out, err := exec.CommandContext(ctx, "ffprobe", // #nosec G204 -- args constructed internally
		"-v", "error",
		"-read_intervals", strconv.FormatFloat(seconds, 'f', 3, 64)+"%+#1",
		"-select_streams", stream,
		"-show_entries", "packet=pts_time,pos",
		"-of", "csv=p=0",
		filePath,
	).Output()
	if err != nil {
		return 0, 0, err
	}
	line, _, _ := strings.Cut(string(out), "\n")
	fields := strings.Split(strings.TrimSpace(line), ",")
	if len(fields) < 2 {
		return 0, 0, fmt.Errorf("no %s packet at %.0f s", stream, seconds)
	}
	if pts, err = strconv.ParseFloat(fields[0], 64); err != nil {
		return 0, 0, err
	}
	pos, err = strconv.ParseInt(fields[1], 10, 64)
	return pos, pts, err
}
