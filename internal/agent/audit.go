package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"encoding/json"
)

// OpenAudit creates the audit log of a run.
func OpenAudit(dir string, runID string) (*Audit, error) {
	file, err := os.OpenFile(filepath.Join(dir, runID+AUDIT_EXT), os.O_CREATE|os.O_WRONLY|os.O_APPEND, AUDIT_FILE_MODE)
	if err != nil {
		return nil, fmt.Errorf("open audit log: %w", err)
	}
	return &Audit{file: file, encoder: json.NewEncoder(file)}, nil
}

// Record appends one event. A nil Audit records nothing.
func (audit *Audit) Record(kind string, data any) error {
	if audit == nil {
		return nil
	}
	err := audit.encoder.Encode(event{Time: time.Now().UTC().Format(TIME_FORMAT), Kind: kind, Data: data})
	if err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	return nil
}

// Path is the log file.
func (audit *Audit) Path() string {
	return audit.file.Name()
}

// Close flushes the log.
func (audit *Audit) Close() error {
	return audit.file.Close()
}
