package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const CheatEventsQueueKey = "queue:cheat_events"

// CheatEvent represents an anti-cheat warning or auto-void event queued via Redis.
type CheatEvent struct {
	UserID    uuid.UUID  `json:"userId"`
	ExamID    *uuid.UUID `json:"examId,omitempty"`
	Level     int        `json:"level"`
	Title     string     `json:"title"`
	Message   string     `json:"message"`
	CreatedAt time.Time  `json:"createdAt"`
}

type cheatRedisClient interface {
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
	SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.BoolCmd
	Exists(ctx context.Context, keys ...string) *redis.IntCmd
	LPush(ctx context.Context, key string, values ...interface{}) *redis.IntCmd
	RPopCount(ctx context.Context, key string, count int) *redis.StringSliceCmd
}

var (
	testCheatClientMu sync.RWMutex
	testCheatClient   cheatRedisClient
	cheatWorkerOnce   sync.Once
)

// SetCheatQueueClientForTest overrides the Redis client used by the cheat queue in unit tests.
func SetCheatQueueClientForTest(client cheatRedisClient) {
	testCheatClientMu.Lock()
	defer testCheatClientMu.Unlock()
	testCheatClient = client
}

func getCheatRedisClient() cheatRedisClient {
	testCheatClientMu.RLock()
	c := testCheatClient
	testCheatClientMu.RUnlock()
	if c != nil {
		return c
	}
	if config.RedisClient != nil {
		return config.RedisClient
	}
	return nil
}

// HasCheatRedis returns true when a Redis client is available for queuing anti-cheat events.
func HasCheatRedis() bool {
	return getCheatRedisClient() != nil
}

func cheatDedupKey(userID uuid.UUID, examID *uuid.UUID, level int) string {
	examStr := "global"
	if examID != nil && *examID != uuid.Nil {
		examStr = examID.String()
	}
	return fmt.Sprintf("cheat_dedup:%s:%s:%d", userID.String(), examStr, level)
}

func cheatVoidKey(userID uuid.UUID, examID uuid.UUID) string {
	return fmt.Sprintf("exam_void:%s:%s", userID.String(), examID.String())
}

// TryAcquireCheatDedup uses Redis SETNX to ensure at most one notification per user+exam+level within ttl.
func TryAcquireCheatDedup(ctx context.Context, userID uuid.UUID, examID *uuid.UUID, level int, ttl time.Duration) (bool, error) {
	client := getCheatRedisClient()
	if client == nil {
		return true, nil
	}
	key := cheatDedupKey(userID, examID, level)
	return client.SetNX(ctx, key, "1", ttl).Result()
}

// MarkExamVoidInRedis sets an immediate revocation flag in Redis so exam submission can reject voided attempts before the DB batch flushes.
func MarkExamVoidInRedis(ctx context.Context, userID uuid.UUID, examID uuid.UUID) error {
	if examID == uuid.Nil {
		return nil
	}
	client := getCheatRedisClient()
	if client == nil {
		return nil
	}
	return client.Set(ctx, cheatVoidKey(userID, examID), "1", 24*time.Hour).Err()
}

// IsExamVoidInRedis returns true if the user's exam attempt has been flagged as void in Redis.
func IsExamVoidInRedis(ctx context.Context, userID uuid.UUID, examID uuid.UUID) bool {
	if examID == uuid.Nil {
		return false
	}
	client := getCheatRedisClient()
	if client == nil {
		return false
	}
	n, err := client.Exists(ctx, cheatVoidKey(userID, examID)).Result()
	return err == nil && n > 0
}

