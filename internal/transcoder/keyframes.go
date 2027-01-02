package transcoder

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// maxMoovSize bounds what is read into memory. An index this large would
// describe many hours of video.
const maxMoovSize = 128 << 20

var errBadMP4 = errors.New("unreadable MP4 index")

// keyframeTimes returns the presentation time, in seconds, of every keyframe of
// an MP4's first video track. It reads only the file's index, not the video, so
// it stays quick for large files on slow storage.
func keyframeTimes(path string) ([]float64, error) {
	moov, err := readMoov(path)
	if err != nil {
		return nil, err
	}

	var movieScale uint32
	if mvhd := child(moov, "mvhd"); mvhd != nil {
		movieScale = timescaleOf(mvhd)
	}
	for _, box := range boxes(moov) {
		if box.kind != "trak" {
			continue
		}
		mdia := child(box.body, "mdia")
		hdlr := child(mdia, "hdlr")
		if len(hdlr) < 12 || string(hdlr[8:12]) != "vide" {
			continue
		}
		return trackKeyframes(box.body, mdia, movieScale)
	}
	return nil, fmt.Errorf("%w: no video track", errBadMP4)
}

// readMoov finds the index box, wherever in the file it is.
func readMoov(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}

	header := make([]byte, 16)
	for offset := int64(0); offset+8 <= stat.Size(); {
		if _, err := file.ReadAt(header[:8], offset); err != nil {
			return nil, err
		}
		size, headerSize := int64(binary.BigEndian.Uint32(header)), int64(8)
		switch size {
		case 0: // runs to the end of the file
			size = stat.Size() - offset
		case 1: // 64-bit size follows the type
			if _, err := file.ReadAt(header[8:], offset+8); err != nil {
				return nil, err
			}
			size, headerSize = int64(binary.BigEndian.Uint64(header[8:])), 16 //nolint:gosec // checked below
		}
		if size < headerSize || size > stat.Size()-offset {
			break
		}
		if string(header[4:8]) == "moov" {
			if size > maxMoovSize {
				break
			}
			body := make([]byte, size-headerSize)
			if _, err := file.ReadAt(body, offset+headerSize); err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			return body, nil
		}
		offset += size
	}
	return nil, fmt.Errorf("%w: no moov box", errBadMP4)
}

type mp4Box struct {
	kind string
	body []byte
}

// boxes splits data into boxes, stopping at anything malformed.
func boxes(data []byte) []mp4Box {
	var found []mp4Box
	for len(data) >= 8 {
		size := int64(binary.BigEndian.Uint32(data))
		if size < 8 || size > int64(len(data)) {
			break
		}
		found = append(found, mp4Box{kind: string(data[4:8]), body: data[8:size]})
		data = data[size:]
	}
	return found
}

// child returns the body of the first box of a kind, or nil.
func child(data []byte, kind string) []byte {
	for _, box := range boxes(data) {
		if box.kind == kind {
			return box.body
		}
	}
	return nil
}

// timescaleOf reads the units per second of an mvhd or mdhd box, or 0.
func timescaleOf(header []byte) uint32 {
	offset := 12 // version and flags, then two 32-bit timestamps
	if len(header) > 0 && header[0] == 1 {
		offset = 20 // the timestamps are 64-bit
	}
	if len(header) < offset+4 {
		return 0
	}
	return binary.BigEndian.Uint32(header[offset:])
}

// table returns the entries of a box laid out as version, flags, a count and
// then fixed-size entries.
func table(box []byte, entrySize int) ([][]byte, error) {
	if len(box) < 8 {
		return nil, errBadMP4
	}
	count := int(binary.BigEndian.Uint32(box[4:]))
	if count < 0 || count > (len(box)-8)/entrySize {
		return nil, errBadMP4
	}
	entries := make([][]byte, count)
	for i := range entries {
		entries[i] = box[8+i*entrySize : 8+(i+1)*entrySize]
	}
	return entries, nil
}

// sampleValues expands a run-length table of (sample count, value) pairs.
func sampleValues(box []byte, limit int) ([]uint32, error) {
	runs, err := table(box, 8)
	if err != nil {
		return nil, err
	}
	var values []uint32
	for _, run := range runs {
		count, value := int(binary.BigEndian.Uint32(run)), binary.BigEndian.Uint32(run[4:])
		if count < 0 || count > limit-len(values) {
			return nil, errBadMP4
		}
		for range count {
			values = append(values, value)
		}
	}
	return values, nil
}

// editShift returns how the edit list moves a track's times: the media time at
// which presentation begins, and any delay before it, in seconds.
func editShift(trak []byte, movieScale uint32) (mediaStart int64, delay float64) {
	elst := child(child(trak, "edts"), "elst")
	entrySize, wide := 12, len(elst) > 0 && elst[0] == 1
	if wide {
		entrySize = 20
	}
	entries, err := table(elst, entrySize)
	if err != nil {
		return 0, 0
	}
	for _, entry := range entries {
		var duration, start int64
		if wide {
			duration = int64(binary.BigEndian.Uint64(entry))  //nolint:gosec // times are small
			start = int64(binary.BigEndian.Uint64(entry[8:])) //nolint:gosec // signed by definition
		} else {
			duration = int64(binary.BigEndian.Uint32(entry))
			start = int64(int32(binary.BigEndian.Uint32(entry[4:]))) //nolint:gosec // signed by definition
		}
		if start != -1 {
			return start, delay
		}
		if movieScale > 0 { // an empty edit
			delay += float64(duration) / float64(movieScale)
		}
	}
	return 0, delay
}

func trackKeyframes(trak, mdia []byte, movieScale uint32) ([]float64, error) {
	scale := timescaleOf(child(mdia, "mdhd"))
	stbl := child(child(mdia, "minf"), "stbl")
	if scale == 0 || stbl == nil {
		return nil, errBadMP4
	}

	// No file has more samples than its index has bytes to describe them.
	limit := maxMoovSize / 4
	durations, err := sampleValues(child(stbl, "stts"), limit)
	if err != nil || len(durations) == 0 {
		return nil, errBadMP4
	}
	var offsets []uint32 // how far after decoding each sample is shown
	if ctts := child(stbl, "ctts"); ctts != nil {
		if offsets, err = sampleValues(ctts, limit); err != nil {
			return nil, err
		}
	}

	// Without a sync table every sample is a keyframe.
	keyframe := func(int) bool { return true }
	if stss := child(stbl, "stss"); stss != nil {
		entries, err := table(stss, 4)
		if err != nil {
			return nil, err
		}
		sync := make(map[int]bool, len(entries))
		for _, entry := range entries {
			sync[int(binary.BigEndian.Uint32(entry))-1] = true
		}
		keyframe = func(i int) bool { return sync[i] }
	}

	mediaStart, delay := editShift(trak, movieScale)
	var times []float64
	decodeTime := int64(0)
	for i, duration := range durations {
		if keyframe(i) {
			shown := decodeTime - mediaStart
			if i < len(offsets) {
				shown += int64(int32(offsets[i])) //nolint:gosec // signed in version 1
			}
			times = append(times, float64(shown)/float64(scale)+delay)
		}
		decodeTime += int64(duration)
	}
	return times, nil
}
