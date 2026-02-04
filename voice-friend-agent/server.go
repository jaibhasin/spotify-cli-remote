package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Server struct {
	cfg          *Config
	logger       *EventLogger
	consentStore *ConsentStore
	consent      bool
	consentMu    sync.Mutex
	openai       *OpenAIClient
	deepgram     *DeepgramClient
	elevenlabs   *ElevenLabsClient
	twilio       *TwilioClient
	convos       map[string]*Conversation
	convoMu      sync.Mutex
	upgrader     websocket.Upgrader
}

func NewServer(cfg *Config) (*Server, error) {
	logger := NewEventLogger(cfg.TranscriptFile, cfg.EventsFile)
	consentStore := &ConsentStore{path: cfg.ConsentFile}
	initialConsent, err := consentStore.Load(true)
	if err != nil {
		return nil, err
	}

	return &Server{
		cfg:          cfg,
		logger:       logger,
		consentStore: consentStore,
		consent:      initialConsent,
		openai:       NewOpenAIClient(cfg.OpenAIAPIKey, cfg.OpenAIModel),
		deepgram:     NewDeepgramClient(cfg.DeepgramAPIKey),
		elevenlabs:   NewElevenLabsClient(cfg.ElevenLabsAPIKey, cfg.ElevenLabsVoiceID),
		twilio:       NewTwilioClient(cfg.TwilioAccountSID, cfg.TwilioAuthToken, cfg.TwilioFromNumber, cfg.BaseURL),
		convos:       map[string]*Conversation{},
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}, nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/twilio/voice", s.handleVoice)
	mux.HandleFunc("/twilio/events", s.handleEvents)
	mux.HandleFunc("/twilio/stream", s.handleStream)
	mux.HandleFunc("/call/start", s.handleStartCall)
	return mux
}

