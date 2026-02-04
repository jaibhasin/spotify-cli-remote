package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

const (
	authURL  = "https://accounts.spotify.com/authorize"
	tokenURL = "https://accounts.spotify.com/api/token"
	apiBase  = "https://api.spotify.com/v1"
)

var scopes = []string{
	"user-read-playback-state",
	"user-modify-playback-state",
	"user-read-currently-playing",
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "login":
		if err := login(); err != nil {
			fatal(err)
		}
	case "devices":
		if err := devicesCmd(); err != nil {
			fatal(err)
		}
	case "transfer":
		if err := transferCmd(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "play":
		if err := playCmd(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "pause":
		if err := simplePlayerCmd("PUT", "/me/player/pause", ""); err != nil {
			fatal(err)
		}
	case "next":
		if err := simplePlayerCmd("POST", "/me/player/next", ""); err != nil {
			fatal(err)
		}
	case "prev":
		if err := simplePlayerCmd("POST", "/me/player/previous", ""); err != nil {
			fatal(err)
		}
	case "volume":
		if err := volumeCmd(os.Args[2:]); err != nil {
			fatal(err)
		}
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("spotifyctl - control Spotify Connect from your terminal")
	fmt.Println("\nUsage:")
	fmt.Println("  spotifyctl login")
	fmt.Println("  spotifyctl devices")
	fmt.Println("  spotifyctl transfer <device-name-or-id>")
	fmt.Println("  spotifyctl play [--device <name-or-id>] [--uri <spotify:track:...>] [query]")
	fmt.Println("  spotifyctl pause")
	fmt.Println("  spotifyctl next")
	fmt.Println("  spotifyctl prev")
	fmt.Println("  spotifyctl volume <0-100>")
	fmt.Println("\nEnv:")
	fmt.Println("  SPOTIFY_CLIENT_ID, SPOTIFY_CLIENT_SECRET, SPOTIFY_REDIRECT_URI")
	fmt.Println("  SPOTIFY_DEVICE (optional default device name or id)")
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func oauthConfig() (*oauth2.Config, error) {
	clientID := strings.TrimSpace(os.Getenv("SPOTIFY_CLIENT_ID"))
	clientSecret := strings.TrimSpace(os.Getenv("SPOTIFY_CLIENT_SECRET"))
	redirectURI := strings.TrimSpace(os.Getenv("SPOTIFY_REDIRECT_URI"))
	if clientID == "" || clientSecret == "" || redirectURI == "" {
		return nil, errors.New("set SPOTIFY_CLIENT_ID, SPOTIFY_CLIENT_SECRET, and SPOTIFY_REDIRECT_URI")
	}

	return &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURI,
		Scopes:       scopes,
		Endpoint: oauth2.Endpoint{
			AuthURL:  authURL,
			TokenURL: tokenURL,
		},
	}, nil
}

func login() error {
	cfg, err := oauthConfig()
	if err != nil {
		return err
	}

	redirectURL, err := url.Parse(cfg.RedirectURL)
	if err != nil {
		return fmt.Errorf("invalid SPOTIFY_REDIRECT_URI: %w", err)
	}
	if redirectURL.Scheme != "http" || redirectURL.Host == "" {
		return errors.New("SPOTIFY_REDIRECT_URI must be http://localhost:<port>/callback")
	}

	state := fmt.Sprintf("state-%d", time.Now().UnixNano())
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)

	mux := http.NewServeMux()
	mux.HandleFunc(redirectURL.Path, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			errCh <- errors.New("state mismatch; try login again")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("state mismatch"))
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			errCh <- errors.New("missing code in callback")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("missing code"))
			return
		}
		_, _ = w.Write([]byte("Login complete. You can close this tab."))
		codeCh <- code
	})

	listener, err := net.Listen("tcp", redirectURL.Host)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", redirectURL.Host, err)
	}
	server := &http.Server{Handler: mux}

	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	defer func() {
		_ = server.Shutdown(context.Background())
	}()

	authURL := cfg.AuthCodeURL(state)
	fmt.Println("Open this URL to authorize:")
	fmt.Println(authURL)

	select {
	case code := <-codeCh:
		tok, err := cfg.Exchange(context.Background(), code)
		if err != nil {
			return err
		}
		if err := saveToken(tok); err != nil {
			return err
		}
		fmt.Println("Saved token to .spotifyctl/token.json")
		return nil
	case err := <-errCh:
		return err
	case <-time.After(2 * time.Minute):
		return errors.New("timed out waiting for login")
	}
}

func tokenPath() string {
	return filepath.Join(".spotifyctl", "token.json")
}

func saveToken(tok *oauth2.Token) error {
	if err := os.MkdirAll(filepath.Dir(tokenPath()), 0o755); err != nil {
		return err
	}
	f, err := os.Create(tokenPath())
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(tok)
}

func loadToken() (*oauth2.Token, error) {
	f, err := os.Open(tokenPath())
	if err != nil {
		return nil, fmt.Errorf("token not found; run 'spotifyctl login' first")
	}
	defer f.Close()
	var tok oauth2.Token
	if err := json.NewDecoder(f).Decode(&tok); err != nil {
		return nil, err
	}
	return &tok, nil
}

func apiClient() (*http.Client, error) {
	cfg, err := oauthConfig()
	if err != nil {
		return nil, err
	}
	tok, err := loadToken()
	if err != nil {
		return nil, err
	}
	src := cfg.TokenSource(context.Background(), tok)
	fresh, err := src.Token()
	if err != nil {
		return nil, err
	}
	if fresh.AccessToken != tok.AccessToken {
		_ = saveToken(fresh)
	}
	return oauth2.NewClient(context.Background(), src), nil
}

