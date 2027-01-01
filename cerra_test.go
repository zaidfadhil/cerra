package cerra_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zaidfadhil/cerra"
)

func TestEnqueue(t *testing.T) {
	queue := cerra.NewQueue(cerra.NewInMemoryBackend(), 1)

	task := &cerra.Task{
		ID:      "test_task",
		Payload: []byte("test_payload"),
	}

	err := queue.Enqueue(task)
	if err != nil {
		t.Errorf("enqueu error: %v", err)
	}
}

func TestAddHandler(t *testing.T) {
	queue := cerra.NewQueue(cerra.NewInMemoryBackend(), 1)

	queue.AddHandler(func(ctx context.Context, t *cerra.Task) error {
		return nil
	})

	queue.Start()
	defer queue.Close()

	task := &cerra.Task{
		ID:      "test_task",
		Payload: []byte("test_payload"),
	}

	err := queue.Enqueue(task)
	if err != nil {
		t.Errorf("enqueu error: %v", err)
	}
}

func TestTaskRetry(t *testing.T) {
	queue := cerra.NewQueue(cerra.NewInMemoryBackend(), 1)

	var taskRetryCount int32

	queue.AddHandler(func(ctx context.Context, t *cerra.Task) error {
		atomic.AddInt32(&taskRetryCount, 1)
		return errors.New("retry error")
	})

	queue.Start()
	defer queue.Close()

	task := &cerra.Task{
		ID:         "test_task",
		Payload:    []byte("test_payload"),
		RetryLimit: 5,
	}

	err := queue.Enqueue(task)
	if err != nil {
		t.Errorf("enqueue error: %v", err)
	}

	time.Sleep(500 * time.Millisecond)

	if atomic.LoadInt32(&taskRetryCount) != 6 {
		t.Errorf("wrong task retry count. %v", taskRetryCount)
	}
}

func TestZeroTimeoutTaskGetsLiveContext(t *testing.T) {
	queue := cerra.NewQueue(cerra.NewInMemoryBackend(), 1)
	type result struct {
		err         error
		hasDeadline bool
		remaining   time.Duration
	}
	resCh := make(chan result, 1)

	queue.AddHandler(func(ctx context.Context, _ *cerra.Task) error {
		deadline, ok := ctx.Deadline()
		resCh <- result{
			err:         ctx.Err(),
			hasDeadline: ok,
			remaining:   time.Until(deadline),
		}
		return nil
	})

	queue.Start()
	defer queue.Close()

	if err := queue.Enqueue(&cerra.Task{ID: "zero_timeout", Payload: []byte("payload")}); err != nil {
		t.Fatalf("enqueue error: %v", err)
	}

	select {
	case res := <-resCh:
		if res.err != nil {
			t.Fatalf("expected live context for zero-timeout task, got %v", res.err)
		}
		if !res.hasDeadline {
			t.Fatal("expected deadline to be set for zero-timeout task")
		}
		if res.remaining < cerra.DefaultTaskTimeout-5*time.Second || res.remaining > cerra.DefaultTaskTimeout {
			t.Fatalf("unexpected remaining timeout %v (default %v)", res.remaining, cerra.DefaultTaskTimeout)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handler")
	}
}

func TestNewTaskDefaultTimeout(t *testing.T) {
	t1 := cerra.NewTask([]byte("a"))
	t2 := cerra.NewTaskWithID("id", []byte("b"))
	if t1.Timeout != cerra.DefaultTaskTimeout {
		t.Errorf("NewTask timeout = %v, want %v", t1.Timeout, cerra.DefaultTaskTimeout)
	}
	if t2.Timeout != cerra.DefaultTaskTimeout {
		t.Errorf("NewTaskWithID timeout = %v, want %v", t2.Timeout, cerra.DefaultTaskTimeout)
	}
}

func TestTaskTimeoutExpiresAndRetries(t *testing.T) {
	queue := cerra.NewQueue(cerra.NewInMemoryBackend(), 1)
	var attempts atomic.Int32
	doneCh := make(chan error, 2)

	queue.AddHandler(func(ctx context.Context, _ *cerra.Task) error {
		attempts.Add(1)
		<-ctx.Done()
		doneCh <- ctx.Err()
		return ctx.Err()
	})

	queue.Start()
	defer queue.Close()

	task := cerra.NewTask([]byte("slow"))
	task.SetTimeout(15 * time.Millisecond)
	task.SetRetryLimit(1)
	if err := queue.Enqueue(task); err != nil {
		t.Fatalf("enqueue error: %v", err)
	}

	for i := 0; i < 2; i++ {
		select {
		case err := <-doneCh:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("attempt %d err = %v, want %v", i+1, err, context.DeadlineExceeded)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for attempt %d", i+1)
		}
	}

	if got := attempts.Load(); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

func TestTaskTimeoutSucceedsBeforeDeadline(t *testing.T) {
	queue := cerra.NewQueue(cerra.NewInMemoryBackend(), 1)
	doneCh := make(chan error, 1)

	queue.AddHandler(func(ctx context.Context, _ *cerra.Task) error {
		doneCh <- ctx.Err()
		return nil
	})

	queue.Start()
	defer queue.Close()

	task := cerra.NewTask([]byte("fast"))
	task.SetTimeout(2 * time.Second)
	if err := queue.Enqueue(task); err != nil {
		t.Fatalf("enqueue error: %v", err)
	}

	select {
	case err := <-doneCh:
		if err != nil {
			t.Fatalf("expected nil ctx error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handler")
	}
}
