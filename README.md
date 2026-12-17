# DJAlgoRhythm 🎵

<div align="center">
  <img src="djalgorhythm.png" alt="DJAlgoRhythm Logo" width="200"/>

## 🤖 The AI-Powered Chat-to-Spotify DJ Bot

Turn your group chat into a collaborative music experience

  [![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)](https://golang.org/)
  [![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
  [![Spotify](https://img.shields.io/badge/Platform-Spotify-1DB954?style=flat&logo=spotify)](https://spotify.com/)

</div>

---

## ⚠️ **DISCLAIMER**

**This is a vibe-coded passion project!** 🚀

While DJAlgoRhythm works great for personal use and small groups, it was built with enthusiasm rather than
enterprise-grade standards. **Not recommended for production environments** or critical applications. Use at your
own risk and have fun with it!

---

## 🎯 **What is DJAlgoRhythm?**

DJAlgoRhythm transforms your group chat into an intelligent music curator. Simply drop a song name, artist, Spotify link,
or even cross-platform music links (YouTube, Apple Music, Tidal, etc.) into the chat, and watch as the bot
automatically adds it to your shared Spotify playlist.

It ships with its own **self-hosted web chat**: guests scan a QR code, pick a name, and start requesting songs — no
accounts, no apps, nothing to install.

**✨ The magic happens when someone says:** *"Play some Arctic Monkeys"* and the AI figures out exactly which song they meant!

## ✨ **Features**

<table>
<tr>
<td width="50%">

### 🎵 **Smart Music Detection**

- **Spotify Links** → Instant playlist addition
- **Cross-Platform Links** → Smart matching with confirmation (YouTube, Apple Music, Tidal, Beatport, Amazon Music, SoundCloud)
- **Free Text** → *"play some chill lofi beats"* → Perfect track selection

### 🤖 **AI-Powered Disambiguation**

- **OpenAI GPT** for intelligent song matching
- **Anthropic Claude** for the same, over the Messages API
- **Local Ollama** (interface only - not yet implemented)

</td>
<td width="50%">

### 💬 **Built-in Web Chat**

- **QR code to join** → no accounts, no app to install
- **Five languages** → everyone reads the room in their own
- **Reactions, replies and a live queue** → in the browser
- **Guest and Admin invite links** → admins get priority requests

### 🛡️ **Smart Safeguards**

- **Duplicate Prevention** → Bloom filters + LRU cache
- **User Confirmations** → 👍/👎 reactions or inline buttons
- **Admin Controls** → Approval workflows for organized groups
- **Flood Protection** → Anti-spam built-in

</td>
</tr>
</table>

### 🔧 **Developer-Friendly**

- **📊 Observability** → Prometheus metrics, health checks, structured logging
- **🐳 Containerized** → Docker support
- **⚡ Performance** → Efficient API usage with smart caching
- **🔄 Resilient** → Automatic retries, graceful shutdown, comprehensive error handling

## 🚀 **Quick Start**

> Get your group vibing in under 5 minutes!

### 📋 **Prerequisites**

| Requirement | Status | Notes |
| ------------- | -------- | ------- |
| 🐹 **Go 1.25+** | ✅ Required | For building from source |
| 💚 **Spotify Premium** | ✅ Required | Free accounts can't control playback |
| 🤖 **AI Provider** | ✅ Required | OpenAI or Anthropic; Ollama is a stub |

### ⚡ **Installation**

<details>
<summary><strong>🎯 Option 1: devenv (Recommended for developers)</strong></summary>

```bash
# First, install devenv if you haven't already
# See: https://devenv.sh/getting-started/

# Clone the repository
git clone https://github.com/Enteee/DJAlgoRhythm.git
cd DJAlgoRhythm

# Enter the development environment
devenv shell

# Or with direnv for automatic environment switching
direnv allow
```

</details>

<details>
<summary><strong>🛠️ Option 2: Manual Go Setup</strong></summary>

```bash
# Ensure you have Go 1.25+ installed
git clone https://github.com/Enteee/DJAlgoRhythm.git
cd DJAlgoRhythm
go mod download
```

</details>

<details>
<summary><strong>🐳 Option 3: Docker</strong></summary>

```bash
# Option A: Docker Hub (recommended)
docker run --env-file .env -p 8080:8080 enteee/djalgorhythm:latest

# Option B: GitHub Container Registry
docker run --env-file .env -p 8080:8080 ghcr.io/enteee/djalgorhythm:latest
```

</details>

### 💬 **The Web Chat**

A self-hosted group chat served by DJAlgoRhythm itself. Nobody needs an account.

```bash
# Bind to all interfaces so phones on the same network can reach it
djalgorhythm --server-host=0.0.0.0
```

Two invite links are printed at startup and shown in the UI:

| Link | Grants |
| ------ | -------- |
| **Guest** | Join the room, chat, request songs, react, vote the queue up and down |
| **Admin** | Everything a guest can do, plus **priority requests** (`prio: <song>` plays next), removing queued tracks, skipping the current one, and approving other people's tracks |

The UI shows a QR code for each link, so guests join by scanning. What you get in the room:
normal messages everyone sees, replies with quoted context, emoji reactions (👍/👎 plus any
emoji you like), live presence and typing indicators, a name you choose on joining, and
the bot asking *you* directly which song you meant when a request is ambiguous.

#### 🌍 Everyone reads the room in their own language

**English, German, Swiss German (Bärndütsch), French and Italian.** Each guest's browser
decides, and a 🌐 picker in the top bar overrides it. It is genuinely per person, not per room:
if a French speaker asks for a track, a German guest sees the bot's confirmation in German
while the French guest sees it in French — the same message, rendered twice. Switching mid-party
re-renders the messages already on screen, so the log never ends up half in one language.

The interface and the bot's messages are both covered. Three things are not, by design:

- **Track titles, artists and people's names** are data. They are never translated.
- **The LLM's mood phrase** (*"energetic rock anthems"*) is generated in English. Producing it
  per language would mean one model call per language per track, so it stays one phrase
  everyone sees.
- **Bärndütsch is a dialect with no standard orthography.** It falls back to standard German
  for anything it does not say differently, which is normal reading in Switzerland.

`--language` is now only the **fallback** for a browser that asks for none of the five — not the
room's language. Request detection was taught the other four too, so *"bitte sofort: Rammstein"*
and *"mets du Stromae"* are understood as a priority request and a song request respectively.

> [!NOTE]
> The German is mine and has been reviewed; the French and Italian are my drafts and have not
> been read by a native speaker. The tests guarantee they cannot *break* — every message renders
> in every language with no missing or swapped arguments — but not that the idiom is right.

The top bar names the currently playing track, crediting whoever requested it when that is
known, and the album artwork becomes the room's background — blurred and dimmed so it reads as
ambient colour rather than a picture. Attribution is only known for tracks requested during
the current run: anything already in the playlist at startup, anything the bot queued itself,
and everything after a restart shows just the title and artist. Covers are proxied through the
app rather than loaded from Spotify's CDN, so they still appear for guests whose phones have no
internet access. Use `--now-playing-interval-secs` to trade freshness against API calls.

**Up next** opens a queue panel on the left of the chat, beside the invite panel on the right —
both can be open at once on a laptop; on a phone each is a bottom drawer. Every row shows the
track, who asked for it and roughly when it plays. **Anyone can vote a track up or down**, which
genuinely reorders what plays next rather than only ranking a list: ties keep first-come order, so
a room where nobody votes behaves like a plain queue. A downvote only sinks a track — dropping one
stays an explicit admin action, next to **Skip current**.

The list shows only what DJAlgoRhythm itself lined up. Spotify always has something of its own
queued — autoplay, and the rest of whatever context is playing — and those picks are deliberately
left out: nobody asked for them, and the next request displaces them anyway.

> [!NOTE]
> The top of the list is marked *locked* and carries no controls. Spotify's queue is append-only:
> once DJAlgoRhythm has handed a track over it cannot be reordered or removed, only skipped. To
> keep that window as small as possible, exactly one track is handed over, about 15 seconds before
> the current one ends — so the locked head is a single row and everything else stays votable.
> `--queue-push-lead-secs` moves that moment. Later gives the room longer to change its mind;
> too late and Spotify, which prefetches the upcoming track, plays its own pick instead, so the
> setting has a five-second floor. The order and the votes live in memory: a restart loses them,
> though the tracks themselves survive in the playlist. Votes are per browser session, so clearing
> cookies earns a fresh vote.

**Set `--public-url` if the auto-detected address is wrong.** Left empty, DJAlgoRhythm uses the
server's bind address, falling back to the primary LAN address when bound to `0.0.0.0`. Behind
a reverse proxy or a tunnel, set it explicitly so the QR code points somewhere reachable:

```bash
djalgorhythm --public-url=https://dj.party.example
```

> [!WARNING]
> The web chat has no password: **anyone who gets a link can use it.** The guest link lets people
> queue songs; the admin link lets them control playback. Invite tokens are regenerated on every
> restart, so a leaked admin link stops working once you restart — but a printed QR code stops
> working too. Do not expose the port to the public internet unless that is what you want.
> Note that the Docker image defaults to `DJALGORHYTHM_SERVER_HOST=0.0.0.0`.

Sessions live in memory: a restart clears the room's history and signs everyone out, leaving the
playlist and queue untouched. Set `--webchat-session-secret` to keep people signed in across
restarts.

**On a closed network, `--webchat-open-join` drops the guest token.** `/join` without a token then
admits a guest, so the guest link is the same on every start — what a captive portal or a printed
poster needs. The admin link keeps its token. `--webchat-invite-file` writes both links to a file
(mode 0640) at startup, so a local kiosk browser can open the room as admin without the token ever
appearing in a log. Both exist for the [appliance](#-appliance); `/join` also accepts
`?next=/chat/...` to land on a specific room page.

**Admins can promote people from the room.** Tap "N online" in the top bar for the people list;
an admin sees "Make admin" next to everyone else. Someone promoted there gets every admin control
but is never shown the admin link, so another admin can take it back with "Remove admin". Admins
who joined with the admin link cannot be removed (they could open it again), and nobody can change
their own role. Promotions are kept in memory and end when DJAlgoRhythm restarts.

### ⚙️ **Configuration**

> **The fun part! Let's connect everything together** 🔗

#### **Step 1: Environment Setup**

```bash
cp .env.example .env
```

Now edit `.env` with your credentials (see steps below).

#### **Step 2: Spotify Setup** 🎵

<details>
<summary>Click to expand Spotify configuration</summary>

1. Go to [Spotify Developer Dashboard](https://developer.spotify.com/dashboard)
2. Create a new app named "DJAlgoRhythm"
3. **Enable required APIs** (check both boxes):
   - ✅ **Web API**
   - ✅ **Web Playback SDK**
4. Add redirect URI: `http://127.0.0.1:8080/callback`
5. Copy your Client ID and Secret

6. **Create a Spotify Playlist**:
   - Open Spotify and create a new playlist (e.g., "Group DJ Queue")
   - Right-click the playlist → Share → Copy link to playlist
   - Extract the Playlist ID from the URL:
     - URL format: `https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M`
     - Playlist ID: `37i9dQZF1DXcBWIGoYBM5M` (everything after `/playlist/`)

7. Add all credentials to `.env`:

```bash
DJALGORHYTHM_SPOTIFY_CLIENT_ID=your_client_id_here
DJALGORHYTHM_SPOTIFY_CLIENT_SECRET=your_client_secret_here
DJALGORHYTHM_SPOTIFY_PLAYLIST_ID=37i9dQZF1DXcBWIGoYBM5M  # Your playlist ID from step 6
```

</details>

#### **Step 3: AI Setup (Required)** 🤖

<details>
<summary>Click to expand AI provider configuration</summary>

Choose your AI provider for smart song disambiguation:

##### OpenAI

```bash
DJALGORHYTHM_LLM_PROVIDER=openai
DJALGORHYTHM_LLM_OPENAI_API_KEY=sk-...
DJALGORHYTHM_LLM_MODEL=gpt-6-luna  # Optional; this is the default
```

##### Anthropic Claude

```bash
DJALGORHYTHM_LLM_PROVIDER=anthropic
DJALGORHYTHM_LLM_ANTHROPIC_API_KEY=sk-ant-...
DJALGORHYTHM_LLM_MODEL=claude-haiku-5-5  # Optional; this is the default
```

##### Keys

`DJALGORHYTHM_LLM_API_KEY` is the shared key, and setting only it is enough
if you use one provider. A provider's own key takes precedence over it, so
both can stay configured and switching providers is a one-word change rather
than an exchange of secrets. A key is never lent across providers: if only
`DJALGORHYTHM_LLM_ANTHROPIC_API_KEY` is set and the provider is `openai`, the
bot refuses to start rather than sending a key that would be rejected on
every call.

Leaving `DJALGORHYTHM_LLM_MODEL` unset is the safer choice. It applies to
whichever provider is selected, so a `claude-*` model left behind while
switching to OpenAI is a 404 on every AI call — and the bot stays up through
that, because every AI call degrades gracefully on its own.

##### Local Ollama (Not Yet Implemented)

**Note:** Ollama provider is currently only a stub interface. Implementation coming soon!

```bash
# NOT CURRENTLY WORKING - Interface only
DJALGORHYTHM_LLM_PROVIDER=ollama
DJALGORHYTHM_LLM_BASE_URL=http://localhost:11434
DJALGORHYTHM_LLM_MODEL=llama3.2  # Install with: ollama pull llama3.2
```

</details>

### 🎬 **Running DJAlgoRhythm**

#### Option 1: Quick Start

```bash
# Build and run (recommended)
make build
./bin/djalgorhythm
```

#### Option 2: Development Mode

```bash
# Run directly from source
go run ./cmd/djalgorhythm
```

#### Option 3: Advanced Configuration

```bash
# Custom config and debug logging
./bin/djalgorhythm --config myconfig.env --log-level debug
```

#### 🎉 **Hosting a party with the web chat**

```bash
# Reachable from phones on the same network
./bin/djalgorhythm --server-host=0.0.0.0
```

The startup logs print a guest and an admin invite link. Open the guest link yourself to show
the QR code on a laptop or a TV, and let people scan it. See
[The Web Chat](#-the-web-chat) for what each link grants.

#### 🔐 **First Run: Spotify Authorization**

On first startup there is no saved token, so DJAlgoRhythm asks the owner to log in. It does not
block: the web chat comes up straight away and requests start once the login is done.

1. Open the **admin** invite link. A **Connect Spotify** banner appears (guests see that the DJ is
   still connecting). The same URL is printed on the terminal.
2. Log in to Spotify and click "Agree".
3. Spotify redirects to the redirect URL (`http://127.0.0.1:8080/callback` by default), which the
   bot's own web server answers. The token is saved to `--spotify-token-path` and the bot starts.

Spotify only allows plain-`http` redirect URIs on loopback, so with the default redirect URL the
login has to happen in a browser on the machine running the bot. The redirect URI must be registered
exactly in the Spotify developer dashboard. If its port differs from `--server-port`, a temporary
listener on `--spotify-oauth-bind-host` serves the callback instead.

🎉 **Additional Setup**: Share the guest invite link printed at startup and people can join by scanning it.

---

## 🎼 **How to Use DJAlgoRhythm**

> Just drop music into your group chat and watch the magic happen! ✨

### 🎯 **Message Types**

<div align="center">

| Type | Example | What Happens |
| ------ | --------- | -------------- |
| **🔗 Spotify Link** | `https://open.spotify.com/track/4uLU6hMCjMI75M1A2tKUQC` | ⚡ **Instant add** (if not duplicate) |
| **🎥 Cross-Platform Link** | `https://www.youtube.com/watch?v=dQw4w9WgXcQ` | 🔍 **Resolves → Shows match** → 👍 confirm |
| **💬 Natural Language** | `"play some chill arctic monkeys"` | 🤖 **AI figures it out** → 👍 confirm |

</div>

> **Supported Music Platforms:** YouTube, YouTube Music, Apple Music, Tidal, Beatport, Amazon Music, SoundCloud
>
> **Technical Details:**
>
> - **API-Based Providers** (reliable, fast): YouTube (oEmbed), SoundCloud (oEmbed),
>   Apple Music (iTunes Lookup API with ISRC support)
> - **HTML Scraping Providers** (may break if provider changes page structure):
>   Tidal, Beatport, Amazon Music
> - All providers include graceful fallback to AI disambiguation on failure

### 💡 **Real Examples**

#### Spotify Links → Instant gratification

```text
User: https://open.spotify.com/track/0DiWol3AO6WpXZgp0goxAV
Bot: ✅ Added: Daft Punk - One More Time
```

#### Casual Requests → AI-powered magic

```text
User: "Something upbeat by Taylor Swift"
Bot: 🎵 Did you mean Taylor Swift - Anti-Hero (2022)?
     React 👍 to add or 👎 to skip
```

#### Cross-Platform Links → Smart Matching

```text
User: https://www.youtube.com/watch?v=dQw4w9WgXcQ
Bot: 🎵 Found: Rick Astley - Never Gonna Give You Up (1987)
     React 👍 to add or 👎 to skip

User: https://www.beatport.com/track/love-songs-feat-kosmo-kint/21977538
Bot: 🎵 Found: Prospa, Kosmo Kint - Love Songs (feat. Kosmo Kint) (Extended Mix)
     React 👍 to add or 👎 to skip

User: https://soundcloud.com/rick-astley-official/never-gonna-give-you-up-4
Bot: 🎵 Found: Rick Astley - Never Gonna Give You Up
     React 👍 to add or 👎 to skip
```

### 🎮 **How Users Interact**

#### 💬 In the Web Chat

- 😊 **Emoji Reactions** → react with 👍/👎, or any emoji you like
- ↩️ **Inline Replies** → answer the bot right under its question
- 🗳️ **Queue Voting** → vote tracks up or down to reorder what plays next
- 👑 **Admin Controls** → approval workflows, priority requests, remove and skip

### 🔄 **The DJAlgoRhythm Flow**

```mermaid
graph TD
    A["💬 User sends message"] --> B{"🤔 What type?"}
    B -->|"🔗 Spotify Link"| C1["🔍 Check for duplicates"]
    B -->|"🎥 Cross-Platform Link"| C3["🔍 Resolve & match to Spotify"]
    B -->|"💭 Free text"| E["🤖 4-stage LLM disambiguation"]

    C3 -->|"Success"| CONFIRM["👍 User confirms track?"]
    C3 -->|"Failed"| D["💬 Ask: Which song?"]

    C1 -->|"New track"| C2{"🛡️ Admin approval required?"}
    C1 -->|"Duplicate"| REJECT_DUP["❌ Duplicate track"]

    E --> CONFIRM

    CONFIRM -->|"Yes"| C1
    CONFIRM -->|"No"| D

    C2 -->|"Yes"| ADMIN["⏳ Await admin/community approval"]
    C2 -->|"No"| PRIORITY{"👑 Admin priority request?"}

    ADMIN -->|"Approved"| PRIORITY
    ADMIN -->|"Denied"| REJECT_DENY["❌ Track rejected"]

    PRIORITY -->|"Yes"| QUEUE["⚡ Add to queue (play next)"]
    PRIORITY -->|"No"| PLAYLIST["➕ Add to playlist"]

    QUEUE --> J["✅ Priority track queued!"]
    PLAYLIST --> J["✅ Added to playlist!"]

    style PLAYLIST fill:#1DB954
    style QUEUE fill:#FF6B35
    style J fill:#1DB954
    style A fill:#26A5E4
    style REJECT_DUP fill:#FF4444
    style REJECT_DENY fill:#FF4444
    style CONFIRM fill:#E67E22
    style C3 fill:#9B59B6
```

## Configuration

### CLI Flags

<!-- markdownlint-disable MD013 -->
```bash
djalgorhythm --help

Flags:
      --admin-needs-approval                         Require approval even for admins (for testing)
      --committed-track-max-age-hours int            How long a played track stays out of the playlist walk before it may come round again, in hours (default 6)
      --community-approval int                       Number of 👍 reactions needed to bypass admin approval (0 disables feature)
      --config string                                config file (default is .env)
      --confirm-admin-timeout-secs int               Admin confirmation timeout in seconds (default 3600)
      --confirm-timeout-secs int                     Confirmation timeout in seconds (default 120)
      --flood-limit-per-minute int                   Maximum messages per user per minute (default 6)
      --generate-env-example                         Generate .env.example file from current configuration and exit
  -h, --help                                         help for djalgorhythm
      --language string                              Fallback language for a browser that asks for none of en, de, de-ch, fr, it (default "en")
      --llm-anthropic-api-key string                 Anthropic API key (overrides --llm-api-key)
      --llm-api-key string                           LLM API key for whichever provider has no key of its own
      --llm-model string                             LLM model name
      --llm-openai-api-key string                    OpenAI API key (overrides --llm-api-key)
      --llm-provider string                          LLM provider (openai, anthropic, ollama) - REQUIRED
      --log-format string                            log format (json, text) (default "text")
      --log-level string                             log level (debug, info, warn, error) (default "info")
      --lyrics                                       Show time-synced lyrics from lrclib.net on the /chat/screen big-screen view (default true)
      --max-queue-track-replacements int             Maximum queue track replacement attempts before auto-accepting (default 3)
      --now-playing-interval-secs int                How often to refresh the web chat now-playing display, in seconds (default 10)
      --playback-state-file string                   File the Spotify app's playback position is written to (appliance); else the Web API's is used
      --public-url string                            Externally reachable base URL for web chat invite links (defaults to the LAN address)
      --queue-ahead-duration-secs int                How far ahead to line up music, which is the window an auto-queued song has to be approved in, in seconds (default 90)
      --queue-check-interval-secs int                Queue check interval in seconds (default 45)
      --queue-db string                              SQLite file the room's waiting requests are kept in across restarts; empty keeps them in memory only
      --queue-push-lead-secs int                     How long before the current song ends the next one is handed to Spotify, in seconds (default 15)
      --queue-track-approval-timeout-secs int        Queue track approval timeout in seconds (default 30)
      --server-host string                           HTTP server host (default "127.0.0.1")
      --server-port int                              HTTP server port (default 8080)
      --shadow-queue-maintenance-interval-mins int   Shadow queue maintenance interval in minutes (default 5)
      --shadow-queue-max-age-mins int                Ceiling on how long a track handed to Spotify may sit unreconciled, in minutes (default 30)
      --spotify-client-id string                     Spotify client ID
      --spotify-client-secret string                 Spotify client secret
      --spotify-oauth-bind-host string               Host for OAuth callback server to bind to (defaults to server-host, use 0.0.0.0 in containers)
      --spotify-playlist-id string                   Spotify playlist ID
      --webchat-devices-socket string                Unix socket of the appliance's network helper; enables the admins' Devices panel
      --webchat-history-size int                     Number of recent web chat messages replayed to joining clients (default 200)
      --webchat-invite-file string                   Write the guest and admin invite links to this file as JSON at startup
      --webchat-open-join                            Let anyone who opens /join without a token in as a guest (for captive portals)
      --webchat-session-secret string                Secret signing web chat identity cookies (random each run when empty)
      --wifi-psk string                              Party WiFi password for that QR code (visible to everyone in the room)
      --wifi-ssid string                             Party WiFi name, shown as a join QR code on the /chat/screen big-screen view
```
<!-- markdownlint-enable MD013 -->

### Environment Variables

All configuration options can be set via environment variables. See [`.env.example`](.env.example) for the complete list
with detailed comments, examples, and setup guides.

## Development

### Project Structure

```text
cmd/djalgorhythm/           # Main application entry point
internal/
  ├── chat/           # Unified chat frontend interface
  │   ├── chattest/   # Fake frontend + contract suite for any implementation
  │   └── webchat/    # Self-hosted web chat (WebSocket hub + Svelte UI in ui/)
  ├── core/           # Domain types and message dispatcher
  ├── spotify/        # Spotify Web API client (zmb3/spotify)
  ├── llm/            # LLM providers (OpenAI, Anthropic; Ollama stub)
  ├── store/          # Dedup store (Bloom filter + LRU cache)
  ├── http/           # HTTP server, metrics, and service page
  ├── flood/          # Flood protection and rate limiting
  └── i18n/           # Internationalization (en, de, de-ch, fr, it)
pkg/
  ├── text/           # Message parsing and URL detection
  ├── fuzzy/          # String similarity and normalization
  └── musiclink/      # Cross-platform music link resolvers
nix/package.nix       # Nix package (pnpm-built UI embedded in the Go binary)
appliance/            # NixOS USB-stick appliance for an Intel NUC (+ VM tests)
scripts/              # build-appliance, appliance-vm, update-nix-hashes
```

### Development Environment

The project uses **devenv** (Nix) for reproducible development:

```bash
# Enter development shell
devenv shell

# Available tools
devenv-help

# VS Code with extensions
code .
```

Included tools:

- Go toolchain with delve debugger
- golangci-lint for linting
- Git LFS for large files
- Claude Code extension for AI assistance

### Building

```bash
# Build binary (also builds the web chat UI via GoReleaser's before-hook)
make build

# Build only the web chat UI bundle
make build-frontend

# Run tests
make test

# Run all quality checks (fmt, vet, lint, test, build)
make check

# Clean build artifacts
make clean

# Build Docker images (multi-platform: linux/amd64, linux/arm64)
make snapshot-release
```

#### Docker Build

The `snapshot-release` target uses GoReleaser to build multi-platform Docker images automatically:

**Built platforms:**

- `linux/amd64` - Linux x86_64
- `linux/arm64` - Linux ARM64 (Raspberry Pi, AWS Graviton, etc.)

**What it does:**

1. Builds Go binaries for all platforms (cross-compilation)
2. Creates Docker images for each platform
3. Tags images as `djalgorhythm:latest`
4. Uses GoReleaser configuration from `.goreleaser.yml`

No manual platform selection needed - GoReleaser handles everything automatically!

### Testing

```bash
# Run all tests
go test ./...

# Run tests with coverage
go test -cover ./...

# Run tests with race detection
go test -race ./...

# Test specific package
go test ./internal/chat/webchat/
```

## API Endpoints

| Endpoint | Description |
| ---------- | ------------- |
| `GET /` | Service information and status |
| `GET /healthz` | Health check (liveness probe) |
| `GET /readyz` | Readiness check |
| `GET /metrics` | Prometheus metrics |
| `GET /join?t=<token>` | Exchange an invite token for a session (web chat only); `next=/chat/...` picks the landing page |
| `GET /chat` | Web chat UI (web chat only) |
| `GET /chat/ws` | Room WebSocket (web chat only) |

### Metrics

Key metrics exposed at `/metrics`:

- `djalgorhythm_playlist_size` - Current playlist track count

*Note: Additional metrics for message processing, LLM calls, errors, and active sessions are planned for future releases.*

## Deployment

### Docker

```bash
# Run with environment file
docker run --env-file .env -p 8080:8080 enteee/djalgorhythm:latest
```

### Production Considerations

- **Secrets**: Use proper secret management (not .env files)
- **Monitoring**: Set up Prometheus + Grafana dashboards
- **Logs**: Forward structured logs to your logging system
- **Backup**: Chat frontend sessions and Spotify tokens
- **Scaling**: Single instance recommended (chat sessions are stateful)
- **Compliance**: Be aware of chat platform ToS
- **Web chat exposure**: The room is protected only by its invite links, so do not expose the
  port publicly unless you intend to. Put it behind a reverse proxy with TLS and set
  `--public-url` so cookies are marked `Secure` and the QR code is reachable.
- **Web chat sessions**: Set `--webchat-session-secret` in production; without it, a fresh
  random secret each run signs everyone out on restart.

### 📦 Appliance

A party box you plug in: an Intel NUC that boots DJAlgoRhythm from a USB stick.

- It opens its own **WPA2 WiFi**. Phones that join get the chat as a **captive portal**, the
  "sign in to network" sheet, with no invite link to share.
- A **desktop** (labwc) logs in by itself and shows the big-screen view `/chat/screen` fullscreen:
  now playing, the queue, the chat, and a QR code for the WiFi, whose portal opens the chat.
  **Every HDMI output shows the same picture**, so a beamer can be plugged in at any time.
  Behind it, a background in the cover's colours moves with the music the box is playing.
- **Karaoke lyrics** run along the bottom of the big screen for songs that have time-synced
  lyrics on [LRCLIB](https://lrclib.net). Only the version whose length matches is used. The
  box then checks the timing against the singing it hears: lyrics that fit get a small offset
  corrected, lyrics of a different take disappear. The position comes from the Spotify app
  itself, to the millisecond. `?lyricsdebug` on `/chat/screen` shows the check;
  `DJALGORHYTHM_LYRICS=false` turns lyrics off (artist, title, album and duration of each
  playing song are otherwise sent to lrclib.net).
- The room's **queue survives a reboot**: waiting requests, their votes and who asked are saved
  to `/var/lib/djalgorhythm/state.db` (SQLite) after every change. Requests that Spotify played
  while the box was off are dropped on startup.
- The official **Spotify app** runs on the desktop as the playing device. Audio goes to HDMI when
  a beamer or TV with speakers is connected, otherwise to the headphone jack.
- Only the box talks to the internet, through **Ethernet or USB tethering** from a phone.
  Guests on its WiFi reach the chat and nothing else.

**Build and flash** from the devenv shell, either the live stick (the appliance runs from it) or
an installer that puts the appliance onto the NUC's internal disk:

```bash
build-appliance --env .env --device /dev/sdX               # live stick
build-appliance --env .env --device /dev/sdX --installer   # installer stick
```

Add `--output file.img` instead of `--device` for an image file. The `.env` needs
`DJALGORHYTHM_WIFI_SSID` and `DJALGORHYTHM_WIFI_PSK` in addition to the Spotify and LLM settings
(see the Appliance section of `.env.example`).

**Encrypted:** the stick's root is a LUKS volume holding the `.env` (your API keys). The script
asks for a password and seals it in after the build, so neither ever enters the Nix store, and
every boot asks for it on the NUC's keyboard. The prompt uses a **US keyboard layout**: on a
Swiss or German keyboard, avoid `y`, `z` and symbols in the password. Change the configuration
later by rebuilding, or over SSH in `/var/lib/djalgorhythm-secrets/djalgorhythm.env`.

**Installer:** boot the NUC from the installer stick and type the password. It finds the one
internal disk (and refuses if there are none or several), counts down 15 seconds (any key
aborts), then partitions and encrypts it with the same password, copies the appliance and the
configuration, and powers off. Remove the stick; from then on the NUC boots from its own disk
and asks for the same password.

**Wiper:** `build-appliance --device /dev/sdX --wiper` makes a stick that is not the appliance at
all: booted, it lists every disk of the machine except itself, counts down 30 seconds (any key
aborts), and erases them all at once with a progress bar per disk: seven passes of random data,
then the drive's own secure erase where it has one (NVMe sanitize or secure format, ATA Security
Erase), a discard, and blank partition tables. Then it powers off. It asks no password and needs
no `.env`. Any other stick plugged in is erased too. On SSDs only the firmware erase reaches
blocks the controller has remapped; a drive the BIOS has frozen gets the overwrite alone, and its
bar says so.

The script refuses devices that are not removable or USB, and asks you to type the device name
before it overwrites anything.

**First boot:**

1. In your Spotify developer app, register `http://127.0.0.1:8080/callback` as a redirect URI.
2. Connect Ethernet or tether a phone over USB, and boot the NUC from the stick (UEFI).
3. Log into the Spotify app (Super+S) and start playing something; DJAlgoRhythm only queues.
4. On the big screen, press **Connect Spotify** and log in. The token is kept on the stick.

Keys on the box: Super+B big screen, Super+C chat as admin, Super+S Spotify, Super+D displays,
Super+T terminal, F11 leaves fullscreen to reveal the panel. The power button shuts down cleanly.
Displays (the bar's 🖥 button) sets resolution, scale, rotation and position for each HDMI output;
every output beyond the first mirrors it, and switching one off ends its mirror.

**Remote access:** set `DJALGORHYTHM_SSH_AUTHORIZED_KEYS` to your public key (several are
separated by `;`) and you can `ssh root@<box>` from the upstream network. It is key-only, root
only, and never reachable from the party WiFi; without the setting there is no SSH server. The
box generates its own host keys on first boot, so they differ per stick.

**Speakers and other devices that need internet:** guests on the box's WiFi reach the chat and
nothing else. Admins open **Devices** in the chat's top bar to see every device on the WiFi
(name, maker, address) and give one internet, for example Chromecast Audios that play the
party's Spotify. Granted devices can also reach each other, which a Chromecast speaker group
needs; guests stay isolated from everyone. Grants are kept on the stick across reboots and use
the box's mobile data. To set up a Chromecast in the Google Home app, give your phone internet
for the few minutes it takes, then take it away again.

If the env file is incomplete, the box shows what is missing instead of starting.
`appliance-vm --env .env` boots the same image in QEMU (no WiFi there), and `appliance-test`
runs the VM tests: a simulated phone joining the WiFi and landing in the chat, SSH from the
upstream side only, an incomplete
configuration, and the desktop.

> [!NOTE]
> iOS and Android open the chat inside their captive-portal sheet. It works there, but the sheet
> closes when you tap **Done**. Reopen `http://10.42.0.1` in the real browser if you want it
> in a tab.

## Troubleshooting

### Common Issues

**Web Chat Access:**

```bash
# Bind to every interface, or only this machine can reach the room
djalgorhythm --server-host=0.0.0.0

# Check the room answers on the address the invite link uses
curl -I http://<your-lan-ip>:8080/chat

# Behind a proxy or tunnel, set the public URL explicitly
djalgorhythm --public-url=https://dj.party.example
```

### Spotify Authentication

```bash
# Verify redirect URI matches Spotify app settings
# Check client ID and secret are correct
# Ensure playlist ID is valid and accessible
```

### LLM Errors

```bash
# Check API key is valid
# Verify model name is correct
# Monitor rate limits in logs
```

### Debug Mode

```bash
# Enable debug logging
DJALGORHYTHM_LOG_LEVEL=debug ./bin/djalgorhythm

# Or with flag
./bin/djalgorhythm --log-level debug
```

## Contributing

1. **Fork** the repository
2. **Create** a feature branch (`git checkout -b feature/amazing-feature`)
3. **Commit** your changes (`git commit -m 'Add amazing feature'`)
4. **Push** to the branch (`git push origin feature/amazing-feature`)
5. **Open** a Pull Request

### Development Guidelines

- Follow Go conventions and idioms
- Add tests for new functionality
- Update documentation for user-facing changes
- Run `make check` before committing (runs fmt, vet, lint, tests, and build)
- Use conventional commit messages

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## 🙏 **Acknowledgments**

DJAlgoRhythm stands on the shoulders of giants:

- 🎵 **[zmb3/spotify](https://github.com/zmb3/spotify)** - Spotify Web API wrapper
- 🧠 **[OpenAI](https://openai.com/) / [Anthropic](https://anthropic.com/)** - AI disambiguation power
- 📊 **[Prometheus](https://prometheus.io/)** - Monitoring and alerting

---

<div align="center">

### Made with ❤️ and 🎵 by the DJAlgoRhythm community

*Keep the music alive!* 🎸

[![GitHub Stars](https://img.shields.io/github/stars/Enteee/DJAlgoRhythm?style=social)](https://github.com/Enteee/DJAlgoRhythm)
[![Follow on GitHub](https://img.shields.io/github/followers/Enteee?style=social)](https://github.com/Enteee)
[![GitHub Sponsors](https://img.shields.io/github/sponsors/Enteeee?style=social)](https://github.com/sponsors/Enteee)

</div>
