// Package playback decides how a source should play and owns remux and HLS
// playback sessions.
package playback

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/media"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/sources"
)

var (
	// ErrSessionNotFound means the playback session id is unknown.
	ErrSessionNotFound = errors.New("playback session not found")
	// ErrNotReady means an HLS playlist or segment has not been produced yet.
	ErrNotReady = errors.New("playback is not ready")
	// ErrTranscodeFailed means remuxing or starting an HLS transcode failed.
	ErrTranscodeFailed = errors.New("transcode failed")
)

const (
	sessionIdleTTL = 30 * time.Minute
	playlistWait   = 8 * time.Second
	segmentWait    = 5 * time.Second

	hdrTonemapChain = "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv,format=yuv420p"
)

var segmentPattern = regexp.MustCompile(`^seg_[0-9]{5}\.m4s$`)

// Session is one active playback decision and its resources.
type Session struct {
	ID       string
	SourceID string
	Mode     media.PlaybackMode
	URL      string
	Mime     string
	Reason   string
	Width    int
	Height   int

	dir        string
	mediaID    string
	cancel     context.CancelFunc
	done       chan struct{}
	exitErr    error
	lastAccess time.Time
}

// OpenedFile is a file ready to be served with HTTP range support.
type OpenedFile struct {
	File         *os.File
	Info         os.FileInfo
	ContentType  string
	CacheControl string
}

