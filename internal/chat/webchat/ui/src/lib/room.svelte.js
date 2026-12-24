// Room state and the WebSocket client that keeps it in sync.
//
// The server speaks one flat envelope per direction, so this is a single
// switch over `type` plus the small amount of local state the UI needs
// (reply target, transient notices, who is typing).

import { i18n } from './i18n.svelte.js';
import { loadSeen, nextSeen, saveSeen, unreadPrivate } from './private.js';
import { appendKeepingPins, pinnedOf } from './pins.js';
import { receivedAtFor } from './lyrics.js';

const RECONNECT_DELAY_MS = 1500;
const RECONNECT_MAX_MS = 15000;
const TYPING_ECHO_MS = 1500;
const TYPING_CLEAR_MS = 2500;
const NOTICE_CLEAR_MS = 4000;
/** How long "clearing the playlist" may show without an answer (server: 2 min). */
const CLEARING_MAX_MS = 130000;
/** How many messages the room keeps; the server replays the last 200 on joining. */
const MESSAGES_KEPT = 300;
const HIGHLIGHT_MS = 2500;

/** Roles that may answer admin-only prompts. */
const ADMIN_ROLES = new Set(['admin', 'owner']);

class Room {
  /** @type {{id: string, name: string, role: string} | null} */
  self = $state(null);
  // The big payloads are $state.raw: always replaced whole, never changed in
  // place, so a presence or taste update with a hundred guests does not build
  // a deep reactive copy of every one of them, on every page reading them.
  /** @type {Array<object>} */
  messages = $state.raw([]);
  /** @type {Array<{id: string, name: string, role: string}>} */
  presence = $state.raw([]);
  /** Presence by user ID, for the many lookups by person. */
  #byId = $derived(new Map(this.presence.map((user) => [user.id, user])));
  /** Whether this admin may manage WiFi devices here (appliance only). */
  deviceControl = $state(false);
  /** The WiFi's devices, while the Devices panel asks for them. */
  devices = $state([]);
  /** @type {{guest: string, admin?: string} | null} */
  invites = $state(null);
  /** @type {Array<string>} */
  typingNames = $state([]);
  /**
   * What is playing, or null when nothing is. Arrives as a snapshot in hello
   * and is re-broadcast whole on every change, the same way presence is.
   *
   * @type {{title: string, artist: string, album?: string, requestedBy?: string, artPath?: string} | null}
   */
  nowPlaying = $state(null);
  /**
   * True from an admin's "clear playlist" until the new song plays or the
   * server refuses: the AI DJ's pick takes a few seconds.
   */
  clearing = $state(false);
  #clearingTimer = null;
  /**
   * The playing track's synced lyrics; lines is empty when it has none.
   *
   * @type {{trackId: string, lines: Array<{atMs: number, text: string}>} | null}
   */
  lyrics = $state(null);
  /**
   * The last playback position the server sent, stamped (receivedAt, in
   * performance.now() terms) with when the server read it; lib/lyrics.js
   * counts on from there.
   *
   * @type {{trackId: string, positionMs: number, playing: boolean, sampledAtMs?: number, receivedAt: number} | null}
   */
  playback = $state(null);
  /**
   * The upcoming queue, committed entries first. Arrives as a snapshot in
   * hello and whole on every change, like presence and now-playing.
   *
   * @type {Array<object>}
   */
  queue = $state.raw([]);
  /**
   * The room's taste map for the big screen: who stood behind which songs,
   * the links and crews that makes, and the awards. A snapshot in hello and
   * whole on every change, like the queue.
   *
   * @type {{songs: Array<object>, edges: Array<object>, crews: Array<object>, awards: Array<object>} | null}
   */
  taste = $state.raw(null);
  /**
   * The look an admin picked for the playing song, or null for the song's
   * own. Bound to the track it was picked for; the server drops it when the
   * song changes.
   *
   * @type {{name: string, trackId: string} | null}
   */
  look = $state(null);
  /**
   * Whether the "how it works" card is open: the server asks for it once,
   * right after someone's first name, and the ? in the bar opens it again.
   */
  welcome = $state(false);
  /**
   * The settings admins can change mid-party, as the server last said. A
   * snapshot in hello and whole on every change.
   *
   * @type {{adminApproval: boolean, communityApproval: number, floodLimit: number, lyrics: boolean} | null}
   */
  settings = $state(null);
  /**
   * What the room keeps out, as the server last said: avoided styles and
   * blocked artists (an artist without an ID is remembered by name). A
   * snapshot in hello and whole on every change.
   *
   * @type {{styles: string[], artists: {id: string, name: string}[]} | null}
   */
  exclusions = $state(null);
  /**
   * How the song quiz stands: {on, round, phase ('guessing'|'revealed'),
   * guessEndsAtMs, skipAtMs, year, winnerId, winnerName, yearBy, scores:
   * [{userId, name, points}]}, or null before the server said. While a round
   * is guessed the server sends no title, artist, cover or lyrics at all.
   */
  quiz = $state(null);
  /**
   * Whether the bot is logged into Spotify. loginUrl is only ever sent to
   * administrators, who get the button that starts the login.
   *
   * @type {{connected: boolean, loginUrl?: string}}
   */
  spotify = $state({ connected: true });
  /**
   * The party WiFi, when the server was told one (the appliance does). Shown
   * as a QR code on the big screen so people can get onto the network.
   *
   * @type {{ssid: string, psk?: string} | null}
   */
  wifi = $state(null);
  /**
   * How many messages this client has sent. The chat log watches it to jump
   * back to the bottom on send, which is why it has to be reactive state.
   */
  sentCount = $state(0);
  connected = $state(false);
  /**
   * Whether the room has ever finished loading — set by the first hello.
   *
   * Distinct from connected, which drops on every reconnect: a brief blip
   * mid-party should not blank the room back to a loading screen.
   */
  ready = $state(false);
  /**
   * Consecutive failed attempts to open the socket. After a restart the
   * invite tokens change, so a link from before it stops working and would
   * otherwise retry silently for ever behind a spinner.
   */
  attempts = $state(0);
  /**
   * The transient notice, as a catalog key plus its variables rather than a
   * finished sentence: a notice on screen has to follow a language switch, and
   * the server sends a stable code for exactly that reason.
   *
   * @type {{code: string, vars?: object} | null}
   */
  notice = $state(null);
  /**
   * ID of the message whose inline reply box is open, or '' for none. Only one
   * is open at a time, the way a single composer would behave.
   *
   * @type {string}
   */
  replyingTo = $state('');
  /** Whether the open reply box answers privately. */
  replyingPrivately = $state(false);
  /**
   * Whom the composer writes to privately, or null for the room.
   *
   * @type {{id: string, name: string} | null}
   */
  privateTo = $state(null);
  /**
   * The last private message this browser has seen, as a sequence number,
   * remembered across visits so "while you were away" means something.
   */
  privateSeen = $state(loadSeen(globalThis.localStorage));
  /**
   * How many private messages arrived while this person was away, as the
   * hello that brought them said; 0 hides the banner.
   */
  privateBanner = $state(0);
  /**
   * Everyone's drawings by user ID, as the server keeps them (drawing.js
   * format). Kept for people who left too, so their messages keep a face.
   *
   * @type {Record<string, object>}
   */
  drawings = $state.raw({});
  /**
   * Whether the profile card is open again from your chip in the bar; the
   * first time, before a name, it is how someone joins (App.svelte).
   */
  profileOpen = $state(false);
  /** The person whose profile is open from the people list, or ''. */
  viewing = $state('');
  /** The message briefly highlighted after a jump, or ''. */
  highlighted = $state('');
  #highlightTimer = null;

