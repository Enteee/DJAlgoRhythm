# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Development Environment

This project uses **devenv** (Nix-based development environment) for consistent development setup across machines.

### Claude Code Settings

This repository includes Claude Code settings in the `.claude/` directory that control what operations Claude can perform.

**Settings Structure:**

- **`.claude/settings.json`** - Base permissions for all environments (local + CI/CD)
- **`.claude/settings.local.json`** - Your local overrides (gitignored)
- **`.claude/settings.local.json.example`** - Template for creating local settings

**Precedence Hierarchy:**

```text
settings.local.json → settings.json → ~/.claude/settings.json
(highest)                              (lowest)
```

Settings are automatically merged, with local settings overriding base settings.

**Creating Local Overrides:**

If you need additional permissions for local development:

```bash
cp .claude/settings.local.json.example .claude/settings.local.json
# Edit .claude/settings.local.json to add your permissions
```

Your local settings are gitignored and won't affect other developers or CI/CD.

**Documentation:** See `.claude/README.md` for detailed information about the settings system.

### Essential Commands

- `devenv shell` - Enter the development environment
- `devenv-help` - Display available helper scripts
- `git lfs pull` - Pull Git LFS artifacts (done automatically on shell init)

### Environment Setup

- The project automatically initializes Git LFS and pulls artifacts when entering an interactive shell
- Locale is set to C.UTF-8 for consistent behavior
- DO_NOT_TRACK=1 is set by default
- Poetry keyring backend is disabled to avoid keyring queries

## Development Tools

The devenv provides:

- Git and Git LFS
- Claude Code CLI
- VS Code with pre-configured extensions (interactive mode only)
- Nix language support

## Code Quality & Git Hooks

Pre-commit hooks are automatically configured and include:

- **dos2unix** - Convert line endings (excludes assets)
- **trim-trailing-whitespace** - Remove trailing whitespace
- **nixfmt-rfc-style** - Format Nix files
- **shellcheck** - Shell script analysis with extended checks
- **hadolint** - Dockerfile linting
- **markdownlint** - Markdown formatting (120 char line limit)
- **yamllint** - YAML validation (excludes pnpm-lock.yaml, charts/)
- **check-json/check-toml** - JSON/TOML validation
- **trufflehog/ripsecrets** - Secret detection
- **typos** - Spell checking (excludes SVG files)

### Mandatory Code Quality Checks

**CRITICAL**: After making ANY code changes, you MUST run `make check`
before proceeding or considering the task complete. This command runs:

1. **make fmt** - Format all Go code with `go fmt` and `gofmt -s`
2. **make vet** - Run `go vet` to catch common Go mistakes
3. **make lint** - Run `golangci-lint` for comprehensive linting
4. **make test** - Run all tests with race detection
5. **make build** - Ensure the code builds successfully

**Never skip this step.** All changes must pass these checks. If any check fails, fix the issues before proceeding.

### Development Commands

**Running the application:**

```bash
# Quick run requires real credentials
# See .env.example for required Spotify and LLM configuration

# Run with debug logging
go run ./cmd/djalgorhythm --log-level=debug

# Run with custom config file
go run ./cmd/djalgorhythm --config=myconfig.env
```

**The whole room locally (`devenv up`):** `scripts/dev-room.sh` starts the party box's parts as
devenv processes: `backend` (DJAlgoRhythm on `127.0.0.1:8080`, wired like
`appliance/djalgorhythm.nix`, with `.env`), `ui` (Vite on `127.0.0.1:5173`, hot reload),
`screen` (the big screen in a Chromium app window, joined as admin through Vite) and `playback`
(the shared MPRIS bridge `appliance/playback-bridge.sh`, for lyrics when the Spotify desktop app
runs). `DJALGO_DEV=fake devenv up` swaps the backend for the staged party of
`scripts/screenshots`, which needs no Spotify, AI or internet. Without a Spotify token yet, open
`http://127.0.0.1:8080` once to log in. State (invites, queue db, session secret, the screen's
Chromium profile) lives in `.devenv/state/dev-room`.

**Testing specific components:**

```bash
# Test a specific package
go test ./internal/flood/
go test ./internal/chat/webchat/
go test ./internal/core/

# Run tests with verbose output
go test -v ./internal/core/

# Test with coverage
go test -cover ./...
go tool cover -html=coverage.out  # After running with -coverprofile=coverage.out
```

**Debugging and troubleshooting:**

```bash
# Check application help and all CLI flags
go run ./cmd/djalgorhythm --help

# Validate configuration without running
go run ./cmd/djalgorhythm --config=.env --help

# Test with different languages
env DJALGORHYTHM_LANGUAGE=de-ch go run ./cmd/djalgorhythm
```

## Go Development Best Practices

### Code Quality Standards

