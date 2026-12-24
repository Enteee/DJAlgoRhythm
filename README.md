<!-- markdownlint-disable-next-line MD041 -->
<div align="center">

<img src="djalgorhythm.png" alt="DJAlgoRhythm" width="160"/>

# DJAlgoRhythm

**The party's DJ is the group chat.**

[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)](https://golang.org/)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

<img src="docs/screenshots/big-screen.png"
  alt="The big screen: now playing, up next, the chat, a WiFi QR code, the guests' taste crews and karaoke lyrics"/>

</div>

| | |
| --- | --- |
| 💬 | Scan a QR code, type *"something upbeat by Taylor Swift"*. No app, no account. |
| 🤖 | AI finds the song. Spotify, YouTube, Apple Music and Tidal links work too. |
| 🗳️ | The room votes on what plays next: ▲ ▼ in the queue, or 👍 🔥 👎 on a request. |
| ✉️ | Guests can message each other privately; never on the big screen, and admins can switch it off. |
| 📌 | Admins pin up to three messages (*"cake at midnight"*): on top of every phone and on the big screen until unpinned. |
| ✏️ | Draw yourself a stick figure, add your pronouns and a few labels (♀️ 🎂 💘 🇫🇷). When your song plays, the big screen shows you and your crew. |
| 🎛️ | No requests? An AI DJ keeps it going. |
| 🌍 | English, German, Bärndütsch, Wallissertiitsch, French, Italian, per person. |
| 🖥️ | Big screen with visuals, karaoke lyrics, and crews of guests who like the same songs. |
| 📦 | Or flash a USB stick and get a whole party box. |

<table>
<tr>
<td width="62%">
  <img src="docs/screenshots/chat.png" alt="The chat on a laptop, with the queue and a private confirmation"/>
</td>
<td><img src="docs/screenshots/phone-chat.png" alt="The chat on a phone"/></td>
<td><img src="docs/screenshots/phone-queue.png" alt="The queue on a phone"/></td>
</tr>
</table>

## 🚀 Start

You need Spotify Premium, a [Spotify app](https://developer.spotify.com/dashboard) with the redirect URI
`http://127.0.0.1:8080/callback`, and an OpenAI or Anthropic key.

```bash
cp .env.example .env      # fill in Spotify, playlist and AI key
docker run --env-file .env -p 8080:8080 enteee/djalgorhythm:latest
```

Open the admin link from the log, press **Connect Spotify**, start playing. Share the guest QR code.

> [!WARNING]
> Whoever has a link is in. Don't put it on the internet.

## 📦 Party box

Any x86-64 PC with UEFI and a WiFi card that can host a network. Flash a stick, boot it: own WiFi,
captive portal, kiosk on the TV, encrypted keys.

```bash
build-appliance --env .env --device /dev/sdX               # live stick
build-appliance --env .env --device /dev/sdX --installer   # install onto its disk
build-appliance --device /dev/sdX --wiper                  # ⚠️ wipe every disk of a machine
```

Remote access: click **Tailscale** in the box's panel and scan the code. Your tailnet then gets the
chat and `ssh root@djalgorhythm`, even from the phone that gives the box its internet. Whoever
approves the code gets root, so join it before the guests arrive.

Song quiz: switch it on in the chat's Mood panel. The AI DJ plays songs without showing them, and
whoever names title and artist first in the chat wins the round (the year is a bonus point).

Bluetooth speakers: click **Bluetooth** in the panel and pair them. The music moves to them while
they're connected, and back to the TV when they go.

## ⚙️ Config

Every flag is an env var too (`--queue-db` → `DJALGORHYTHM_QUEUE_DB`). See [`.env.example`](.env.example).

<details>
<summary>All flags</summary>

### CLI Flags

<!-- markdownlint-disable MD013 -->
```bash
djalgorhythm --help

Flags:
      --admin-approval                               Every song needs an admin's OK; admins can switch it in the chat
      --admin-needs-approval                         Require approval even for admins (for testing)
      --big-screen                                   Show the /chat/screen big screen; off, it is black; admins can switch it in the chat (default true)
      --committed-track-max-age-hours float          How long a played track stays out of the playlist walk before it may come round again, in hours (default 1.5)
      --community-approval int                       Number of 👍 reactions needed to bypass admin approval (0 disables feature); admins can change it in the chat
      --config string                                config file (default is .env)
      --confirm-admin-timeout-secs int               Admin confirmation timeout in seconds (default 3600)
      --confirm-timeout-secs int                     Confirmation timeout in seconds (default 120)
      --flood-limit-per-minute int                   Maximum messages per user per minute; admins can change it in the chat (default 6)
      --generate-env-example                         Generate .env.example file from current configuration and exit
  -h, --help                                         help for djalgorhythm
      --language string                              Fallback language for a browser that asks for none of en, de, de-ch, wae, fr, it (default "en")
      --llm-anthropic-api-key string                 Anthropic API key (overrides --llm-api-key)
      --llm-api-key string                           LLM API key for whichever provider has no key of its own
      --llm-model string                             LLM model name
      --llm-openai-api-key string                    OpenAI API key (overrides --llm-api-key)
      --llm-provider string                          LLM provider (openai, anthropic, ollama) - REQUIRED
      --log-format string                            log format (json, text) (default "text")
      --log-level string                             log level (debug, info, warn, error) (default "info")
      --lyrics                                       Show time-synced lyrics from lrclib.net on the /chat/screen big-screen view; admins can switch it in the chat (default true)
      --max-queue-track-replacements int             Maximum queue track replacement attempts before auto-accepting (default 3)
      --mood string                                  The room's starting mood, which steers the AI DJ and the big screen (lounge, dinner, party, full-energy, cooldown, christmas); admins can change it in the chat (default "party")
      --now-playing-interval-secs int                How often to refresh the web chat now-playing display, in seconds (default 10)
      --playback-state-file string                   File the Spotify app's playback position is written to (appliance); else the Web API's is used
      --private-messages                             Let guests send each other private messages in the chat; admins can switch it in the chat (default true)
      --public-url string                            Externally reachable base URL for web chat invite links (defaults to the LAN address)
      --queue-ahead-duration-secs int                How far ahead to line up music, which is the window an auto-queued song has to be approved in, in seconds (default 90)
      --queue-check-interval-secs int                Queue check interval in seconds (default 45)
      --queue-db string                              SQLite file the room's waiting requests, taste and names are kept in across restarts; empty keeps them in memory only
      --queue-push-lead-secs int                     How long before the current song ends the next one is handed to Spotify, in seconds (default 15)
      --queue-track-approval-timeout-secs int        Queue track approval timeout in seconds (default 30)
      --screen-languages strings                     Languages the /chat/screen big screen rotates through, comma-separated (default: all); admins can change them in the chat
      --server-host string                           HTTP server host (default "127.0.0.1")
      --server-port int                              HTTP server port (default 8080)
      --shadow-queue-maintenance-interval-mins int   Shadow queue maintenance interval in minutes (default 5)
      --shadow-queue-max-age-mins int                Ceiling on how long a track handed to Spotify may sit unreconciled, in minutes (default 30)
      --social-playlist                              Let guests chat, request and vote; off, the DJ plays on its own and only admins chat; admins can switch it in the chat (default true)
      --song-quiz                                    Start with the song quiz on: the AI DJ plays hidden songs and the room guesses them in the chat; admins can switch it in the chat
      --spotify-client-id string                     Spotify client ID
      --spotify-client-secret string                 Spotify client secret
      --spotify-oauth-bind-host string               Host for OAuth callback server to bind to (defaults to server-host, use 0.0.0.0 in containers)
      --spotify-playlist-id string                   Spotify playlist ID
      --visuals                                      Draw the music-reactive background on the /chat/screen big screen; admins can switch it in the chat (default true)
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

## 🛠️ Hack

`devenv shell`, then `make check`. Architecture and conventions: [`CLAUDE.md`](CLAUDE.md).

---

<div align="center">

A passion project, built for parties. MIT licensed.

[![GitHub Stars](https://img.shields.io/github/stars/Enteee/DJAlgoRhythm?style=social)](https://github.com/Enteee/DJAlgoRhythm)
[![GitHub Sponsors](https://img.shields.io/github/sponsors/Enteee?style=social)](https://github.com/sponsors/Enteee)

</div>
