package common

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	"github.com/abema/go-mp4"
	"github.com/go-audio/aiff"
	"github.com/go-audio/wav"
	"github.com/jfreymuth/oggvorbis"
	"github.com/mewkiz/flac"
	"github.com/pkg/errors"
	"github.com/tcolgate/mp3"
	"github.com/yapingcat/gomedia/go-codec"
)

// GetAudioDuration returns the audio duration in seconds using Go libraries.
// It does not require ffmpeg or ffprobe.
func GetAudioDuration(ctx context.Context, f io.ReadSeeker, ext string) (duration float64, err error) {
	SysLog(LogText("GetAudioDuration: ext=%s", ext))
	ext = strings.ToLower(ext)
	// Choose the parser by file extension.
	switch ext {
	case ".mp3":
		duration, err = getMP3Duration(f)
	case ".wav":
		duration, err = getWAVDuration(f)
	case ".flac":
		duration, err = getFLACDuration(f)
	case ".m4a", ".mp4":
		duration, err = getM4ADuration(f)
	case ".ogg", ".oga", ".opus":
		duration, err = getOGGDuration(f)
		if err != nil {
			duration, err = getOpusDuration(f)
		}
	case ".aiff", ".aif", ".aifc":
		duration, err = getAIFFDuration(f)
	case ".webm":
		duration, err = getWebMDuration(f)
	case ".aac":
		duration, err = getAACDuration(f)
	default:
		return 0, fmt.Errorf("unsupported audio format: %s", ext)
	}
	SysLog(LogText("GetAudioDuration: duration=%f", duration))
	return duration, err
}

// getMP3Duration estimates the duration of an MP3 file.
// For variable-bitrate MP3s this estimate may differ from the exact duration.
// Unlike FFmpeg, this library does not scan the entire file for an exact value.
func getMP3Duration(r io.Reader) (float64, error) {
	d := mp3.NewDecoder(r)
	var f mp3.Frame
	skipped := 0
	duration := 0.0

	for {
		if err := d.Decode(&f, &skipped); err != nil {
			if err == io.EOF {
				break
			}
			return 0, errors.Wrap(err, "failed to decode mp3 frame")
		}
		duration += f.Duration().Seconds()
	}
	return duration, nil
}

// getWAVDuration reads the duration from the WAV header.
func getWAVDuration(r io.ReadSeeker) (float64, error) {
	// Rewind before parsing.
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, errors.Wrap(err, "failed to seek wav file")
	}

	dec := wav.NewDecoder(r)

	// IsValidFile reads the fmt chunk.
	if !dec.IsValidFile() {
		return 0, errors.New("invalid wav file")
	}

	// Locate the data chunk.
	if err := dec.FwdToPCM(); err != nil {
		return 0, errors.Wrap(err, "failed to find PCM data chunk")
	}

	pcmSize := int64(dec.PCMSize)

	// If the chunk size is zero, estimate it from the file size.
	if pcmSize == 0 {
		// Find the total size.
		currentPos, err := r.Seek(0, io.SeekCurrent) // Usually just past the data chunk header.
		if err != nil {
			return 0, errors.Wrap(err, "failed to get wav position")
		}
		endPos, err := r.Seek(0, io.SeekEnd)
		if err != nil {
			return 0, errors.Wrap(err, "failed to get wav size")
		}
		fileSize := endPos

		// Restore the original position.
		if _, err := r.Seek(currentPos, io.SeekStart); err != nil {
			return 0, errors.Wrap(err, "failed to restore wav position")
		}

		// The data size is approximately the file size minus the header length.
		// After FwdToPCM succeeds, the reader should be just past the data chunk ID
		// and size, at the start of the samples. A typical WAV header is 44 bytes.
		if fileSize > 44 {
			// The reader is at the start of the data chunk, so treat the remaining bytes
			// as audio data.
			pcmSize = fileSize - currentPos

			// Fall back to a 44-byte header if the estimate is zero or negative.
			if pcmSize <= 0 {
				pcmSize = fileSize - 44
			}
		}
	}

	numChans := int64(dec.NumChans)
	bitDepth := int64(dec.BitDepth)
	sampleRate := float64(dec.SampleRate)

	if sampleRate == 0 || numChans == 0 || bitDepth == 0 {
		return 0, errors.New("invalid wav header metadata")
	}

	bytesPerFrame := numChans * (bitDepth / 8)
	if bytesPerFrame == 0 {
		return 0, errors.New("invalid byte depth calculation")
	}

	totalFrames := pcmSize / bytesPerFrame

	durationSeconds := float64(totalFrames) / sampleRate
	return durationSeconds, nil
}

// getFLACDuration reads the FLAC STREAMINFO block.
func getFLACDuration(r io.Reader) (float64, error) {
	stream, err := flac.Parse(r)
	if err != nil {
		return 0, errors.Wrap(err, "failed to parse flac stream")
	}
	defer func() { _ = stream.Close() }()

	// Divide the sample count by the sample rate to get seconds.
	duration := float64(stream.Info.NSamples) / float64(stream.Info.SampleRate)
	return duration, nil
}

