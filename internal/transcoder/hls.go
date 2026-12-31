package transcoder

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"media-viewer/internal/logging"
)

// HLS tuning constants.
const (
	// hlsSegmentDuration controls the target MPEG-TS segment length in seconds.
	// Shorter segments mean ffmpeg flushes to disk more frequently, so the player
	// advances through the segment boundary before the next one is ready far less
	// often.  2 s is a common low-latency HLS value; it pairs with the
	// 2-segment minimum in GetHLSPlaylist to give the player a 4 s initial buffer.
	hlsSegmentDuration = 2 // target segment length in seconds

	hlsSegmentWaitTimeout  = 60 * time.Second
	hlsPlaylistWaitTimeout = 30 * time.Second
	hlsSegmentPollInterval = 200 * time.Millisecond
	hlsIdleKillTimeout     = 10 * time.Minute

	// Restartable encoders are cheap to stop: the next segment request starts
	// them again, so an abandoned one need not run on for long.
	hlsRestartableIdleTimeout = time.Minute
	hlsCleanerInterval        = 15 * time.Second

	// hlsRestartDistance is how far ahead of the encoder, in segments, a
	// request may be and still be worth waiting for. Anything further is a
	// seek, and the encoder restarts there.
	hlsRestartDistance = 15

	// hlsTimestampBase is where segmented sessions' timestamps start, in
	// seconds. The player works relative to it.
	hlsTimestampBase = 10

	// The "lite" rendition, for playback speeds the network cannot feed.
	hlsLiteShortSide = 720
	hlsLiteBitrate   = "3M"
	hlsLiteMaxrate   = "4M"
	hlsLiteBufsize   = "8M"
)

// HLSSession holds the state for one HLS transcoding session.
// A session is keyed by a stable hash of (sourcePath, targetWidth) so the same
// source file always maps to the same directory on disk.
type HLSSession struct {
	// Immutable after creation
	ID          string
	SourcePath  string
	TargetWidth int
	SessionDir  string
	srcModTime  time.Time // mtime of source when session was created
	Lite        bool      // bit-rate capped rendition
	// Segmented sessions publish their whole playlist up front, and their
	// encoder can be stopped and restarted at any segment.
	Segmented bool
	info      VideoInfo
	copyVideo bool                  // repackaged: the video is not re-encoded
	starts    []float64             // where each segment of a segmented session begins
	ensure    func(index int) error // nil unless Segmented

	restartMu sync.Mutex // serializes encoder restarts

	mu         sync.Mutex
	cmd        *exec.Cmd
	started    bool
	done       chan struct{} // closed by the ffmpeg-waiter goroutine
	err        error         // ffmpeg exit error; set before done is closed
	lastAccess time.Time
	generation int  // bumped when a run is stopped on purpose
	stopped    bool // the current run was stopped on purpose
	runStart   int  // first segment of the current run
	nextSeg    int  // first segment the current run has not been seen to write
}

// PlaylistPath returns the path to the HLS playlist file for this session.
func (s *HLSSession) PlaylistPath() string {
	return filepath.Join(s.SessionDir, "playlist.m3u8")
}

// SegmentPath returns the on-disk path for segment number index.
func (s *HLSSession) SegmentPath(index int) string {
	return filepath.Join(s.SessionDir, fmt.Sprintf("seg%d.ts", index))
}

// IsDone reports whether the ffmpeg process has exited.
func (s *HLSSession) IsDone() bool {
	select {
	case <-s.doneChan():
		return true
	default:
		return false
	}
}

// doneChan returns the current run's completion channel; a restart replaces it.
func (s *HLSSession) doneChan() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done
}

// stop ends the current encoder run and waits for it to exit. Unlike kill, the
// session stays usable: the next request for a missing segment restarts it.
func (s *HLSSession) stop() {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return
	}
	s.generation++
	s.stopped = true
	s.err = nil
	done := s.done
	s.mu.Unlock()

	s.kill()
	<-done
}

// Touch updates the last-access timestamp (called on every client request).
func (s *HLSSession) Touch() {
	s.mu.Lock()
	s.lastAccess = time.Now()
	s.mu.Unlock()
}

