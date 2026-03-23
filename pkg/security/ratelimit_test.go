package security

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUserRateLimit_NoLimit(t *testing.T) {
	r := NewUserRateLimit(map[string]int{})
	// User with no configured limit is always allowed
	assert.True(t, r.Allow("unknown-user"))
}

func TestUserRateLimit_WithinLimit(t *testing.T) {
	r := NewUserRateLimit(map[string]int{"user1": 5})
	for i := 0; i < 5; i++ {
		assert.True(t, r.Allow("user1"), "request %d should be allowed", i+1)
	}
}

func TestUserRateLimit_ExceedsLimit(t *testing.T) {
	r := NewUserRateLimit(map[string]int{"user1": 3})
	for i := 0; i < 3; i++ {
		assert.True(t, r.Allow("user1"))
	}
	assert.False(t, r.Allow("user1"), "4th request should be denied")
}

func TestUserRateLimit_ZeroLimit(t *testing.T) {
	r := NewUserRateLimit(map[string]int{"blocked": 0})
	assert.False(t, r.Allow("blocked"), "user with zero limit should be denied")
}

func TestUserRateLimit_IndependentUsers(t *testing.T) {
	r := NewUserRateLimit(map[string]int{"user1": 2, "user2": 2})
	assert.True(t, r.Allow("user1"))
	assert.True(t, r.Allow("user1"))
	assert.False(t, r.Allow("user1"))
	// user2 should still be allowed
	assert.True(t, r.Allow("user2"))
	assert.True(t, r.Allow("user2"))
	assert.False(t, r.Allow("user2"))
}

func TestUserRateLimit_SetLimit(t *testing.T) {
	r := NewUserRateLimit(map[string]int{})
	assert.True(t, r.Allow("user1")) // no limit

	r.SetLimit("user1", 1)
	assert.True(t, r.Allow("user1"))  // 1st in new window
	assert.False(t, r.Allow("user1")) // exceeds
}
