package security

import (
	"sync"
	"time"
)

// UserRateLimit tracks per-user request rates.
type UserRateLimit struct {
	mu       sync.Mutex
	limits   map[string]int // user ID -> max requests per minute
	counters map[string]*rateBucket
}

type rateBucket struct {
	count    int
	windowAt time.Time
}

// NewUserRateLimit creates a rate limiter from the given per-user limits map.
func NewUserRateLimit(limits map[string]int) *UserRateLimit {
	return &UserRateLimit{
		limits:   limits,
		counters: make(map[string]*rateBucket),
	}
}

// Allow checks whether the given user ID is within their rate limit.
// Returns true if the request is allowed.
func (r *UserRateLimit) Allow(userID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	maxRPM, exists := r.limits[userID]
	if !exists {
		// No rate limit configured for this user — allow
		return true
	}
	if maxRPM <= 0 {
		return false
	}

	now := time.Now()
	bucket, exists := r.counters[userID]
	if !exists || now.Sub(bucket.windowAt) >= time.Minute {
		// Start new window
		r.counters[userID] = &rateBucket{count: 1, windowAt: now}
		return true
	}

	if bucket.count >= maxRPM {
		return false
	}
	bucket.count++
	return true
}

// SetLimit updates the rate limit for a specific user.
func (r *UserRateLimit) SetLimit(userID string, maxRPM int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limits[userID] = maxRPM
}
