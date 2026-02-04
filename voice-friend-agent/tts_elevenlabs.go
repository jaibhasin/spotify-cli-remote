package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type ElevenLabsClient struct {
	APIKey  string
	VoiceID string
	Client  *http.Client
}

func NewElevenLabsClient(apiKey, voiceID string) *ElevenLabsClient {
	return &ElevenLabsClient{
		APIKey:  apiKey,
		VoiceID: voiceID,
		Client:  &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *ElevenLabsClient) Synthesize(text string) ([]byte, error) {
	if c.APIKey == "" || c.VoiceID == "" {
		return nil, errors.New("ElevenLabs not configured")
	}

	payload := map[string]any{
		"text":     text,
		"model_id": "eleven_turbo_v2",
		"voice_settings": map[string]any{
			"stability":        0.4,
			"similarity_boost": 0.75,
			"style":            0.4,
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("https://api.elevenlabs.io/v1/text-to-speech/%s/stream?output_format=mulaw_8000", c.VoiceID)
	req, err := http.NewRequest("POST", url, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("xi-api-key", c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("elevenlabs error: %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

