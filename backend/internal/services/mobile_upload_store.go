package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"reflect"
	"sync"
	"time"

	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/redis/go-redis/v9"
)

const (
	// MobileUploadSessionTTL is the lifetime of a QR mobile upload session.
	MobileUploadSessionTTL  = 10 * time.Minute
	mobileUploadRedisPrefix = "mobile_upload:session:"
)

// MobileUploadSession represents the state of a mobile QR upload flow.
type MobileUploadSession struct {
	SessionID   string    `json:"sessionId"`
	UserID      string    `json:"userId"`
	UploadType  string    `json:"uploadType"` // "ocr" | "diagram"
	Status      string    `json:"status"`     // "waiting" | "completed"
	Text        string    `json:"text"`
	DiagramURL  string    `json:"diagramUrl,omitempty"`
	PageCount   int       `json:"pageCount"`
	UploadCount int       `json:"uploadCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// MobileUploadStore abstracts distributed (Redis) and fallback in-memory storage for mobile upload sessions.
type MobileUploadStore interface {
	Save(ctx context.Context, session MobileUploadSession, ttl time.Duration) error
	Get(ctx context.Context, sessionID string) (MobileUploadSession, bool, error)
	Delete(ctx context.Context, sessionID string) error
}

type redisSessionClient interface {
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
	Get(ctx context.Context, key string) *redis.StringCmd
	Del(ctx context.Context, keys ...string) *redis.IntCmd
}

// RedisMobileUploadStore stores mobile upload sessions in Redis with automatic TTL expiration.
type RedisMobileUploadStore struct {
	client redisSessionClient
}

// NewRedisMobileUploadStore constructs a RedisMobileUploadStore, returning nil if client is nil.
func NewRedisMobileUploadStore(client redisSessionClient) *RedisMobileUploadStore {
	if client == nil {
		return nil
	}
	v := reflect.ValueOf(client)
	if v.Kind() == reflect.Ptr && v.IsNil() {
		return nil
	}
	return &RedisMobileUploadStore{client: client}
}

func mobileUploadRedisKey(sessionID string) string {
	return mobileUploadRedisPrefix + sessionID
}

func (s *RedisMobileUploadStore) Save(ctx context.Context, session MobileUploadSession, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = MobileUploadSessionTTL
	}
	payload, err := json.Marshal(session)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, mobileUploadRedisKey(session.SessionID), payload, ttl).Err()
}

func (s *RedisMobileUploadStore) Get(ctx context.Context, sessionID string) (MobileUploadSession, bool, error) {
	val, err := s.client.Get(ctx, mobileUploadRedisKey(sessionID)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return MobileUploadSession{}, false, nil
		}
		return MobileUploadSession{}, false, err
	}

	var session MobileUploadSession
	if err := json.Unmarshal([]byte(val), &session); err != nil {
		return MobileUploadSession{}, false, err
	}
	return session, true, nil
}

func (s *RedisMobileUploadStore) Delete(ctx context.Context, sessionID string) error {
	return s.client.Del(ctx, mobileUploadRedisKey(sessionID)).Err()
}

type inMemorySessionEntry struct {
	session   MobileUploadSession
	expiresAt time.Time
}

// InMemoryMobileUploadStore is a thread-safe local store for unit tests and single-instance fallback.
type InMemoryMobileUploadStore struct {
	mu      sync.RWMutex
	entries map[string]inMemorySessionEntry
}

func NewInMemoryMobileUploadStore() *InMemoryMobileUploadStore {
	return &InMemoryMobileUploadStore{
		entries: make(map[string]inMemorySessionEntry),
	}
}

func (s *InMemoryMobileUploadStore) Save(ctx context.Context, session MobileUploadSession, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = MobileUploadSessionTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for k, entry := range s.entries {
		if now.After(entry.expiresAt) || now.Sub(entry.session.CreatedAt) > MobileUploadSessionTTL {
			delete(s.entries, k)
		}
	}

	s.entries[session.SessionID] = inMemorySessionEntry{
		session:   session,
		expiresAt: now.Add(ttl),
	}
	return nil
}

func (s *InMemoryMobileUploadStore) Get(ctx context.Context, sessionID string) (MobileUploadSession, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[sessionID]
	if !ok {
		return MobileUploadSession{}, false, nil
	}

	now := time.Now()
	if now.After(entry.expiresAt) || now.Sub(entry.session.CreatedAt) > MobileUploadSessionTTL {
		delete(s.entries, sessionID)
		return MobileUploadSession{}, false, nil
	}
	return entry.session, true, nil
}

func (s *InMemoryMobileUploadStore) Delete(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, sessionID)
	return nil
}

// DefaultMobileUploadStore returns a Redis-backed store when Redis is connected, otherwise an in-memory store.
func DefaultMobileUploadStore() MobileUploadStore {
	if config.RedisClient != nil {
		return NewRedisMobileUploadStore(config.RedisClient)
	}
	return NewInMemoryMobileUploadStore()
}

// GenerateMobileUploadSessionID generates a 48-char hex CSPRNG session identifier (192 bits of entropy).
func GenerateMobileUploadSessionID() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
