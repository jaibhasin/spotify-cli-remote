# spotify-cli-remote

Control Spotify Connect playback from your Mac terminal using the Spotify Web API.

## Why this repo name
Describes exactly what it does: a CLI remote for Spotify playback.

## Features
- OAuth login flow
- List available devices
- Transfer playback to a device (e.g. your phone)
- Play/pause/next/previous
- Set volume
- Search and play a track by query

## Prerequisites
- Go 1.21+
- A Spotify Premium account (required for playback control)

## Setup
1. Create a Spotify app in the Spotify Developer Dashboard.
2. Add a Redirect URI in the app settings:
   `http://localhost:8888/callback`
3. Export env vars:

```bash
export SPOTIFY_CLIENT_ID="your_client_id"
export SPOTIFY_CLIENT_SECRET="your_client_secret"
export SPOTIFY_REDIRECT_URI="http://localhost:8888/callback"
```

Optional default device:

```bash
export SPOTIFY_DEVICE="Your iPhone"
```

## Login

```bash
go run . login
```

This opens a local callback and saves your token to `.spotifyctl/token.json`.

## Usage

```bash
# List devices
go run . devices

# Transfer playback to your phone
go run . transfer "Your iPhone"

# Play a track by search query
go run . play "daft punk harder better"

# Play a specific URI
go run . play --uri "spotify:track:4uLU6hMCjMI75M1A2tKUQC"

# Control playback
go run . pause
go run . next
go run . prev

# Set volume (0-100)
go run . volume 45
```

## Troubleshooting
- If no devices show up, open Spotify on your phone and try again.
- If you see auth errors, re-run `go run . login`.

## Roadmap ideas
- Package as a standalone `spotifyctl` binary
- Add album/playlist support
- Add `status` command

## License
MIT
