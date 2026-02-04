package main

import (
	"strings"
	"sync"
)

type Conversation struct {
	mu       sync.Mutex
	Messages []ChatMessage
	MaxTurns int
}

func NewConversation(maxTurns int) *Conversation {
	return &Conversation{MaxTurns: maxTurns}
}

func (c *Conversation) Add(role, content string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Messages = append(c.Messages, ChatMessage{Role: role, Content: content})
	if c.MaxTurns > 0 && len(c.Messages) > c.MaxTurns {
		c.Messages = c.Messages[len(c.Messages)-c.MaxTurns:]
	}
}

func (c *Conversation) Snapshot() []ChatMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ChatMessage, len(c.Messages))
	copy(out, c.Messages)
	return out
}

func DetectOptOut(text string) bool {
	text = strings.ToLower(strings.TrimSpace(text))
	return strings.Contains(text, "stop calling") || strings.Contains(text, "don’t call") || strings.Contains(text, "do not call")
}

