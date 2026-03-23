package security

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AuditLogger logs exec calls and other security-relevant events to an audit log file.
type AuditLogger struct {
	mu      sync.Mutex
	path    string
	enabled bool
}

// NewAuditLogger creates a new audit logger that writes to the given path.
func NewAuditLogger(path string, enabled bool) *AuditLogger {
	return &AuditLogger{
		path:    path,
		enabled: enabled,
	}
}

// LogExec records an exec tool invocation with timestamp, command, and outcome.
func (a *AuditLogger) LogExec(command, workingDir, outcome string) {
	if !a.enabled {
		return
	}
	a.log("EXEC", fmt.Sprintf("cmd=%q dir=%q outcome=%s", command, workingDir, outcome))
}

// LogAccess records a file access event.
func (a *AuditLogger) LogAccess(action, path, outcome string) {
	if !a.enabled {
		return
	}
	a.log("ACCESS", fmt.Sprintf("action=%s path=%q outcome=%s", action, path, outcome))
}

// log writes a timestamped entry to the audit log file.
func (a *AuditLogger) log(category, message string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(a.path), 0o700); err != nil {
		return
	}

	f, err := os.OpenFile(a.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()

	entry := fmt.Sprintf("%s [%s] %s\n", time.Now().UTC().Format(time.RFC3339), category, message)
	_, _ = f.WriteString(entry)
}
