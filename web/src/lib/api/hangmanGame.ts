import { get } from 'svelte/store';
import { getApiUrl, API_ENDPOINTS } from './config';
import { locale } from '../stores/locale';

/** The server keeps the word, so it can't be read in the browser. */
export interface HangmanView {
	sessionId: string;
	/** One item per character; "_" is a hidden letter. */
	mask: string[];
	/** The word is in English letters because this keyboard can't type it. */
	english: boolean;
	letters: number;
	words: number;
	wrongGuesses: number;
	maxWrongGuesses: number;
	score: number;
	total: number;
	rounds: number;
	roundOver: boolean;
	finished: boolean;
	/** Empty until the round is over. */
	word: string;
}

export interface HangmanGuess extends HangmanView {
	repeated: boolean;
	hit: boolean;
	won: boolean;
	lost: boolean;
}

async function post<T>(endpoint: string, body: unknown): Promise<T> {
	const response = await fetch(getApiUrl(endpoint), {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body),
	});
	if (!response.ok) {
		throw new Error(`Hangman request failed: ${response.status}`);
	}
	return response.json();
}

/** `keys` are the letters on the player's keyboard. */
export const startHangman = (region: string, keys: string) =>
	post<HangmanView>(API_ENDPOINTS.HANGMAN_START, { region, keys, locale: get(locale) || 'en' });

export const guessHangman = (sessionId: string, letter: string) =>
	post<HangmanGuess>(API_ENDPOINTS.HANGMAN_GUESS, { sessionId, letter });

export const nextHangman = (sessionId: string) => post<HangmanView>(API_ENDPOINTS.HANGMAN_NEXT, { sessionId });
