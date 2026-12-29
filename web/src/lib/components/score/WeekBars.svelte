<script lang="ts">
	// Points for every day of this week, Monday first.
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';

	export let days: number[];

	$: L = $locale;
	$: max = Math.max(1, ...days);
	const today = (new Date().getUTCDay() + 6) % 7;

	function dayName(i: number, loc: string, weekday: 'short' | 'long'): string {
		// 5 January 1970 was a Monday.
		return new Intl.DateTimeFormat(loc, { weekday, timeZone: 'UTC' }).format(new Date(Date.UTC(1970, 0, 5 + i)));
	}
</script>

<ul class="grid grid-cols-7 gap-2 list-none p-0 m-0" data-testid="week">
	{#each days as n, i}
		<li class="text-center min-w-0" title="{dayName(i, L, 'long')}: {n}">
			<div class="h-24 flex flex-col justify-end items-center">
				{#if n > 0}<span class="text-sm font-semibold text-sandy-light stat-number leading-tight">{n}</span>{/if}
				<div class="w-full max-w-[1.5rem] rounded-t bg-warning" style="height: {n ? Math.max(4, (n / max) * 72) : 0}px"></div>
			</div>
			<div class="border-t border-white/20 pt-1 text-xs truncate {i === today ? 'font-bold text-sandy-light' : 'text-text-muted'}">
				{dayName(i, L, 'short')}
				<span class="sr-only">{n} {t('score.points', undefined, L)}</span>
			</div>
		</li>
	{/each}
</ul>
