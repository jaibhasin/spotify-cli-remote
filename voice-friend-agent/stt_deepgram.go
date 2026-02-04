package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Transcript struct {
	Text   string
	Final  bool
	Sender string
}

type DeepgramClient struct {
	APIKey string
	Conn   *websocket.Conn
	mu     sync.Mutex
}

func NewDeepgramClient(apiKey string) *DeepgramClient {
	return &DeepgramClient{APIKey: apiKey}
}

func (d *DeepgramClient) Connect(ctx context.Context) (<-chan Transcript, error) {
	if d.APIKey == "" {
		return nil, errors.New("Deepgram API key not configured")
	}

	endpoint := "wss://api.deepgram.com/v1/listen"
	params := url.Values{}
	params.Set("encoding", "mulaw")
	params.Set("sample_rate", "8000")
	params.Set("channels", "1")
	params.Set("punctuate", "true")
	params.Set("endpointing", "300")
	params.Set("interim_results", "true")
	endpoint = endpoint + "?" + params.Encode()

	header := http.Header{}
	header.Set("Authorization", "Token "+d.APIKey)

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, endpoint, header)
	if err != nil {
		return nil, err
	}
	d.Conn = conn

	out := make(chan Transcript, 8)
	go d.readLoop(out)
	return out, nil
}

func (d *DeepgramClient) readLoop(out chan<- Transcript) {
	defer close(out)
	for {
		_, msg, err := d.Conn.ReadMessage()
		if err != nil {
			return
		}
		var payload struct {
			Type string `json:"type"`
			IsFinal bool `json:"is_final"`
			Channel struct {
				Alternatives []struct {
					Transcript string `json:"transcript"`
				} `json:"alternatives"`
			} `json:"channel"`
		}
		if err := json.Unmarshal(msg, &payload); err != nil {
			continue
		}
		if len(payload.Channel.Alternatives) == 0 {
			continue
		}
		text := payload.Channel.Alternatives[0].Transcript
		if text == "" {
			continue
		}
		out <- Transcript{Text: text, Final: payload.IsFinal, Sender: "user"}
	}
}

func (d *DeepgramClient) SendAudio(pcm []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Conn == nil {
		return errors.New("deepgram not connected")
	}
	return d.Conn.WriteMessage(websocket.BinaryMessage, pcm)
}

func (d *DeepgramClient) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Conn != nil {
		_ = d.Conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(2*time.Second))
		_ = d.Conn.Close()
		d.Conn = nil
	}
}

func (d *DeepgramClient) Ready() error {
	if d.APIKey == "" {
		return errors.New("Deepgram API key not configured")
	}
	return nil
}

func (d *DeepgramClient) Ping() error {
	if d.Conn == nil {
		return fmt.Errorf("deepgram not connected")
	}
	return d.Conn.WriteMessage(websocket.TextMessage, []byte("{}"))
}

