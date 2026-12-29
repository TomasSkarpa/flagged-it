<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import LoadingSpinner from '$lib/components/ui/LoadingSpinner.svelte';
	import PartyRound from '$lib/components/party/PartyRound.svelte';
	import DailyResults from '$lib/components/daily/DailyResults.svelte';
	import { fetchDaily, joinDaily, loadDailySeat, type Daily } from '$lib/api/daily';
	import { ScoresError } from '$lib/api/scores';
	import { getState, sendAction, sendAnswer, type PartyView } from '$lib/api/party';

	let daily: Daily | null = null;
	let view: PartyView | null = null;
	let seat = '';
	let vs = '';
	let busy = false;
	let failed = false;
	let slow = false; // too many new players at once
	let fresh = false;
	let timer: ReturnType<typeof setTimeout>;
	let shownLocale = '';

	$: L = $locale;
	$: you = daily?.result.you ?? null;
	$: invite = daily?.invite;

	async function run(fn: () => Promise<void>) {
		if (busy) return;
		busy = true;
		failed = false;
		try {
			await fn();
		} catch (e) {
			failed = true;
			slow = e instanceof ScoresError && e.code === 'slow_down';
		} finally {
			busy = false;
		}
	}

	const load = () =>
		run(async () => {
			daily = await fetchDaily($player?.token ?? '', seat, vs, daily?.code);
		});

	async function show(v: PartyView) {
		clearTimeout(timer);
		if (v.phase === 'finished') {
			daily = await fetchDaily($player?.token ?? '', seat, vs, v.code);
			fresh = true;
			view = null;
			window.scrollTo({ top: 0 });
			return;
		}
		if (v.phase === 'question' && v.round !== view?.round) window.scrollTo({ top: 0, behavior: 'smooth' });
		view = v;
		// Time runs out on the server: ask for the answer when it does.
		if (v.phase === 'question') timer = setTimeout(sync, v.remainingMs + 400);
	}

	async function sync() {
		if (!view) return;
		// An answer is on its way, or the internet is gone for a moment.
		if (busy) timer = setTimeout(sync, 1000);
		else {
			await run(async () => show(await getState(view!.code, seat, L)));
			if (failed) timer = setTimeout(sync, 3000);
		}
	}

	/** Sends an answer or "next". If the reply got lost, the server may have moved on: ask where we are. */
	const act = (send: () => Promise<PartyView>) =>
		run(async () => {
			if (!view) return;
			const { code, phase, round } = view;
			let v: PartyView;
			try {
				v = await send();
			} catch {
				v = await getState(code, seat, L);
				if (v.phase === phase && v.round === round) v = await send();
			}
			await show(v);
		});

	const start = () =>
		run(async () => {
			const joined = await joinDaily($player?.token ?? '', seat, vs, L);
			seat = joined.token;
			shownLocale = L;
			await show(joined.view);
		});

	function answer(e: CustomEvent<{ optionId?: string; r?: number; g?: number; b?: number }>) {
		const { code, round } = view!;
		act(() => sendAnswer(code, seat, L, { round, ...e.detail }));
	}

	const next = () => act(() => sendAction(view!.code, seat, L, 'next'));

	// Country names follow the language, also in the middle of a round.
	$: if (view && !busy && L !== shownLocale) {
		shownLocale = L;
		void sync();
	}

	onMount(() => {
		vs = new URLSearchParams(location.search).get('vs') ?? '';
		seat = loadDailySeat();
		load();
	});
	onDestroy(() => clearTimeout(timer));
</script>

<svelte:head>
	<title>{t('daily.title', undefined, L)} - Flagged It</title>
	<meta name="description" content={t('daily.description', undefined, L)} />
</svelte:head>

<div class="min-h-screen p-4 md:p-8">
	<div class="max-w-4xl mx-auto">
		{#if view?.question}
			<PartyRound {view} code={view.code} token={seat} isSubmitting={busy} on:answer={answer} on:next={next} />
		{:else if daily && you}
			<DailyResults {daily} {you} {seat} {fresh} onSaved={load} />
		{:else if daily}
			<div class="card-game max-w-xl mx-auto text-center">
				{#if invite}
					<div class="text-7xl leading-none mb-4" aria-hidden="true">{invite.avatar}</div>
					<h1 class="text-3xl md:text-4xl font-bold text-sandy-light mt-0 mb-2" data-testid="invite">{t('daily.vs', { Name: invite.name }, L)}</h1>
					{#if invite.score > 0}
						<p class="text-xl font-semibold text-sandy-light mt-3 mb-4">🎯 {t('daily.vs_score', { Score: invite.score }, L)}</p>
					{/if}
				{:else}
					<div class="text-7xl leading-none mb-4" aria-hidden="true">⚡</div>
					<h1 class="text-3xl md:text-4xl font-bold text-sandy-light mt-0 mb-2">{t('daily.title', undefined, L)}</h1>
				{/if}
				<p class="text-lg text-text-muted mb-6">{t('daily.description', undefined, L)}</p>
				<button type="button" class="btn-primary w-full sm:w-auto px-14 py-4 text-xl font-bold" disabled={busy} on:click={start}>
					{t(daily.result.started ? 'daily.continue' : 'daily.start', undefined, L)}
				</button>
			</div>
		{:else if !failed}
			<div class="flex justify-center py-20"><LoadingSpinner /></div>
		{/if}
		{#if failed}
			<div class="mt-6 p-4 bg-error/20 border border-error rounded-lg max-w-md mx-auto text-center" role="alert">
				<p class="text-sandy-light font-semibold">{t(slow ? 'score.error.slow_down' : 'score.error.network', undefined, L)}</p>
				{#if !daily}
					<button type="button" class="btn-secondary px-6 py-3 mt-3" on:click={load}>{t('score.retry', undefined, L)}</button>
				{/if}
			</div>
		{/if}
	</div>
</div>
