<script>
  import { room } from './room.svelte.js';
  import EmojiPicker from './EmojiPicker.svelte';

  let { message } = $props();

  let pickerOpen = $state(false);
  let answerText = $state('');
  let replyText = $state('');

  const isOwn = $derived(message.kind === 'user' && message.senderId === room.self?.id);
  const quoted = $derived(message.replyTo ? room.find(message.replyTo) : null);
  const canAnswer = $derived(room.mayAnswer(message.question));
  const replying = $derived(room.replyingTo === message.id);

  const time = $derived(
    new Date(message.ts).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }),
  );

  function reacted(reaction) {
    return room.self ? reaction.users.includes(room.self.id) : false;
  }
</script>

<article class="msg" class:own={isOwn} class:bot={message.kind === 'bot'} class:private={message.private}>
  <header>
    <span class="who">{message.kind === 'bot' ? 'DJAlgoRhythm' : message.senderName}</span>
    <span class="time">{time}</span>
    {#if message.private}
      <span class="tag">only you</span>
    {/if}
  </header>

  {#if quoted}
    <p class="quote">
      <span class="quote-who">{quoted.kind === 'bot' ? 'DJAlgoRhythm' : quoted.senderName}</span>
      {quoted.text}
    </p>
  {:else if message.replyTo}
    <p class="quote quote-gone">original message is no longer here</p>
  {/if}

  <p class="text">{message.text}</p>

  <footer>
    {#each message.reactions ?? [] as reaction (reaction.emoji)}
      <button
        type="button"
        class="chip"
        class:mine={reacted(reaction)}
        title={reaction.users.length === 1 ? '1 reaction' : `${reaction.users.length} reactions`}
        onclick={() => room.react(message.id, reaction.emoji)}
      >
        {reaction.emoji} {reaction.users.length}
      </button>
    {/each}

    <div class="actions">
      <button type="button" class="ghost" onclick={() => room.react(message.id, '👍')}>👍</button>
      <button type="button" class="ghost" onclick={() => room.react(message.id, '👎')}>👎</button>
      <div class="picker-anchor">
        <button
          type="button"
          class="ghost"
          aria-expanded={pickerOpen}
          onclick={() => (pickerOpen = !pickerOpen)}
        >
          +
        </button>
        {#if pickerOpen}
          <EmojiPicker
            onpick={(emoji) => room.react(message.id, emoji)}
            onclose={() => (pickerOpen = false)}
          />
        {/if}
      </div>
      <button
        type="button"
        class="ghost"
        aria-expanded={replying}
        onclick={() => room.startReply(message.id)}
      >
        reply
      </button>
    </div>
  </footer>

  {#if replying}
    <form
      class="reply-box"
      onsubmit={(event) => {
        event.preventDefault();
        room.post(replyText, message.id);
        replyText = '';
      }}
    >
      <!-- svelte-ignore a11y_autofocus -->
      <input
        bind:value={replyText}
        placeholder={`Reply to ${message.kind === 'bot' ? 'DJAlgoRhythm' : message.senderName}…`}
        aria-label="Your reply"
        autocomplete="off"
        maxlength="2000"
        autofocus
        oninput={() => room.signalTyping()}
        onkeydown={(event) => {
          if (event.key === 'Escape') {
            room.cancelReply();
          }
        }}
      />
      <button type="submit" class="primary" disabled={!replyText.trim()}>Send</button>
      <button type="button" class="secondary" onclick={() => room.cancelReply()}>Cancel</button>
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
          <input bind:value={answerText} placeholder="Your answer…" aria-label="Your answer" />
          <button type="submit" class="primary">Reply</button>
        </form>
      {:else}
        <button
          type="button"
          class="primary"
          onclick={() => room.answer(message.question.id, { approved: true })}
        >
          👍 Yes
        </button>
        <button
          type="button"
          class="secondary"
          onclick={() => room.answer(message.question.id, { approved: false })}
        >
          👎 No
        </button>
      {/if}
    </div>
  {:else if message.question}
    <p class="awaiting">
      {message.question.adminOnly ? 'Waiting for an admin…' : 'Waiting for the requester…'}
    </p>
  {/if}
</article>

<style>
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

  header {
    display: flex;
    gap: 0.4rem;
    align-items: baseline;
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

  .picker-anchor {
    position: relative;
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
