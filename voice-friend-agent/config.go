package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Port             string
	BaseURL          string
	TwilioAccountSID string
	TwilioAuthToken  string
	TwilioFromNumber string
	UserPhoneNumber  string
	ConsentFile      string
	TranscriptFile   string
	EventsFile       string
	AudioLogDir      string
	StoreAudio       bool
	Timezone         *time.Location
	CallWindow       CallWindow

	DeepgramAPIKey    string
	OpenAIAPIKey      string
	OpenAIModel       string
	ElevenLabsAPIKey  string
	ElevenLabsVoiceID string
}

type ConsentStore struct {
	path string
	mu   sync.Mutex
}

type consentPayload struct {
	Consent bool `json:"consent"`
}

func LoadConfig() (*Config, error) {
	loc := time.Local
	if tz := strings.TrimSpace(os.Getenv("TIMEZONE")); tz != "" {
		loaded, err := time.LoadLocation(tz)
		if err != nil {
			return nil, fmt.Errorf("invalid TIMEZONE: %w", err)
		}
		loc = loaded
	}

	window, err := ParseCallWindow(envOr("CALL_WINDOW_START", "06:30"), envOr("CALL_WINDOW_END", "00:30"))
	if err != nil {
		return nil, err
	}

	storeAudio := false
	if val := strings.TrimSpace(os.Getenv("STORE_AUDIO")); val != "" {
		parsed, err := strconv.ParseBool(val)
		if err != nil {
			return nil, fmt.Errorf("invalid STORE_AUDIO: %w", err)
		}
		storeAudio = parsed
	}

	cfg := &Config{
		Port:              envOr("PORT", "8080"),
		BaseURL:           strings.TrimRight(envOr("BASE_URL", ""), "/"),
		TwilioAccountSID:  strings.TrimSpace(os.Getenv("TWILIO_ACCOUNT_SID")),
		TwilioAuthToken:   strings.TrimSpace(os.Getenv("TWILIO_AUTH_TOKEN")),
		TwilioFromNumber:  strings.TrimSpace(os.Getenv("TWILIO_FROM_NUMBER")),
		UserPhoneNumber:   strings.TrimSpace(os.Getenv("USER_PHONE_NUMBER")),
		ConsentFile:       envOr("CONSENT_FILE", filepath.Join("data", "consent.json")),
		TranscriptFile:    envOr("TRANSCRIPT_FILE", filepath.Join("data", "transcripts.jsonl")),
		EventsFile:        envOr("EVENTS_FILE", filepath.Join("data", "events.jsonl")),
		AudioLogDir:       envOr("AUDIO_LOG_DIR", filepath.Join("data", "audio")),
		StoreAudio:        storeAudio,
		Timezone:          loc,
		CallWindow:        window,
		DeepgramAPIKey:    strings.TrimSpace(os.Getenv("DEEPGRAM_API_KEY")),
		OpenAIAPIKey:      strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		OpenAIModel:       envOr("OPENAI_MODEL", "gpt-4o-mini"),
		ElevenLabsAPIKey:  strings.TrimSpace(os.Getenv("ELEVENLABS_API_KEY")),
		ElevenLabsVoiceID: envOr("ELEVENLABS_VOICE_ID", ""),
	}

	if cfg.BaseURL == "" {
		return nil, errors.New("BASE_URL is required (public https URL for Twilio webhooks)")
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	return val
}

func (s *ConsentStore) Load(defaultConsent bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultConsent, nil
		}
		return false, err
	}
	var payload consentPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return false, err
	}
	return payload.Consent, nil
}

func (s *ConsentStore) Save(consent bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	payload := consentPayload{Consent: consent}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}

