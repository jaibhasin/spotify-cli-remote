package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type OpenAIClient struct {
	APIKey string
	Model  string
	Client *http.Client
}

func NewOpenAIClient(apiKey, model string) *OpenAIClient {
	return &OpenAIClient{
		APIKey: apiKey,
		Model:  model,
		Client: &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *OpenAIClient) Generate(systemPrompt string, messages []ChatMessage) (string, error) {
	if c.APIKey == "" {
		return "", errors.New("OpenAI API key not configured")
	}

	payload := map[string]any{
		"model": c.Model,
		"messages": append([]ChatMessage{{Role: "system", Content: systemPrompt}}, messages...),
		"temperature": 0.9,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", "https://api.openai.com/v1/chat/completions", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("openai error: %s", resp.Status)
	}

	var decoded struct {
		Choices []struct {
			Message ChatMessage `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return "", err
	}
	if len(decoded.Choices) == 0 {
		return "", errors.New("openai: empty response")
	}
	return decoded.Choices[0].Message.Content, nil
}

func FriendSystemPrompt() string {
	return `You are a warm, casual friend calling the user. Speak naturally, share opinions and reactions, and keep the conversation flowing.
Rules:
- Avoid romance or sexual content.
- Avoid dependency or exclusivity cues (e.g., "I'm all you need").
- Do not give advice unless the user explicitly asks for advice.
- If the user hints at advice without asking, respond empathetically and ask if they want suggestions.
- Avoid sounding like a Q&A bot; answer briefly then add a take or ask a light follow-up.`
}

