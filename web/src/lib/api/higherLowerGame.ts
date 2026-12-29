import { getApiUrl, API_ENDPOINTS } from './config';
import { get } from 'svelte/store';
import { locale } from '../stores/locale';

// Helper to get current locale
function getCurrentLocale(): string {
	if (typeof window === 'undefined') return 'en';
	return get(locale) || 'en';
}

export type HigherLowerCategory = 'population' | 'area';

export interface HigherLowerItem {
	name: string;
	value: number;
	cca2?: string;
	imageUrl?: string;
}

export interface HigherLowerComparison {
	left: HigherLowerItem;
	/** The server leaves out `value` until the player answers (see HigherLowerAnswerResponse.rightValue). */
	right: Omit<HigherLowerItem, 'value'> & { value?: number };
	category: HigherLowerCategory;
	valueLabel: string;
}

export interface HigherLowerStartResponse {
	sessionId: string;
	comparison: HigherLowerComparison;
	score: number;
	highScore: number;
}

export interface HigherLowerAnswerResponse {
	correct: boolean;
	leftValue: number;
	rightValue: number;
	score: number;
	highScore: number;
	gameOver: boolean;
	nextComparison?: HigherLowerComparison;
}

export async function startHigherLowerGame(
	category: HigherLowerCategory = 'population',
	opts?: { roundCount?: number }
): Promise<HigherLowerStartResponse> {
	const currentLocale = getCurrentLocale();
	const body: { category: HigherLowerCategory; locale: string; roundCount?: number } = {
		category,
		locale: currentLocale,
	};
	if (opts?.roundCount != null && opts.roundCount > 0) {
		body.roundCount = opts.roundCount;
	}
	const response = await fetch(getApiUrl(API_ENDPOINTS.HIGHER_LOWER_START), {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body),
	});
	if (!response.ok) {
		throw new Error('Failed to start game');
	}
	return response.json();
}

export async function submitHigherLowerAnswer(
	sessionId: string,
	answer: 'higher' | 'lower',
	/** The country being judged, so a repeated request isn't taken for the next one. */
	right?: string
): Promise<HigherLowerAnswerResponse> {
	const currentLocale = getCurrentLocale();
	const response = await fetch(getApiUrl(API_ENDPOINTS.HIGHER_LOWER_ANSWER), {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ sessionId, answer, right, locale: currentLocale }),
	});
	if (!response.ok) {
		throw new Error('Failed to submit answer');
	}
	return response.json();
}