// Service owns playback sessions and the FFmpeg processes backing them.
type Service struct {
	cache       *cache.Store
	ffmpegPath  string
	maxLongSide int
	encoder     platform.H264Encoder
	hdrTonemap  bool
	now         func() time.Time

	mu       sync.Mutex
	sessions map[string]*Session

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New builds a playback service and cleans stale ephemeral session files.
func New(store *cache.Store, ffmpegPath string, maxLongSide int, encoder platform.H264Encoder, hdrTonemap bool) *Service {
	if maxLongSide <= 0 {
		maxLongSide = 1920
	}
	if encoder.Name == "" {
		encoder.Name = "libx264"
	}
	if ffmpegPath == "" {
		encoder = platform.H264Encoder{Name: "libx264"}
	}

	ctx, cancel := context.WithCancel(context.Background())
	service := &Service{
		cache:       store,
		ffmpegPath:  ffmpegPath,
		maxLongSide: maxLongSide,
		encoder:     encoder,
		hdrTonemap:  hdrTonemap,
		now:         time.Now,
		sessions:    make(map[string]*Session),
		ctx:         ctx,
		cancel:      cancel,
	}

	_ = os.RemoveAll(filepath.Join(store.Root(), "playback"))
	_ = os.MkdirAll(filepath.Join(store.Root(), "playback"), 0o755)

	service.wg.Add(1)
	go service.janitor()

	return service
}

// Encoder reports the H.264 encoder selected for this process.
func (s *Service) Encoder() platform.H264Encoder {
	return s.encoder
}

// Create decides how to play a source and starts a session when needed.
// strategy may be empty or "hls" to force transcoding.
func (s *Service) Create(ctx context.Context, source sources.Source, caps *Capabilities, strategy string) (Session, error) {
	decision := Decide(source.Probe, ContainerFromPath(source.Path), caps)
	if strategy == string(media.PlaybackHLS) && decision.Mode != media.PlaybackNativeImage {
		decision = Decision{Mode: media.PlaybackHLS, Mime: hlsMime, Reason: "client requested transcoding"}
	}
	decision = describeTranscode(source.Probe.Video, decision, s.hdrTonemap)

	switch decision.Mode {
	case media.PlaybackNativeImage:
		return Session{
			SourceID: source.ID,
			Mode:     decision.Mode,
			URL:      "/v1/sources/" + source.ID + "/stream",
			Mime:     decision.Mime,
			Reason:   decision.Reason,
			Width:    source.Probe.Video.Width,
			Height:   source.Probe.Video.Height,
		}, nil
	case media.PlaybackDirect:
		return Session{
			SourceID: source.ID,
			Mode:     decision.Mode,
			URL:      "/v1/sources/" + source.ID + "/stream",
			Mime:     decision.Mime,
			Reason:   decision.Reason,
		}, nil
	case media.PlaybackUnsupported:
		return Session{SourceID: source.ID, Mode: decision.Mode, Reason: decision.Reason}, nil
	}

	if s.ffmpegPath == "" {
		return Session{}, media.ErrFFmpegUnavailable
	}

	if decision.Mode == media.PlaybackRemux {
		return s.createRemux(ctx, source, decision)
	}
	return s.createHLS(source, decision)
}

// OpenMaster waits briefly for the HLS playlist and opens it.
func (s *Service) OpenMaster(ctx context.Context, id string) (*OpenedFile, error) {
	session, ok := s.lookup(id)
	if !ok {
		return nil, ErrSessionNotFound
	}
	if session.Mode != media.PlaybackHLS {
		return nil, fmt.Errorf("%w: session is not HLS", ErrSessionNotFound)
	}

	path := filepath.Join(session.dir, "master.m3u8")
	deadline := time.Now().Add(playlistWait)
	for {
		file, info, err := openIfReady(path)
		if err == nil {
			return &OpenedFile{
				File:         file,
				Info:         info,
				ContentType:  hlsMime,
				CacheControl: "no-cache",
			}, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, s.notReady(session, "playlist")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// OpenFile opens a playlist, init segment, media segment, or remuxed file.
func (s *Service) OpenFile(ctx context.Context, id, name string) (*OpenedFile, error) {
	session, ok := s.lookup(id)
	if !ok {
		return nil, ErrSessionNotFound
	}

	if session.Mode == media.PlaybackRemux {
		if name != "media.mp4" {
			return nil, ErrSessionNotFound
		}
		asset, err := s.cache.OpenMedia(session.mediaID)
		if err != nil {
			return nil, err
		}
		return &OpenedFile{
			File:         asset.File,
			Info:         asset.Info,
			ContentType:  "video/mp4",
			CacheControl: "private, max-age=31536000, immutable",
		}, nil
	}

	if session.Mode != media.PlaybackHLS {
		return nil, ErrSessionNotFound
	}
	if name != "master.m3u8" && name != "init.mp4" && !segmentPattern.MatchString(name) {
		return nil, ErrSessionNotFound
	}

	path := filepath.Join(session.dir, name)
	deadline := time.Now().Add(segmentWait)
	for {
		file, info, err := openIfReady(path)
		if err == nil {
			return &OpenedFile{
				File:         file,
				Info:         info,
				ContentType:  hlsContentType(name),
				CacheControl: hlsCacheControl(name),
			}, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if name == "master.m3u8" {
			return s.OpenMaster(ctx, id)
		}
		if time.Now().After(deadline) {
			return nil, s.notReady(session, "segment")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// Delete terminates a session and cleans its ephemeral files.
func (s *Service) Delete(id string) error {
	s.mu.Lock()
	session, ok := s.sessions[id]
	if !ok {
		s.mu.Unlock()
		return ErrSessionNotFound
	}
	delete(s.sessions, id)
	s.mu.Unlock()

	s.stop(session)
	return nil
}

// Close stops all sessions and the janitor.
func (s *Service) Close() {
	s.cancel()

	s.mu.Lock()
	sessions := make([]*Session, 0, len(s.sessions))
	for _, session := range s.sessions {
		sessions = append(sessions, session)
	}
	s.sessions = make(map[string]*Session)
	s.mu.Unlock()

	for _, session := range sessions {
		s.stop(session)
	}
	s.wg.Wait()
}

func (s *Service) createRemux(ctx context.Context, source sources.Source, decision Decision) (Session, error) {
	params := []byte("remux\x00" + fmt.Sprint(decision.AudioIncompatible))
	assetID := cache.MediaAssetID(source.Fingerprint, params)

	if !s.cache.MediaReady(assetID) {
		err := s.cache.WriteMedia(assetID, func(output string) error {
			return runRemux(ctx, s.ffmpegPath, source.Path, output, decision.AudioIncompatible)
		})
		if err != nil {
			return Session{}, err
		}
	}

	id := newSessionID()
	session := &Session{
		ID:         id,
		SourceID:   source.ID,
		Mode:       media.PlaybackRemux,
		URL:        "/v1/playback/" + id + "/media.mp4",
		Mime:       "video/mp4",
		Reason:     decision.Reason,
		mediaID:    assetID,
		lastAccess: s.now(),
	}
	s.mu.Lock()
	s.sessions[id] = session
	s.mu.Unlock()

	return *session, nil
}

func (s *Service) createHLS(source sources.Source, decision Decision) (Session, error) {
	id := newSessionID()
	dir := filepath.Join(s.cache.Root(), "playback", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Session{}, err
	}

	ctx, cancel := context.WithCancel(s.ctx)
	logFile, err := os.Create(filepath.Join(dir, "ffmpeg.log"))
	if err != nil {
		cancel()
		_ = os.RemoveAll(dir)
		return Session{}, err
	}

	cmd := exec.CommandContext(ctx, s.ffmpegPath, s.hlsArgs(source.Path, isHDRVideo(source.Probe.Video))...)
	cmd.Dir = dir
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		cancel()
		_ = os.RemoveAll(dir)
		return Session{}, fmt.Errorf("%w: %v", ErrTranscodeFailed, err)
	}

	session := &Session{
		ID:         id,
		SourceID:   source.ID,
		Mode:       media.PlaybackHLS,
		URL:        "/v1/playback/" + id + "/master.m3u8",
		Mime:       hlsMime,
		Reason:     decision.Reason,
		dir:        dir,
		cancel:     cancel,
		done:       make(chan struct{}),
		lastAccess: s.now(),
	}

	s.mu.Lock()
	s.sessions[id] = session
	s.mu.Unlock()

	go func() {
		waitErr := cmd.Wait()
		_ = logFile.Close()

		s.mu.Lock()
		session.exitErr = waitErr
		close(session.done)
		s.mu.Unlock()

		cancel()
	}()

	return *session, nil
}

func (s *Service) hlsArgs(input string, hdr bool) []string {
	filters := fmt.Sprintf(
		"scale='min(%d,iw)':'min(%d,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2:flags=lanczos",
		s.maxLongSide, s.maxLongSide,
	)
	if hdr && s.hdrTonemap {
		filters += "," + hdrTonemapChain
	} else {
		filters += ",format=yuv420p"
	}

	args := []string{
		"-hide_banner", "-v", "error", "-nostdin", "-y",
		"-i", input,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", filters,
		"-c:v", s.encoder.Name,
	}

	if s.encoder.Name == "libx264" {
		args = append(args, "-preset", "veryfast", "-crf", "21", "-profile:v", "high")
	} else {
		args = append(args, "-b:v", "5M", "-profile:v", "high")
	}

	args = append(args,
		"-g", "48", "-keyint_min", "48", "-sc_threshold", "0",
		"-c:a", "aac", "-b:a", "160k", "-ac", "2",
		"-f", "hls", "-hls_time", "2", "-hls_playlist_type", "event",
		"-hls_segment_type", "fmp4",
		"-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", "seg_%05d.m4s",
		"master.m3u8",
	)

	return args
}

func isHDRVideo(video *media.VideoStream) bool {
	return video != nil && isHDR(video.ColorTransfer)
}

func describeTranscode(video *media.VideoStream, decision Decision, tonemap bool) Decision {
	if decision.Mode != media.PlaybackHLS || video == nil {
		return decision
	}

	var notes []string
	if isHDR(video.ColorTransfer) {
		if tonemap {
			notes = append(notes, "HDR tone mapping applied")
		} else {
			notes = append(notes, "HDR tone mapping unavailable; colors may be inaccurate")
		}
	}
	if video.HasAlpha {
		notes = append(notes, "alpha channel is dropped by H.264 transcoding")
	}
	if len(notes) == 0 {
		return decision
	}
	if decision.Reason == "" {
		decision.Reason = strings.Join(notes, "; ")
	} else {
		decision.Reason += "; " + strings.Join(notes, "; ")
	}
	return decision
}

func (s *Service) lookup(id string) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[id]
	if !ok {
		return nil, false
	}
	session.lastAccess = s.now()
	return session, true
}

func (s *Service) stop(session *Session) {
	if session.cancel != nil {
		session.cancel()
	}
	if session.dir != "" {
		go func() {
			if session.done != nil {
				select {
				case <-session.done:
				case <-time.After(2 * time.Second):
				}
			}
			_ = os.RemoveAll(session.dir)
		}()
	}
}

func (s *Service) janitor() {
	defer s.wg.Done()

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}

		now := s.now()
		var expired []*Session
		s.mu.Lock()
		for id, session := range s.sessions {
			if session.Mode == media.PlaybackHLS && now.Sub(session.lastAccess) > sessionIdleTTL {
				delete(s.sessions, id)
				expired = append(expired, session)
			}
		}
		s.mu.Unlock()

		for _, session := range expired {
			s.stop(session)
		}
	}
}

func runRemux(ctx context.Context, ffmpegPath, input, output string, muteAudio bool) error {
	args := []string{
		"-hide_banner", "-v", "error", "-nostdin", "-y",
		"-i", input,
		"-map", "0:v:0",
	}
	if muteAudio {
		args = append(args, "-an")
	} else {
		args = append(args, "-map", "0:a:0?")
	}
	args = append(args,
		"-c", "copy",
		"-movflags", "+faststart",
		output,
	)

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return fmt.Errorf("%w: %v: %s", ErrTranscodeFailed, err, tail(stderr.String()))
	}
	return nil
}

func openIfReady(path string) (*os.File, os.FileInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if info.IsDir() || info.Size() == 0 {
		_ = file.Close()
		return nil, nil, os.ErrNotExist
	}
	return file, info, nil
}

func (s *Service) notReady(session *Session, what string) error {
	detail := ""
	if data, err := os.ReadFile(filepath.Join(session.dir, "ffmpeg.log")); err == nil {
		detail = tail(string(data))
	}
	if detail == "" {
		return fmt.Errorf("%w: %s is not ready", ErrNotReady, what)
	}
	return fmt.Errorf("%w: %s is not ready: %s", ErrNotReady, what, detail)
}

func hlsContentType(name string) string {
	switch {
	case name == "master.m3u8":
		return hlsMime
	case name == "init.mp4":
		return "video/mp4"
	case segmentPattern.MatchString(name):
		return "video/iso.segment"
	default:
		return "application/octet-stream"
	}
}

func hlsCacheControl(name string) string {
	if name == "master.m3u8" {
		return "no-cache"
	}
	return "private, max-age=31536000, immutable"
}

func tail(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 2000 {
		return value[len(value)-2000:]
	}
	return value
}

func newSessionID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "ps_" + time.Now().UTC().Format("20060102150405.000000000")
	}
	return "ps_" + hex.EncodeToString(buf)
}
