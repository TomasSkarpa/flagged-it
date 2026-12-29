// Players, points and the leaderboard. We never send points: the server works
// them out from the finished game.
import { getApiUrl } from './config';

export type GameId =
	| 'flag'
	| 'flag-color'
	| 'shape'
	| 'capital'
	| 'higher-lower'
	| 'hangman'
	| 'worldle'
	| 'facts'
	| 'party'
	| 'daily';

export type BoardPeriod = 'week' | 'all';

export interface Nick {
	name: string;
	avatar: string;
}

export interface Player extends Nick {
	id: string;
	points: number;
	weekPoints: number;
	weekRank: number; // 0 = no points this week
	toNext: number;
	streak: number;
	playedDay: boolean;
	plays: number;
	games: Partial<Record<GameId, { points: number; plays: number; best: number }>>;
	badges: string[];
	weekDays?: number[]; // points by day, Monday first
	friends?: number;
}

export interface BoardRow extends Nick {
	rank: number;
	id: string;
	points: number;
}

export interface Board {
	period: BoardPeriod;
	game: string;
	rows: BoardRow[];
	me: BoardRow | null;
	players: number;
	resetsAt: string;
}

/** Which finished game to save: a solo session, or a seat in a party room. */
export type FinishedGame =
	| { game: Exclude<GameId, 'party' | 'daily'>; sessionId: string }
	| { game: 'party' | 'daily'; code: string; seat: string };

export interface ClaimResult {
	points: number;
	perfect: boolean;
	saved: boolean;
	alreadySaved?: boolean;
	newBest?: boolean;
	newBadges?: string[];
	player?: Player;
}

/** `code` is a short reason from the server, or "network". */
export class ScoresError extends Error {
	constructor(public code: string) {
		super(code);
	}
}

export async function request<T>(path: string, body?: unknown): Promise<T> {
	let res: Response;
	try {
		res = await fetch(
			getApiUrl(path),
			body === undefined
				? undefined
				: { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }
		);
	} catch {
		throw new ScoresError('network');
	}
	if (!res.ok) {
		const reply = await res.json().catch(() => ({}));
		throw new ScoresError(typeof reply.error === 'string' ? reply.error : 'network');
	}
	return res.json();
}

export const suggestNicks = () => request<{ names: Nick[] }>('/player/suggest').then((r) => r.names);
export const createPlayer = (name: string) => request<{ token: string; player: Player }>('/player', { name });
export const fetchPlayer = (token: string) => request<Player>('/player/me', { token });
export const renamePlayer = (token: string, name: string) => request<Player>('/player/rename', { token, name });
export const deletePlayer = (token: string) => request<{ ok: boolean }>('/player/delete', { token });
export const claimPoints = (game: FinishedGame, token: string) =>
	request<ClaimResult>('/scores/claim', { ...game, token });

/** A score to beat in one game: a friend's, another player's or your own best. */
export interface Target extends Nick {
	kind: 'friend' | 'player' | 'self';
	points: number;
}

/** Scores to beat, lowest first. */
export const fetchTargets = (token: string, game: GameId) =>
	request<{ targets: Target[] }>('/scores/targets', { token, game }).then((r) => r.targets);
export const fetchFriends = (token: string) =>
	request<{ rows: BoardRow[] }>('/player/friends', { token }).then((r) => r.rows);

export function fetchBoard(period: BoardPeriod, game: GameId | '', me = ''): Promise<Board> {
	return request<Board>(`/leaderboard?${new URLSearchParams({ period, game, me })}`);
}
