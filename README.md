░  ░░░░  ░░  ░░░░  ░░        ░░        ░
▒   ▒▒   ▒▒  ▒▒▒▒  ▒▒▒▒▒▒▒  ▒▒▒  ▒▒▒▒▒▒▒
▓        ▓▓  ▓▓▓▓  ▓▓▓▓▓  ▓▓▓▓▓      ▓▓▓
█  █  █  ██  ████  ███  ███████  ███████
█  ████  ███      ███        ██        █
                                        

# muze

A small Spotify player for your terminal, built with [Bubble Tea](https://charm.land/bubbletea/), [Bubbles](https://charm.land/bubbles/), [Huh](https://github.com/charmbracelet/huh), [Harmonica](https://github.com/charmbracelet/harmonica), and [Lip Gloss](https://charm.land/lipgloss/).

Run `muze` to see the current song, playback progress, volume, controls, and Spotify's upcoming queue. It uses the Ayu Dark palette with a large block text headline. On wide screens, the player sits on the left and the muted queue on the right. Search opens in the player pane while Up Next stays visible. On narrower screens, the player or search sits above the queue; small terminals use a compact view.

muze controls the official **Spotify macOS desktop app** through Automation. On first use, macOS may ask you to let your terminal control Spotify under **System Settings → Privacy & Security → Automation**. Music plays through Spotify, so Spotify must be installed and signed in.

## Build and run

Requires Go 1.26 or newer. Go's automatic toolchain selection can download the required version when using an older supported Go installation.

```sh
go build -o muze .
./muze
```

On startup, muze checks and refreshes your saved Spotify connection. If you haven't configured a client ID, paste it into the startup screen and press Enter. Muze saves it and opens Spotify authorization in your browser. Approve access; muze captures and privately saves the token, then opens the player. Future launches reuse the saved connection. If sign-in fails or is cancelled, press Enter to retry or `s` to continue with desktop playback controls only. No config-file editing or token copying is needed.

To install into a directory on your PATH:

```sh
mkdir -p ~/.local/bin
go build -o ~/.local/bin/muze .
```

## Choose music

- Press `s`, type a song or artist, press Enter, move through results with ↑/↓ (or `j`/`k`), and press Enter to play.
- Press `u`, paste an `https://open.spotify.com/track/...` link or `spotify:track:...` URI, then press Enter. A track link also works in the search box.
- For a one shot command, run `muze -play 'https://open.spotify.com/track/...'`.

Press `p` to list all playlists you own or follow immediately. Use ↑/↓ and Enter to open a playlist, then select a track and press Enter to play it. Press `/` in the list to fuzzy-filter by name or owner; Enter applies the filter, and Enter again opens the selection. Esc or Backspace returns to the playlist results with the filter and selection preserved. Tab switches between song and playlist search while typing. The upcoming queue stays visible.

On first use, Spotify may open a browser to grant read access to private and collaborative playlists. Spotify only exposes playlist tracks when you own the playlist or collaborate on it; followed playlists can appear in the list even when their tracks cannot be opened.

Pasting a track link and controlling playback work without Spotify API setup. In-app search and the upcoming queue use the Spotify Web API. Sign-in grants read-only playback and playlist access and opens your browser when needed. muze stores its own token at `~/.config/muze/token.json` with private file permissions (`0600`, inside a `0700` directory). It does not use another player's token. Press `c` to reconnect if queue access is unavailable.

To set up search, register your Spotify developer app with this redirect URI:

```text
http://127.0.0.1:19872/login
```

Paste your app's client ID into Muze's startup screen. It saves the configuration automatically. Alternatively, create `~/.config/muze/config.json` yourself:

```json
{"client_id":"YOUR_SPOTIFY_CLIENT_ID"}
```

You can also set `MUZE_SPOTIFY_CLIENT_ID`. No client secret is needed; sign-in uses PKCE. Your Spotify account must have access to your developer app.

## Appearance and settings

The interface uses Ayu Dark throughout: near-black surfaces, gold accents, green playback indicators, and teal highlights. The full-width spectrum uses CAVA and a macOS Core Audio tap to visualize system output. Install CAVA with `brew install cava` and allow system audio recording when macOS asks. It settles when Spotify is paused and hides in small player panes. The gradient timeline advances locally between Spotify status updates without increasing API polling.

Press `?` for contextual keyboard help or `,` for settings. Huh forms let you choose equalizer, pulse, or no effect; enable reduced motion; reconnect Spotify; or change your app client ID. Tab/Enter advances through settings, and Esc cancels. Preferences are saved separately in `~/.config/muze/preferences.json`. Reduced motion disables animated indicators and uses one-second timeline updates. Loading spinners appear while signing in, searching, or fetching playlists.

## Keys

| Key | Action |
| --- | --- |
| Space | Play or pause |
| Right arrow | Next track |
| Left arrow | Previous track |
| `+` / `-` | Raise or lower volume |
| `s` | Search Spotify |
| `p` | List your playlists |
| `u` | Paste a track URL |
| `c` | Reconnect Spotify search |
| `r` | Refresh player |
| `?` | Show contextual help |
| `,` | Appearance and account settings |
| `/` in playlists | Fuzzy-filter the list |
| Esc | Go back or close the current screen |
| `q` | Quit outside text entry |
| Ctrl+C | Quit |

For scripts, use `muze -status`, `muze -toggle`, `muze -next`, or `muze -previous`. Choose one command per invocation. Commands print the observed Spotify state; when a command produces no observed change, a note is printed to stderr.

## Development

```sh
go test -race ./...
go vet ./...
```

Tests use a fake player and local HTTP servers, so they do not change real Spotify playback or require account credentials. Live playback and sign-in require manual verification on macOS.

This repository was reconstructed from 50 photographs of the original source and UI. See [RECOVERY.md](RECOVERY.md) for provenance and reconstruction details.