// kill terminates the ffmpeg process if it is still running.
func (s *HLSSession) kill() {
	s.mu.Lock()
	cmd := s.cmd
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// WaitForPlaylist blocks until the playlist file contains at least minSegments
// EXTINF entries, or until the context / timeout fires.
func (s *HLSSession) WaitForPlaylist(ctx context.Context, minSegments int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		if s.playlistSegmentCount() >= minSegments {
			return nil
		}

		// If ffmpeg finished, accept whatever we have (short video edge case).
		select {
		case <-s.done:
			s.mu.Lock()
			sessionErr := s.err
			s.mu.Unlock()
			if sessionErr != nil {
				return fmt.Errorf("HLS transcode failed: %w", sessionErr)
			}
			if s.playlistSegmentCount() >= 1 {
				return nil
			}
			return fmt.Errorf("no segments produced")
		default:
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting for HLS playlist")
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(hlsSegmentPollInterval):
		}
	}
}

// WaitForSegment blocks until seg{index}.ts exists on disk, or the context /
// timeout fires. Returns the segment path on success.
func (s *HLSSession) WaitForSegment(ctx context.Context, index int, timeout time.Duration) (string, error) {
	segPath := s.SegmentPath(index)
	deadline := time.Now().Add(timeout)

	if s.ensure != nil {
		if err := s.ensure(index); err != nil {
			return "", err
		}
	}

	for {
		if _, err := os.Stat(segPath); err == nil {
			return segPath, nil
		}

		// If ffmpeg has exited, the segment will never appear.
		select {
		case <-s.doneChan():
			if _, err := os.Stat(segPath); err == nil {
				return segPath, nil
			}
			s.mu.Lock()
			sessionErr, stopped := s.err, s.stopped
			s.mu.Unlock()
			if sessionErr != nil {
				return "", fmt.Errorf("ffmpeg failed: %w", sessionErr)
			}
			if !stopped || s.ensure == nil {
				return "", fmt.Errorf("segment %d not found (transcoding complete)", index)
			}
			// Stopped while this request was waiting: start it again.
			if err := s.ensure(index); err != nil {
				return "", err
			}
		default:
		}

		if time.Now().After(deadline) {
			return "", fmt.Errorf("timeout waiting for segment %d", index)
		}

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(hlsSegmentPollInterval):
		}
	}
}

// playlistSegmentCount counts EXTINF tags in the playlist to determine how
// many segments have been written.
func (s *HLSSession) playlistSegmentCount() int {
	data, err := os.ReadFile(s.PlaylistPath())
	if err != nil {
		return 0
	}
	return strings.Count(string(data), "#EXTINF:")
}

// ---------------------------------------------------------------------------
// Transcoder HLS API
// ---------------------------------------------------------------------------

// hlsSessionKey returns the 16-hex-char directory/session identifier for a
// given (sourcePath, targetWidth) pair.  The identifier contains only [0-9a-f]
// so it is safe to embed in URL paths matched by the regex {sessionId:[0-9a-f]+}.
func hlsSessionKey(sourcePath string, targetWidth int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s_w%d", sourcePath, targetWidth)))
	return fmt.Sprintf("%x", h[:8]) // 16 hex characters
}

// GetOrCreateHLSSession returns an existing valid session for the given source
// file and target width, or creates (and starts) a new one.
//
// A session is considered stale if the source file's mtime has advanced since
// the session was created; stale sessions are discarded and recreated.
func (t *Transcoder) GetOrCreateHLSSession(_ context.Context, sourcePath string, targetWidth int, info *VideoInfo) (*HLSSession, error) {
	//nolint:contextcheck // Background context is intentional: HLS encoding must outlive the HTTP request.
	return t.getOrCreateHLSSession(sourcePath, targetWidth, info, false)
}

// GetOrCreateLiteHLSSession is GetOrCreateHLSSession for the lighter rendition:
// H.264 re-encoded at no more than 720p with a capped bit rate.
func (t *Transcoder) GetOrCreateLiteHLSSession(_ context.Context, sourcePath string, targetWidth int, info *VideoInfo) (*HLSSession, error) {
	//nolint:contextcheck // Background context is intentional: HLS encoding must outlive the HTTP request.
	return t.getOrCreateHLSSession(sourcePath, targetWidth, info, true)
}