This project enforces strict code quality through golangci-lint with
comprehensive linter configuration. All code must satisfy these requirements:

#### Documentation & Comments

- **godot**: All comments must end with a period (`.`)
  - Example: `// ProcessMessage handles incoming messages.` ✓
  - Example: `// ProcessMessage handles incoming messages` ✗
- Comments should start with the function/type name they document
- Use complete sentences for all public function/type comments

#### Complexity Management

- **gocyclo**: Cyclomatic complexity must not exceed 15
  - Cyclomatic complexity measures independent paths through code
  - If exceeded, refactor by extracting helper functions or simplifying conditional logic

- **gocognit**: Cognitive complexity should be reasonable
  - Cognitive complexity measures how hard code is to understand
  - Break down complex functions into smaller, focused helpers with clear names
  - Reduce nested conditionals and loops

- **cyclop**: Package-level complexity limit is 10
  - Entire packages should maintain low overall complexity

- **nestif**: Avoid deeply nested if statements
  - Maximum nesting depth should be limited
  - Use early returns to reduce nesting
  - Extract complex conditionals into well-named boolean functions

#### Magic Numbers & Constants

- **mnd**: No magic numbers in code
  - All numeric literals (except 0, 1, 0.0, 1.0) must be named constants
  - Applies to: arguments, case statements, conditions, operations, returns, assignments
  - Example: `const maxRetries = 3` then use `maxRetries` in code

- **goconst**: Repeated strings (2+ occurrences) must be constants
  - Minimum string length: 2 characters
  - Prevents string duplication and typos

#### Error Handling

- **errcheck**: Never ignore errors
  - All error returns must be checked explicitly
  - Use `_ = func()` with comment if intentionally ignoring (rare cases only)

- **errorlint**: Use modern Go 1.13+ error wrapping
  - Use `fmt.Errorf("context: %w", err)` for error wrapping
  - Check for `errors.Is()` and `errors.As()` usage where appropriate

#### Code Structure

- **funlen**: Functions should not exceed 100 lines or 50 statements
  - Long functions are hard to test and understand
  - Extract logical blocks into helper functions

- **dupl**: Avoid code duplication (threshold: 100 tokens)
  - Extract common logic into shared functions

- **lll**: Line length must not exceed 140 characters
  - Break long lines appropriately at logical boundaries

#### Other Quality Standards

- **No unused parameters**: Rename unused parameters to `_` (underscore)
- **HTTP requests**: Use `http.NoBody` instead of `nil` for requests without body
- **Context usage**: Pass context through function calls for cancellation/timeout
- **govet**: Enable shadow variable detection to catch accidental variable shadowing

### Writing Linter-Compliant Code

When writing new code or refactoring existing code:

1. **Start simple**: Write the logic first, then refactor to meet complexity limits
2. **Extract early**: If a function grows beyond 50 lines, look for extraction opportunities
3. **Name well**: Helper functions should have clear, descriptive names explaining their purpose
4. **Document everything**: Public functions, types, and constants need godoc comments with periods
5. **Test helpers**: Mark test helper functions with `t.Helper()` for better error reporting
6. **Iterate**: Run `make lint` frequently during development to catch issues early

### Configuration Management

**CRITICAL**: When introducing new configuration options:

1. **Add to config structs** - Update the relevant config struct in `internal/core/config.go`
2. **Update .env.example** - ALWAYS add the new option to `.env.example` with:
   - Clear documentation comment explaining the option
   - Sensible default value or example
   - Required/optional status indication
3. **Add CLI flags** - Add corresponding command-line flags in `cmd/djalgorhythm/main.go`
4. **Update README.md** - Add the new option to the configuration table in README.md
5. **Test the option** - Ensure the new configuration works with both environment variables and CLI flags

**Never add a config option without updating `.env.example` - this is the primary reference for users.**

### Makefile Usage

The project includes a comprehensive Makefile with targets for:

- `make build` - Build the binary
- `make test` - Run tests with race detection
- `make fmt` - Format code
- `make vet` - Run go vet
- `make lint` - Run golangci-lint
- `make check` - **Run all quality checks (fmt, vet, lint, test, build)**
- `make clean` - Clean build artifacts
- `make run` - Build and run the application

Use `make help` to see all available targets.

## Project Architecture

DJAlgoRhythm is an AI-powered chat-to-Spotify DJ bot built with Go. Key architectural components:

### Core Architecture

- **`cmd/djalgorhythm/main.go`** - Application entry point using Cobra CLI framework
- **`internal/core/dispatcher.go`** - Central message dispatcher that coordinates all components
- **`internal/core/config.go`** - Configuration management with environment variables and CLI flags
- **`internal/chat/frontend.go`** - The single `chat.Frontend` interface every frontend implements
- **`internal/chat/webchat/`** - Self-hosted web chat (WebSocket hub + Svelte UI in `ui/`)
- **`internal/chat/chattest/`** - `FakeFrontend` and `RunComplianceSuite`; use these to test
  anything that touches a frontend
