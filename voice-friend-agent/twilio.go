package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type TwilioClient struct {
	AccountSID string
	AuthToken  string
	FromNumber string
	BaseURL    string
	Client     *http.Client
}

func NewTwilioClient(accountSID, authToken, fromNumber, baseURL string) *TwilioClient {
	return &TwilioClient{
		AccountSID: accountSID,
		AuthToken:  authToken,
		FromNumber: fromNumber,
		BaseURL:    baseURL,
		Client:     &http.Client{Timeout: 15 * time.Second},
	}
}

func (t *TwilioClient) StartCall(toNumber, callbackURL string) error {
	endpoint := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Calls.json", t.AccountSID)
	form := url.Values{}
	form.Set("From", t.FromNumber)
	form.Set("To", toNumber)
	form.Set("Url", callbackURL)
	form.Set("Method", "POST")
	form.Set("StatusCallback", t.BaseURL+"/twilio/events")
	form.Set("StatusCallbackEvent", "completed")
	form.Set("StatusCallbackMethod", "POST")

	req, err := http.NewRequest("POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(t.AccountSID, t.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := t.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("twilio call failed: %s", resp.Status)
	}
	return nil
}

func TwiMLStreamResponse(streamURL string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<Response>
  <Connect>
    <Stream url="%s" />
  </Connect>
</Response>`, streamURL)
}

type TwilioStreamMessage struct {
	Event string `json:"event"`
	Start *struct {
		CallSID   string `json:"callSid"`
		StreamSID string `json:"streamSid"`
		From      string `json:"from"`
		To        string `json:"to"`
	} `json:"start,omitempty"`
	Media *struct {
		Payload string `json:"payload"`
	} `json:"media,omitempty"`
	Stop *struct {
		CallSID string `json:"callSid"`
	} `json:"stop,omitempty"`
}

type TwilioMediaMessage struct {
	Event string `json:"event"`
	Media struct {
		Payload string `json:"payload"`
	} `json:"media"`
}

func EncodeMediaPayload(audio []byte) (string, error) {
	return base64.StdEncoding.EncodeToString(audio), nil
}

func DecodeMediaPayload(payload string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(payload)
}

func ParseTwilioMessage(data []byte) (*TwilioStreamMessage, error) {
	var msg TwilioStreamMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