func devicesCmd() error {
	client, err := apiClient()
	if err != nil {
		return err
	}
	resp, err := client.Get(apiBase + "/me/player/devices")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return readAPIError(resp)
	}
	var payload struct {
		Devices []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Type     string `json:"type"`
			Active   bool   `json:"is_active"`
			Volume   int    `json:"volume_percent"`
			Private  bool   `json:"is_private_session"`
			Restricted bool `json:"is_restricted"`
		} `json:"devices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return err
	}
	if len(payload.Devices) == 0 {
		fmt.Println("No active devices found. Open Spotify on your phone and try again.")
		return nil
	}
	for _, d := range payload.Devices {
		active := ""
		if d.Active {
			active = "(active)"
		}
		fmt.Printf("%s %s - %s %s vol:%d\n", d.ID, d.Name, d.Type, active, d.Volume)
	}
	return nil
}

func transferCmd(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: spotifyctl transfer <device-name-or-id>")
	}
	client, err := apiClient()
	if err != nil {
		return err
	}
	deviceID, err := resolveDeviceID(client, args[0])
	if err != nil {
		return err
	}
	body := map[string]any{
		"device_ids": []string{deviceID},
		"play":       true,
	}
	return doJSON(client, "PUT", apiBase+"/me/player", body)
}

func playCmd(args []string) error {
	fs := newFlagSet("play")
	device := fs.String("device", "", "device name or id")
	uri := fs.String("uri", "", "spotify uri to play")
	if err := fs.Parse(args); err != nil {
		return err
	}

	client, err := apiClient()
	if err != nil {
		return err
	}

	deviceID := strings.TrimSpace(*device)
	if deviceID == "" {
		deviceID = strings.TrimSpace(os.Getenv("SPOTIFY_DEVICE"))
	}
	if deviceID != "" {
		resolved, err := resolveDeviceID(client, deviceID)
		if err != nil {
			return err
		}
		deviceID = resolved
	}

	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	playURL := apiBase + "/me/player/play"
	if deviceID != "" {
		playURL = playURL + "?device_id=" + url.QueryEscape(deviceID)
	}

	if *uri == "" && query != "" {
		trackURI, err := searchTrack(client, query)
		if err != nil {
			return err
		}
		*uri = trackURI
	}

	if *uri == "" {
		return doRequest(client, "PUT", playURL, nil)
	}
	body := map[string]any{"uris": []string{*uri}}
	return doJSON(client, "PUT", playURL, body)
}

func volumeCmd(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: spotifyctl volume <0-100>")
	}
	value := strings.TrimSpace(args[0])
	if value == "" {
		return errors.New("volume must be 0-100")
	}
	client, err := apiClient()
	if err != nil {
		return err
	}
	endpoint := apiBase + "/me/player/volume?volume_percent=" + url.QueryEscape(value)
	return doRequest(client, "PUT", endpoint, nil)
}

func simplePlayerCmd(method, path, body string) error {
	client, err := apiClient()
	if err != nil {
		return err
	}
	return doRequest(client, method, apiBase+path, strings.NewReader(body))
}

func doJSON(client *http.Client, method, endpoint string, payload any) error {
	buf, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return doRequest(client, method, endpoint, strings.NewReader(string(buf)))
}

func doRequest(client *http.Client, method, endpoint string, body io.Reader) error {
	req, err := http.NewRequest(method, endpoint, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted {
		return nil
	}
	return readAPIError(resp)
}

func readAPIError(resp *http.Response) error {
	data, _ := io.ReadAll(resp.Body)
	if len(data) == 0 {
		return fmt.Errorf("spotify api error: %s", resp.Status)
	}
	return fmt.Errorf("spotify api error: %s: %s", resp.Status, strings.TrimSpace(string(data)))
}

func searchTrack(client *http.Client, query string) (string, error) {
	endpoint := apiBase + "/search?type=track&limit=1&q=" + url.QueryEscape(query)
	resp, err := client.Get(endpoint)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", readAPIError(resp)
	}
	var payload struct {
		Tracks struct {
			Items []struct {
				URI  string `json:"uri"`
				Name string `json:"name"`
			} `json:"items"`
		} `json:"tracks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	if len(payload.Tracks.Items) == 0 {
		return "", errors.New("no tracks found for query")
	}
	return payload.Tracks.Items[0].URI, nil
}

func resolveDeviceID(client *http.Client, nameOrID string) (string, error) {
	nameOrID = strings.TrimSpace(nameOrID)
	if nameOrID == "" {
		return "", errors.New("device name or id required")
	}
	resp, err := client.Get(apiBase + "/me/player/devices")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", readAPIError(resp)
	}
	var payload struct {
		Devices []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"devices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	for _, d := range payload.Devices {
		if strings.EqualFold(d.ID, nameOrID) || strings.EqualFold(d.Name, nameOrID) {
			return d.ID, nil
		}
	}
	return "", fmt.Errorf("device not found: %s", nameOrID)
}

type flagSet struct {
	set *flagSetImpl
}

type flagSetImpl struct {
	args  []string
	flags map[string]*string
}

func newFlagSet(name string) *flagSet {
	return &flagSet{set: &flagSetImpl{flags: map[string]*string{}}}
}

func (f *flagSet) String(name, def, usage string) *string {
	v := def
	f.set.flags[name] = &v
	return &v
}

func (f *flagSet) Parse(args []string) error {
	f.set.args = nil
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			key := strings.TrimPrefix(arg, "--")
			val := ""
			if i+1 < len(args) {
				val = args[i+1]
				i++
			}
			if ptr, ok := f.set.flags[key]; ok {
				*ptr = val
				continue
			}
			return fmt.Errorf("unknown flag --%s", key)
		}
		f.set.args = append(f.set.args, arg)
	}
	return nil
}

func (f *flagSet) Args() []string {
	return f.set.args
}
