// Package jobs runs background media tasks with progress reporting, cancellation,
// and SSE-friendly event subscriptions.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// ErrNotFound means the requested job does not exist.
var ErrNotFound = errors.New("job not found")

// State is a job lifecycle state.
type State string

const (
	StateQueued    State = "queued"
	StateRunning   State = "running"
	StateCompleted State = "completed"
	StateFailed    State = "failed"
	StateCancelled State = "cancelled"
)

// Progress is the normalized progress reported by a task.
type Progress struct {
	Phase     string
	Percent   int
	Processed int
	Total     int
}

// Job is an immutable snapshot of one background task.
type Job struct {
	ID         string
	Type       string
	SourceID   string
	State      State
	Progress   Progress
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
	Error      string
	Result     any
}

// Event is one SSE event emitted for a job.
type Event struct {
	Type string
	Job  Job
}

// Spec describes a task submitted to the manager.
type Spec struct {
	Type     string
	SourceID string
	Run      func(ctx context.Context, report func(Progress)) (any, error)
}

type jobState struct {
	Job
	ctx      context.Context
	cancel   context.CancelFunc
	run      func(ctx context.Context, report func(Progress)) (any, error)
	subs     map[chan Event]struct{}
	terminal bool
}

// Manager runs a bounded worker pool and retains recent job snapshots.
type Manager struct {
	mu      sync.Mutex
	jobs    map[string]*jobState
	order   []string
	queue   chan *jobState
	workers int
	retain  int
	locks   keyedLocks
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	now     func() time.Time
}

// New starts a manager with the given number of workers.
func New(workers int) *Manager {
	if workers < 1 {
		workers = 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		jobs:    make(map[string]*jobState),
		queue:   make(chan *jobState, 256),
		workers: workers,
		retain:  200,
		locks:   keyedLocks{locks: make(map[string]*keyedLock)},
		ctx:     ctx,
		cancel:  cancel,
		now:     time.Now,
	}

	m.wg.Add(workers)
	for range workers {
		go m.worker()
	}

	return m
}

// Submit queues a task and returns its initial snapshot.
func (m *Manager) Submit(spec Spec) Job {
	jobCtx, cancel := context.WithCancel(m.ctx)
	now := m.now().UTC()
	state := &jobState{
		Job: Job{
			ID:        newID(),
			Type:      spec.Type,
			SourceID:  spec.SourceID,
			State:     StateQueued,
			Progress:  Progress{Phase: "queued"},
			CreatedAt: now,
		},
		ctx:    jobCtx,
		cancel: cancel,
		run:    spec.Run,
		subs:   make(map[chan Event]struct{}),
	}

	m.mu.Lock()
	m.jobs[state.ID] = state
	m.order = append(m.order, state.ID)
	m.evictLocked()
	snapshot := state.Job
	m.mu.Unlock()

	select {
	case m.queue <- state:
	case <-m.ctx.Done():
		m.finish(state, StateCancelled, "job cancelled", nil)
	}

	return snapshot
}

// Get returns a snapshot of a job.
func (m *Manager) Get(id string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	state, ok := m.jobs[id]
	if !ok {
		return Job{}, false
	}
	return state.Job, true
}

// Cancel requests cancellation. It reports whether the job exists. Queued jobs
// move to cancelled immediately; running jobs stop when their task returns.
func (m *Manager) Cancel(id string) (Job, bool) {
	m.mu.Lock()
	state, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return Job{}, false
	}
	if state.terminal {
		snapshot := state.Job
		m.mu.Unlock()
		return snapshot, true
	}

	wasQueued := state.State == StateQueued
	state.cancel()
	snapshot := state.Job
	m.mu.Unlock()

	if wasQueued {
		m.finish(state, StateCancelled, "job cancelled", nil)
	}
	return snapshot, true
}

// Subscribe returns the current snapshot and a channel that receives progress
// and terminal events. The returned function unsubscribes.
func (m *Manager) Subscribe(id string) (Job, <-chan Event, func(), bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	state, ok := m.jobs[id]
	if !ok {
		return Job{}, nil, nil, false
	}

	snapshot := state.Job
	if state.terminal {
		ch := make(chan Event, 2)
		ch <- Event{Type: "job.progress", Job: snapshot}
		ch <- Event{Type: terminalEvent(state.State), Job: snapshot}
		close(ch)
		return snapshot, ch, func() {}, true
	}

	ch := make(chan Event, 128)
	state.subs[ch] = struct{}{}
	unsubscribe := func() {
		m.mu.Lock()
		delete(state.subs, ch)
		m.mu.Unlock()
	}
	return snapshot, ch, unsubscribe, true
}

