package services

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/redis/go-redis/v9"
)

const (
	GradingQueueKey    = "queue:grading"
	GradingDLQKey      = "queue:grading:dlq"
	MaxGradingAttempts = 5
	gradingRetryDelay  = 5 * time.Second
)

type GradingJob struct {
	SubmissionID uuid.UUID `json:"submissionId"`
	Attempts     int       `json:"attempts,omitempty"`
	LastError    string    `json:"lastError,omitempty"`
	FailedAt     string    `json:"failedAt,omitempty"`
}

type gradingRedisClient interface {
	LPush(ctx context.Context, key string, values ...interface{}) *redis.IntCmd
	BRPop(ctx context.Context, timeout time.Duration, keys ...string) *redis.StringSliceCmd
}

var (
	testGradingClientMu sync.RWMutex
	testGradingClient   gradingRedisClient
)

// SetGradingQueueClientForTest overrides the Redis client used by grading workers in unit tests.
func SetGradingQueueClientForTest(client gradingRedisClient) {
	testGradingClientMu.Lock()
	defer testGradingClientMu.Unlock()
	testGradingClient = client
}

func getGradingRedisClient() gradingRedisClient {
	testGradingClientMu.RLock()
	c := testGradingClient
	testGradingClientMu.RUnlock()
	if c != nil {
		return c
	}
	if config.RedisClient != nil {
		return config.RedisClient
	}
	return nil
}

// QueueGradingJob pushes a grading job to the Redis queue.
func QueueGradingJob(submissionID uuid.UUID) error {
	client := getGradingRedisClient()
	if client == nil {
		return nil
	}
	ctx := context.Background()
	job := GradingJob{SubmissionID: submissionID}

	data, err := json.Marshal(job)
	if err != nil {
		return err
	}

	return client.LPush(ctx, GradingQueueKey, data).Err()
}

func runGradingWithRecover(processFunc func(uuid.UUID) error, submissionID uuid.UUID) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic recovered during grading: %v", r)
		}
	}()
	return processFunc(submissionID)
}

func processGradingMessage(
	ctx context.Context,
	client gradingRedisClient,
	raw string,
	processFunc func(uuid.UUID) error,
	retryDelay time.Duration,
) error {
	var job GradingJob
	if err := json.Unmarshal([]byte(raw), &job); err != nil {
		return fmt.Errorf("failed to parse grading job: %w", err)
	}

	err := runGradingWithRecover(processFunc, job.SubmissionID)
	if err == nil {
		return nil
	}

	job.Attempts++
	job.LastError = err.Error()
	job.FailedAt = time.Now().UTC().Format(time.RFC3339)

	payload, marshalErr := json.Marshal(job)
	if marshalErr != nil {
		return fmt.Errorf("grading failed (%v) and marshal failed (%w)", err, marshalErr)
	}

	// Use background context when persisting retry/DLQ so an in-flight shutdown never drops a job.
	persistCtx := context.Background()
	if job.Attempts >= MaxGradingAttempts {
		if pushErr := client.LPush(persistCtx, GradingDLQKey, payload).Err(); pushErr != nil {
			log.Printf("[GradingWorker] Failed to push submission %s to DLQ: %v", job.SubmissionID, pushErr)
		} else {
			log.Printf("[GradingWorker] Moved submission %s to DLQ after %d attempts: %v", job.SubmissionID, job.Attempts, err)
		}
		return err
	}

	if retryDelay > 0 {
		timer := time.NewTimer(retryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}

	if pushErr := client.LPush(persistCtx, GradingQueueKey, payload).Err(); pushErr != nil {
		log.Printf("[GradingWorker] Failed to re-queue submission %s (attempt %d): %v", job.SubmissionID, job.Attempts, pushErr)
	} else {
		log.Printf("[GradingWorker] Re-queued submission %s (attempt %d/%d): %v", job.SubmissionID, job.Attempts, MaxGradingAttempts, err)
	}

	return err
}

// StartGradingWorkers starts a pool of workers to process grading jobs from Redis
// and exits cleanly when ctx is cancelled.
func StartGradingWorkers(ctx context.Context, wg *sync.WaitGroup, workerCount int, processFunc func(submissionID uuid.UUID) error) {
	client := getGradingRedisClient()
	if client == nil {
		log.Println("Redis client is nil, grading workers will not start.")
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	log.Printf("Starting %d grading workers...", workerCount)
	for i := 0; i < workerCount; i++ {
		if wg != nil {
			wg.Add(1)
		}
		go func(workerID int) {
			if wg != nil {
				defer wg.Done()
			}
			for {
				if ctx.Err() != nil {
					log.Printf("Worker %d: shutting down.", workerID)
					return
				}

				// BRPop blocks up to 2s so shutdown signals are observed promptly.
				result, err := client.BRPop(ctx, 2*time.Second, GradingQueueKey).Result()
				if err != nil {
					if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
						log.Printf("Worker %d: shutting down.", workerID)
						return
					}
					continue
				}

				if len(result) == 2 {
					log.Printf("Worker %d: Processing grading job...", workerID)
					if procErr := processGradingMessage(ctx, client, result[1], processFunc, gradingRetryDelay); procErr != nil {
						log.Printf("Worker %d: Grading error: %v", workerID, procErr)
					} else {
						log.Printf("Worker %d: Finished grading job.", workerID)
					}
				}
			}
		}(i)
	}
}