  #socket = null;
  /** The UI build the first hello named; another one later means reload. */
  #build = '';
  #reconnectDelay = RECONNECT_DELAY_MS;
  #typingTimers = new Map();
  #typingNames = new Map();
  #lastTypingSent = 0;
  #noticeTimer = null;
  // The server's resolved language is adopted once, and only when the client
   // had nothing better: a stored choice or a browser hint is better
   // information about this person than the DJ's configuration.
  #langSettled = false;
  // A passive page never tells the server its language; see connect().
  #passiveLanguage = false;
  // The big screen, which the server leaves out of presence; see connect().
  #screen = false;
  // The language the big screen last told the server it shows, so the hello
  // the server answers with does not set off another round. Cleared with
  // every new connection, which starts without a page language.
  #screenLang = '';

  get isAdmin() {
    return this.self ? ADMIN_ROLES.has(this.self.role) : false;
  }

  /** The private messages to this person not yet seen here, oldest first. */
  get unreadPrivate() {
    return unreadPrivate(this.messages, this.self?.id, this.privateSeen);
  }

  /** Whether the social playlist is on: guests chat, request and vote. */
  get socialOn() {
    return this.settings?.socialPlaylist !== false;
  }

  /**
   * Whether this person may take part: chat, react, vote and answer. With
   * the social playlist off only admins may; everyone else reads along.
   */
  get canInteract() {
    return this.isAdmin || this.socialOn;
  }

