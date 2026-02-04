package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type EventLogger struct {
	transcriptPath string
	eventPath      string
	mu             sync.Mutex
}

type TranscriptEntry struct {
	CallID    string    `json:"call_id"`
	Role      string    `json:"role"`
	Text      string    `json:"text"`
	Timestamp time.Time `json:"timestamp"`
}

type CallEvent struct {
	CallID    string                 `json:"call_id"`
	Event     string                 `json:"event"`
	Details   map[string]any         `json:"details,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
}

func NewEventLogger(transcriptPath, eventPath string) *EventLogger {
	return &EventLogger{transcriptPath: transcriptPath, eventPath: eventPath}
}

func (l *EventLogger) WriteTranscript(entry TranscriptEntry) error {
	return l.writeJSONLine(l.transcriptPath, entry)
}

func (l *EventLogger) WriteEvent(event CallEvent) error {
	return l.writeJSONLine(l.eventPath, event)
}

func (l *EventLogger) writeJSONLine(path string, payload any) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	enc := json.NewEncoder(file)
	return enc.Encode(payload)
}

