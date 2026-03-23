package security

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScrubber_OpenAIKey(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "Here is my key: sk-abc123def456ghi789jklmnopqrstuvw"
	result := s.Scrub(input)
	assert.NotContains(t, result, "sk-abc123")
	assert.Contains(t, result, redacted)
}

func TestScrubber_GoogleAPIKey(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "Google key: AIzaSyC1234567890abcdefghijklmnopqr"
	result := s.Scrub(input)
	assert.NotContains(t, result, "AIzaSy")
	assert.Contains(t, result, redacted)
}

func TestScrubber_SynapseToken(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "Token is syt_abcdef1234567890abcdef1234567890"
	result := s.Scrub(input)
	assert.NotContains(t, result, "syt_abcdef")
	assert.Contains(t, result, redacted)
}

func TestScrubber_AWSAccessKey(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "AWS key: AKIAIOSFODNN7EXAMPLE"
	result := s.Scrub(input)
	assert.NotContains(t, result, "AKIAIOSFODNN7EXAMPLE")
	assert.Contains(t, result, redacted)
}

func TestScrubber_GitHubToken(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "ghp_1234567890abcdefghijklmnopqrstuvwxyz"
	result := s.Scrub(input)
	assert.NotContains(t, result, "ghp_12345")
	assert.Contains(t, result, redacted)
}

func TestScrubber_FieldNamePatterns(t *testing.T) {
	s := NewScrubber(true, nil)

	tests := []struct {
		name  string
		input string
	}{
		{"api_key equals", `api_key=sk1234567890abcdef`},
		{"token colon", `token: mytoken12345678`},
		{"password equals", `password="secretpass1234"`},
		{"secret colon", `secret: very_secret_value_123`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := s.Scrub(tc.input)
			assert.Contains(t, result, redacted)
		})
	}
}

func TestScrubber_Disabled(t *testing.T) {
	s := NewScrubber(false, nil)
	input := "sk-abc123def456ghi789jklmnopqrstuvw"
	result := s.Scrub(input)
	assert.Equal(t, input, result, "disabled scrubber should not modify text")
}

func TestScrubber_EmptyString(t *testing.T) {
	s := NewScrubber(true, nil)
	assert.Equal(t, "", s.Scrub(""))
}

func TestScrubber_NoSecrets(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "Hello, this is a normal message with no secrets."
	assert.Equal(t, input, s.Scrub(input))
}

func TestScrubber_CustomPatterns(t *testing.T) {
	s := NewScrubber(true, []string{"my_custom_field", "another_secret"})
	input := `my_custom_field=some_value_1234`
	result := s.Scrub(input)
	assert.Contains(t, result, redacted)
}

func TestScrubber_BearerToken(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.payload.sig"
	result := s.Scrub(input)
	assert.NotContains(t, result, "eyJhbGci")
	assert.Contains(t, result, redacted)
}

func TestScrubber_MultipleSecrets(t *testing.T) {
	s := NewScrubber(true, nil)
	input := "key1=sk-abc123def456ghi789jklmnopqrstuvw and key2=AIzaSyC1234567890abcdefghijklmnopqr"
	result := s.Scrub(input)
	assert.NotContains(t, result, "sk-abc123")
	assert.NotContains(t, result, "AIzaSy")
}

func TestScrubber_SetEnabled(t *testing.T) {
	s := NewScrubber(false, nil)
	assert.False(t, s.IsEnabled())
	s.SetEnabled(true)
	assert.True(t, s.IsEnabled())

	input := "sk-abc123def456ghi789jklmnopqrstuvw"
	result := s.Scrub(input)
	assert.Contains(t, result, redacted)
}
