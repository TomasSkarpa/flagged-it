<script lang="ts">
	import type { Mark } from '$lib/api/daily';

	export let marks: Mark[];
	export let big = false;

	const colors: Record<Mark, string> = { right: 'bg-success', close: 'bg-warning', wrong: 'bg-error' };
	const signs: Record<Mark, string> = { right: '✓', close: '~', wrong: '✕' };
</script>

<span class="inline-flex {big ? 'gap-1.5 min-[360px]:gap-2' : 'gap-1'}" dir="ltr" aria-hidden="true" data-testid="marks">
	{#each marks as m}
		<span class="{colors[m]} text-white font-bold inline-flex items-center justify-center leading-none {big ? 'w-9 h-9 min-[360px]:w-11 min-[360px]:h-11 rounded-xl text-xl' : 'w-4 h-4 rounded text-[0.65rem]'}">{signs[m]}</span>
	{/each}
</span>
