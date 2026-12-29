<script lang="ts">
	// Points while you play: what this game is worth, the combo, and a score to beat.
	import { onDestroy, onMount } from 'svelte';
	import { fly } from 'svelte/transition';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import { fetchTargets, type GameId, type Target } from '$lib/api/scores';

	export let game: GameId;
	export let points: number;
	/** Right answers in a row, in games with combos. */
	export let run = 0;

	let targets: Target[] = [];
	let passed: Target | null = null; // the last one left behind
	let celebrate = false;
	let timer: ReturnType<typeof setTimeout>;
	let before = points;
	let gained = 0;
	let pop = 0;

	$: L = $locale;
	$: if (points !== before) {
		gained = points - before;
		before = points;
		if (gained > 0) pop++;
		overtake();
	}
	$: next = targets.find((x) => x.points >= points);
	$: party = passed && (celebrate || !next) ? passed : null;
	$: text = party ? passedText(party, L) : next ? chaseText(next, points, L) : '';

	/** Everybody with fewer points is behind; say it about the best of them for a moment. */
	function overtake() {
		const behind = targets.filter((x) => x.points < points).pop() ?? null;
		if (behind && behind !== passed) {
			celebrate = true;
			clearTimeout(timer);
			timer = setTimeout(() => (celebrate = false), 2500);
		}
		passed = behind;
	}

	const passedText = (x: Target, loc: string) =>
		t(x.kind === 'self' ? 'target.self_passed' : 'target.passed', { Name: x.name }, loc);

	function chaseText(x: Target, now: number, loc: string): string {
		const self = x.kind === 'self';
		if (x.points === now) return t(self ? 'target.self_draw' : 'daily.draw', { Name: x.name }, loc);
		return t(self ? 'target.self' : 'target.to_go', { Name: x.name, Points: x.points, ToGo: x.points - now }, loc);
	}

	onMount(async () => {
		try {
			targets = await fetchTargets($player?.token ?? '', game);
		} catch {
			// The game is fine without somebody to beat.
		}
	});
	onDestroy(() => clearTimeout(timer));
</script>

<div class="flex items-center gap-x-4 gap-y-1 flex-wrap mt-3 min-h-[2rem]" data-testid="chase">
	<span class="relative font-bold text-xl text-sandy-light stat-number whitespace-nowrap">
		<span aria-hidden="true">⭐</span>
		{points}
		<span class="sr-only">{t('score.points', undefined, L)}</span>
		{#key pop}
			{#if pop > 0}
				<span class="gain" aria-hidden="true">+{gained}</span>
			{/if}
		{/key}
	</span>
	{#if run >= 2}
		<span class="px-3 py-0.5 rounded-full bg-warning/20 border border-warning/60 font-bold text-sandy-light whitespace-nowrap" in:fly={{ y: 8, duration: 200 }} data-testid="combo">
			🔥 {t('combo.label', { Count: run }, L)}
		</span>
	{/if}
	{#if text}
		<span class="text-sm md:text-base leading-tight {party ? 'font-bold text-success' : 'text-text-muted'}" aria-live="polite" data-testid="target">
			<span aria-hidden="true">{party ? '🎉' : next?.avatar}</span>
			{text}
		</span>
	{/if}
</div>

<style>
	.gain {
		position: absolute;
		inset-inline-start: 1.75rem;
		bottom: 90%;
		z-index: 10;
		font-size: 1rem;
		color: var(--color-success);
		pointer-events: none;
		animation: gain 1.2s ease-out forwards;
	}
	@keyframes gain {
		0% { opacity: 0; transform: translateY(0.5rem); }
		20% { opacity: 1; }
		100% { opacity: 0; transform: translateY(-0.75rem); }
	}
	@media (prefers-reduced-motion: reduce) {
		.gain { animation: none; opacity: 0; }
	}
</style>