// Close stops workers and cancels all unfinished jobs.
func (m *Manager) Close() {
	m.cancel()

	m.mu.Lock()
	pending := make([]*jobState, 0)
	for _, state := range m.jobs {
		if !state.terminal {
			pending = append(pending, state)
		}
	}
	m.mu.Unlock()

	for _, state := range pending {
		state.cancel()
		m.finish(state, StateCancelled, "server shutting down", nil)
	}

	m.wg.Wait()
}

func (m *Manager) worker() {
	defer m.wg.Done()

	for {
		select {
		case <-m.ctx.Done():
			return
		case state := <-m.queue:
			m.run(state)
		}
	}
}

func (m *Manager) run(state *jobState) {
	unlock := m.locks.Lock(state.Type + "|" + state.SourceID)
	defer unlock()

	m.mu.Lock()
	if state.terminal {
		m.mu.Unlock()
		return
	}
	if state.ctx.Err() != nil {
		m.mu.Unlock()
		m.finish(state, StateCancelled, "job cancelled", nil)
		return
	}

	now := m.now().UTC()
	state.State = StateRunning
	state.StartedAt = &now
	state.Progress = Progress{Phase: "start"}
	snapshot := state.Job
	m.mu.Unlock()

	m.publish(state, Event{Type: "job.progress", Job: snapshot})

	result, err := state.run(state.ctx, func(progress Progress) {
		m.report(state, progress)
	})

	switch {
	case state.ctx.Err() != nil:
		m.finish(state, StateCancelled, "job cancelled", nil)
	case err != nil:
		m.finish(state, StateFailed, summarize(err), nil)
	default:
		m.finish(state, StateCompleted, "", result)
	}
}

func (m *Manager) report(state *jobState, progress Progress) {
	if progress.Percent == 0 && progress.Total > 0 {
		progress.Percent = progress.Processed * 100 / progress.Total
	}
	if progress.Percent < 0 {
		progress.Percent = 0
	}
	if progress.Percent > 100 {
		progress.Percent = 100
	}

	m.mu.Lock()
	if state.terminal {
		m.mu.Unlock()
		return
	}
	state.Progress = progress
	snapshot := state.Job
	m.mu.Unlock()

	m.publish(state, Event{Type: "job.progress", Job: snapshot})
}

func (m *Manager) publish(state *jobState, event Event) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if state.terminal {
		return
	}
	for ch := range state.subs {
		select {
		case ch <- event:
		default:
		}
	}
}

func (m *Manager) finish(state *jobState, outcome State, detail string, result any) {
	m.mu.Lock()
	if state.terminal {
		m.mu.Unlock()
		return
	}

	now := m.now().UTC()
	state.State = outcome
	state.FinishedAt = &now
	state.Error = detail
	state.Result = result
	state.terminal = true
	if outcome == StateCompleted {
		state.Progress.Percent = 100
	}
	if state.Progress.Phase == "" || state.Progress.Phase == "queued" {
		state.Progress.Phase = string(outcome)
	}
	event := Event{Type: terminalEvent(outcome), Job: state.Job}

	for ch := range state.subs {
		for len(ch) > 0 {
			select {
			case <-ch:
			default:
			}
		}
		select {
		case ch <- event:
		default:
		}
		close(ch)
	}
	state.subs = make(map[chan Event]struct{})
	m.mu.Unlock()

	state.cancel()
}

func (m *Manager) evictLocked() {
	excess := len(m.order) - m.retain
	if excess <= 0 {
		return
	}

	kept := make([]string, 0, len(m.order))
	for _, id := range m.order {
		state := m.jobs[id]
		if excess > 0 && state != nil && state.terminal {
			delete(m.jobs, id)
			excess--
			continue
		}
		kept = append(kept, id)
	}
	m.order = kept
}

func terminalEvent(state State) string {
	switch state {
	case StateCompleted:
		return "job.completed"
	case StateFailed:
		return "job.failed"
	case StateCancelled:
		return "job.cancelled"
	default:
		return "job.progress"
	}
}

func summarize(err error) string {
	message := err.Error()
	if len(message) > 500 {
		message = message[len(message)-500:]
	}
	return message
}

func newID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "job_" + time.Now().UTC().Format("20060102150405.000000000")
	}
	return "job_" + hex.EncodeToString(buf)
}

type keyedLock struct {
	mu   sync.Mutex
	refs int
}

type keyedLocks struct {
	mu    sync.Mutex
	locks map[string]*keyedLock
}

func (k *keyedLocks) Lock(key string) func() {
	k.mu.Lock()
	entry := k.locks[key]
	if entry == nil {
		entry = &keyedLock{}
		k.locks[key] = entry
	}
	entry.refs++
	k.mu.Unlock()

	entry.mu.Lock()

	return func() {
		entry.mu.Unlock()

		k.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(k.locks, key)
		}
		k.mu.Unlock()
	}
}
