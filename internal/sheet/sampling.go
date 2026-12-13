package sheet

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var scenePTS = regexp.MustCompile(`pts_time:([0-9]+(?:\.[0-9]+)?)`)

func (s *Service) sampleTimes(ctx context.Context, input Input, params Params, progress func(Progress)) ([]float64, error) {
	duration := input.Probe.DurationSeconds

	switch params.Strategy {
	case StrategyUniform:
		return uniformTimes(duration, params.Count), nil
	case StrategyInterval:
		return intervalTimes(duration, params.IntervalSeconds, params.Count), nil
	case StrategyKeyframe:
		if s.ffprobePath == "" {
			return nil, ErrFFmpegUnavailable
		}
		times, err := listKeyframeTimes(ctx, s.ffprobePath, input.Path)
		if err != nil {
			return nil, err
		}
		if len(times) == 0 {
			return nil, fmt.Errorf("%w: no keyframes found", ErrUnsupportedMedia)
		}
		return pickEvenly(times, params.Count), nil
	case StrategyScene:
		if s.ffmpegPath == "" {
			return nil, ErrFFmpegUnavailable
		}
		return detectSceneTimes(ctx, s.ffmpegPath, input.Path, params.SceneThreshold, duration, params.Count, progress)
	default:
		return nil, fmt.Errorf("%w: strategy %q is not supported", ErrInvalidParams, params.Strategy)
	}
}

func intervalTimes(duration, interval float64, count int) []float64 {
	if interval <= 0 {
		interval = defaultIntervalSeconds
	}
	if count < 1 {
		count = 1
	}

	times := make([]float64, 0, count)
	for index := 0; index < count; index++ {
		timestamp := float64(index) * interval
		if timestamp >= duration {
			break
		}
		times = append(times, timestamp)
	}
	return times
}

func listKeyframeTimes(ctx context.Context, ffprobePath, path string) ([]float64, error) {
	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-select_streams", "v:0",
		"-skip_frame", "nokey",
		"-show_entries", "frame=best_effort_timestamp_time,pts_time,pkt_pts_time",
		"-of", "json",
		path,
	)

	out, err := cmd.Output()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			detail := strings.TrimSpace(string(exitErr.Stderr))
			if len(detail) > 2000 {
				detail = detail[len(detail)-2000:]
			}
			return nil, fmt.Errorf("%w: ffprobe keyframes: %s", ErrUnsupportedMedia, detail)
		}
		return nil, fmt.Errorf("%w: ffprobe keyframes: %v", ErrUnsupportedMedia, err)
	}

	return parseKeyframeTimes(out)
}

func parseKeyframeTimes(data []byte) ([]float64, error) {
	var raw struct {
		Frames []struct {
			BestEffort string `json:"best_effort_timestamp_time"`
			PTS        string `json:"pts_time"`
			PacketPTS  string `json:"pkt_pts_time"`
		} `json:"frames"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%w: parse ffprobe keyframes: %v", ErrUnsupportedMedia, err)
	}

	times := make([]float64, 0, len(raw.Frames))
	for _, frame := range raw.Frames {
		for _, value := range []string{frame.BestEffort, frame.PTS, frame.PacketPTS} {
			if timestamp, ok := parseTimestamp(value); ok {
				times = append(times, timestamp)
				break
			}
		}
	}
	return dedupeTimes(times), nil
}

func detectSceneTimes(ctx context.Context, ffmpegPath, path string, threshold, duration float64, count int, progress func(Progress)) ([]float64, error) {
	filter := fmt.Sprintf("scale=320:-2:flags=fast_bilinear,select='gt(scene,%.4f)',showinfo", threshold)
	args := []string{
		"-hide_banner", "-nostdin", "-nostats",
		"-progress", "pipe:1",
		"-v", "info",
		"-i", path,
		"-map", "0:v:0", "-an", "-sn", "-dn",
		"-vf", filter,
		"-f", "null", "-",
	}

	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: scene detection: %v", ErrUnsupportedMedia, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: scene detection: %v", ErrUnsupportedMedia, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: scene detection: %v", ErrUnsupportedMedia, err)
	}

	var times []float64
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		scanner := bufio.NewScanner(stdout)
		lastSecond := -1
		for scanner.Scan() {
			value, ok := strings.CutPrefix(scanner.Text(), "out_time_us=")
			if !ok || duration <= 0 || progress == nil {
				continue
			}
			microseconds, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				continue
			}
			processed := int(float64(microseconds) / 1_000_000)
			if processed > int(duration) {
				processed = int(duration)
			}
			if processed == lastSecond {
				continue
			}
			lastSecond = processed
			total := int(duration)
			if total < 1 {
				total = 1
			}
			progress(Progress{Phase: "detect", Processed: processed, Total: total})
		}
	}()

	go func() {
		defer wg.Done()
		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			if timestamp, ok := parseSceneTimestamp(scanner.Text()); ok {
				times = append(times, timestamp)
			}
		}
	}()

	wg.Wait()
	if err := cmd.Wait(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if len(times) == 0 {
			return nil, fmt.Errorf("%w: scene detection failed: %v", ErrUnsupportedMedia, err)
		}
	}

	times = dedupeTimes(times)
	if len(times) == 0 {
		return nil, fmt.Errorf(
			"%w above threshold %.2f; lower the threshold or choose another sampling method",
			ErrNoSceneChanges,
			threshold,
		)
	}
	return pickEvenly(times, count), nil
}

func pickEvenly(values []float64, count int) []float64 {
	if count < 1 || len(values) <= count {
		return values
	}
	if count == 1 {
		return []float64{values[len(values)/2]}
	}

	result := make([]float64, count)
	last := len(values) - 1
	for index := range result {
		source := int(math.Round(float64(index) * float64(last) / float64(count-1)))
		result[index] = values[source]
	}
	return result
}

func dedupeTimes(values []float64) []float64 {
	sort.Float64s(values)
	unique := values[:0]
	for _, value := range values {
		if len(unique) == 0 || value-unique[len(unique)-1] > 1e-3 {
			unique = append(unique, value)
		}
	}
	return unique
}

func parseSceneTimestamp(line string) (float64, bool) {
	match := scenePTS.FindStringSubmatch(line)
	if match == nil {
		return 0, false
	}
	return parseTimestamp(match[1])
}

func parseTimestamp(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" || value == "N/A" {
		return 0, false
	}
	timestamp, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(timestamp) || math.IsInf(timestamp, 0) || timestamp < 0 {
		return 0, false
	}
	return timestamp, true
}
