package services

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type fakeGradingRedis struct {
	mu    sync.Mutex
	lists map[string][]string
}

func newFakeGradingRedis() *fakeGradingRedis {
	return &fakeGradingRedis{lists: make(map[string][]string)}
}

func (f *fakeGradingRedis) LPush(ctx context.Context, key string, values ...interface{}) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range values {
		var s string
		switch val := v.(type) {
		case string:
			s = val
		case []byte:
			s = string(val)
		}
		f.lists[key] = append([]string{s}, f.lists[key]...)
	}
	return redis.NewIntResult(int64(len(f.lists[key])), nil)
}

func (f *fakeGradingRedis) BRPop(ctx context.Context, timeout time.Duration, keys ...string) *redis.StringSliceCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, key := range keys {
		items := f.lists[key]
		if len(items) > 0 {
			last := items[len(items)-1]
			f.lists[key] = items[:len(items)-1]
			return redis.NewStringSliceResult([]string{key, last}, nil)
		}
	}
	return redis.NewStringSliceResult(nil, redis.Nil)
}

func (f *fakeGradingRedis) snapshot(key string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.lists[key]))
	copy(out, f.lists[key])
	return out
}

func TestProcessGradingMessage_SuccessDoesNotRequeue(t *testing.T) {
	fake := newFakeGradingRedis()
	subID := uuid.New()
	raw, _ := json.Marshal(GradingJob{SubmissionID: subID})

	err := processGradingMessage(context.Background(), fake, string(raw), func(id uuid.UUID) error {
		if id != subID {
			t.Fatalf("expected %s, got %s", subID, id)
		}
		return nil
	}, 0)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if got := len(fake.snapshot(GradingQueueKey)); got != 0 {
		t.Fatalf("expected empty main queue, got %d", got)
	}
	if got := len(fake.snapshot(GradingDLQKey)); got != 0 {
		t.Fatalf("expected empty DLQ, got %d", got)
	}
}

func TestProcessGradingMessage_RetriesOnErrorUntilMaxThenDLQ(t *testing.T) {
	fake := newFakeGradingRedis()
	subID := uuid.New()
	raw, _ := json.Marshal(GradingJob{SubmissionID: subID, Attempts: 0})

	// Fail Attempts 1..MaxGradingAttempts-1 -> re-queued to GradingQueueKey
	currentRaw := string(raw)
	for attempt := 1; attempt < MaxGradingAttempts; attempt++ {
		err := processGradingMessage(context.Background(), fake, currentRaw, func(uuid.UUID) error {
			return errors.New("gemini 503")
		}, 0)
		if err == nil {
			t.Fatalf("attempt %d: expected error", attempt)
		}
		q := fake.snapshot(GradingQueueKey)
		if len(q) != 1 {
			t.Fatalf("attempt %d: expected 1 item in retry queue, got %d", attempt, len(q))
		}
		if dlq := fake.snapshot(GradingDLQKey); len(dlq) != 0 {
			t.Fatalf("attempt %d: expected empty DLQ, got %d", attempt, len(dlq))
		}
		// Pop for next attempt
		res, _ := fake.BRPop(context.Background(), 0, GradingQueueKey).Result()
		currentRaw = res[1]

		var job GradingJob
		if err := json.Unmarshal([]byte(currentRaw), &job); err != nil {
			t.Fatalf("unmarshal retry job: %v", err)
		}
		if job.Attempts != attempt {
			t.Fatalf("expected Attempts=%d, got %d", attempt, job.Attempts)
		}
		if job.LastError != "gemini 503" {
			t.Fatalf("expected LastError='gemini 503', got %q", job.LastError)
		}
	}

	// Final attempt hits MaxGradingAttempts -> moved to DLQ
	err := processGradingMessage(context.Background(), fake, currentRaw, func(uuid.UUID) error {
		return errors.New("gemini still down")
	}, 0)
	if err == nil {
		t.Fatalf("expected error on final attempt")
	}
	if q := fake.snapshot(GradingQueueKey); len(q) != 0 {
		t.Fatalf("expected empty main queue after DLQ move, got %d", len(q))
	}
	dlq := fake.snapshot(GradingDLQKey)
	if len(dlq) != 1 {
		t.Fatalf("expected 1 item in DLQ, got %d", len(dlq))
	}
	var dlqJob GradingJob
	if err := json.Unmarshal([]byte(dlq[0]), &dlqJob); err != nil {
		t.Fatalf("unmarshal DLQ job: %v", err)
	}
	if dlqJob.Attempts != MaxGradingAttempts {
		t.Fatalf("expected DLQ Attempts=%d, got %d", MaxGradingAttempts, dlqJob.Attempts)
	}
	if dlqJob.LastError != "gemini still down" {
		t.Fatalf("expected DLQ LastError='gemini still down', got %q", dlqJob.LastError)
	}
}

func TestProcessGradingMessage_PanicRecoveredAndRetried(t *testing.T) {
	fake := newFakeGradingRedis()
	subID := uuid.New()
	raw, _ := json.Marshal(GradingJob{SubmissionID: subID})

	err := processGradingMessage(context.Background(), fake, string(raw), func(uuid.UUID) error {
		panic("unexpected nil pointer")
	}, 0)
	if err == nil {
		t.Fatalf("expected error from recovered panic")
	}
	q := fake.snapshot(GradingQueueKey)
	if len(q) != 1 {
		t.Fatalf("expected panic job to be retried, got %d items", len(q))
	}
}

func TestStartGradingWorkers_GracefulShutdown(t *testing.T) {
	fake := newFakeGradingRedis()
	SetGradingQueueClientForTest(fake)
	defer SetGradingQueueClientForTest(nil)

	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	StartGradingWorkers(ctx, &wg, 2, func(uuid.UUID) error {
		return nil
	})

	cancel()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("grading workers did not shut down cleanly within timeout")
	}
}