- **`internal/spotify/`** - Spotify Web API client for playlist management
- **`internal/llm/`** - LLM provider abstraction: shared behaviour in `completer.go`, one
  transport per provider (OpenAI, Anthropic; Ollama still a stub)

### Message Processing Flow

1. **Chat Frontend** → receives messages from the web chat
2. **Dispatcher** → processes messages and determines track requests
3. **LLM Provider** → disambiguates natural language requests
4. **Spotify Client** → adds tracks to playlist
5. **Dedup Store** → refuses a request for what is already waiting, queued or playing (Bloom filter + LRU cache)

### Key Components

- **Shadow Queue** (`internal/core/shadow_queue.go`) - Tracks queued songs for reliable state management.
  It follows Spotify's own queue (`syncShadowQueue`, `spotify_queue.go`) on startup, after a skip, on
  the maintenance tick and before every push: Spotify lists its queue and then the playing context
  with no marker, so `spotifysQueue` cuts off the run of consecutive playlist tracks at the end, and
  songs a restart made us forget are adopted (source `spotify`) instead of being pushed over. A skip
  waits for Spotify to report the new track (`awaitTrackChange`) before reconciling. The anchors
  (`judgeShadowHead`) are only the fallback when the queue cannot be read, and a stopped or paused player
  counts as unreadable: Spotify lists no queue then, though its app keeps one. A song we handed over
  that vanishes from the listing before playback moved past where it went in (`lostTracks`; Spotify's
  app puts back its old queue when it reconnects after an uplink drop) is handed over again, once
