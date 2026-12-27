package utils

import (
	"log"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
)

// InitSentry initializes Sentry error tracking when DSN is configured.
// Returns a flush function to call during graceful shutdown.
func InitSentry(dsn, environment string) func() {
	if strings.TrimSpace(dsn) == "" {
		return func() {}
	}

	err := sentry.Init(sentry.ClientOptions{
		Dsn:         dsn,
		Environment: environment,
		// Keep quota focused on real server errors, not traces
		TracesSampleRate: 0,
		BeforeSend:       filterSentryEvent,
	})
	if err != nil {
		log.Printf("[Sentry] Init failed: %v", err)
		return func() {}
	}

	log.Printf("[Sentry] Initialized (env=%s)", environment)
	return func() {
		sentry.Flush(2 * time.Second)
	}
}

// filterSentryEvent drops harmless 404s and client-side network/disconnect errors
// so Sentry Cloud Free quota (5,000 errors/month) is preserved for real bugs.
func filterSentryEvent(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
	if event == nil {
		return nil
	}

	// Drop 404 responses (often bots scanning missing URLs)
	if event.Request != nil && strings.Contains(event.Message, "404") {
		return nil
	}

	msg := strings.ToLower(event.Message)
	for _, exc := range event.Exception {
		combined := strings.ToLower(exc.Type + " " + exc.Value)
		if isHarmlessSentryError(combined) {
			return nil
		}
	}
	if isHarmlessSentryError(msg) {
		return nil
	}
	if hint != nil && hint.OriginalException != nil {
		if isHarmlessSentryError(strings.ToLower(hint.OriginalException.Error())) {
			return nil
		}
	}

	return event
}

func isHarmlessSentryError(s string) bool {
	if s == "" {
		return false
	}
	harmlessPatterns := []string{
		"context canceled",
		"broken pipe",
		"connection reset by peer",
		"client disconnected",
		"eof",
		"404 not found",
	}
	for _, p := range harmlessPatterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}