// getM4ADuration reads the mvhd box in an M4A or MP4 file.
func getM4ADuration(r io.ReadSeeker) (float64, error) {
	// go-mp4 requires an io.ReadSeeker.
	info, err := mp4.Probe(r)
	if err != nil {
		return 0, errors.Wrap(err, "failed to probe m4a/mp4 file")
	}
	// Divide the duration in ticks by the timescale to get seconds.
	return float64(info.Duration) / float64(info.Timescale), nil
}

// getOGGDuration reads the duration of an Ogg Vorbis file.
func getOGGDuration(r io.ReadSeeker) (float64, error) {
	// Rewind the reader.
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, errors.Wrap(err, "failed to seek ogg file")
	}

	reader, err := oggvorbis.NewReader(r)
	if err != nil {
		return 0, errors.Wrap(err, "failed to create ogg vorbis reader")
	}

	// Divide the total sample count by the sample rate.
	// Finding the total sample count requires reading the entire file.
	channels := reader.Channels()
	sampleRate := reader.SampleRate()

	// Read to EOF to count the samples.
	var totalSamples int64
	buf := make([]float32, 4096*channels)
	for {
		n, err := reader.Read(buf)
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, errors.Wrap(err, "failed to read ogg samples")
		}
		totalSamples += int64(n / channels)
	}

	duration := float64(totalSamples) / float64(sampleRate)
	return duration, nil
}

// getOpusDuration reads the duration of Opus audio in an Ogg container.
func getOpusDuration(r io.ReadSeeker) (float64, error) {
	// Opus is usually stored in an Ogg container. Read its pages to find the duration.
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, errors.Wrap(err, "failed to seek opus file")
	}

	// Read the Ogg page header.
	var totalGranulePos int64
	buf := make([]byte, 27) // Minimum Ogg page header size.

	for {
		n, err := r.Read(buf)
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, errors.Wrap(err, "failed to read opus/ogg page")
		}
		if n < 27 {
			break
		}

		// Look for the Ogg page signature.
		if string(buf[0:4]) != "OggS" {
			// Skip ahead and continue looking for a page.
			if _, err := r.Seek(-26, io.SeekCurrent); err != nil {
				break
			}
			continue
		}

		// Read the little-endian granule position at bytes 6 through 13.
		// #nosec G115 -- the Ogg granule position is a signed 64-bit field; -1 marks a page with no finished packet
		granulePos := int64(binary.LittleEndian.Uint64(buf[6:14]))
		if granulePos > totalGranulePos {
			totalGranulePos = granulePos
		}

		// Read the segment table length.
		numSegments := int(buf[26])
		segmentTable := make([]byte, numSegments)
		if _, err := io.ReadFull(r, segmentTable); err != nil {
			break
		}

		// Calculate the page payload size and skip it.
		var pageSize int
		for _, segSize := range segmentTable {
			pageSize += int(segSize)
		}
		if _, err := r.Seek(int64(pageSize), io.SeekCurrent); err != nil {
			break
		}
	}

	// Opus uses a fixed 48 kHz clock.
	duration := float64(totalGranulePos) / 48000.0
	return duration, nil
}

// getAIFFDuration reads the duration from the AIFF header.
func getAIFFDuration(r io.ReadSeeker) (float64, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, errors.Wrap(err, "failed to seek aiff file")
	}

	dec := aiff.NewDecoder(r)
	if !dec.IsValidFile() {
		return 0, errors.New("invalid aiff file")
	}

	d, err := dec.Duration()
	if err != nil {
		return 0, errors.Wrap(err, "failed to get aiff duration")
	}

	return d.Seconds(), nil
}

// getWebMDuration inspects the header of a WebM file.
// WebM uses the Matroska container format.
func getWebMDuration(r io.ReadSeeker) (float64, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, errors.Wrap(err, "failed to seek webm file")
	}

	// Only inspect the header. Locating the Duration element (0x4489) requires a full EBML parser.
	buf := make([]byte, 8192)
	n, err := r.Read(buf)
	if err != nil && err != io.EOF {
		return 0, errors.Wrap(err, "failed to read webm file")
	}

	if n > 0 {
		if len(buf) >= 4 && binary.BigEndian.Uint32(buf[0:4]) == 0x1A45DFA3 {
			return 0, errors.New("webm duration parsing requires full EBML parser (consider using ffprobe for webm files)")
		}
	}

	return 0, errors.New("failed to parse webm file")
}

// getAACDuration reads the duration of an ADTS AAC file.
// It uses gomedia to parse AAC frames.
func getAACDuration(r io.ReadSeeker) (float64, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, errors.Wrap(err, "failed to seek aac file")
	}

	// Read the entire file.
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, errors.Wrap(err, "failed to read aac file")
	}

	var totalFrames int64
	var sampleRate int

	// Split the AAC frames with gomedia.
	codec.SplitAACFrame(data, func(aac []byte) {
		// Read the sample rate from the ADTS header.
		if len(aac) >= 7 {
			// Convert the header to an AudioSpecificConfig.
			asc, err := codec.ConvertADTSToASC(aac)
			if err == nil && sampleRate == 0 {
				sampleRate = codec.AACSampleIdxToSample(int(asc.Sample_freq_index))
			}
			totalFrames++
		}
	})

	if sampleRate == 0 || totalFrames == 0 {
		return 0, errors.New("no valid aac frames found")
	}

	// Each ADTS AAC frame contains 1024 samples.
	totalSamples := totalFrames * 1024
	duration := float64(totalSamples) / float64(sampleRate)
	return duration, nil
}