  /** Whether private messages are switched on in this room. */
  get privateOn() {
    return this.settings?.privateMessages !== false;
  }

  /** Whether this person refuses private messages from userId. */
  blocks(userId) {
    return (this.self?.blocks ?? []).includes(userId);
  }

  /** Whether this person can write privately to userId now. */
  canMessage(userId) {
    return (
      this.privateOn &&
      this.canInteract &&
      !!this.self?.named &&
      !!userId &&
      userId !== this.self?.id &&
      !this.blocks(userId)
    );
  }

  /** The people this person can write privately to now, for @ suggestions. */
  get messageablePeople() {
    return this.presence.filter((user) => this.canMessage(user.id));
  }

  /** Someone in presence by ID, or undefined. */
  personOf(userId) {
    return this.#byId.get(userId);
  }

  /** The labels someone wears now, as codes. */
  tagsOf(userId) {
    if (userId && userId === this.self?.id) return this.self.tags ?? [];
    return this.personOf(userId)?.tags ?? [];
  }

  /** Replaces this person's labels. */
  setTags(tags) {
    this.#send({ type: 'setTags', tags });
  }

  /** Replaces this person's drawing; null removes it. */
  setDrawing(drawing) {
    this.#send({ type: 'setDrawing', drawing });
  }

  /** Takes someone's drawing away. Admins only; the server checks. */
  removeDrawing(userId) {
    this.#send({ type: 'removeDrawing', userId });
  }

  /** The pinned messages, oldest pin first. */
  get pinned() {
    return pinnedOf(this.messages);
  }

  /** Pins one of the room's messages for everyone. Admins only. */
  pin(messageId) {
    this.#send({ type: 'pinMessage', messageId });
  }

  /** Takes a message's pin away. Admins only. */
  unpin(messageId) {
    this.#send({ type: 'unpinMessage', messageId });
  }

  /** Whether userId has a page open right now (not away, not gone). */
  isHere(userId) {
    const user = this.#byId.get(userId);
    return !!user && !user.away;
  }

