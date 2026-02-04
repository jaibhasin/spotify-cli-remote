# Voice Friend Agent (Outbound Calling)

A Go service that places outbound calls and chats like a warm, opinionated friend. It uses:
- Twilio for calling and media streams
- Deepgram for streaming speech-to-text
- OpenAI for conversation
- ElevenLabs for streaming text-to-speech

## Behavior
- Casual, friendly conversation (not a Q&A bot)
- Shares opinions and keeps the conversation flowing
- No romance/sexual content
- **No advice unless explicitly asked**
- Opt-out phrase: "stop calling me"

## Quick Start

### 1) Set env vars

```bash
export PORT=8080
export BASE_URL="https://your-public-url"

export TWILIO_ACCOUNT_SID="..."
export TWILIO_AUTH_TOKEN="..."
export TWILIO_FROM_NUMBER="+15551234567"

export USER_PHONE_NUMBER="+15557654321"
export CALL_WINDOW_START="06:30"
export CALL_WINDOW_END="00:30"

export DEEPGRAM_API_KEY="..."
export OPENAI_API_KEY="..."
export OPENAI_MODEL="gpt-4o-mini"
export ELEVENLABS_API_KEY="..."
export ELEVENLABS_VOICE_ID="..."
```

Optional:
```bash
export STORE_AUDIO=false
export TIMEZONE="America/Los_Angeles"
```

### 2) Run the server

```bash
go run .
```

### 3) Start a call

```bash
curl -X POST http://localhost:8080/call/start \
  -H 'Content-Type: application/json' \
  -d '{"to_number":"+15557654321","reason":"hello"}'
```

## Notes
- Twilio Media Streams expect mulaw 8k audio. This service uses ElevenLabs `mulaw_8000` output.
- The agent will only place calls within **6:30 AM–12:30 AM local time**.

## Files
- `data/transcripts.jsonl` — full conversation logs
- `data/events.jsonl` — call lifecycle events
- `data/consent.json` — persistent opt-out flag

## Safety
- No romance or sexual content
- No advice unless the user explicitly asks
- Opt‑out disables outbound calls

