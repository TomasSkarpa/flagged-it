import type { GameId } from '$lib/api/scores';

/** Icon, title key and page of every game that earns points, in display order. */
export const GAMES: { id: GameId; icon: string; title: string; route: string; howKey: string }[] = [
	{ id: 'daily', icon: '⚡', title: 'daily.title', route: '/daily', howKey: 'scoreboard.how.daily' },
	{ id: 'flag', icon: '🚩', title: 'game.flag.title', route: '/flag-game', howKey: 'scoreboard.how.choice' },
	{ id: 'shape', icon: '🗺️', title: 'game.shape.title', route: '/shape-game', howKey: 'scoreboard.how.choice' },
	{ id: 'capital', icon: '🏛️', title: 'home.game.capital.title', route: '/capital-game', howKey: 'scoreboard.how.choice' },
	{ id: 'flag-color', icon: '🎨', title: 'game.flag_color.title', route: '/flag-color-game', howKey: 'scoreboard.how.flag_color' },
	{ id: 'higher-lower', icon: '↕️', title: 'game.higher_lower.title', route: '/higher-lower', howKey: 'scoreboard.how.higher_lower' },
	{ id: 'hangman', icon: '🎯', title: 'game.hangman.title', route: '/hangman-game', howKey: 'scoreboard.how.rounds' },
	{ id: 'facts', icon: '📚', title: 'game.facts.title', route: '/facts-game', howKey: 'scoreboard.how.rounds' },
	{ id: 'worldle', icon: '🌍', title: 'game.guessing.title', route: '/worldle-game', howKey: 'scoreboard.how.worldle' },
	{ id: 'party', icon: '👥', title: 'home.game.party.title', route: '/party', howKey: 'scoreboard.how.party' }
];

/** Points for a finished country in hangman and facts, and for a right answer in higher or lower. */
export const POINTS_ROUND = 20;
export const POINTS_HIGHER_LOWER = 10;
export const POINTS_HIGHER_LOWER_MAX = 200;

/** The flag color score turned into points, the same way the server does it. */
export function flagColorPoints(score: number, max: number, hard: boolean): number {
	const p = Math.floor((score * 100) / max);
	return hard ? Math.floor((p * 3) / 2) : p;
}

/** Badges in display order. The ids come from the server. */
export const BADGES: { id: string; icon: string }[] = [
	{ id: 'first_game', icon: '👋' },
	{ id: 'perfect', icon: '💯' },
	{ id: 'explorer', icon: '🧭' },
	{ id: 'friends', icon: '🤝' },
	{ id: 'streak_3', icon: '🔥' },
	{ id: 'streak_7', icon: '🚀' },
	{ id: 'points_500', icon: '⭐' },
	{ id: 'points_2000', icon: '👑' }
];

export const badgeIcon = (id: string) => BADGES.find((b) => b.id === id)?.icon ?? '🏅';

/** Short, localized number: 10.7M, 10,7 mil. */
export function compactNumber(n: number, locale: string): string {
	try {
		return new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 }).format(n);
	} catch {
		return String(n);
	}
}