  /**
   * Opens the socket and keeps it open across drops.
   *
   * Also subscribes to language turns the person did not click: the rotating
   * language setting changes on a timer, and bot messages are rendered per
   * viewer, so the server has to hear about each one.
   *
   * `passiveLanguage` is for the big screen. The server keeps one language
   * per person, and on the appliance the screen and the admin chat are the
   * same person in the same browser: a screen that reported its rotation
   * would switch the admin chat every minute, the chat would report its own
   * language back, and the two would argue without end. A passive page shows
   * its own language and leaves the person's alone.
   *
   * The big screen still tells the server each language its rotation turns
   * to, as a `screen` connection: the server then renders the screen's own
   * page (bot messages, the backlog included) in it and leaves the person's
   * language be.
   *
   * `screen` is for the big screen too: it watches the room without being
   * someone in it, so the server leaves it out of who is online.
   *
   * @param {{passiveLanguage?: boolean, screen?: boolean}} [options]
   */
  connect({ passiveLanguage = false, screen = false } = {}) {
    this.#passiveLanguage = passiveLanguage;
    this.#screen = screen;
    if (!passiveLanguage) {
      i18n.onAutoChange((lang) => this.setLang(lang));
    } else if (screen) {
      i18n.onAutoChange((lang) => this.#tellScreenLang(lang));
    }

    this.#open();
  }

  /**
   * Opens the socket, and again after every drop. Separate from connect() so
   * a reconnect keeps what the page said it is: it used to call connect()
   * bare, and a big screen came back from a blip as an active guest.
   */
  #open() {
    const screen = this.#screen;
    this.#screenLang = '';
    const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
    const query = screen ? '?screen=1' : '';
    const socket = new WebSocket(`${scheme}://${location.host}/chat/ws${query}`);
    this.#socket = socket;

    socket.onopen = () => {
      this.connected = true;
      this.attempts = 0;
      this.#reconnectDelay = RECONNECT_DELAY_MS;
    };

    socket.onmessage = (event) => {
      try {
        this.#apply(JSON.parse(event.data));
      } catch {
        // A malformed frame is not worth tearing the room down for.
      }
    };

    socket.onclose = () => {
      this.connected = false;
      this.attempts++;
      setTimeout(() => this.#open(), this.#reconnectDelay);
      // Back off so a server that stays down is not hammered.
      this.#reconnectDelay = Math.min(this.#reconnectDelay * 2, RECONNECT_MAX_MS);
    };
  }

  /** @param {object} action */
  #send(action) {
    if (this.#socket && this.#socket.readyState === WebSocket.OPEN) {
      this.#socket.send(JSON.stringify(action));
    }
  }

