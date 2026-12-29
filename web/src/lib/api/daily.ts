// The daily challenge: one short quiz a day, the same for everybody. Rounds are
// played through the party API; this is the way in and the results.
import { request, type Nick } from './scores';
import type { PartySeat } from './party';

export type Mark = 'right' | 'close' | 'wrong';

export interface DailyRow extends Nick {
	rank: number;
	id: string; // empty for guests
	score: number;
	marks: Mark[];
	isYou: boolean;
}

export interface DailyResult {
	rounds: number;
	players: number;
	started: boolean;
	you: DailyRow | null;
	rival: (Nick & { score: number }) | null;
	friends: DailyRow[];
	top: DailyRow[];
}

export interface Daily {
	code: string;
	endsAt: string;
	result: DailyResult;
	/** The friend whose link was opened. */
	invite?: Nick & { score: number };
}

const SEAT_KEY = 'daily-seat';

/** The seat is this browser's secret for today; the server ignores an old one. */
export function loadDailySeat(): string {
	try {
		return localStorage.getItem(SEAT_KEY) ?? '';
	} catch {
		return '';
	}
}

function saveDailySeat(seat: string) {
	try {
		localStorage.setItem(SEAT_KEY, seat);
	} catch {
		// Private mode: the seat lasts until the page is closed.
	}
}

/** `code` asks for the challenge just played, which at midnight is yesterday's. */
export const fetchDaily = (token: string, seat: string, vs = '', code = '') =>
	request<Daily>('/daily', { token, seat, vs, code });

export async function joinDaily(token: string, seat: string, vs: string, locale: string): Promise<PartySeat> {
	const joined = await request<PartySeat>(`/daily/join?locale=${encodeURIComponent(locale)}`, { token, seat, vs });
	saveDailySeat(joined.token);
	return joined;
}
