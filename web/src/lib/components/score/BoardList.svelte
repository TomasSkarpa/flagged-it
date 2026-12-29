<script lang="ts">
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import type { BoardRow } from '$lib/api/scores';

	export let rows: BoardRow[];
	export let myId: string;
	/** The player's own row when it is further down. */
	export let mine: BoardRow | null | undefined = null;

	$: L = $locale;

	const medal = (r: BoardRow) => (r.points > 0 && ['🥇', '🥈', '🥉'][r.rank - 1]) || `${r.rank}.`;
</script>

<ol class="list-none p-0 m-0" data-testid="board">
	{#each mine ? [...rows, mine] : rows as r (r.id)}
		{#if r === mine}
			<li class="text-center text-text-muted leading-none pb-2" aria-hidden="true">⋯</li>
		{/if}
		<li
			class="flex items-center gap-3 px-3 py-3 mb-2 rounded-xl border-2 {r.id === myId
				? 'border-warning bg-warning/20'
				: 'border-transparent bg-white/5'}"
			aria-current={r.id === myId ? 'true' : undefined}
		>
			<span class="w-10 text-center font-bold text-sandy-light flex-shrink-0 {r.rank <= 3 && r.points > 0 ? 'text-2xl leading-none' : ''}">{medal(r)}</span>
			<span class="text-2xl leading-none" aria-hidden="true">{r.avatar}</span>
			<span class="flex-1 min-w-0 font-semibold text-sandy-light leading-tight">
				<bdi>{r.name}</bdi>
				{#if r.id === myId}<span class="text-sm font-normal">({t('scoreboard.you', undefined, L)})</span>{/if}
			</span>
			<span class="font-bold text-sandy-light">{r.points.toLocaleString(L)}</span>
		</li>
	{/each}
</ol>