func (t *Transcoder) getOrCreateHLSSession(sourcePath string, targetWidth int, info *VideoInfo, lite bool) (*HLSSession, error) {
	if !t.enabled {
		return nil, fmt.Errorf("transcoding required but disabled")
	}

	keyPath := sourcePath
	if lite {
		keyPath += "\x00lite"
	}
	sessionID := hlsSessionKey(keyPath, targetWidth)
	sessionDir := filepath.Join(t.cacheDir, "hls", sessionID)

	t.hlsSessionsMu.Lock()

	if existing, ok := t.hlsSessions[sessionID]; ok {
		// Validate freshness against source mtime.
		srcInfo, err := os.Stat(sourcePath)
		if err == nil && !srcInfo.ModTime().After(existing.srcModTime) {
			// Session is still valid.
			existing.Touch()
			t.hlsSessionsMu.Unlock()
			return existing, nil
		}
		// Source changed or stat failed — invalidate.
		logging.Info("HLS: invalidating stale session %s for %s", sessionID, sourcePath)
		existing.kill()
		delete(t.hlsSessions, sessionID)
		_ = os.RemoveAll(sessionDir)
	}

	// Create a fresh session.
	srcInfo, err := os.Stat(sourcePath)
	if err != nil {
		t.hlsSessionsMu.Unlock()
		return nil, fmt.Errorf("failed to stat source file: %w", err)
	}

	needsScaling := targetWidth > 0 && targetWidth < info.Width
	copyVideo := info.NeedsRemux && !lite && !needsScaling
	segmented := info.Duration > 0 && (copyVideo || lite || needsScaling || !compatibleCodecs[info.Codec])
	var starts []float64
	switch {
	case copyVideo:
		if starts, err = keyframeStarts(sourcePath, info.Duration); err != nil {
			t.hlsSessionsMu.Unlock()
			return nil, fmt.Errorf("failed to index video: %w", err)
		}
	case segmented:
		starts = evenStarts(info.Duration)
	}
	if segmented {
		// Segments left by an earlier server run would look like this run's.
		_ = os.RemoveAll(sessionDir)
	}

	if err := os.MkdirAll(sessionDir, 0o750); err != nil {
		t.hlsSessionsMu.Unlock()
		return nil, fmt.Errorf("failed to create HLS session directory: %w", err)
	}

	session := &HLSSession{
		ID:          sessionID,
		SourcePath:  sourcePath,
		TargetWidth: targetWidth,
		SessionDir:  sessionDir,
		srcModTime:  srcInfo.ModTime(),
		done:        make(chan struct{}),
		lastAccess:  time.Now(),
		Lite:        lite,
		Segmented:   segmented,
		info:        *info,
		copyVideo:   copyVideo,
		starts:      starts,
	}
	if segmented {
		if err := os.WriteFile(session.PlaylistPath(), vodPlaylist(starts, info.Duration), 0o600); err != nil {
			t.hlsSessionsMu.Unlock()
			return nil, fmt.Errorf("failed to write HLS playlist: %w", err)
		}
		session.ensure = func(index int) error { return t.ensureHLSEncoder(session, index) }
	}

	// Held until ffmpeg is running, so an early request cannot start a second one.
	session.restartMu.Lock()
	defer session.restartMu.Unlock()
	t.hlsSessions[sessionID] = session
	t.hlsSessionsMu.Unlock()

	// Start ffmpeg (must happen outside the lock).
	//nolint:contextcheck // Background context is intentional: HLS encoding must outlive the HTTP request.
	if err := t.startHLSTranscode(session, info); err != nil {
		t.hlsSessionsMu.Lock()
		delete(t.hlsSessions, sessionID)
		t.hlsSessionsMu.Unlock()
		_ = os.RemoveAll(sessionDir)
		return nil, err
	}

	return session, nil
}