- **Queue Manager** (`internal/core/queue_manager.go`) - Maintains continuous playback by managing queue ahead duration
- **Approval Handler** (`internal/core/approval_handler.go`) - Manages user confirmations via reactions/buttons
- **Flood Protection** (`internal/flood/`) - Anti-spam protection with sliding window rate limiting
- **Internationalization** (`internal/i18n/`) - Per-viewer localization in English, German,
  Bärndütsch (`de-ch`), Wallissertiitsch (`wae`), French and Italian. The two dialects fall
  back to German but are kept complete, each in its own consistent spelling (rules in each
  catalog's header); write new keys in the dialect, never Züritüütsch or High German.
  Language is a property of a person, not the process:
  `internal/core` hands out unrendered `i18n.Text` and the frontend renders it once per
  recipient. A test fails if anything in `internal/core` constructs a Localizer. The web chat UI
  has its own catalogs under `internal/chat/webchat/ui/src/lib/locales/`, checked by
  `make check-locales`
- **Pending Queue** (`internal/core/pending_queue.go`) - The room's voted queue; persisted through
  `core.QueueStore` by `internal/queuedb` when `--queue-db` is set. The same file keeps who is who
  (`chat.IdentityStore`): names, who has ever been an admin, who is one by promotion from the people
  list (`RoomAdmin`, until demoted; admin-link admins carry the role in their cookie), and which
  device first joined as whom
- **Playlist walk and repeats** (`internal/core/playlist_cursor.go`) - With nothing requested the
  autodj walks the playlist; `committedTracks` is what has left the running order, and the cursor is
  derived from it (a track's first copy only, so a re-request appended at the tail cannot move it).
  A playlist song playing that the bot did not hand over (started in the Spotify app, or reached by
  Spotify itself) counts as played and moves the cursor forward (`followPlayingTrack`, before every
  push and skip); our own request or AI pick playing as handed over does not. Records last while
  their track is in the playlist and are saved with the queue (queuedb schema 9),
  so neither time nor a restart replays the night; a spent walk hands over to the AI DJ, which
  never repeats a song in the playlist, in any version or cover (`avoidance`, `fuzzy.SongKey`).
  The dedup store holds only what is waiting, queued or playing (`followPlayingClaim` releases a
  song once the next starts); `claimRequest` also makes a guest wait
  `--committed-track-max-age-hours` (1.5) after a song played before asking for it again, and
  lets an admin ask at once
- **Pins** (`internal/chat/webchat/pins.go`, `ui/src/lib/PinnedBar.svelte`, `pins.js`) - An admin
  pins up to three of the room's messages (`pinMessage`/`unpinMessage`; a fourth unpins the oldest).
  Only what everyone sees, never a private message or a prompt, which leaves once answered. A pin
  is the message sent again with `pinnedAt`; no event of its own. Trimming passes pinned messages
  over (`Hub.append`, and `appendKeepingPins` on the client), so every hello carries them. They
  sit above the log on phones and above the feed on the big screen, social playlist off included.
  Kept through `chat.PinStore` in queuedb (schema 8) with their text rendered in every language,
  since `i18n.Text` does not survive JSON; a restored pin moves `seq` past its ID
- **Taste map** (`internal/core/taste.go`, `taste_graph.go`) - Who requested, upvoted or downvoted
  which song in the last 12 hours, the links and crews that makes, and the awards. The big screen
  draws it as a constellation across the whole wall, behind the panels
  (`ui/src/lib/Constellation.svelte`), and as badges on the people list (`PeopleBadges.svelte`).
  Only upvotes draw links, and they fade: a shared song counts half after 15 minutes
  (`linkHalfLife`) and a link below half a song is gone (`linkFloor`), so one shared upvote lasts
  a quarter of an hour after its song played, and crews follow the night. A waiting request links
  at full strength. A downvote takes its song's strength off the downvoter's links to its
  supporters (never makes one) and earns the downvoter badge. The night's awards and activity keep
  the 12-hour window. The screen draws a backbone of the links (`backbone()`, constellation.js): one
  per person, their dance partner, always (new and liked links come first while both ends have
  room, never over it); the dance partners on the phone and the award line are the same pairs. It
  shows a crew
  only on members tied by links to enough present crew-mates (`crewMembership()`, taste.js). While
  a requester's crew plays, the wall and the people list show only that crew; the link and glow colours
  come from the cover (`accentOf()`). The wall does not turn: every couple (and anyone without a
  partner) roams it on its own random path (`roam()`, `roamTarget()`), partners circling each
  other, the playing song's supporters held in front and its requester (the biggest on the wall)
  holding the middle with their partner (`CENTRE_PULL`). Everyone dances on the beat
  (`constellation/dance.js`): a groove follows the kicks' tempo, each
  person has a move of their own (bob, sway, wiggle, pogo), every few bars turns to a new heading,
  any way up, on their own beat and holds it (now and then with a spin), squashes on the kick and
  shimmers with the highs, as much as the mood's energy says (`danceAmount`): a dinner barely sways,
  full energy goes wild. The wall shows no names or emoji, of people or crews: people are their
  dot and their drawing, drawn big (`AVATAR_GROWTH`), and a crew is its colour. Names are in the
  people lists, the chat and the cover profile; the phone's people list groups everyone under
  their crew's name and colour (`PeoplePanel.svelte`). The
  room is as deep as it takes for whoever is nearest to be drawn big enough to make out
  (`cameraFor`, `READABLE_SCALE`), so a crowd gets a deep room; links taper with the depth. A
  downvote that cuts a visible link snaps it red, with the song's cover and 👎 at the break, and one that only weakens
  it makes it shudder (`dislikes()`,
  constellation.js); a dislike alone never draws a line. A new link flashes with its song's cover,
  centred on the line, turned along it and a little bigger than the two dots; taste songs keep
  their cover URL (queuedb schema 5) and are announced to the cover proxy. Crew names move on: a
  name is renewed when its crew's members or shared songs drift
  from those it was given for, or after 30 minutes, never within 10 (`renameDue`, taste.go), and
  every naming call is told the names in use and the crew's former ones to avoid. Votes are
  recorded
  when a request leaves for Spotify, so an admin's removal leaves no trace. Presence keeps someone
  whose last connection closed for 15 minutes as `away` (`defaultPresenceGrace`, hub.go), so the
  wall and the people lists show them dimmed, links and all, instead of blinking them out; the
  "online" counts include only who is connected
- **Profiles** (`internal/chat/webchat/tags.go`, `drawing.go`; `ui/src/lib/tags.js`, `drawing.js`) -
  After the name, a guest can draw themselves with a finger and pick emoji labels; both are
  public (chat, people list, big screen, and over the cover while their song plays). Labels come
  from one fixed catalog kept equal in `tags.go` and `tags.js` (a Go test compares them; words
  are `tag.<code>` in the catalogs): one per group, except the languages someone speaks (as
  many as they like, shown as flags alone), and 🔕 also refuses private messages. A drawing is
  strokes on a 256×256 grid (pen 0 is the person's own colour, `markColor`; no gradient), never
  pixels; the server checks the bounds and keeps
  a canonical copy, sends everyone's in hello and changes as `drawing` events (not in presence,
  which goes out on every join). An admin can remove a drawing, which locks that person's until
  restart. Labels and drawings are remembered with the name (queuedb schema 6)
- **Big screen performance** - Everything on `/chat/screen` that moves runs from one frame loop
  (`ui/src/lib/frame.js`) and writes to the page itself (a canvas, a style) or to Svelte state only
  when what it shows changes; never `$state` per frame. The constellation is one canvas
  (`lib/constellation/render.js`, pure helpers in `paint.js`): drawings are sprites
  (ImageBitmaps) made once, and the frame loop reads a plain snapshot of the room
  (`world` in `Constellation.svelte`), not reactive values. `make bench-screen` stages 120 made-up
  guests (`scripts/screenshots -guests`) and measures main-thread time per frame in headless
  Chromium on the GPU; headless costs ~8 ms of GPU per changing full-screen layer, so its frame rate
  is lower than the kiosk's and main-thread time per frame is the number to compare
- **Big screen looks** (`ui/src/lib/visuals/looks.js`) - The one registry of the wall's looks. A song
  gets its own by hash (`songLook`); an admin can pick another for the playing song from the
  Visuals panel (`setLook`, `internal/chat/webchat/looks.go`), which ends when the song does.
  The server keeps only the name and the track, never a list; `chooseLook` decides on the screen,
  and the panel's previews (`visuals/previews.js`) are real frames in the cover's colours. New
  looks go at the end of `LOOKS`, so other moods' songs keep theirs. Every look has the wall
  behind it (`visuals/looks/wall.js`): four soft fields in the palette's colours drifting on the
  scene clock, laid with `lighten` after a 2D look's frame (`walled()`) and with `max()` after a
  shader's (`gl.js` renames the look's `main` to `lookMain`). A look only paints its own dark
  ground; the wall lifts only what is darker than it, and `WALL_MAX_LUMA` caps it (fields take
  the brighter, never the sum) so the looks and the guests' drawings over it stand out. Every
  mood, Christmas included, uses the cover's own colours
- **Mood** (`internal/core/mood.go`, `ui/src/lib/mood.js`, kept equal by `mood_catalog_test.go`) - A
  live setting (`--mood`, default party): Lounge, Dinner, Party, Full Energy, Cooldown, Christmas. The AI DJ
  gets the mood's guidance in its mood prompt (`GenerateTrackMoodToward`, with its last phrases to
  avoid) and its ranking query (`rankingQuery`), leaning each pick toward the next of the mood's
  flavors (`facets`, `facetCycle`), and searches that flavor without an AI. On the wall, each look lists
  its moods (`LOOK_MOODS`, at least ten per mood, a test checks) and a song hashes into its mood's
  looks; the mood's energy is applied once in `Background.svelte` through `visuals/energy.js`
  (`drive`: pace scales dt and the clock, punch the beat pulse, sway the levels, glow the canvas's
  opacity), so a look needs no per-mood code, and the constellation dances on a clock at the
  mood's pace. A change eases in over a few seconds and the bot announces it. Admins set it in
  the Mood panel (`ui/src/lib/MoodPanel.svelte`, opened from the mood's emoji in the bar)
- **Song quiz** (`internal/core/quiz.go`, `quiz_judge.go`; `webchat/quiz.go`; `ui/src/lib/quiz.js`) - A
  live setting (`--song-quiz`, the Mood panel's switch). While it is on, the AI DJ picks every song,
  pushed straight to Spotify (`quizPush`, no approval prompt, which would name the song), and
  requests wait in the pending queue. A round is the playing track: a new track starts one
  (`quizTrackChanged`, from the now-playing poll), so skips and songs ending lead into the next
  round alike. **The server withholds, the UI only presents:** while a round is guessed the
  dispatcher publishes a stand-in now-playing (`quizDisplay`: ID `quiz-<round>`, the length, nothing
  else) and no committed queue entries; the hub masks the playback position (`maskPlaybackLocked`),
  and the lyrics look nothing up for a song without a title, so no client ever holds the answer.
  Guesses are judged by a cheap match first (`matchGuess`, `pkg/fuzzy`) and the AI only when that
  finds less than title and artist (`JudgeGuess`). Title and artist from one person win the round
  (2 points), the first year within one is a bonus point; 90 s without a winner reveals the song,
  and 20 s after any reveal the box skips to the next round. Scores last until the quiz is off
- **What the room keeps out** (`internal/core/exclusions.go`, Mood panel) - An avoid list of
  styles in words and a blocklist of Spotify artists, kept in `--queue-db` (queuedb schema 7) until
  Clear all, unlike the settings, and kept out of `RoomSettings` (its own actions and `exclusions`
  event, so a tab re-sending the settings cannot blank them). The AI DJ gets them as `Steering`
  (mood + exclusions, `Steering.Guidance()` adds "never play …") in its search and ranking, drops
  candidates by blocked artists, and walks the ranked list asking the AI's style check
  (`MatchesAvoidedStyle`, at most `MaxStyleChecks`) for one in no avoided style (`ErrAllAvoided`
  otherwise). A guest's request by a blocked artist is refused (`refuseBlocked`); one the style
  check matches needs approval like admin approval, its message saying why. Songs nobody asked for
  by a blocked artist are never pushed (`keptOut`: `ErrExcluded`, wrapped with `ErrUnplayable` so
  every retry loop moves on). An admin's "🚫 Not this kind of music" (`NotThisMusic`) blocks the
  playing song's artists (`Track.Artists`, with Spotify IDs), adds the style the AI names
  (`NameTrackStyle`), tells the room and skips
- **Lyrics and playback position** (`internal/lyrics`, `internal/playback`) - LRCLIB lookups and where
  in the track playback is, for the big screen
- **Outgoing HTTP** (`internal/netx`) - The one HTTP client every API call uses; it survives the box
  switching uplinks under a running process
- **Store** (`internal/store`) - Dedup store (Bloom filter + LRU cache): what is waiting, queued or playing
- **HTTP server** (`internal/http`) - Service page, `/healthz`, `/readyz`, `/metrics`
  (`djalgorhythm_playlist_size`); the web chat mounts `/join`, `/chat`, `/chat/ws`, `/chat/screen`
  and the cover proxy `/chat/art/`, and the Spotify login returns to `/callback`
- **Link resolvers** (`pkg/musiclink`) - YouTube and SoundCloud (oEmbed) and Apple Music (iTunes
  lookup) use APIs; Tidal, Beatport and Amazon Music scrape HTML and break when those pages change

### Testing Strategy

- **Unit tests** for all core components (use `go test ./...`)
- **Frontend tests** use `internal/chat/chattest`: `FakeFrontend` as a double, and
  `RunComplianceSuite` as the contract every implementation must satisfy
- **Race detection** enabled by default in `make test`
- **Test-specific patterns**: Mock external dependencies, test error conditions

### README and screenshots

The README is for people deciding whether to throw a party with this: short, concrete, and
pictures over prose. Instructions for working on the code belong in this file, not there. Keep
README claims true to the code (check the flag, the message catalog, the protocol) and keep it
from regrowing paragraphs.

- The `### CLI Flags` block must match `--help` exactly; `make check-help-sync` compares them.
  It sits inside a `<details>` and must stay under that heading.
- The screenshots in `docs/screenshots/` are generated, not taken by hand: `make screenshots`
  (`go run -tags screenshots ./scripts/screenshots -serve` keeps the staged room open). It runs
  the real `webchat.Frontend` and UI with a scripted party, real catalog messages, generated cover
  art and a made-up song with made-up lyrics, and drives headless Chromium (`CHROMIUM` overrides
  the binary) over the DevTools protocol. It needs no Spotify, AI or internet. Regenerate them
  when the UI changes visibly. The `screenshots` build tag keeps it out of lint and tests.
- Never put real song lyrics or real album art into the screenshots.

## Important Implementation Details

### LLM Provider Support Status

- **OpenAI**: implemented (`internal/llm/openai.go`)
- **Anthropic**: implemented (`internal/llm/anthropic.go`)
- **Ollama**: not implemented; `NewProvider` returns an error for it

A provider is a transport and nothing else. The prompts, the parsing and
the fallbacks live once in `chatClient` (`internal/llm/completer.go`), and a
backend implements only `completer`: answer a question, name your model,
name yourself. Adding Ollama is about 60 lines of that interface; do not add
a second copy of the ten methods.

What crosses the seam is a `callKind`, not a temperature and a token
budget. Those do not mean the same thing to both providers and one of them
rejects temperature outright — the Anthropic Messages API returns 400 for
`temperature`, `top_p` or `top_k` at any value, and the Go SDK does not
offer the fields. Each backend maps the ten kinds to its own tuning in an
exhaustive switch, so a tenth call site cannot be added without tuning it
everywhere.

Anthropic specifics worth knowing before touching `anthropic.go`: thinking
is on by default and its tokens count against `max_tokens`, so the budgets
there are much larger than the answers need, and a reply arrives as a
thinking block plus a text block — `answerFrom` takes only the text. A reply
with no text at all is an error rather than an empty string, because all ten
callers read an empty reply as a graceful failure.

### Why the LLM layer is written defensively

Every one of the ten AI calls degrades gracefully and independently: the
classifiers answer "no" (the style check included, so a song is let through,
and the song quiz's judge, which leaves judging to the quiz's own matching),
the mood falls back to a generic search, ranking keeps Spotify's order,
extraction searches for the text as typed, a crew the AI could not name is
shown without a name, and a song whose style it could not name only has its
artist blocked. That is
correct behaviour individually and a trap in aggregate — a retired default
model once made every AI call 404 while the bot looked completely healthy,
and the only visible symptom was that priority requests had silently stopped
existing.

Two things exist because of that, and should not be removed:

- **The startup probe** (`Provider.Probe`) makes one real call and logs the
  provider, the **resolved** model and the error. Always log the resolved
  model, never `config.Model` — the configured field is usually empty, and
  `"model": ""` is worse than no log line at all.
- **Default models come from the SDK's own constants** where the SDK has
  one, so a retirement is a compile error on the next dependency bump rather
  than a 404 on every call.

### Appliance and Nix packaging

- **`nix/package.nix`** builds the binary with the pnpm-built UI embedded. Its two
  fixed-output hashes move with `go.sum` and `pnpm-lock.yaml`: after any dependency bump run
  `update-nix-hashes`, or the appliance stops building.
- **`appliance/`** is a non-flake NixOS configuration (devenv hands it the one pinned
  nixpkgs) for an Intel NUC: `media.nix` is the disk layout and boot (three media: the live
  stick, the installer stick, the installed disk, with distinct partition labels),
  `installer.nix` the installer, `seal.nix` the sealing, `configuration.nix` everything else,
  `tests/` the VM tests (`appliance-test`). `wiper.nix` is a separate minimal system, not a
  medium of the appliance (`build-appliance --wiper`): it erases every disk except itself
  (`djalgo-wipe-*` labels), is never sealed and must never carry the env file.
- The root is LUKS2. Images are built unencrypted; `seal-image` (run by build-appliance, and by
  the media tests with a fixed test password) writes the env into the root and encrypts it in
  place, unprivileged, so no password or key ever enters the store. Never move secrets back onto
  the ESP.
- The box's secrets live in `/var/lib/djalgorhythm-secrets/djalgorhythm.env`, never in the store.
  `djalgorhythm-config` checks it at boot; units skip (`ExecCondition`) rather than
  crash-loop while it is incomplete, and the kiosk shows what is missing.
- SSH (`ssh.nix`) runs only when the env file names `DJALGORHYTHM_SSH_AUTHORIZED_KEYS`; it is
  root-only, key-only and firewalled off the party WiFi.
- Tailscale (`tailscale.nix`) runs on every box. Until the box has joined a tailnet, the panel's
  Tailscale button (`desktop.nix`) shows the QR code of Tailscale's login URL, and whoever approves
  it adds the box to their tailnet, with root through Tailscale SSH. That's on purpose, and the
  panel always names the tailnet and its account. `DJALGORHYTHM_TAILSCALE_AUTHKEY` joins without
  scanning. The chat is served on the tailnet as plain HTTP (`tailscale serve --http=80`, WireGuard
  encrypts it; serve answers by MagicDNS name only, not the 100.x address) through its own nginx
  listener (`tailnetProxy`), which empties `X-Real-IP`. A tailnet client's own header would
  otherwise arrive over loopback and be believed (`clientIP`), handing it a WiFi guest's
  identity. The box is an endpoint only (no exit node, no
  routes, its DNS left alone), and the forward chain keeps granted WiFi devices off `tailscale0`.
  `tests.tailscale` runs it against a headscale.
- Bluetooth speakers (`desktop.nix`): blueman pairs them from the panel's `bluetooth` module
  (`blueman-applet` in labwc's autostart is the pairing agent). The box is never discoverable and is
  an A2DP source only (`51-bluetooth-speakers`: no HFP/HSP, so a speaker with a microphone can't
  drop to the mono headset profile, and no phone can play through the box). A connected speaker
  outranks HDMI (priority 3000 vs 2000), so the music and the visuals' loopback follow it. Its
  output latency (~100-250 ms) puts the lyrics slightly ahead of what it plays; nothing corrects
  that yet.
- The party WiFi is the bridge `djbr0`, with the access point `djwl0` as its hairpin port
  (hostapd `ap_isolate` stays on). Rules about the WiFi match `djbr0` at the IP layer, and
  `djwl0` only in the bridge table; matching `djwl0` alone in an inet rule no longer sees WiFi
  traffic.
- `djalgorhythm-netd` (`netd.nix`, `internal/netd`) is the only root part the chat can drive: it
  keeps granted MACs in `/var/lib/djalgorhythm-netd/granted` and in the `granted` nft sets of
  the portal and isolation tables, and re-applies them when nftables reloads.
- The session cookie always decides who someone is. Only a phone's portal sheet, which forgets
  its cookies on every reconnect, falls back to the device: `/join` without a cookie asks netd
  (`GET /devices/by-ip/{ip}`, from nginx's `X-Real-IP`, believed only over loopback) which MAC it
  is and hands that device's first user back (`internal/chat/webchat/identity.go`); a `/join` with
  a cookie claims an unclaimed device for the cookie's user. Never handed back to anyone who has
  ever been an admin: a MAC is easy to copy, and the role would come along.
- Karaoke lyrics: `internal/lyrics` finds them on LRCLIB and rejects any whose duration or timing
  cannot be the playing version (Spotify's own lyrics are not in its public API; never use the
  internal endpoint). The position comes from the Spotify app's MPRIS, which only the kiosk user's
  session bus offers: `djalgorhythm-playback` (desktop.nix) writes it to `playbackStateFile`, and
  `internal/playback` reads that, falling back to the Web API. The big screen checks the timing
  against the vocal energy it hears (`ui/src/lib/lyrics.js`) and hides lyrics that fail.
- The room's waiting requests survive restarts: `internal/queuedb` (pure-Go SQLite, no cgo) saves
  them after every change through `core.QueueStore`, and `restoreQueue` drops on startup any whose
  track the play history shows has played since. The appliance pins `--queue-db` to
  `/var/lib/djalgorhythm/state.db`.
- The appliance pins its own wiring (bind address, public URL, open join, invite file, token
  path, redirect URL) as flags or script exports so the env file cannot override them. A new
  config option the appliance depends on needs the same treatment in
  `appliance/djalgorhythm.nix`.
- Guests reach the chat through nginx on `10.42.0.1:80`; DJAlgoRhythm itself listens on
  loopback only, and the kiosk browser talks to `127.0.0.1:8080` directly, which is also where
  the Spotify login returns.

### Configuration Validation

- All configuration goes through **dual validation**: environment variables AND CLI flags
- USE CLI flags in `cmd/djalgorhythm/main.go` as the authoritative source for configuration options
- `.env.example` must match CLI flags.
- **Required fields**: Spotify credentials, LLM provider, and an API key for it
- **API keys resolve through `core.LLMConfig.KeyFor`**, never by reading a field
  directly: the provider's own key (`DJALGORHYTHM_LLM_OPENAI_API_KEY`,
  `DJALGORHYTHM_LLM_ANTHROPIC_API_KEY`) first, then the shared
  `DJALGORHYTHM_LLM_API_KEY`. One method so the validation that says a key is
  present and the client that sends one cannot disagree about which key that
  is. A key is never lent across providers — sending the wrong one would be
  rejected on every call, which all ten call sites read as a graceful failure.
- **Provider names come from `core.Provider*`.** The name is load-bearing in the
  selection switch, the validation and `KeyFor`, and all three have to agree.
- **Live settings** (`core.RoomSettings`, `internal/core/settings.go`): admin approval,
  community approval, the flood limit, lyrics, private messages (`--private-messages`), the
  social playlist (`--social-playlist`), the big screen (`--big-screen`; off, `/chat/screen` is black
  and listens to nothing) and its visuals (`--visuals`; off, only the moving background goes), the
  mood (`--mood`) and the big screen's language rotation (`--screen-languages`) start from their flags and an admin can
  change them in the chat's Settings panel. With `--queue-db` a change outlives a restart (queuedb
  schema 10, `SetSettingsStore`, `settings_store.go`), except where a flag was edited since the save:
  that setting takes the new flag (`mergeSavedSettings`, field by field).
  Read them through `Dispatcher.Settings()`, never from `Config`; the web chat hears changes
  through `SetSettingsObserver`. Adding one means the struct, `Validate`, the wire type in
  `webchat/settings.go` and the panel (`ui/src/lib/SettingsPanel.svelte`). A settings message
  without a mood keeps the mood (a tab from before moods), and the struct is ordered so it stays
  under gocritic's copy limit (bools last).
- **Social playlist** (`--social-playlist`, a live setting): off, the DJ plays on its own. The hub
  refuses a guest's send, react, typing, vote and answer (`checkSocial`,
  `internal/chat/webchat/social.go`), so no request or vote reaches the dispatcher; admins chat
  and request as before, and requests already waiting play out. Guests read along
  (`room.canInteract`); the big screen drops the chat, the codes, the graph and the people list.
  The wire field is a pointer: a settings message without it keeps the switch as it is, and so are
  the big screen's two (`keepScreenSettings`).

### Message Processing Pipeline

1. **Frontend Layer** - Chat platform abstraction (`internal/chat/frontend.go`)
2. **Dispatcher** - Central coordinator with context management and concurrent safety
3. **Message Contexts** - Track ongoing conversations with users (`MessageContext` in dispatcher)
4. **Shadow Queue** - Maintains reliable queue state separate from Spotify's queue
5. **Approval Flow** - Reaction-based confirmations with configurable timeouts

### Concurrency Patterns

- **Context-based cancellation** throughout the application
- **Mutex protection** for shared state (queue, contexts, admin warnings)
- **Graceful shutdown** with 30-second timeout and 2-second delay
- **Race-safe operations** for all map access patterns

### Error Handling Strategy

- **Structured logging** with zap logger throughout
- **Context propagation** for request tracing
- **Fallback behaviors** when external services fail
- **User-friendly error messages** via i18n system
