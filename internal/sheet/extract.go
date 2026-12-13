package sheet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

func extractFrames(ctx context.Context, ffmpegPath, path string, times []float64, tileWidth int, fps float64, workers int, progress func(processed, total int)) ([][]byte, error) {
	if workers < 1 {
		workers = 1
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	frames := make([][]byte, len(times))
	errs := make(chan error, len(times))
	sem := make(chan struct{}, workers)
	var completed atomic.Int64

	var wg sync.WaitGroup
	for index, timestamp := range times {
		wg.Add(1)
		go func(index int, timestamp float64) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}

			frame, err := extractFrame(ctx, ffmpegPath, path, timestamp, tileWidth, fps)
			if err != nil {
				errs <- err
				cancel()
				return
			}
			frames[index] = frame
			if progress != nil {
				progress(int(completed.Add(1)), len(times))
			}
		}(index, timestamp)
	}

	wg.Wait()

	select {
	case err := <-errs:
		return nil, err
	default:
		return frames, nil
	}
}

func extractFrame(ctx context.Context, ffmpegPath, path string, timestamp float64, tileWidth int, fps float64) ([]byte, error) {
	frame, err := runExtract(ctx, ffmpegPath, path, timestamp, tileWidth)
	if err != nil {
		return nil, err
	}
	if len(frame) > 0 {
		return frame, nil
	}

	retry := timestamp
	if fps > 0 {
		retry -= 2 / fps
	} else {
		retry -= 0.1
	}
	if retry < 0 {
		retry = 0
	}
	if retry == timestamp {
		return nil, fmt.Errorf("%w: empty frame at %.3fs", ErrUnsupportedMedia, timestamp)
	}

	frame, err = runExtract(ctx, ffmpegPath, path, retry, tileWidth)
	if err != nil {
		return nil, err
	}
	if len(frame) == 0 {
		return nil, fmt.Errorf("%w: empty frame at %.3fs", ErrUnsupportedMedia, timestamp)
	}
	return frame, nil
}

func runExtract(ctx context.Context, ffmpegPath, path string, timestamp float64, tileWidth int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	args := []string{
		"-hide_banner", "-v", "error", "-nostdin",
		"-ss", strconv.FormatFloat(timestamp, 'f', 3, 64),
		"-i", path,
		"-map", "0:v:0", "-an", "-sn", "-dn",
		"-vf", fmt.Sprintf("scale=%d:-2:flags=lanczos", tileWidth),
		"-frames:v", "1",
		"-f", "image2pipe",
		"-c:v", "mjpeg",
		"-q:v", strconv.Itoa(extractJPEGQuality),
		"-",
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			detail := strings.TrimSpace(stderr.String())
			if len(detail) > 2000 {
				detail = detail[len(detail)-2000:]
			}
			return nil, fmt.Errorf("%w: ffmpeg: %s", ErrUnsupportedMedia, detail)
		}
		return nil, fmt.Errorf("%w: %v", ErrUnsupportedMedia, err)
	}

	return stdout.Bytes(), nil
}
