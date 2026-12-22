<script lang="ts">
	import { FileTree } from '@pierre/trees';
	import SearchIcon from '@lucide/svelte/icons/search';
	import XIcon from '@lucide/svelte/icons/x';

	interface Props {
		paths: string[];
		onSelectFile: (path: string) => void;
	}

	let { paths, onSelectFile }: Props = $props();
	let container = $state<HTMLDivElement | null>(null);
	let query = $state('');

	let filteredPaths = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return paths;
		return paths.filter((p) => p.toLowerCase().includes(q));
	});

	$effect(() => {
		const el = container;
		const currentPaths = [...filteredPaths];
		if (!el) return;

		el.innerHTML = '';
		if (currentPaths.length === 0) return;

		const isSearching = query.trim().length > 0;
		const tree = new FileTree({
			paths: currentPaths,
			search: false,
			flattenEmptyDirectories: true,
			initialExpansion: isSearching ? 'open' : 'closed',
			onSelectionChange: (selected) => {
				const first = selected[0];
				if (first && !first.endsWith('/')) {
					onSelectFile(first);
				}
			}
		});
		tree.render({ containerWrapper: el });

		return () => {
			tree.cleanUp();
		};
	});
</script>

<div class="flex h-full flex-col bg-background">
	<div class="flex h-10 shrink-0 items-center gap-2 border-b border-border px-3">
		<SearchIcon class="size-3.5 shrink-0 text-muted-foreground" />
		<input
			type="text"
			bind:value={query}
			placeholder="Filter files..."
			aria-label="Filter files"
			class="h-full w-full bg-transparent text-xs text-foreground placeholder:text-muted-foreground focus:outline-none"
		/>
		{#if query}
			<button
				type="button"
				onclick={() => (query = '')}
				class="inline-flex size-4 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground"
				aria-label="Clear filter"
			>
				<XIcon class="size-3" />
			</button>
		{/if}
	</div>

	<div class="relative min-h-0 flex-1">
		{#if filteredPaths.length === 0}
			<div class="px-3 py-6 text-center text-xs text-muted-foreground">No matching files</div>
		{/if}
		<div
			bind:this={container}
			class={['pierre-tree-host h-full w-full overflow-hidden py-1', filteredPaths.length === 0 && 'hidden']}
		></div>
	</div>
</div>
