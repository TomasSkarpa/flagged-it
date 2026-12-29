import { get, writable } from 'svelte/store';
import {
	claimPoints,
	createPlayer,
	deletePlayer,
	fetchPlayer,
	renamePlayer,
	ScoresError,
	type ClaimResult,
	type FinishedGame,
	type Player
} from '$lib/api/scores';

// The player is this browser: a secret token in localStorage, no account.
const KEY = 'player';

interface Saved {
	token: string;
	player: Player;
}

function load(): Saved | null {
	if (typeof window === 'undefined') return null;
	try {
		const s = JSON.parse(localStorage.getItem(KEY) ?? 'null');
		return s?.token && s?.player?.id ? s : null;
	} catch {
		return null;
	}
}

function createPlayerStore() {
	const store = writable<Saved | null>(load());

	function save(s: Saved | null) {
		try {
			if (s) localStorage.setItem(KEY, JSON.stringify(s));
			else localStorage.removeItem(KEY);
		} catch {
			// Private mode: the player lasts until the tab is closed.
		}
		store.set(s);
	}

	// Picked or changed in another tab.
	if (typeof window !== 'undefined') {
		window.addEventListener('storage', (e) => {
			if (e.key === KEY || e.key === null) store.set(load());
		});
	}

	const token = () => get(store)?.token ?? '';

	/** Runs a call as the player. If the server no longer knows them, forget them here too. */
	async function asPlayer<T>(fn: (token: string) => Promise<T>): Promise<T> {
		try {
			return await fn(token());
		} catch (e) {
			if (e instanceof ScoresError && e.code === 'no_player') save(null);
			throw e;
		}
	}

	const update = (player: Player) => save({ token: token(), player });

	return {
		subscribe: store.subscribe,
		async create(name: string) {
			save(await createPlayer(name));
		},
		async refresh() {
			if (token()) update(await asPlayer(fetchPlayer));
		},
		async rename(name: string) {
			update(await asPlayer((t) => renamePlayer(t, name)));
		},
		async remove() {
			await asPlayer(deletePlayer);
			save(null);
		},
		/** Saves a finished game. Without a player it only returns what the game is worth. */
		async claim(game: FinishedGame): Promise<ClaimResult> {
			const result = await asPlayer((t) => claimPoints(game, t));
			if (result.player) update(result.player);
			return result;
		}
	};
}

export const player = createPlayerStore();