  /** @param {object} event */
  #apply(event) {
    switch (event.type) {
      case 'hello':
        this.#applyHello(event);
        break;
      case 'message':
        this.#upsert(event.message);
        break;
      case 'reaction':
        this.#applyReaction(event.reaction);
        break;
      case 'resolved':
        this.#resolveQuestion(event.questionId);
        break;
      case 'deleted':
        this.messages = this.messages.filter((m) => m.id !== event.messageId);
        break;
      case 'presence':
        this.presence = event.presence ?? [];
        break;
      case 'typing':
        this.#applyTyping(event.typing);
        break;
      case 'nowPlaying':
        if (this.clearing && event.nowPlaying?.trackId !== this.nowPlaying?.trackId) this.#doneClearing();
        this.nowPlaying = event.nowPlaying ?? null;
        break;
      case 'queue':
        this.queue = event.queue?.entries ?? [];
        break;
      case 'taste':
        this.taste = event.taste ?? null;
        break;
      case 'drawing':
        this.#applyDrawing(event.drawing);
        break;
      case 'settings':
        this.settings = event.settings ?? null;
        if (!this.privateOn) this.privateTo = null;
        break;
      case 'exclusions':
        this.exclusions = event.exclusions ?? null;
        break;
      case 'quiz':
        this.quiz = event.quiz ?? null;
        break;
      case 'look':
        this.look = event.look ?? null;
        break;
      case 'lyrics':
        this.lyrics = event.lyrics ?? null;
        break;
      case 'playback':
        this.#applyPlayback(event.playback);
        break;
      case 'spotify':
        this.spotify = event.spotify ?? { connected: true };
        break;
      case 'devices':
        this.devices = event.devices ?? [];
        break;
      case 'error':
        this.#doneClearing();
        this.flash(`error.${event.code || 'generic'}`);
        break;
      default:
        break;
    }
  }

  #applyHello(event) {
    // The server now serves another UI than this page was loaded with (the
    // box was updated while it stayed open): load the new one, or new
    // features silently do nothing here. The first hello names the build.
    if (event.build) {
      if (this.#build && this.#build !== event.build) {
        location.reload();
        return;
      }
      this.#build = event.build;
    }

    this.ready = true;

    if (event.self) {
      // Promoted or demoted by another admin while connected: say so, since
      // controls appearing or vanishing on their own would be puzzling.
      const was = this.self ? ADMIN_ROLES.has(this.self.role) : null;
      const now = ADMIN_ROLES.has(event.self.role);
      this.self = event.self;
      if (was !== null && was !== now) {
        this.flash(now ? 'notice.nowAdmin' : 'notice.noLongerAdmin');
      }
    }
    // A rename echoes a hello carrying only `self`; keep the rest intact.
    if (event.history) {
      this.messages = event.history;
      // Back after being away, or a reload: say what waited here. A
      // language switch replays the same history and changes nothing.
      this.privateBanner = this.unreadPrivate.length;
    }
    if (this.privateTo && !this.canMessage(this.privateTo.id)) {
      this.privateTo = null;
    }
    if (event.presence) {
      this.presence = event.presence;
    }
    if (event.invites) {
      this.invites = event.invites;
      // Every hello that carries invites is about this person's role, so it
      // also settles whether they get the Devices panel; a rename's hello
      // carries neither and must not switch it off.
      this.deviceControl = !!event.deviceControl;
    }
    // nowPlayingKnown separates "nothing is playing" from "this hello is not
    // about playback", since a null track is itself meaningful.
    if (event.nowPlayingKnown) {
      this.nowPlaying = event.nowPlaying ?? null;
    }
    if (event.self?.lang) {
      this.#applyLang(event.self.lang);
    }
    if (event.queue) {
      this.queue = event.queue.entries ?? [];
    }
    if (event.taste) {
      this.taste = event.taste;
    }
    if (event.lookKnown) {
      this.look = event.look ?? null;
    }
    if (event.welcome) {
      // The profile card was the joining; how it works comes after.
      this.welcome = true;
    }
    if (event.drawings) {
      this.drawings = { ...this.drawings, ...event.drawings };
    }
    if (event.settings) {
      this.settings = event.settings;
    }
    if (event.exclusions) {
      this.exclusions = event.exclusions;
    }
    if (event.quiz) {
      this.quiz = event.quiz;
    }
    if (event.lyrics) {
      this.lyrics = event.lyrics;
    }
    if (event.playback) {
      this.#applyPlayback(event.playback);
    }
    if (event.spotify) {
      this.spotify = event.spotify;
    }
    if (event.wifi) {
      this.wifi = event.wifi;
    }
  }

  #applyDrawing(change) {
    if (!change?.userId) return;
    const next = { ...this.drawings };
    if (change.drawing) next[change.userId] = change.drawing;
    else delete next[change.userId];
    this.drawings = next;
  }

  #upsert(message) {
    if (!message) return;
    const index = this.messages.findIndex((m) => m.id === message.id);
    if (index === -1) {
      // The newest MESSAGES_KEPT, and the pinned ones however old: over a
      // long night the list otherwise grew without end, and every message
      // copied it whole.
      this.messages = appendKeepingPins(this.messages, message, MESSAGES_KEPT);
    } else {
      this.messages = this.messages.with(index, message);
    }
  }

  #patch(messageId, update) {
    const index = this.messages.findIndex((m) => m.id === messageId);
    if (index === -1) return;
    this.messages = this.messages.with(index, update(this.messages[index]));
  }

  #applyReaction(reaction) {
    if (!reaction) return;
    this.#patch(reaction.messageId, (message) => {
      const others = (message.reactions ?? []).filter((r) => r.emoji !== reaction.emoji);
      const next = reaction.users?.length ? [...others, reaction] : others;
      // Stable ordering so chips do not jump around as counts change.
      next.sort((a, b) => a.emoji.localeCompare(b.emoji));
      return { ...message, reactions: next };
    });
  }

  #resolveQuestion(questionId) {
    const index = this.messages.findIndex((m) => m.question?.id === questionId);
    if (index === -1) return;
    this.messages = this.messages.with(index, { ...this.messages[index], question: null });
  }

  #applyTyping(user) {
    if (!user || user.id === this.self?.id) return;

    clearTimeout(this.#typingTimers.get(user.id));
    this.#typingTimers.set(
      user.id,
      setTimeout(() => {
        this.#typingTimers.delete(user.id);
        this.#refreshTyping();
      }, TYPING_CLEAR_MS),
    );

    this.#typingNames.set(user.id, user.name);
    this.#refreshTyping();
  }

  #refreshTyping() {
    this.typingNames = [...this.#typingTimers.keys()]
      .map((id) => this.#typingNames.get(id))
      .filter(Boolean);
  }

  /**
   * Shows a transient notice. Takes a catalog key, not a sentence, so the
   * notice bar follows a language change while it is still on screen.
   *
   * @param {string} code
   * @param {object} [vars]
   */
  flash(code, vars) {
    this.notice = { code, vars };
    clearTimeout(this.#noticeTimer);
    this.#noticeTimer = setTimeout(() => {
      this.notice = null;
    }, NOTICE_CLEAR_MS);
  }

  /** Stamps a position with its arrival, which is what counting on needs. */
  #applyPlayback(playback) {
    this.playback = playback ? { ...playback, receivedAt: receivedAtFor(playback.sampledAtMs) } : null;
  }

  /**
   * Reconciles the server's idea of this person's language with the client's.
   *
   * The client's own answer wins, because the browser knows the reader and the
   * server only knows the DJ's default. The server is then told what it was, so
   * bot messages and the interface agree — which also re-teaches it after a
   * restart, when it has forgotten the session.
   */
  #applyLang(lang) {
    if (this.#passiveLanguage) {
      // The screen's page follows its rotation; what the hello says is the
      // person's language, which the screen leaves alone.
      if (this.#screen) this.#tellScreenLang(i18n.lang);

      return;
    }

    if (!this.#langSettled) {
      this.#langSettled = true;

      if (i18n.source === 'default') {
        i18n.use(lang, { source: 'browser' });
      }
    }

    if (i18n.lang !== lang) {
      this.setLang(i18n.lang);
    }
  }

  /** Tells the server the big screen now shows `lang`, once per change. */
  #tellScreenLang(lang) {
    if (lang === this.#screenLang) return;

    this.#screenLang = lang;
    this.setLang(lang);
  }

  /** Tells the server which language to render bot messages in. */
  setLang(lang) {
    this.#send({ type: 'setLang', lang });
  }

  /** Looks up a message by ID, for rendering reply quotes. */
  find(messageId) {
    return this.messages.find((m) => m.id === messageId);
  }

  /** Reports whether the viewer may answer a question. */
  mayAnswer(question) {
    if (!question || !this.self || !this.canInteract) return false;
    if (question.targetId && question.targetId !== this.self.id) return false;
    if (question.adminOnly && !this.isAdmin) return false;
    return true;
  }

  /**
   * Posts a message, optionally as a reply to replyToID.
   *
   * @param {string} text
   * @param {string} [replyToID]
   */
  post(text, replyToID = '') {
    const trimmed = text.trim();
    if (!trimmed) return;
    this.#send({ type: 'send', text: trimmed, replyTo: replyToID, to: this.privateTo?.id || undefined });
    this.sentCount++;
    if (replyToID && this.replyingTo === replyToID) {
      this.replyingTo = '';
    }
  }

  /**
   * Answers a message privately, to the one who wrote it; answering is
   * reading, so it also counts as seen.
   *
   * @param {string} text
   * @param {string} messageId the message answered
   * @param {string} toId the person written to
   */
  replyPrivately(text, messageId, toId) {
    const trimmed = text.trim();
    if (!trimmed) return;
    this.#send({ type: 'send', text: trimmed, replyTo: messageId, to: toId });
    this.sentCount++;
    this.markPrivateSeen(messageId);
    if (this.replyingTo === messageId) {
      this.cancelReply();
    }
  }

  /** Makes the composer write privately to a person. */
  startPrivate(user) {
    if (!user || !this.canMessage(user.id)) return;
    this.privateTo = { id: user.id, name: user.name };
  }

  /** Takes the composer back to the room. */
  stopPrivate() {
    this.privateTo = null;
  }

  /** Refuses, or again accepts, private messages from a person. */
  setBlock(userId, block) {
    this.#send({ type: 'setBlock', userId, block });
    if (block && this.privateTo?.id === userId) this.privateTo = null;
  }

  /** Remembers that private messages up to this one were seen here. */
  markPrivateSeen(messageId) {
    const next = nextSeen(this.privateSeen, messageId);
    if (next === this.privateSeen) return;
    this.privateSeen = next;
    saveSeen(globalThis.localStorage, next);
    if (this.unreadPrivate.length === 0) this.privateBanner = 0;
  }

  /**
   * Scrolls to the oldest unread private message and highlights the unread
   * ones for a moment; they count as seen from then on.
   */
  showUnreadPrivate() {
    const unread = this.unreadPrivate;
    this.privateBanner = 0;
    if (unread.length === 0) return;

    this.#jump(unread.map((m) => m.id));
    this.markPrivateSeen(unread.at(-1).id);
  }

  /** Scrolls to a message, a pinned one say, and highlights it for a moment. */
  jumpTo(messageId) {
    this.#jump([messageId]);
  }

  /** Scrolls to the first of messageIds and highlights them all for a moment. */
  #jump(messageIds) {
    document.getElementById(`msg-${messageIds[0]}`)?.scrollIntoView({ block: 'center' });
    this.highlighted = messageIds.join(' ');
    clearTimeout(this.#highlightTimer);
    this.#highlightTimer = setTimeout(() => (this.highlighted = ''), HIGHLIGHT_MS);
  }

  /** Whether a message is highlighted after a jump. */
  isHighlighted(messageId) {
    return this.highlighted.split(' ').includes(messageId);
  }

  dismissPrivateBanner() {
    this.privateBanner = 0;
  }

  react(messageId, emoji) {
    this.#send({ type: 'react', messageId, emoji });
  }

  setName(name) {
    const trimmed = name.trim();
    if (!trimmed) return;
    this.#send({ type: 'setName', name: trimmed });
  }

  answer(questionId, { approved = false, answer = '', choice } = {}) {
    this.#send({ type: 'answer', questionId, approved, answer, choice });
  }

  /** Throttled so each keystroke does not become a frame. */
  signalTyping() {
    const now = Date.now();
    if (now - this.#lastTypingSent < TYPING_ECHO_MS) return;
    this.#lastTypingSent = now;
    this.#send({ type: 'typing' });
  }

  /**
   * Opens the inline reply box on a message, closing any other; private
   * answers only the one who wrote it.
   */
  startReply(messageID, { private: privately = false } = {}) {
    const same = this.replyingTo === messageID && this.replyingPrivately === privately;
    this.replyingTo = same ? '' : messageID;
    this.replyingPrivately = privately;
  }

  cancelReply() {
    this.replyingTo = '';
    this.replyingPrivately = false;
  }

  /** Returns the viewer's vote on a queue entry: 1, -1 or 0. */
  myVote(entry) {
    if (!this.self || !entry?.votes) return 0;
    return entry.votes[this.self.id] ?? 0;
  }

  /**
   * Votes on a pending entry. Sending the same direction again clears it, so
   * the buttons toggle.
   *
   *  {string} entryId
   *  {number} vote 1 or -1
   */
  voteQueue(entryId, vote) {
    this.#send({ type: 'voteQueue', entryId, vote });
  }

  /** Drops a pending entry. Administrators only; the server enforces it. */
  removeQueue(entryId) {
    this.#send({ type: 'removeQueue', entryId });
  }

  /**
   * Hands a pending entry to Spotify now, so it plays as soon as the current
   * track ends. Administrators only; the server enforces it.
   *
   * The row then appears in the committed zone, because handing a track over
   * is what locks it: Spotify's queue is append-only. If something of ours was
   * already waiting this one lands behind it, which the committed zone shows
   * honestly rather than the button pretending otherwise.
   */
  playNext(entryId) {
    this.#send({ type: 'playNext', entryId });
  }

  /** Skips the playing track. Administrators only. */
  skipTrack() {
    this.#send({ type: 'skipTrack' });
  }
  /**
   * Empties the playlist and the room's queue and starts again from one song
   * the AI DJ picks to fit what is playing. Administrators only.
   */
  clearPlaylist() {
    this.clearing = true;
    clearTimeout(this.#clearingTimer);
    // A backstop: the server answers with a new song or a refusal well before.
    this.#clearingTimer = setTimeout(() => (this.clearing = false), CLEARING_MAX_MS);
    this.#send({ type: 'clearPlaylist' });
  }
  #doneClearing() {
    this.clearing = false;
    clearTimeout(this.#clearingTimer);
  }
  /**
   * Picks the big screen's look for the playing song; an empty name goes back
   * to the song's own. Admins only; the server refuses anyone else.
   *
   * @param {string} name
   */
  setLook(name) {
    this.#send({ type: 'setLook', look: name });
  }
  /** Opens the "how it works" card again. */
  showWelcome() {
    this.welcome = true;
  }
  /** Closes the "how it works" card. */
  closeWelcome() {
    this.welcome = false;
  }
  /**
   * Replaces the settings admins can change mid-party, all at once. Admins
   * only; the server checks the bounds and tells everyone the result.
   *
   * @param {{adminApproval: boolean, communityApproval: number, floodLimit: number, lyrics: boolean}} settings
   */
  setSettings(settings) {
    this.#send({ type: 'setSettings', settings });
  }
  /**
   * Puts a style on the avoid list. Admins only; the server checks it and
   * tells everyone the lists as they then stand.
   *
   * @param {string} style
   */
  avoidStyle(style) {
    this.#send({ type: 'avoidStyle', style });
  }
  /** Takes a style off the avoid list. Admins only. @param {string} style */
  forgetStyle(style) {
    this.#send({ type: 'forgetStyle', style });
  }
  /**
   * Takes an artist off the blocklist, by its Spotify ID, or by name for one
   * without. Admins only.
   *
   * @param {string} artistId
   */
  unblockArtist(artistId) {
    this.#send({ type: 'unblockArtist', artistId });
  }
  /** Empties the avoid list and the blocklist; the mood stays. Admins only. */
  clearExclusions() {
    this.#send({ type: 'clearExclusions' });
  }
  /**
   * "Not this kind of music" for the playing song: its artists are blocked,
   * its style avoided, and it is skipped. The track ID is the song the admin
   * saw, so a press that arrives after it changed blocks nothing. Admins only.
   *
   * @param {string} trackId
   */
  notThisMusic(trackId) {
    this.#send({ type: 'notThisMusic', trackId });
  }
  /**
   * Makes another participant an admin, or a member again. Admins only; the
   * server refuses anyone else.
   *
   * @param {string} userId
   * @param {boolean} admin
   */
  setRole(userId, admin) {
    this.#send({ type: 'setRole', userId, admin });
  }

  /** Asks for the WiFi's devices; the answer arrives as `devices`. Admins only. */
  listDevices() {
    this.#send({ type: 'listDevices' });
  }

  /**
   * Grants or revokes a device's internet access. Admins only.
   *
   * @param {string} mac
   * @param {boolean} allow
   */
  setDeviceInternet(mac, allow) {
    this.#send({ type: 'setDeviceInternet', mac, allow });
  }

}

export const room = new Room();