// GetHLSSession returns an existing session by its ID, or nil if not found.
func (t *Transcoder) GetHLSSession(sessionID string) *HLSSession {
	t.hlsSessionsMu.Lock()
	defer t.hlsSessionsMu.Unlock()
	return t.hlsSessions[sessionID]
}

// startHLSTranscode launches the ffmpeg process that writes HLS segments and
// the playlist into session.SessionDir.  It returns as soon as the process
// has started; a goroutine waits for it to finish.
func (t *Transcoder) startHLSTranscode(session *HLSSession, info *VideoInfo) error {
	needsScaling := session.TargetWidth > 0 && session.TargetWidth < info.Width
	needsReencode := session.Lite || !compatibleCodecs[info.Codec] || needsScaling

	session.mu.Lock()
	done, generation := session.done, session.generation
	run := hlsRun{lite: session.Lite, segmented: session.Segmented, copyVideo: session.copyVideo, start: session.runStart}
	if session.Segmented {
		run.from = session.starts[run.start]
	}
	session.mu.Unlock()

	args, err := t.buildHLSFFmpegArgs(session.SourcePath, session.SessionDir, session.TargetWidth, info, needsReencode, false, run)
	if err != nil {
		return err
	}

	// Background context is intentional: HLS encoding must outlive the HTTP request.
	cmd := exec.CommandContext(context.Background(), "ffmpeg", args...) // #nosec G204 - no arguments are passed that are user-sourced

	var stderrBuf bytes.Buffer
	logFile := t.createTranscoderLog(session.SourcePath, session.TargetWidth)
	if logFile != nil {
		cmd.Stderr = io.MultiWriter(&stderrBuf, logFile)
	} else {
		cmd.Stderr = &stderrBuf
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start ffmpeg for HLS session %s: %w", session.ID, err)
	}

	session.mu.Lock()
	session.cmd = cmd
	session.started = true
	session.mu.Unlock()

	// Track process for Cleanup().
	processKey := session.SourcePath + ":hls:" + session.ID
	t.processMu.Lock()
	t.processes[processKey] = cmd
	t.processMu.Unlock()

	logging.Info("HLS: started session %s for %s (width=%d)", session.ID, session.SourcePath, session.TargetWidth)

	go t.waitHLSProcess(session, cmd, processKey, &stderrBuf, logFile, info, needsReencode, run, done, generation)

	return nil
}

// waitHLSProcess waits for the ffmpeg process to exit, records the result, and
// triggers a CPU retry if a GPU error is detected.  It must be run in a goroutine.
func (t *Transcoder) waitHLSProcess(session *HLSSession, cmd *exec.Cmd, processKey string, stderrBuf *bytes.Buffer, logFile *os.File, info *VideoInfo, needsReencode bool, run hlsRun, done chan struct{}, generation int) {
	defer func() {
		t.processMu.Lock()
		if t.processes[processKey] == cmd {
			delete(t.processes, processKey)
		}
		t.processMu.Unlock()
		if logFile != nil {
			_ = logFile.Close()
		}
	}()

	cmdErr := cmd.Wait()
	defer close(done)

	session.mu.Lock()
	stopped := session.generation != generation
	session.mu.Unlock()
	if stopped {
		return
	}

	if cmdErr == nil {
		session.mu.Lock()
		session.err = nil
		session.mu.Unlock()
		logging.Info("HLS: session %s completed successfully", session.ID)
		return
	}

	stderrStr := stderrBuf.String()
	session.mu.Lock()
	session.err = fmt.Errorf("ffmpeg error: %w — %s", cmdErr, stderrStr)
	logging.Error("HLS: session %s failed: %v", session.ID, session.err)
	session.mu.Unlock()

	// GPU-then-CPU retry (mirrors the existing transcodeDirectToCache pattern).
	if t.gpuAvailable && t.isGPUError(stderrStr) && !t.shuttingDown.Load() {
		t.retryHLSWithCPU(session, processKey, info, needsReencode, run, generation)
	}
}

