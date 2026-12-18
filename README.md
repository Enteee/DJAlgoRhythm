<!-- markdownlint-disable-next-line MD041 -->
<div align="center">

<img src="djalgorhythm.png" alt="DJAlgoRhythm" width="160"/>

# DJAlgoRhythm

**The party's DJ is the group chat.**

Guests scan a code and type *"something upbeat by Taylor Swift"*. An AI finds the song,
the room votes on what plays next, and Spotify plays it.

[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)](https://golang.org/)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Spotify](https://img.shields.io/badge/Spotify-Premium-1DB954?style=flat&logo=spotify)](https://spotify.com/)

<img src="docs/screenshots/big-screen.png"
  alt="The big screen: now playing, up next, the chat, a WiFi QR code and karaoke lyrics"/>

</div>

## ✨ What it does

| | |
| --- | --- |
| 💬 **Chat, no app** | Scan, pick a name, request. No accounts, nothing to install. |
| 🤖 **Gets what you mean** | Song names, moods, Spotify links, and YouTube, Apple Music, Tidal, SoundCloud, Beatport or Amazon links. |
| 🗳️ **The room decides** | Vote tracks up or down with arrows or reactions (🔥 up, 😴 down). Votes really reorder the queue. |
| 🎛️ **Never goes quiet** | No requests? It plays through your playlist, then an AI DJ picks tracks that fit the mood. |
| 🌍 **Five languages, per person** | English, German, Bärndütsch, French, Italian. Everyone reads the same room in their own. |
| 🖥️ **Big screen** | For the beamer: now playing, up next, the chat, join codes, visuals that move to the music, karaoke lyrics. |
| 📦 **Party box** | Flash a USB stick, plug in a NUC: its own WiFi, captive portal, kiosk, encrypted secrets. |

<table>
<tr>
<td width="62%">
  <img src="docs/screenshots/chat.png" alt="The chat on a laptop, with the queue and a private confirmation"/>
</td>
<td><img src="docs/screenshots/phone-chat.png" alt="The chat on a phone"/></td>
<td><img src="docs/screenshots/phone-queue.png" alt="The queue on a phone"/></td>
</tr>
</table>

## 🚀 Quick start

You need **Spotify Premium** and an **OpenAI or Anthropic** API key.

1. **Spotify app.** On the [developer dashboard](https://developer.spotify.com/dashboard), create an app with the
   Web API and the redirect URI `http://127.0.0.1:8080/callback`. Make a playlist for the party.
2. **Configure.** `cp .env.example .env`, then fill in:

   ```bash
   DJALGORHYTHM_SPOTIFY_CLIENT_ID=...
   DJALGORHYTHM_SPOTIFY_CLIENT_SECRET=...
   DJALGORHYTHM_SPOTIFY_PLAYLIST_ID=...      # the part after /playlist/ in its share link
   DJALGORHYTHM_LLM_PROVIDER=anthropic       # or openai
   DJALGORHYTHM_LLM_API_KEY=...
   ```

3. **Run.**

   ```bash
   docker run --env-file .env -p 8080:8080 enteee/djalgorhythm:latest
   # or, from source:
   go run ./cmd/djalgorhythm --server-host=0.0.0.0
   ```

4. **Connect Spotify.** Open the **admin** link from the log, on the same machine, and press **Connect Spotify**.
   Start playing something in any Spotify app: DJAlgoRhythm queues, it doesn't press play.
5. **Let people in.** Show the guest QR code from the **Invite** button, or put `/chat/screen` on a TV.

## 🎧 How a party works

**Ask for anything.** A Spotify link goes straight in. Anything else is matched by the AI, and only you see
*"Found: … is this it?"*. Say no and you get the next three, then a Spotify search link. Admins jump the line by
saying so: *"prio: Mr. Brightside"*, *"bitte sofort: Rammstein"*.

**Vote.** Up next is the room's: votes reorder it, ties stay first come, first served. About 15 seconds before a
song ends, the top track is handed to Spotify and locked. Admins can also play a track next, remove it, or skip
the current one, which fades out and back in.

**Admins** join with the admin link, or are promoted from the people list. Optionally they approve every guest
request (`DJALGORHYTHM_ADMIN_APPROVAL=true`), or N 👍 from the room do (`--community-approval N`).

**When the room goes quiet,** DJAlgoRhythm keeps about 90 seconds of music lined up: first unplayed songs from
the playlist, then AI picks that match the mood. Admins have 30 seconds to turn a pick down, and the AI DJ
steps aside as soon as someone requests a song again.

**The big screen** at `/chat/screen` cycles through all five languages and leaves private prompts out. With
`--wifi-ssid` and `--wifi-psk` its QR code joins the WiFi. Lyrics come from [LRCLIB](https://lrclib.net), and
only for the version that is actually playing.

**Restarts** lose the queue order and votes, unless you set `--queue-db state.db`.

> [!WARNING]
> **Whoever has a link is in.** Guest links queue music, admin links run the party. Invite tokens change on
> every restart. Don't expose the port to the internet unless you mean to; behind a proxy, set
> `--public-url`.

## 📦 The party box

An Intel NUC that boots DJAlgoRhythm from a USB stick:

- 📶 **Its own WiFi.** Phones that join land in the chat, the way hotel WiFi shows a login page.
- 📺 **A kiosk.** The big screen on every HDMI output, the Spotify app as the player.
- 🌐 **Internet over Ethernet or a tethered phone.** Swap them mid-party.
- 🔒 **Encrypted.** Your API keys live on a LUKS volume that asks for a password at boot.
- 🔊 **Speakers welcome.** Admins give single devices internet, for Chromecasts and the like.
- 🎤 **Hears the music.** The visuals pulse with the bass, and lyrics follow the singing to the millisecond.

```bash
build-appliance --env .env --device /dev/sdX               # live stick
build-appliance --env .env --device /dev/sdX --installer   # install onto the NUC's disk
build-appliance --device /dev/sdX --wiper                  # ⚠️ securely erase every disk of a machine
```

Then boot the NUC from the stick, log into Spotify (**Super+S**), and press **Connect Spotify** on the big
screen. The boot prompt uses a **US keyboard layout**: keep `y`, `z` and symbols out of the password.

<details>
<summary>More about the box</summary>

- **Installer:** installs onto the one internal disk after a 15 s countdown (any key aborts), with the same
  password, then powers off.
- **Wiper:** erases every other disk in parallel, with a progress bar each: 7 random passes, then the drive's
  own secure erase (NVMe sanitize, ATA Secure Erase) where it has one. A 30 s countdown first.
- **SSH:** set `DJALGORHYTHM_SSH_AUTHORIZED_KEYS`. Key-only, root-only, never from the party WiFi.
- **Keys:** Super+B big screen · Super+C chat · Super+S Spotify · Super+D displays · Super+T terminal ·
  F11 leaves fullscreen.
- **Try it in a VM:** `appliance-vm --env .env`.

</details>

## ⚙️ Configuration

Every flag is also an environment variable (`--queue-db` → `DJALGORHYTHM_QUEUE_DB`), and
[`.env.example`](.env.example) explains each one. Leave `DJALGORHYTHM_LLM_MODEL` empty for the current default
model. When requests stop being understood, look for the AI check that runs at startup in the log: it names the
provider, the model and the error.

<details>
<summary>All CLI flags</summary>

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

</details>

## 🛠️ Hacking

```bash
devenv shell      # everything you need
make check        # format, lint, test, build
```

[`CLAUDE.md`](CLAUDE.md) explains the architecture and the conventions. `/healthz`, `/readyz` and `/metrics`
are there for your monitoring.

> [!NOTE]
> A passion project, built for parties rather than production. Have fun with it.

## 🙏 Thanks

[zmb3/spotify](https://github.com/zmb3/spotify) · [OpenAI](https://openai.com/) · [Anthropic](https://anthropic.com/)
· [LRCLIB](https://lrclib.net) · [NixOS](https://nixos.org/)

MIT licensed, see [LICENSE](LICENSE).

<div align="center">

[![GitHub Stars](https://img.shields.io/github/stars/Enteee/DJAlgoRhythm?style=social)](https://github.com/Enteee/DJAlgoRhythm)
[![GitHub Sponsors](https://img.shields.io/github/sponsors/Enteee?style=social)](https://github.com/sponsors/Enteee)

</div>
