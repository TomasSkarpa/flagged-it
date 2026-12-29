<script lang="ts">
	// The player's own card on top of the leaderboard.
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import type { Player } from '$lib/api/scores';
	import { BADGES } from '$lib/utils/games';
	import WeekBars from './WeekBars.svelte';
	import NicknamePicker from './NicknamePicker.svelte';

	export let me: Player;

	let renaming = false;
	let removing = false;
	let failed = false;
	let picked = '';

	$: L = $locale;
	$: earned = BADGES.filter((b) => me.badges.includes(b.id)).length;

	async function remove() {
		failed = false;
		try {
			await player.remove();
		} catch {
			failed = true;
		}
	}
</script>

<section class="card-game mb-6" data-testid="player-card">
	<div class="flex items-center gap-3 mb-4">
		<span class="text-5xl leading-none" aria-hidden="true">{me.avatar}</span>
		<h2 class="text-2xl font-bold text-sandy-light m-0 leading-tight min-w-0 flex-1" dir="ltr">{me.name}</h2>
		<button
			type="button"
			class="btn-icon w-11 h-11 flex-shrink-0"
			aria-label={t('score.nick.change', undefined, L)}
			title={t('score.nick.change', undefined, L)}
			aria-expanded={renaming}
			on:click={() => (renaming = !renaming)}>✏️</button
		>
	</div>

	{#if renaming}
		<div class="mb-5 p-4 rounded-xl bg-white/5 border border-white/10">
			<NicknamePicker rename on:done={() => (renaming = false)} />
			<div class="mt-4 pt-4 border-t border-white/10">
				{#if removing}
					<p class="text-sandy-light mb-3">{t('score.delete.confirm', undefined, L)}</p>
					<div class="flex flex-wrap gap-2">
						<button type="button" class="px-4 py-2 rounded-lg bg-error text-white font-semibold" on:click={remove}>
							{t('score.delete.yes', undefined, L)}
						</button>
						<button type="button" class="btn-secondary px-4 py-2" on:click={() => (removing = false)}>
							{t('score.delete.no', undefined, L)}
						</button>
					</div>
					{#if failed}<p class="text-error font-semibold mt-2" role="alert">{t('score.error.network', undefined, L)}</p>{/if}
				{:else}
					<button type="button" class="py-2 text-sm text-text-muted underline" on:click={() => (removing = true)}>
						{t('score.delete', undefined, L)}
					</button>
				{/if}
			</div>
		</div>
	{/if}

	<dl class="grid grid-cols-3 gap-2 text-center m-0">
		<div class="rounded-xl bg-white/5 p-3">
			<dd class="text-2xl md:text-3xl font-bold text-sandy-light m-0">{me.weekRank ? `${me.weekRank}.` : '–'}</dd>
			<dt class="text-sm text-text-muted leading-tight">{t('score.stat.rank', undefined, L)}</dt>
		</div>
		<div class="rounded-xl bg-white/5 p-3">
			<dd class="text-2xl md:text-3xl font-bold text-sandy-light m-0">{me.weekPoints}</dd>
			<dt class="text-sm text-text-muted leading-tight">{t('score.stat.week_points', undefined, L)}</dt>
		</div>
		<div class="rounded-xl bg-white/5 p-3">
			<dd class="text-2xl md:text-3xl font-bold text-sandy-light m-0">🔥 {me.streak}</dd>
			<dt class="text-sm text-text-muted leading-tight">{t('score.stat.streak', undefined, L)}</dt>
		</div>
	</dl>

	<p class="text-center text-sandy-light font-semibold mt-4 mb-0">
		{#if me.weekPoints === 0}
			{t('score.start_week', undefined, L)}
		{:else if me.toNext > 0}
			{t('score.to_next', { Points: me.toNext }, L)}
		{:else}
			👑 {t('score.leading', undefined, L)}
		{/if}
	</p>

	{#if me.weekPoints > 0 && me.weekDays}
		<div class="mt-5 pt-4 border-t border-white/10">
			<h3 class="text-base font-semibold text-sandy-light mt-0 mb-2">{t('scoreboard.week.title', undefined, L)}</h3>
			<WeekBars days={me.weekDays} />
		</div>
	{/if}

	<div class="mt-5 pt-4 border-t border-white/10">
		<h3 class="text-base font-semibold text-sandy-light mt-0 mb-3">
			{t('score.badges', undefined, L)} {earned}/{BADGES.length}
		</h3>
		<ul class="grid grid-cols-4 sm:grid-cols-8 gap-2 list-none p-0 m-0">
			{#each BADGES as b (b.id)}
				{@const has = me.badges.includes(b.id)}
				<li>
					<button
						type="button"
						class="w-full aspect-square rounded-xl text-3xl leading-none border-2 {picked === b.id ? 'border-accent' : 'border-transparent'} {has ? 'bg-warning/20' : 'bg-white/5'}"
						aria-label="{t(`badge.${b.id}`, undefined, L)}: {t(`badge.${b.id}.how`, undefined, L)}"
						aria-pressed={picked === b.id}
						on:click={() => (picked = picked === b.id ? '' : b.id)}
					>
						<span class={has ? '' : 'grayscale opacity-30'} aria-hidden="true">{b.icon}</span>
					</button>
				</li>
			{/each}
		</ul>
		<p class="text-center text-text-muted mt-3 mb-0 min-h-[1.75rem]">
			{#if picked}
				<strong class="text-sandy-light">{t(`badge.${picked}`, undefined, L)}</strong> – {t(`badge.${picked}.how`, undefined, L)}
			{:else}
				{t('score.badges.hint', undefined, L)}
			{/if}
		</p>
	</div>
</section>
