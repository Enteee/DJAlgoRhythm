<script>
  import { room } from './room.svelte.js';
  import { i18n, t } from './i18n.svelte.js';
  import { linkify, unlink } from './markup.js';
  import { isDirect, otherParty, sequenceOf } from './private.js';
  import { dancing } from './dancing.svelte.js';
  import Avatar from './Avatar.svelte';
  import TagChips from './TagChips.svelte';
  import botPicture from './bot.png';

  // The emoji picker is owned by App, not rendered here: inside the chat log
  // its own overflow clips it and the log's stacking context traps it behind the
  // side panels. This component only says where it should hang off.
  // readonly renders the message for the big screen: counts stay visible, but
  // nothing on it can be pressed, since nobody stands at a beamer to press it.
  let { message, pickerOpen = false, onpicker, readonly = false } = $props();
  let answerText = $state('');
  let replyText = $state('');
  // A cover that will not load is hidden rather than shown broken.
  let coverFailed = $state(false);
  const cover = $derived(message.kind === 'bot' && !coverFailed ? message.artPath : '');

  const isOwn = $derived(message.kind === 'user' && message.senderId === room.self?.id);

  // A guest's private message: only its two people ever get it.
  const direct = $derived(isDirect(message));
  // Whom a private answer goes to: for a private message the other of the
  // two, for a room message its writer.
  const other = $derived(
    direct ? otherParty(message, room.self?.id) : { id: message.senderId, name: message.senderName },
  );
  const canWritePrivately = $derived(
    !readonly && message.kind === 'user' && !isOwn && room.canMessage(other.id),
  );
  // Someone else's name opens a menu: write privately, block, and for admins
  // the role.
  const hasMenu = $derived(!readonly && message.kind === 'user' && !isOwn && !!room.self);
  let menuOpen = $state(false);
  const sender = $derived(room.presence.find((user) => user.id === message.senderId));
  const senderIsAdmin = $derived(sender ? ['admin', 'owner'].includes(sender.role) : false);

  // Unread until it has been on screen, in a tab someone is looking at.
  const unread = $derived(
    direct &&
      message.recipientId === room.self?.id &&
      sequenceOf(message.id) > room.privateSeen,
  );

  /** Marks the message seen once it has been in view. */
  function seenWhenVisible(node) {
    if (typeof IntersectionObserver === 'undefined') return undefined;
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting) && document.visibilityState === 'visible') {
        room.markPrivateSeen(message.id);
        observer.disconnect();
      }
    });
    observer.observe(node);
    return () => observer.disconnect();
  }

  function sendReply(event) {
    event.preventDefault();
    if (room.replyingPrivately) {
      room.replyPrivately(replyText, message.id, other.id);
    } else {
      room.post(replyText, message.id);
    }
    replyText = '';
  }

  // Only the bot's own text is read for links. What a person typed is data and
  // stays verbatim, so nobody can post a label pointing somewhere else.
  const parts = $derived(
    message.kind === 'bot' ? linkify(message.text) : [{ text: message.text }],
  );
  const quoted = $derived(message.replyTo ? room.find(message.replyTo) : null);
  const canAnswer = $derived(!readonly && room.mayAnswer(message.question));
  const replying = $derived(!readonly && room.replyingTo === message.id);

  // Follows the chosen language rather than the browser's, so overriding the
  // language moves the clock format with it.
  const time = $derived(
    new Date(message.ts).toLocaleTimeString(i18n.tag, { hour: '2-digit', minute: '2-digit' }),
  );

  function reacted(reaction) {
    return room.self ? reaction.users.includes(room.self.id) : false;
  }
</script>

<article
  id={`msg-${message.id}`}
  class="msg"
  class:own={isOwn}
  class:bot={message.kind === 'bot'}
  class:private={message.private}
  class:direct
  class:highlight={room.isHighlighted(message.id)}
  class:ignored={message.ignored}
