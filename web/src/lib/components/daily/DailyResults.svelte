<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import { triggerConfetti } from '$lib/utils/confetti';
	import type { Daily, DailyRow, Mark } from '$lib/api/daily';
	import GamePoints from '$lib/components/score/GamePoints.svelte';
	import DailyMarks from './DailyMarks.svelte';

	export let daily: Daily;
	export let you: DailyRow;
	export let seat: string;
	/** The player has just finished, not come back to look. */
	export let fresh = false;
	export let onSaved: () => void;

	const SQUARES: Record<Mark, string> = { right: '🟩', close: '🟨', wrong: '🟥' };

	let points: GamePoints | undefined;
	let copied = false;
	let now = Date.now();
	let clock: ReturnType<typeof setInterval>;

	$: L = $locale;
	$: r = daily.result;
	$: rival = r.rival;
	$: won = !!rival && you.score > rival.score;
	$: withFriends = r.friends.length > 1;
	$: rows = withFriends ? r.friends : r.top;
	$: minutes = Math.max(0, Math.ceil((Date.parse(daily.endsAt) - now) / 60_000));
	$: left = [unit(Math.floor(minutes / 60), 'hour', L), unit(minutes % 60, 'minute', L)].filter(Boolean).join(' ');

	const unit = (n: number, name: 'hour' | 'minute', loc: string) =>
		n ? new Intl.NumberFormat(loc, { style: 'unit', unit: name, unitDisplay: 'short' }).format(n) : '';

	onMount(() => {
		clock = setInterval(() => (now = Date.now()), 20_000);
		if (fresh && (won || you.marks.every((m) => m !== 'wrong'))) {
			setTimeout(() => triggerConfetti({ particleCount: 90, spread: 70, origin: { x: 0.5, y: 0.3 }, duration: 3000 }), 100);
		}
	});
	onDestroy(() => clearInterval(clock));

	async function share() {
		// The link needs a nickname behind it, so that friends find each other.
		if (!$player) await points?.saveAs(you.name);
		const id = $player?.player.id;
		const url = `${location.origin}/daily${id ? `?vs=${id}` : ''}`;
		const text = `${t('daily.share_text', { Score: you.score }, L)}\n${you.marks.map((m) => SQUARES[m]).join('')}`;
		try {
			if (navigator.share && matchMedia('(pointer: coarse)').matches) {
				await navigator.share({ text, url });
				return;
			}
			await navigator.clipboard.writeText(`${text}\n${url}`);
			copied = true;
			setTimeout(() => (copied = false), 2500);
		} catch {
			// Closed the share sheet.
		}
	}

	const medal = (rank: number) => ['🥇', '🥈', '🥉'][rank - 1] ?? `${rank}.`;
</script>

<div class="max-w-xl mx-auto text-center">
	<div class="card-game mb-6">
		<h1 class="text-2xl font-bold text-sandy-light mt-0 mb-4">⚡ {t('daily.title', undefined, L)}</h1>
		<DailyMarks marks={you.marks} big />
		<p class="text-5xl font-bold text-sandy-light stat-number mt-5 mb-1" data-testid="daily-score">⭐ {you.score}</p>
		<p class="text-text-muted mb-4">
			{r.players > 1 ? t('daily.rank', { Rank: you.rank, Players: r.players }, L) : t('daily.first', undefined, L)}
		</p>
		{#if rival}
			<p class="text-xl font-bold text-sandy-light mb-5" data-testid="versus">
				<span aria-hidden="true">{won ? '🎉' : rival.avatar}</span>
				{t(won ? 'daily.won' : you.score === rival.score ? 'daily.draw' : 'daily.lost', { Name: rival.name }, L)}
				<span class="block text-base font-normal text-text-muted stat-number" dir="ltr">{you.score} : {rival.score}</span>
			</p>
		{/if}
		<button type="button" class="btn-primary w-full sm:w-auto px-10 py-4 text-xl font-bold" on:click={share}>
			{copied ? `✓ ${t('party.copied', undefined, L)}` : `📣 ${t('daily.share', undefined, L)}`}
		</button>
	</div>

	<!-- Also when they come back: maybe the points weren't saved the first time. -->
	<GamePoints bind:this={points} finished={{ game: 'daily', code: daily.code, seat }} nick={you} quiet on:saved={onSaved} />

	{#if r.players > 1}
		<section class="card-game mb-6 text-start">
			<h2 class="text-xl font-bold text-sandy-light mt-0 mb-3">
				{t(withFriends ? 'daily.list_friends' : 'daily.list_top', undefined, L)}
			</h2>
			<ol class="list-none p-0 m-0" data-testid="daily-list">
				{#each rows as row}
					<li class="flex items-center gap-3 px-3 py-3 mb-2 rounded-xl border-2 {row.isYou ? 'border-warning bg-warning/20' : 'border-transparent bg-white/5'}">
						<span class="w-8 text-center font-bold text-sandy-light flex-shrink-0 {row.rank <= 3 ? 'text-2xl leading-none' : ''}">{medal(row.rank)}</span>
						<span class="text-2xl leading-none" aria-hidden="true">{row.avatar}</span>
						<span class="flex-1 min-w-0 font-semibold text-sandy-light leading-tight">
							<bdi>{row.name}</bdi>
							{#if row.isYou}<span class="text-sm font-normal">({t('scoreboard.you', undefined, L)})</span>{/if}
							<span class="block mt-1"><DailyMarks marks={row.marks} /></span>
						</span>
						<span class="font-bold text-sandy-light stat-number">{row.score}</span>
					</li>
				{/each}
			</ol>
		</section>
	{/if}

	<p class="text-text-muted">⏳ {t('daily.next', { Time: left }, L)}</p>
	<p><a href="/" class="inline-block py-2 font-semibold text-accent underline">🎮 {t('scoreboard.play', undefined, L)}</a></p>
</div>
