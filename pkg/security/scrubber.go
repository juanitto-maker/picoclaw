package security

import (
	"regexp"
	"strings"
	"sync"
)

const redacted = "***"

// defaultScrubPatterns are field-name substrings whose values should be redacted.
var defaultScrubPatterns = []string{"api_key", "token", "password", "secret"}

// secretValuePatterns match known secret value formats regardless of context.
var secretValuePatterns = []*regexp.Regexp{
	// OpenAI keys
	regexp.MustCompile(`sk-[A-Za-z0-9_-]{20,}`),
	// Synapse tokens
	regexp.MustCompile(`syt_[A-Za-z0-9_-]{20,}`),
	// Google API keys
	regexp.MustCompile(`AIza[A-Za-z0-9_-]{30,}`),
	// Generic bearer tokens (long hex or base64 strings that look like tokens)
	regexp.MustCompile(`(?i)(?:bearer\s+)[A-Za-z0-9_\-/.+]{20,}`),
	// AWS access keys
	regexp.MustCompile(`AKIA[A-Z0-9]{16}`),
	// GitHub tokens
	regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_]{30,}`),
	// Generic "key=value" patterns for known field names
	regexp.MustCompile(`(?i)(?:api_key|api[-_]?secret|password|token|secret[-_]?key)\s*[:=]\s*["']?[A-Za-z0-9_\-/.+]{8,}["']?`),
}

// Scrubber redacts secrets from text before it leaves the system.
type Scrubber struct {
	mu             sync.RWMutex
	enabled        bool
	fieldPatterns  []string
	valuePatterns  []*regexp.Regexp
	customPatterns []*regexp.Regexp
}

// NewScrubber creates a scrubber with the given configuration.
func NewScrubber(enabled bool, patterns []string) *Scrubber {
	s := &Scrubber{
		enabled:       enabled,
		valuePatterns: secretValuePatterns,
	}
	if len(patterns) > 0 {
		s.fieldPatterns = patterns
	} else {
		s.fieldPatterns = defaultScrubPatterns
	}
	s.buildCustomPatterns()
	return s
}

// buildCustomPatterns compiles regex patterns for field-name based scrubbing.
func (s *Scrubber) buildCustomPatterns() {
	s.customPatterns = make([]*regexp.Regexp, 0, len(s.fieldPatterns))
	for _, p := range s.fieldPatterns {
		// Match "field_name": "value" or field_name=value patterns
		escaped := regexp.QuoteMeta(p)
		re := regexp.MustCompile(`(?i)` + escaped + `\s*[:=]\s*["']?([A-Za-z0-9_\-/.+]{4,})["']?`)
		s.customPatterns = append(s.customPatterns, re)
	}
}

// Scrub redacts secrets from the given text. Returns the scrubbed text.
func (s *Scrubber) Scrub(text string) string {
	s.mu.RLock()
	enabled := s.enabled
	valuePatterns := s.valuePatterns
	customPatterns := s.customPatterns
	s.mu.RUnlock()

	if !enabled || text == "" {
		return text
	}

	result := text

	// Apply secret value patterns (known key formats)
	for _, re := range valuePatterns {
		result = re.ReplaceAllString(result, redacted)
	}

	// Apply field-name based patterns
	for _, re := range customPatterns {
		result = re.ReplaceAllStringFunc(result, func(match string) string {
			// Find the separator (: or =) and redact only the value part
			for _, sep := range []string{":", "="} {
				idx := strings.Index(match, sep)
				if idx >= 0 {
					prefix := match[:idx+1]
					return prefix + " " + redacted
				}
			}
			return redacted
		})
	}

	return result
}

// IsEnabled returns whether the scrubber is active.
func (s *Scrubber) IsEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.enabled
}

// SetEnabled enables or disables the scrubber at runtime.
func (s *Scrubber) SetEnabled(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enabled = enabled
}
