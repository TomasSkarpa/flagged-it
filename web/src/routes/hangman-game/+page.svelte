<script lang="ts">
	import { GameSetupScreen, GameHeader, GameContainer, GameOverScreen } from '$lib/components/game';
	import Keyboard, { layoutLetters } from '$lib/components/ui/Keyboard.svelte';
	import type { KeyboardLayout, KeyState } from '$lib/components/ui/keyboardTypes';
	import { guessHangman, nextHangman, startHangman, type HangmanView } from '$lib/api/hangmanGame';
	import { POINTS_ROUND } from '$lib/utils/games';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { getKeyboardLayoutForLocale } from '$lib/utils/keyboardLayout';
	import { calculateCurrentRound } from '$lib/utils/gameUtils';
	import { triggerConfetti } from '$lib/utils/confetti';

	// Accents don't matter (C also uncovers Č), so A-Z is enough for these.
	const LATIN: KeyboardLayout[] = ['spanish', 'turkish', 'vietnamese', 'polish', 'czech', 'indonesian'];
	const ROUNDS = 5;

	let view: HangmanView | null = null;
	let screen: 'setup' | 'play' | 'over' = 'setup';
	let isLoading = false;
	let error: string | null = null;
	let selectedRegion = '';
	let keyStates: Record<string, KeyState> = {};
	let showFeedback = false;
	let isCorrect = false;
	let customMessage = '';
	let gameLocale = '';

	$: L = $locale;
	function layoutFor(loc: string): KeyboardLayout {
		const own = getKeyboardLayoutForLocale(loc);
		return LATIN.includes(own) ? 'english' : own;
	}
	// The words stay in the language the game started in, and so do the keys.
	$: layout = view?.english ? ('english' as KeyboardLayout) : layoutFor(gameLocale || L);

	async function start(event?: CustomEvent<{ region?: string }>) {
		if (event) selectedRegion = event.detail.region ?? '';
		gameLocale = L;
		isLoading = true;
		error = null;
		try {
			show(await startHangman(selectedRegion, layoutLetters(layoutFor(L))));
			screen = 'play';
		} catch {
			error = t('common.try_again', undefined, L);
			screen = 'setup';
		} finally {
			isLoading = false;
		}
	}

	function show(next: HangmanView) {
		view = next;
		queue = [];
		keyStates = {};
		showFeedback = false;
		customMessage = '';
	}

	// Letters typed quickly wait for their turn.
	let queue: string[] = [];

	function press(letter: string) {
		if (screen !== 'play' || showFeedback || keyStates[letter] || queue.includes(letter)) return;
		queue.push(letter);
		if (!isLoading) void playNext();
	}

	async function playNext() {
		const letter = queue[0];
		if (!view || !letter) return;
		const id = view.sessionId;
		isLoading = true;
		error = null;
		try {
			const g = await guessHangman(id, letter);
			if (view?.sessionId !== id) return; // restarted meanwhile
			view = g;
			if (!g.repeated) keyStates = { ...keyStates, [letter]: g.hit ? 'correct' : 'incorrect' };
			queue.shift();
			if (g.roundOver) endRound(g, g.won);
		} catch {
			queue = [];
			error = t('common.try_again', undefined, L);
		} finally {
			isLoading = false;
		}
		if (queue.length) void playNext();
	}

	function endRound(g: HangmanView, won: boolean) {
		queue = [];
		isCorrect = won;
		customMessage = won ? g.word : t('party.reveal.wrong', { Answer: g.word }, L);
		showFeedback = true;
		if (won) {
			triggerConfetti({ particleCount: 50, spread: 60, origin: { x: 0.5, y: 0.4 }, duration: 2500 });
		}
		setTimeout(async () => {
			if (view?.sessionId !== g.sessionId) return;
			if (g.finished) {
				showFeedback = false;
				screen = 'over';
				return;
			}
			for (let tries = 0; ; tries++) {
				try {
					return show(await nextHangman(g.sessionId));
				} catch {
					if (tries === 3) break;
					await new Promise((r) => setTimeout(r, 1500));
				}
			}
			showFeedback = false;
			error = t('common.try_again', undefined, L);
			screen = 'setup';
		}, 2500);
	}

	// A real keyboard works too.
	function handleKeydown(e: KeyboardEvent) {
		if (e.ctrlKey || e.metaKey || e.altKey || e.key.length !== 1) return;
		const keys = layoutLetters(layout);
		// Й or ئ are keys of their own; only other accents are dropped.
		const typed = e.key.toUpperCase();
		const key = keys.includes(typed) ? typed : typed.normalize('NFD')[0];
		if (keys.includes(key)) press(key);
	}
</script>

<svelte:window on:keydown={handleKeydown} />

<svelte:head>
	<title>{t('game.hangman.title', undefined, L)} - Flagged It</title>
	<meta name="description" content={t('game.hangman.description', undefined, L)} />
</svelte:head>

<div class="min-h-screen p-4 {screen === 'play' ? '' : 'md:p-8'}">
	<div class="max-w-4xl mx-auto">
		{#if screen === 'setup'}
			<GameSetupScreen
				title={t('game.hangman.title', undefined, L)}
				emoji="🎯"
				description={t('game.hangman.description', undefined, L)}
				{isLoading}
				{error}
				bind:selectedRegion
				on:start={start}
			/>
		{:else if screen === 'over' && view}
			<GameOverScreen
				finished={{ game: 'hangman', sessionId: view.sessionId }}
				score={view.score}
				totalRounds={ROUNDS}
				on:playAgain={() => (screen = 'setup')}
			/>
		{:else if view}
			<GameHeader
				score={view.score}
				total={view.total}
				currentRound={calculateCurrentRound(view.roundOver ? view.total - 1 : view.total, ROUNDS)}
				totalRounds={ROUNDS}
				game="hangman"
				points={view.score * POINTS_ROUND}
			/>

			<GameContainer question={t('game.hangman.guess_country', undefined, L)} {showFeedback} {isCorrect} {customMessage} {error}>
				<div slot="content" class="flex flex-col items-center gap-3 mb-2">
					<div class="hangman-container relative w-40 h-44 md:w-56 md:h-64 flex items-center justify-center">
						<img
							src="/assets/iconography/hangman.svg"
							alt=""
							class="hangman-image w-full h-full object-contain"
							style="opacity: {Math.max(0.1, view.wrongGuesses / view.maxWrongGuesses)};"
						/>
					</div>

					<!-- Words never break in the middle -->
					<div
						class="flex flex-wrap justify-center gap-x-6 gap-y-2 text-2xl md:text-4xl font-mono font-bold text-sandy-light"
						data-testid="word"
						aria-label={view.mask.join(' ')}
					>
						{#each view.mask.join('\u0000').split('\u0000 \u0000') as word}
							<span class="flex flex-wrap justify-center gap-1 md:gap-2">
								{#each word.split('\u0000') as c}<span class="min-w-[0.7em] text-center">{c}</span>{/each}
							</span>
						{/each}
					</div>

					<p class="text-text-muted m-0" aria-live="polite">
						{t('game.hangman.wrong_guesses', [view.wrongGuesses, view.maxWrongGuesses], L)}
					</p>
				</div>

				<div slot="answers" class="mt-2 -mx-6 sm:mx-0">
					<Keyboard {layout} {keyStates} disabled={showFeedback} on:keypress={(e) => press(e.detail.key)} />
				</div>
			</GameContainer>
		{/if}
	</div>
</div>

<style>
	.hangman-image {
		filter: drop-shadow(0 4px 8px rgba(0, 0, 0, 0.3));
		transition: opacity 0.3s ease;
	}
</style>