// retryHLSWithCPU disables GPU acceleration and re-runs ffmpeg using software
// encoding.  The result is recorded on session.err.
func (t *Transcoder) retryHLSWithCPU(session *HLSSession, processKey string, info *VideoInfo, needsReencode bool, run hlsRun, generation int) {
	logging.Warn("HLS: GPU encode failed for session %s, retrying with CPU", session.ID)

	t.gpuMu.Lock()
	t.gpuAvailable = false
	t.gpuMu.Unlock()

	retryArgs, err := t.buildHLSFFmpegArgs(session.SourcePath, session.SessionDir, session.TargetWidth, info, needsReencode, true, run)
	if err != nil {
		return
	}

	// Background context is intentional: retry must also outlive the HTTP request.
	retryCmd := exec.CommandContext(context.Background(), "ffmpeg", retryArgs...) // #nosec G204 - no arguments are passed that are user-sourced
	var retryStderr bytes.Buffer
	retryCmd.Stderr = &retryStderr

	if err := retryCmd.Start(); err != nil {
		return
	}

	// Let stop and kill reach the retry too.
	session.mu.Lock()
	session.cmd = retryCmd
	stopped := session.generation != generation
	session.mu.Unlock()
	if stopped {
		_ = retryCmd.Process.Kill()
	}

	t.processMu.Lock()
	t.processes[processKey+":cpu"] = retryCmd
	t.processMu.Unlock()

	retryWaitErr := retryCmd.Wait()

	t.processMu.Lock()
	delete(t.processes, processKey+":cpu")
	t.processMu.Unlock()

	session.mu.Lock()
	if session.generation != generation {
		session.mu.Unlock()
		return
	}
	if retryWaitErr != nil {
		session.err = fmt.Errorf("ffmpeg CPU retry error: %w — %s", retryWaitErr, retryStderr.String())
		logging.Error("HLS: CPU retry for session %s also failed: %v", session.ID, session.err)
	} else {
		session.err = nil
		logging.Info("HLS: CPU retry succeeded for session %s", session.ID)
	}
	session.mu.Unlock()
}

// buildHLSFFmpegArgs constructs the ffmpeg argument list for HLS output.
// The output is a set of MPEG-TS segment files and a playlist in sessionDir.
func (t *Transcoder) buildHLSFFmpegArgs(inputPath, sessionDir string, targetWidth int, info *VideoInfo, needsReencode, forceCPU bool, runs ...hlsRun) ([]string, error) {
	var run hlsRun
	if len(runs) > 0 {
		run = runs[0]
	}
	if run.lite && targetWidth == 0 {
		targetWidth = liteWidth(info)
	}

	cleanInput, err := sanitizeFilePath(inputPath)
	if err != nil {
		return nil, fmt.Errorf("invalid input file: %w", err)
	}

	var args []string

	// VA-API hardware initialisation.
	if !forceCPU && t.gpuAvailable && t.gpuEncoder != "" && t.gpuAccel == GPUAccelVAAPI {
		args = append(args, "-init_hw_device", "vaapi=vaapi0:/dev/dri/renderD128", "-filter_hw_device", "vaapi0")
	}

	// Where this run's first segment belongs on the video's timeline.
	from := float64(run.start * hlsSegmentDuration)
	seek := from
	if run.copyVideo {
		from = run.from
		// A copy starts at the keyframe at or before this point: aim just past
		// the one wanted so that rounding cannot pick the one before.
		seek = from + 0.001
	}
	if run.start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(seek, 'f', -1, 64))
	}
	if run.copyVideo {
		args = append(args, "-readrate", strconv.FormatFloat(copyRate(info.BitRate), 'f', -1, 64))
	}
	args = append(args, "-i", cleanInput)

	needsScaling := targetWidth > 0 && targetWidth < info.Width

	switch {
	case !needsReencode && !needsScaling:
		// Stream-copy; segment boundaries may not be perfectly aligned when the
		// source has infrequent keyframes, but this is the fastest path.
		args = append(args, "-c:v", "copy")
	case !forceCPU && t.gpuAvailable && t.gpuEncoder != "":
		args = t.addGPUEncoderArgs(args, targetWidth, info, needsScaling)
	default:
		args = t.addCPUEncoderArgs(args, targetWidth, info, needsScaling)
	}
	if run.lite {
		args = capBitrate(args)
	}

	// Audio.
	args = append(args, "-c:a", "aac", "-b:a", "128k")

	// Force keyframes at every segment boundary when re-encoding so that every
	// segment is independently decodable and seeking is frame-accurate.
	if needsReencode || needsScaling {
		args = append(args,
			"-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%d)", hlsSegmentDuration),
		)
		// Without -forced-idr NVENC's forced frames are not IDR frames, and the
		// muxer only cuts at those. B-frames are off because ffmpeg 5.1 (the
		// NVIDIA image) stamps them with wrong times on 29.97 fps sources.
		if slices.Contains(args, "h264_nvenc") {
			args = append(args, "-forced-idr", "1", "-bf", "0")
		}
	}

	// HLS muxer.
	segmentPattern := filepath.Join(sessionDir, "seg%d.ts")
	playlistPath := filepath.Join(sessionDir, "playlist.m3u8")
	if run.segmented {
		// The published playlist is already complete; keep ffmpeg's apart.
		playlistPath = filepath.Join(sessionDir, "encoder.m3u8")
	}
	if run.segmented {
		// Every run must stamp a segment identically. Left alone, ffmpeg shifts
		// a run from the start (B-frames give it negative DTS) but not a
		// restarted one, so all runs are offset clear of zero.
		args = append(args, "-output_ts_offset", strconv.FormatFloat(from+hlsTimestampBase, 'f', -1, 64))
	}
	if run.start > 0 {
		args = append(args, "-start_number", strconv.Itoa(run.start))
	}

	segmentTime := strconv.Itoa(hlsSegmentDuration)
	if run.copyVideo {
		// Cut at every keyframe, which is what the playlist lists.
		segmentTime = "0.001"
	}

	args = append(args,
		"-f", "hls",
		"-hls_time", segmentTime,
		"-hls_segment_type", "mpegts",
		"-hls_flags", "independent_segments+temp_file",
		"-hls_list_size", "0",
		"-hls_segment_filename", segmentPattern,
		playlistPath,
	)

	return args, nil
}

