<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import { fetchBoard, fetchFriends, type Board, type BoardPeriod, type BoardRow } from '$lib/api/scores';
	import { GAMES } from '$lib/utils/games';
	import NicknamePicker from '$lib/components/score/NicknamePicker.svelte';
	import BoardList from '$lib/components/score/BoardList.svelte';
	import PlayerCard from '$lib/components/score/PlayerCard.svelte';

	const SHORT = 10;
	const PERIODS: BoardPeriod[] = ['week', 'all'];

	let period: BoardPeriod = 'week';
	let friends: BoardRow[] | null = null;
	let board: Board | null = null;
	let failed = false;
	let showAll = false;
	let seq = 0;

	$: L = $locale;
	$: me = $player?.player;
	$: myId = me?.id ?? '';
	$: rows = board ? (showAll ? board.rows : board.rows.slice(0, SHORT)) : [];
	$: mine = board?.me && !rows.some((r) => r.id === board?.me?.id) ? board.me : null;
	$: daysLeft = board ? Math.max(1, Math.ceil((Date.parse(board.resetsAt) - Date.now()) / 86_400_000)) : 0;

	async function load(p: BoardPeriod, id: string) {
		const n = ++seq;
		failed = false;
		try {
			const b = await fetchBoard(p, '', id);
			if (n === seq) board = b;
		} catch {
			if (n === seq) failed = true;
		}
	}

	async function loadFriends(token: string | undefined) {
		if (!token) {
			friends = null;
			return;
		}
		try {
			friends = await fetchFriends(token);
		} catch {
			// The rest of the page still works.
		}
	}

	let mounted = false;
	onMount(() => {
		mounted = true;
		player.refresh().catch(() => {
			// Offline: keep showing the last known numbers.
		});
	});

	// The name is here so that a rename shows up in the list too.
	$: if (mounted) void (me?.name, load(period, myId));

	$: if (mounted) loadFriends($player?.token);
</script>

<svelte:head>
	<title>{t('scoreboard.title', undefined, L)} - Flagged It</title>
	<meta name="description" content={t('scoreboard.description', undefined, L)} />
</svelte:head>

<div class="min-h-screen p-4 md:p-8">
	<div class="max-w-2xl mx-auto">
		<header class="text-center mb-6">
			<h1 class="text-4xl md:text-5xl font-bold mb-2">
				<span aria-hidden="true">🏆</span>
				<span class="gradient-text">{t('scoreboard.title', undefined, L)}</span>
			</h1>
			<p class="text-lg text-text-muted">{t('scoreboard.description', undefined, L)}</p>
		</header>

		{#if me}
			<PlayerCard {me} />
		{:else}
			<section class="card-game mb-6">
				<h2 class="text-2xl font-bold text-sandy-light mt-0 mb-2">{t('scoreboard.join', undefined, L)}</h2>
				<NicknamePicker />
			</section>
		{/if}

		{#if me && friends}
			<section class="card-game mb-6" data-testid="friends">
				<h2 class="text-xl font-bold text-sandy-light mt-0 mb-3">{t('scoreboard.friends.title', undefined, L)}</h2>
				{#if friends.length > 1}
					<BoardList rows={friends.slice(0, SHORT)} mine={friends.slice(SHORT).find((r) => r.id === myId)} {myId} />
				{:else}
					<p class="text-text-muted mb-4">{t('scoreboard.friends.empty', undefined, L)}</p>
					<a href="/daily" class="btn-primary inline-block px-8 py-3 font-bold no-underline">⚡ {t('daily.title', undefined, L)}</a>
				{/if}
			</section>
		{/if}

		<section class="card-game" aria-busy={!board && !failed}>
			<h2 class="text-xl font-bold text-sandy-light mt-0 mb-3">{t('scoreboard.everyone', undefined, L)}</h2>
			<div class="grid grid-cols-2 gap-2 mb-3" role="group" aria-label={t('scoreboard.period', undefined, L)}>
				{#each PERIODS as p}
					<button
						type="button"
						class="px-3 py-3 rounded-lg border-2 font-semibold transition-colors {period === p
							? 'bg-primary/30 border-primary text-sandy-light'
							: 'bg-white/10 border-white/20 text-text-muted'}"
						aria-pressed={period === p}
						on:click={() => (period = p)}
					>
						{t(p === 'week' ? 'scoreboard.week' : 'scoreboard.all_time', undefined, L)}
					</button>
				{/each}
			</div>

			{#if failed}
				<div class="text-center py-8">
					<p class="text-sandy-light mb-4">{t('score.error.network', undefined, L)}</p>
					<button type="button" class="btn-secondary px-6 py-3" on:click={() => load(period, myId)}>
						{t('score.retry', undefined, L)}
					</button>
				</div>
			{:else if !board}
				{#each Array(5) as _}
					<div class="h-14 mb-2 rounded-xl bg-white/10 animate-pulse"></div>
				{/each}
			{:else if board.rows.length === 0}
				<div class="text-center py-8">
					<div class="text-5xl mb-3" aria-hidden="true">🏁</div>
					<p class="text-xl font-semibold text-sandy-light mb-4">{t('scoreboard.empty', undefined, L)}</p>
					<a href="/daily" class="btn-primary inline-block px-8 py-3 no-underline">
						{t('scoreboard.play', undefined, L)}
					</a>
				</div>
			{:else}
				<BoardList {rows} {mine} {myId} />
				{#if board.rows.length > SHORT}
					<button type="button" class="block mx-auto px-4 py-3 text-accent font-semibold underline" on:click={() => (showAll = !showAll)}>
						{t(showAll ? 'scoreboard.show_less' : 'scoreboard.show_more', undefined, L)}
					</button>
				{/if}
			{/if}
			{#if period === 'week' && board}
				<p class="text-center text-sm text-text-muted mt-4 mb-0">⏳ {t('scoreboard.resets', { Days: daysLeft }, L)}</p>
			{/if}
		</section>

		<details class="card-game mt-6">
			<summary class="cursor-pointer text-lg font-semibold text-sandy-light py-1">💡 {t('scoreboard.how.title', undefined, L)}</summary>
			<p class="mt-4 mb-0 text-sandy-light">🔥 {t('scoreboard.how.combo', undefined, L)}</p>
			<ul class="list-none p-0 mt-4 mb-0">
				{#each GAMES as g (g.id)}
					<li class="flex gap-3 py-3 border-t border-white/10">
						<span class="text-2xl leading-none" aria-hidden="true">{g.icon}</span>
						<span>
							<a href={g.route} class="font-semibold text-sandy-light underline">{t(g.title, undefined, L)}</a><br />
							<span class="text-text-muted">{t(g.howKey, undefined, L)}</span>
						</span>
					</li>
				{/each}
			</ul>
		</details>
	</div>
</div>