// QueueCheatEvent serializes and pushes a CheatEvent into the Redis list queue.
func QueueCheatEvent(ctx context.Context, event CheatEvent) error {
	client := getCheatRedisClient()
	if client == nil {
		return fmt.Errorf("redis client not initialized")
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now()
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return client.LPush(ctx, CheatEventsQueueKey, string(payload)).Err()
}

// PopCheatEventBatch pops up to maxBatch events from the tail of the Redis list (FIFO).
func PopCheatEventBatch(ctx context.Context, maxBatch int) ([]CheatEvent, error) {
	client := getCheatRedisClient()
	if client == nil {
		return nil, nil
	}
	if maxBatch <= 0 {
		maxBatch = 100
	}
	items, err := client.RPopCount(ctx, CheatEventsQueueKey, maxBatch).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	events := make([]CheatEvent, 0, len(items))
	for _, raw := range items {
		var evt CheatEvent
		if unmarshalErr := json.Unmarshal([]byte(raw), &evt); unmarshalErr != nil {
			log.Printf("[CheatWorker] failed to unmarshal cheat event: %v", unmarshalErr)
			continue
		}
		events = append(events, evt)
	}
	return events, nil
}

type userExamPair struct {
	UserID uuid.UUID
	ExamID uuid.UUID
}

// ProcessCheatEventBatch bulk-inserts Notifications and AuditLogs, voids Level 3 submissions, and dispatches Telegram alerts with bounded concurrency.
func ProcessCheatEventBatch(ctx context.Context, db *gorm.DB, events []CheatEvent) error {
	if db == nil || len(events) == 0 {
		return nil
	}

	notifications := make([]models.Notification, 0, len(events))
	auditLogs := make([]models.AuditLog, 0, len(events))
	uniqueUserIDs := make([]uuid.UUID, 0, len(events))
	seenUsers := make(map[uuid.UUID]struct{}, len(events))
	seenVoids := make(map[userExamPair]struct{})
	voidPairs := make([]userExamPair, 0)

	for _, evt := range events {
		createdAt := evt.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now()
		}
		notifications = append(notifications, models.Notification{
			UserID:    evt.UserID,
			Title:     evt.Title,
			Message:   evt.Message,
			IsRead:    false,
			Link:      "/student",
			CreatedAt: createdAt,
		})

		metaBytes, _ := json.Marshal(map[string]interface{}{
			"title":   evt.Title,
			"message": evt.Message,
		})
		auditLogs = append(auditLogs, models.AuditLog{
			UserID:    evt.UserID,
			ExamID:    evt.ExamID,
			EventType: fmt.Sprintf("cheat_level_%d", evt.Level),
			Level:     evt.Level,
			MetaData:  string(metaBytes),
			CreatedAt: createdAt,
		})

		if _, ok := seenUsers[evt.UserID]; !ok {
			seenUsers[evt.UserID] = struct{}{}
			uniqueUserIDs = append(uniqueUserIDs, evt.UserID)
		}

		if evt.Level == 3 && evt.ExamID != nil && *evt.ExamID != uuid.Nil {
			pair := userExamPair{UserID: evt.UserID, ExamID: *evt.ExamID}
			if _, ok := seenVoids[pair]; !ok {
				seenVoids[pair] = struct{}{}
				voidPairs = append(voidPairs, pair)
			}
		}
	}

	if len(voidPairs) > 0 {
		clauses := make([]string, 0, len(voidPairs))
		args := make([]interface{}, 0, len(voidPairs)*2)
		for _, vp := range voidPairs {
			clauses = append(clauses, "(user_id = ? AND exam_id = ?)")
			args = append(args, vp.UserID, vp.ExamID)
		}
		whereClause := strings.Join(clauses, " OR ")
		if err := db.WithContext(ctx).Model(&models.Submission{}).
			Where("status = ?", models.StatusInProgress).
			Where("("+whereClause+")", args...).
			Updates(map[string]interface{}{
				"status":      "void",
				"total_score": 0,
			}).Error; err != nil {
			log.Printf("[CheatWorker] batch void submissions failed: %v", err)
		}
	}

	if err := db.WithContext(ctx).CreateInBatches(&notifications, 100).Error; err != nil {
		return fmt.Errorf("batch insert notifications: %w", err)
	}
	if err := db.WithContext(ctx).CreateInBatches(&auditLogs, 100).Error; err != nil {
		return fmt.Errorf("batch insert audit_logs: %w", err)
	}

	if len(uniqueUserIDs) > 0 {
		var users []models.User
		if err := db.WithContext(ctx).Where("id IN ?", uniqueUserIDs).Find(&users).Error; err == nil {
			userMap := make(map[uuid.UUID]models.User, len(users))
			for _, u := range users {
				userMap[u.ID] = u
			}
			notifier := NewTelegramNotifier()
			sem := make(chan struct{}, 10)
			for _, evt := range events {
				u, ok := userMap[evt.UserID]
				if !ok {
					continue
				}
				userCopy := u
				tgText := fmt.Sprintf("%s\n%s", evt.Title, evt.Message)
				sem <- struct{}{}
				go func(target models.User, text string) {
					defer func() { <-sem }()
					notifier.SendToUser(&target, text)
				}(userCopy, tgText)
			}
		}
	}

	return nil
}

func flushCheatEventBatches(db *gorm.DB, maxBatch int) {
	drainCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for {
		batch, err := PopCheatEventBatch(drainCtx, maxBatch)
		if err != nil {
			log.Printf("[CheatWorker] pop batch error: %v", err)
			return
		}
		if len(batch) == 0 {
			return
		}
		if procErr := ProcessCheatEventBatch(drainCtx, db, batch); procErr != nil {
			log.Printf("[CheatWorker] process batch error (%d events): %v", len(batch), procErr)
		}
		if len(batch) < maxBatch {
			return
		}
	}
}

// StartCheatEventWorkers launches the background ticker that drains Redis cheat events into PostgreSQL in batches.
func StartCheatEventWorkers(ctx context.Context, wg *sync.WaitGroup, db *gorm.DB, flushInterval time.Duration, maxBatch int) {
	if db == nil {
		log.Println("[CheatWorker] skipped: DB is nil")
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if flushInterval <= 0 {
		flushInterval = 2 * time.Second
	}
	if maxBatch <= 0 {
		maxBatch = 100
	}

	cheatWorkerOnce.Do(func() {
		log.Printf("[CheatWorker] started batch worker (interval=%s, maxBatch=%d)", flushInterval, maxBatch)
		if wg != nil {
			wg.Add(1)
		}
		go func() {
			if wg != nil {
				defer wg.Done()
			}
			ticker := time.NewTicker(flushInterval)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					log.Println("[CheatWorker] flushing remaining cheat events before shutdown...")
					flushCheatEventBatches(db, maxBatch)
					return
				case <-ticker.C:
					flushCheatEventBatches(db, maxBatch)
				}
			}
		}()
	})
}