>
  {#if unread && !readonly}
    <span class="seen-probe" {@attach seenWhenVisible}></span>
  {/if}
  <header>
    {#if message.kind === 'bot'}
      <!-- DJAlgoRhythm's own face: the robot from the project's logo. -->
      <Avatar userId="" name={message.senderName} picture={botPicture} size="1.5rem" />
    {:else if message.kind === 'user'}
      <Avatar
        userId={message.senderId}
        name={message.senderName}
        drawing={room.drawings[message.senderId]}
        size="1.5rem"
      />
    {/if}
    {#if hasMenu}
      <span class="who-wrap">
        <button
          type="button"
          class="who as-button"
          aria-haspopup="menu"
          aria-expanded={menuOpen}
          onclick={() => (menuOpen = !menuOpen)}>{message.senderName}</button
        >{#if dancing.with(message.senderId)}<span class="dancing" title={t('dancing.mark')} aria-label={t('dancing.mark')}
            >💃</span
          >{/if}
        {#if menuOpen}
          <span class="menu" role="menu">
            <span class="profile">
              <Avatar
                userId={message.senderId}
                name={message.senderName}
                drawing={room.drawings[message.senderId]}
                size="4rem"
              />
              <TagChips codes={room.tagsOf(message.senderId)} words />
            </span>
            {#if canWritePrivately}
              <button
                type="button"
                role="menuitem"
                onclick={() => {
                  room.startPrivate({ id: message.senderId, name: message.senderName });
                  menuOpen = false;
                }}>{t('private.message')}</button
              >
            {/if}
            {#if room.privateOn}
              <button
                type="button"
                role="menuitem"
                onclick={() => {
                  room.setBlock(message.senderId, !room.blocks(message.senderId));
                  menuOpen = false;
                }}
              >
                {room.blocks(message.senderId) ? t('private.unblock') : t('private.block')}
              </button>
            {/if}
            {#if room.isAdmin && sender && !(senderIsAdmin && sender.viaLink)}
              <button
                type="button"
                role="menuitem"
                onclick={() => {
                  room.setRole(message.senderId, !senderIsAdmin);
                  menuOpen = false;
                }}
              >
                {senderIsAdmin ? t('people.removeAdmin') : t('people.makeAdmin')}
              </button>
            {/if}
            {#if room.isAdmin && room.drawings[message.senderId]}
              <button
                type="button"
                role="menuitem"
                onclick={() => {
                  room.removeDrawing(message.senderId);
                  menuOpen = false;
                }}>{t('drawing.remove')}</button
              >
            {/if}
            <button type="button" role="menuitem" class="dim" onclick={() => (menuOpen = false)}>
              {t('common.cancel')}
            </button>
          </span>
        {/if}
      </span>
    {:else}
      <span class="who">{message.senderName}</span>
    {/if}
    {#if message.kind === 'user'}
      <TagChips codes={room.tagsOf(message.senderId)} />
    {/if}
    <span class="time">{time}</span>
    {#if direct}
      <span class="tag direct-tag">
        {isOwn ? t('private.tagTo', { name: message.recipientName }) : t('private.tagFrom')}
      </span>
    {:else if message.private}
      <span class="tag">{t('message.privateTag')}</span>
    {/if}
    <!-- The bot read it and took it for chat, not a request. The monkey it
         reacts with is easy to miss next to the eyes, so it says so here. -->
    {#if message.ignored}
      <span class="tag ignored" title={t('message.ignoredHint')}>{t('message.ignoredTag')}</span>
    {/if}
    {#if message.pinnedAt}
      <span class="tag pinned-tag"><span aria-hidden="true">📌</span> {t('message.pinnedTag')}</span>
    {/if}
  </header>

  {#if quoted}
    <p class="quote">
      <span class="quote-who">{quoted.senderName}</span>
      {quoted.kind === 'bot' ? unlink(quoted.text) : quoted.text}
    </p>
  {:else if message.replyTo}
    <p class="quote quote-gone">{t('message.quoteGone')}</p>
  {/if}

  <!-- A bot message about one song shows its album cover beside the text;
       alt is empty because the title is right there in the text. -->
  <!-- Tapping a private message writes back to the other of the two; the
       reply buttons stay the keyboard's way to do it. -->
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    class="body"
    class:with-cover={!!cover}
    class:tappable={direct && canWritePrivately}
    onclick={(event) => {
      if (!direct || !canWritePrivately || event.target.closest('a, button, input')) return;
      room.startPrivate(other);
      room.markPrivateSeen(message.id);
    }}
  >
    {#if cover}
      <img class="cover" src={cover} alt="" loading="lazy" onerror={() => (coverFailed = true)} />
    {/if}
    <p class="text">
      {#each parts as part, index (index)}{#if part.href}<a
          href={part.href}
          target="_blank"
          rel="noopener noreferrer"
        >{#if part.strong}<strong>{part.text}</strong>{:else}{part.text}{/if}</a
        >{:else if part.strong}<strong>{part.text}</strong>{:else}{part.text}{/if}{/each}
    </p>
  </div>

  <footer>
    {#each message.reactions ?? [] as reaction (reaction.emoji)}
      {#if readonly}
        <span class="chip" title={t('message.reactionCount', { count: reaction.users.length })}>
          {reaction.emoji} {reaction.users.length}
        </span>
      {:else}
        <button
          type="button"
          class="chip"
          class:mine={reacted(reaction)}
          title={t('message.reactionCount', { count: reaction.users.length })}
          onclick={() => room.react(message.id, reaction.emoji)}
        >
          {reaction.emoji} {reaction.users.length}
        </button>
      {/if}
    {/each}

    {#if !readonly}
      <div class="actions">
        <button type="button" class="ghost" onclick={() => room.react(message.id, '👍')}>👍</button>
        <button type="button" class="ghost" onclick={() => room.react(message.id, '👎')}>👎</button>
        <button
          type="button"
          class="ghost"
          aria-label={t('message.pickReaction')}
          aria-expanded={pickerOpen}
          onclick={(event) => onpicker?.(message.id, event.currentTarget)}
        >
          {t('message.pickReactionGlyph')}
        </button>
        {#if direct}
          <!-- An answer to a private message stays between the two. -->
          {#if canWritePrivately}
            <button
              type="button"
              class="ghost"
              aria-expanded={replying}
              onclick={() => room.startReply(message.id, { private: true })}
            >
              {t('message.reply')}
            </button>
          {/if}
        {:else}
          <button
            type="button"
            class="ghost"
            aria-expanded={replying && !room.replyingPrivately}
            onclick={() => room.startReply(message.id)}
          >
            {t('message.reply')}
          </button>
          {#if canWritePrivately}
            <button
              type="button"
              class="ghost"
              aria-expanded={replying && room.replyingPrivately}
              onclick={() => room.startReply(message.id, { private: true })}
            >
              {t('message.replyPrivately')}
            </button>
          {/if}
        {/if}
        <!-- Only what everyone sees, and no prompt: it leaves once answered. -->
        {#if room.isAdmin && !message.private && !message.question}
          <button
            type="button"
            class="ghost"
            aria-pressed={!!message.pinnedAt}
            onclick={() => (message.pinnedAt ? room.unpin(message.id) : room.pin(message.id))}
          >
            {message.pinnedAt ? t('message.unpin') : t('message.pin')}
          </button>
        {/if}
      </div>
    {/if}
  </footer>

  {#if replying}
    <form class="reply-box" class:private={room.replyingPrivately} onsubmit={sendReply}>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        bind:value={replyText}
        placeholder={room.replyingPrivately
          ? t('private.placeholder', { name: other.name })
          : t('message.replyPlaceholder', { name: message.senderName })}
        aria-label={t('message.replyLabel')}
        autocomplete="off"
        maxlength="2000"
        autofocus
        oninput={() => {
          if (!room.replyingPrivately) room.signalTyping();
        }}
        onkeydown={(event) => {
          if (event.key === 'Escape') {
            room.cancelReply();
          }
        }}
      />
      <button type="submit" class="primary" disabled={!replyText.trim()}>{t('common.send')}</button>
      <button type="button" class="secondary" onclick={() => room.cancelReply()}>
        {t('common.cancel')}
      </button>
    </form>
  {/if}

  {#if message.question && canAnswer}
    <div class="question">
      {#if message.question.kind === 'text'}
        <form
          onsubmit={(event) => {
            event.preventDefault();
            room.answer(message.question.id, { answer: answerText });
            answerText = '';
          }}
        >
          <input
            bind:value={answerText}
            placeholder={t('question.answerPlaceholder')}
            aria-label={t('question.answerLabel')}
          />
          <button type="submit" class="primary">{t('question.send')}</button>
        </form>
      {:else if message.question.kind === 'choice'}
        <!-- The last option is the way out ("None of those"), so it looks
             like the other questions' "No". -->
        {#each message.question.options ?? [] as option, index (index)}
          <button
            type="button"
            class={index === message.question.options.length - 1 ? 'secondary' : 'primary'}
            onclick={() => room.answer(message.question.id, { choice: index })}
          >
            {option}
          </button>
        {/each}
      {:else}
        <button
          type="button"
          class="primary"
          onclick={() => room.answer(message.question.id, { approved: true })}
        >
          {t('question.yes')}
        </button>
        <button
          type="button"
          class="secondary"
          onclick={() => room.answer(message.question.id, { approved: false })}
        >
          {t('question.no')}
        </button>
      {/if}
    </div>
  {:else if message.question}
    <p class="awaiting">
      {message.question.adminOnly ? t('message.waitingAdmin') : t('message.waitingRequester')}
    </p>
  {/if}
</article>

<style>
  /* Someone you dance with (dancing.svelte.js): a mark after their name. */
  .dancing {
    margin-left: 0.25rem;
    font-size: 0.85em;
  }

  .msg {
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    padding: 0.5rem 0.65rem;
    max-width: min(42rem, 92%);
    align-self: flex-start;
  }

  .msg.own {
    align-self: flex-end;
    background: var(--own);
    border-color: #2c5540;
  }

  .msg.bot {
    border-color: #2d3a4a;
  }

  .msg.private {
    border-style: dashed;
  }

  .msg.direct {
    background: var(--private-bg);
    border-color: var(--private);
    position: relative;
  }

  .msg.highlight {
    box-shadow: 0 0 0 2px var(--private);
    transition: box-shadow 0.3s;
  }

  .seen-probe {
    position: absolute;
    width: 1px;
    height: 1px;
    pointer-events: none;
  }

  .tag.direct-tag {
    background: rgb(201 167 255 / 18%);
    color: var(--private);
  }

  .who-wrap {
    position: relative;
  }

  .as-button {
    background: transparent;
    border: 0;
    padding: 0;
    font: inherit;
    cursor: pointer;
    text-decoration: underline dotted;
    text-underline-offset: 0.2em;
  }

  .menu {
    position: absolute;
    top: 1.4em;
    left: 0;
    z-index: 5;
    display: flex;
    flex-direction: column;
    min-width: 12rem;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.25rem;
    box-shadow: 0 0.4rem 1.2rem rgb(0 0 0 / 45%);
    font-size: 1.2em;
  }

  .menu button {
    text-align: left;
    background: transparent;
    border: 0;
    border-radius: 0.35rem;
    padding: 0.4rem 0.55rem;
    color: var(--fg);
  }

  .menu button:hover {
    background: var(--line);
  }

  .menu .profile {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.4rem;
    padding: 0.4rem 0.3rem 0.6rem;
    border-bottom: 1px solid var(--line);
    margin-bottom: 0.25rem;
  }

  .menu .dim {
    color: var(--dim);
  }

  .reply-box.private input {
    border-style: dashed;
    border-color: var(--private);
  }

  header {
    display: flex;
    gap: 0.4rem;
    align-items: center;
    font-size: 0.78em;
    color: var(--dim);
    margin-bottom: 0.15rem;
  }

  .who {
    font-weight: 600;
    color: var(--fg);
  }

  .tag {
    background: var(--line);
    border-radius: 999px;
    padding: 0 0.4rem;
  }

  .tag.ignored {
    background: rgb(240 217 168 / 18%);
    color: #f0d9a8;
  }

  .tag.pinned-tag {
    background: color-mix(in srgb, var(--accent) 22%, transparent);
    color: var(--accent);
  }

  /* Still readable, but visibly set aside. */
  .msg.ignored > :not(header) {
    opacity: 0.65;
  }

  .quote {
    margin: 0 0 0.25rem;
    padding-left: 0.45rem;
    border-left: 2px solid var(--accent);
    font-size: 0.85em;
    color: var(--dim);
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .quote-who {
    font-weight: 600;
    margin-right: 0.3rem;
  }

  .quote-gone {
    border-left-color: var(--line);
    font-style: italic;
  }

  .text {
    margin: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .body.tappable {
    cursor: pointer;
  }

  .body.with-cover {
    display: flex;
    align-items: flex-start;
    gap: 0.6rem;
  }

  .body.with-cover .text {
    flex: 1;
    min-width: 0;
  }

  .cover {
    flex: none;
    width: 3.5rem;
    height: 3.5rem;
    border-radius: 0.4rem;
    object-fit: cover;
    background: var(--panel-raised);
    box-shadow: 0 0.2rem 0.6rem rgb(0 0 0 / 35%);
  }

  /* Underlined rather than only recoloured: the bubble is already tinted, and
     colour alone is not something everyone can see. */
  .text a {
    color: inherit;
    text-decoration: underline;
    text-underline-offset: 0.15em;
  }

  .text a:hover {
    text-decoration-thickness: 2px;
  }

  footer {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    flex-wrap: wrap;
    margin-top: 0.35rem;
  }

  .chip,
  .ghost {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.05rem 0.45rem;
    font-size: 0.85em;
  }

  .chip.mine {
    border-color: var(--accent);
  }

  .actions {
    display: flex;
    gap: 0.25rem;
    margin-left: auto;
    opacity: 0.35;
    transition: opacity 0.12s;
  }

  .msg:hover .actions,
  .actions:focus-within {
    opacity: 1;
  }

  .reply-box,
  .question {
    display: flex;
    gap: 0.4rem;
    flex-wrap: wrap;
    margin-top: 0.5rem;
    padding-top: 0.5rem;
    border-top: 1px solid var(--line);
  }

  .reply-box input {
    flex: 1;
    min-width: 8rem;
    background: var(--panel-raised);
    border: 1px solid var(--accent);
    border-radius: 0.5rem;
    padding: 0.35rem 0.5rem;
  }

  .reply-box button:disabled {
    opacity: 0.45;
    cursor: default;
  }

  .question form {
    display: flex;
    gap: 0.4rem;
    flex: 1;
  }

  .question input {
    flex: 1;
    min-width: 0;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.35rem 0.5rem;
  }

  .primary {
    background: var(--accent);
    color: var(--accent-ink);
    border: 0;
    border-radius: 0.5rem;
    padding: 0.35rem 0.8rem;
    font-weight: 600;
  }

  .secondary {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.35rem 0.8rem;
  }

  .awaiting {
    margin: 0.4rem 0 0;
    font-size: 0.8em;
    color: var(--dim);
    font-style: italic;
  }

  /* Touch devices have no hover, so the actions must always be reachable. */
  @media (hover: none) {
    .actions {
      opacity: 1;
    }
  }
</style>