// ---------------------------------------------------------------------------
// Background cleanup
// ---------------------------------------------------------------------------

// startHLSSessionCleaner launches a goroutine that periodically kills ffmpeg
// processes for sessions that clients have stopped touching.
func (t *Transcoder) startHLSSessionCleaner() {
	go func() {
		ticker := time.NewTicker(hlsCleanerInterval)
		defer ticker.Stop()
		for range ticker.C {
			if t.shuttingDown.Load() {
				return
			}
			t.cleanIdleHLSSessions()
		}
	}()
}

// cleanIdleHLSSessions kills ffmpeg for any session whose ffmpeg is still
// running but hasn't been accessed for hlsIdleKillTimeout.  Completed sessions
// (ffmpeg already exited) are not removed — their segment files remain as a
// disk cache for future requests.
func (t *Transcoder) cleanIdleHLSSessions() {
	t.hlsSessionsMu.Lock()
	defer t.hlsSessionsMu.Unlock()

	for id, session := range t.hlsSessions {
		if session.IsDone() {
			continue
		}
		session.mu.Lock()
		idle := time.Since(session.lastAccess)
		session.mu.Unlock()

		if session.Segmented {
			// A session in the middle of a restart is in use. TryLock also keeps
			// the lock order: a restart may need hlsSessionsMu, held here.
			if idle > hlsRestartableIdleTimeout && session.restartMu.TryLock() {
				logging.Info("HLS: stopping idle encoder for session %s (idle for %v)", id, idle.Round(time.Second))
				session.stop()
				session.restartMu.Unlock()
			}
		} else if idle > hlsIdleKillTimeout {
			logging.Info("HLS: killing idle session %s (idle for %v)", id, idle.Round(time.Second))
			session.kill()
		}
	}
}

// cleanupAllHLSSessions kills all active HLS ffmpeg processes.  Called from Cleanup().
func (t *Transcoder) cleanupAllHLSSessions() {
	t.hlsSessionsMu.Lock()
	defer t.hlsSessionsMu.Unlock()

	for _, session := range t.hlsSessions {
		session.kill()
	}
}
