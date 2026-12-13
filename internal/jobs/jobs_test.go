package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestManagerCompletesWithProgress(t *testing.T) {
	manager := New(2)
	t.Cleanup(manager.Close)

	job := manager.Submit(Spec{
		Type:     "sheet",
		SourceID: "src_test",
		Run: func(_ context.Context, report func(Progress)) (any, error) {
			report(Progress{Phase: "extract", Processed: 1, Total: 2})
			report(Progress{Phase: "extract", Processed: 2, Total: 2})
			return "done", nil
		},
	})

	completed := waitForState(t, manager, job.ID, StateCompleted)
	if completed.Result != "done" {
		t.Fatalf("result = %#v, want done", completed.Result)
	}
	if completed.Progress.Percent != 100 {
		t.Errorf("percent = %d, want 100", completed.Progress.Percent)
	}
	if completed.StartedAt == nil || completed.FinishedAt == nil {
		t.Error("startedAt or finishedAt is missing")
	}
}

func TestManagerReportsProgressThroughSubscription(t *testing.T) {
	manager := New(1)
	t.Cleanup(manager.Close)

	release := make(chan struct{})
	job := manager.Submit(Spec{
		Type: "sheet",
		Run: func(_ context.Context, report func(Progress)) (any, error) {
			report(Progress{Phase: "extract", Processed: 1, Total: 4})
			<-release
			return nil, nil
		},
	})

	_, events, unsubscribe, ok := manager.Subscribe(job.ID)
	if !ok {
		t.Fatal("subscribe failed")
	}
	defer unsubscribe()

	sawProgress := false
	for {
		select {
		case event := <-events:
			if event.Type == "job.progress" && event.Job.Progress.Processed == 1 {
				sawProgress = true
			}
			if event.Type == "job.completed" {
				if !sawProgress {
					t.Error("completed event arrived without progress")
				}
				return
			}
			if event.Type == "job.failed" {
				t.Fatalf("job failed: %s", event.Job.Error)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for progress")
		}
		select {
		case <-release:
		default:
			close(release)
		}
	}
}

func TestManagerCancelsQueuedJob(t *testing.T) {
	manager := New(1)
	t.Cleanup(manager.Close)

	blocker := make(chan struct{})
	first := manager.Submit(Spec{
		Type: "sheet",
		Run: func(ctx context.Context, _ func(Progress)) (any, error) {
			select {
			case <-blocker:
				return nil, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	})
	second := manager.Submit(Spec{
		Type: "sheet",
		Run: func(context.Context, func(Progress)) (any, error) {
			return nil, nil
		},
	})

	waitForState(t, manager, first.ID, StateRunning)
	if _, ok := manager.Cancel(second.ID); !ok {
		t.Fatal("cancel did not find job")
	}
	cancelled := waitForState(t, manager, second.ID, StateCancelled)
	if cancelled.Error == "" {
		t.Error("cancelled job has no reason")
	}

	close(blocker)
	waitForState(t, manager, first.ID, StateCompleted)
}

func TestManagerCancelsRunningJob(t *testing.T) {
	manager := New(1)
	t.Cleanup(manager.Close)

	started := make(chan struct{})
	job := manager.Submit(Spec{
		Type: "sheet",
		Run: func(ctx context.Context, _ func(Progress)) (any, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		},
	})

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("task did not start")
	}

	if _, ok := manager.Cancel(job.ID); !ok {
		t.Fatal("cancel did not find job")
	}
	waitForState(t, manager, job.ID, StateCancelled)
}

func TestSubscribeToTerminalJobSendsSnapshot(t *testing.T) {
	manager := New(1)
	t.Cleanup(manager.Close)

	job := manager.Submit(Spec{
		Type: "sheet",
		Run: func(context.Context, func(Progress)) (any, error) {
			return nil, errors.New("boom")
		},
	})
	waitForState(t, manager, job.ID, StateFailed)

	_, events, unsubscribe, ok := manager.Subscribe(job.ID)
	if !ok {
		t.Fatal("subscribe failed")
	}
	defer unsubscribe()

	first, ok := <-events
	if !ok {
		t.Fatal("terminal channel closed without an event")
	}
	if first.Type != "job.progress" {
		t.Errorf("first event type = %q, want job.progress", first.Type)
	}

	event, ok := <-events
	if !ok {
		t.Fatal("terminal channel closed without a terminal event")
	}
	if event.Type != "job.failed" {
		t.Errorf("event type = %q, want job.failed", event.Type)
	}
	if event.Job.Error != "boom" {
		t.Errorf("error = %q, want boom", event.Job.Error)
	}
}

func waitForState(t *testing.T, manager *Manager, id string, want State) Job {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := manager.Get(id)
		if !ok {
			t.Fatalf("job %s disappeared", id)
		}
		if job.State == want {
			return job
		}
		time.Sleep(5 * time.Millisecond)
	}

	job, _ := manager.Get(id)
	t.Fatalf("job state = %q, want %q", job.State, want)
	return Job{}
}
