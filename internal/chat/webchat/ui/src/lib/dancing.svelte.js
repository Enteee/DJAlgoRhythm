// Who the person holding this phone dances with: the people the big screen's
// constellation joins them to with a line (partnersOf, taste.js). One shared
// derivation, so the row above the composer and every message read the same
// answer without each working it out again.
import { room } from './room.svelte.js';
import { partnersOf } from './taste.js';

class Dancing {
  /** Partner user IDs, strongest line first. */
  ids = $derived(
    partnersOf(room.taste, room.self?.id ?? '', new Set(room.presence.map((user) => user.id))),
  );

  /** The partners as people, in the same order, for chips. */
  people = $derived.by(() => {
    const byId = new Map(room.presence.map((user) => [user.id, user]));
    return this.ids.map((id) => byId.get(id)).filter(Boolean);
  });

  /** @param {string} userId */
  with(userId) {
    return this.ids.includes(userId);
  }
}

export const dancing = new Dancing();
