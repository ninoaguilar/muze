# muze

A small Spotify player for your terminal, built with [Bubble Tea](https://charm.land/bubbletea/), [Bubbles](https://charm.land/bubbles/), and [Lip Gloss](https://charm.land/lipgloss/).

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

- Press `/`, type a song or artist, press Enter, move through results with ↑/↓ (or `j`/`k`), and press Enter to play.
- Press `o`, paste an `https://open.spotify.com/track/...` link or `spotify:track:...` URI, then press Enter. A track link also works in the search box.
- For a one shot command, run `muze -play 'https://open.spotify.com/track/...'`.

Press `l` to search **your playlists** by name or owner. Leave the search empty and press Enter to browse all playlists you own or follow. Use ↑/↓ and Enter to open a playlist, then select a track and press Enter to play it. Backspace returns to the playlist results. Tab switches between song and playlist search while typing. The upcoming queue stays visible.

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

## Keys

| Key | Action |
| --- | --- |
| Space | Play or pause |
| Right arrow or `n` | Next track |
| Left arrow or `p` | Previous track |
| `+` / `-` | Raise or lower volume |
| `/` | Search Spotify |
| `l` | Search your playlists |
| `o` | Open a track link |
| `c` | Reconnect Spotify search |
| `r` | Refresh player |
| Esc | Close picker; quit from player |
| `q` | Quit when outside a text box; close results |
| Ctrl+C | Quit |

For scripts, use `muze -status`, `muze -toggle`, `muze -next`, or `muze -previous`. Choose one command per invocation. Commands print the observed Spotify state; when a command produces no observed change, a note is printed to stderr.

## Development

```sh
go test -race ./...
go vet ./...
```

Tests use a fake player and local HTTP servers, so they do not change real Spotify playback or require account credentials. Live playback and sign-in require manual verification on macOS.

This repository was reconstructed from 50 photographs of the original source and UI. See [RECOVERY.md](RECOVERY.md) for provenance and reconstruction details.