func (s *Server) handleVoice(w http.ResponseWriter, r *http.Request) {
	callID := uuid.NewString()
	streamURL := fmt.Sprintf("%s/twilio/stream?call_id=%s", s.cfg.BaseURL, callID)
	payload := TwiMLStreamResponse(streamURL)
	w.Header().Set("Content-Type", "text/xml")
	_, _ = w.Write([]byte(payload))

	_ = s.logger.WriteEvent(CallEvent{
		CallID:    callID,
		Event:     "twilio_voice_webhook",
		Details:   map[string]any{"from": r.FormValue("From"), "to": r.FormValue("To")},
		Timestamp: time.Now(),
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	callID := r.FormValue("CallSid")
	status := r.FormValue("CallStatus")
	_ = s.logger.WriteEvent(CallEvent{
		CallID:    callID,
		Event:     "twilio_status",
		Details:   map[string]any{"status": status},
		Timestamp: time.Now(),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStartCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var payload struct {
		ToNumber string `json:"to_number"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if payload.ToNumber == "" {
		payload.ToNumber = s.cfg.UserPhoneNumber
	}
	if payload.ToNumber == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("missing to_number"))
		return
	}

	if !s.isConsentAllowed() {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("consent disabled"))
		return
	}

	if !WithinCallWindow(time.Now(), s.cfg.CallWindow, s.cfg.Timezone) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("outside call window"))
		return
	}

	if err := s.twilio.StartCall(payload.ToNumber, s.cfg.BaseURL+"/twilio/voice"); err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(err.Error()))
		return
	}

	_ = s.logger.WriteEvent(CallEvent{
		CallID:    uuid.NewString(),
		Event:     "outbound_call_requested",
		Details:   map[string]any{"to": payload.ToNumber, "reason": payload.Reason},
		Timestamp: time.Now(),
	})

	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	callID := r.URL.Query().Get("call_id")
	if callID == "" {
		callID = uuid.NewString()
	}

	conv := s.getConversation(callID)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	transcripts, dgErr := s.deepgram.Connect(ctx)
	if dgErr != nil {
		log.Printf("deepgram connect error: %v", dgErr)
	}

	writer := &wsWriter{conn: conn}
	go s.consumeTranscripts(ctx, callID, conv, transcripts, writer)

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		msg, err := ParseTwilioMessage(data)
		if err != nil {
			continue
		}
		switch msg.Event {
		case "start":
			_ = s.logger.WriteEvent(CallEvent{
				CallID:    callID,
				Event:     "stream_start",
				Details:   map[string]any{"twilio_call_sid": msg.Start.CallSID},
				Timestamp: time.Now(),
			})
		case "media":
			if msg.Media == nil {
				continue
			}
			audio, err := DecodeMediaPayload(msg.Media.Payload)
			if err != nil {
				continue
			}
			if dgErr == nil {
				_ = s.deepgram.SendAudio(audio)
			}
		case "stop":
			_ = s.logger.WriteEvent(CallEvent{
				CallID:    callID,
				Event:     "stream_stop",
				Timestamp: time.Now(),
			})
			return
		}
	}
}

func (s *Server) consumeTranscripts(ctx context.Context, callID string, conv *Conversation, transcripts <-chan Transcript, writer *wsWriter) {
	for {
		select {
		case <-ctx.Done():
			return
		case transcript, ok := <-transcripts:
			if !ok {
				return
			}
			if transcript.Final {
				_ = s.logger.WriteTranscript(TranscriptEntry{CallID: callID, Role: "user", Text: transcript.Text, Timestamp: time.Now()})

				if DetectOptOut(transcript.Text) {
					_ = s.setConsent(false)
					_ = s.respond(callID, conv, "Got it. I won’t call you anymore. If you ever want to chat again, just let me know.", writer)
					return
				}

				response, err := s.generateReply(conv, transcript.Text)
				if err != nil {
					log.Printf("llm error: %v", err)
					continue
				}
				_ = s.respond(callID, conv, response, writer)
			}
		}
	}
}

func (s *Server) generateReply(conv *Conversation, userText string) (string, error) {
	conv.Add("user", userText)
	messages := conv.Snapshot()
	response, err := s.openai.Generate(FriendSystemPrompt(), messages)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(response), nil
}

func (s *Server) respond(callID string, conv *Conversation, text string, writer *wsWriter) error {
	if text == "" {
		return nil
	}
	conv.Add("assistant", text)
	_ = s.logger.WriteTranscript(TranscriptEntry{CallID: callID, Role: "assistant", Text: text, Timestamp: time.Now()})

	audio, err := s.elevenlabs.Synthesize(text)
	if err != nil {
		return err
	}
	return writer.SendAudio(audio)
}

func (s *Server) getConversation(callID string) *Conversation {
	s.convoMu.Lock()
	defer s.convoMu.Unlock()
	if conv, ok := s.convos[callID]; ok {
		return conv
	}
	conv := NewConversation(16)
	s.convos[callID] = conv
	return conv
}

func (s *Server) isConsentAllowed() bool {
	s.consentMu.Lock()
	defer s.consentMu.Unlock()
	return s.consent
}

func (s *Server) setConsent(value bool) error {
	s.consentMu.Lock()
	s.consent = value
	s.consentMu.Unlock()
	return s.consentStore.Save(value)
}

type wsWriter struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (w *wsWriter) SendAudio(audio []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	chunkSize := 160
	for i := 0; i < len(audio); i += chunkSize {
		end := i + chunkSize
		if end > len(audio) {
			end = len(audio)
		}
		payload, err := EncodeMediaPayload(audio[i:end])
		if err != nil {
			return err
		}
		msg := TwilioMediaMessage{Event: "media"}
		msg.Media.Payload = payload
		data, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		if err := w.conn.WriteMessage(websocket.TextMessage, data); err != nil {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

func (s *Server) ValidateConfig() error {
	missing := []string{}
	if s.cfg.TwilioAccountSID == "" {
		missing = append(missing, "TWILIO_ACCOUNT_SID")
	}
	if s.cfg.TwilioAuthToken == "" {
		missing = append(missing, "TWILIO_AUTH_TOKEN")
	}
	if s.cfg.TwilioFromNumber == "" {
		missing = append(missing, "TWILIO_FROM_NUMBER")
	}
	if len(missing) > 0 {
		return errors.New("missing required env: " + strings.Join(missing, ", "))
	}
	return nil
}

