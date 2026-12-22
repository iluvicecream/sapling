<script lang="ts">
	import { FileDiff, parsePatchFiles, type FileDiffMetadata } from '@pierre/diffs';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';

	interface Props {
		patch: string;
		diffStyle?: 'unified' | 'split';
	}

	let { patch, diffStyle = 'split' }: Props = $props();

	interface ParsedResult {
		files: FileDiffMetadata[];
		parseFailed: boolean;
	}

	let parsed = $derived.by<ParsedResult>(() => {
		if (!patch.trim()) return { files: [], parseFailed: false };
		try {
			const patches = parsePatchFiles(patch);
			const files: FileDiffMetadata[] = [];
			for (const p of patches) {
				for (const f of p.files) {
					files.push(f);
				}
			}
			return { files, parseFailed: false };
		} catch {
			return { files: [], parseFailed: true };
		}
	});

	let collapsed = $state<Record<number, boolean>>({});

	$effect(() => {
		// Reset collapse state when switching to a different patch
		void patch;
		collapsed = {};
	});

	let allCollapsed = $derived(
		parsed.files.length > 0 && parsed.files.every((_, idx) => Boolean(collapsed[idx]))
	);

	function toggleFile(idx: number) {
		collapsed = { ...collapsed, [idx]: !collapsed[idx] };
	}

	function toggleAll() {
		const next = !allCollapsed;
		const map: Record<number, boolean> = {};
		for (let i = 0; i < parsed.files.length; i++) {
			map[i] = next;
		}
		collapsed = map;
	}

	function getLineStats(file: FileDiffMetadata): { additions: number; deletions: number } {
		let additions = 0;
		let deletions = 0;
		for (const hunk of file.hunks) {
			for (const content of hunk.hunkContent) {
				if (content.type === 'change') {
					additions += content.additions;
					deletions += content.deletions;
				}
			}
		}
		return { additions, deletions };
	}

	function trackSticky(node: HTMLElement) {
		let scrollParent: HTMLElement | null = node.parentElement;
		while (scrollParent) {
			const oy = getComputedStyle(scrollParent).overflowY;
			if (oy === 'auto' || oy === 'scroll') break;
			scrollParent = scrollParent.parentElement;
		}
		if (!scrollParent) return;

		const scroller = scrollParent;
		let raf = 0;

		function update() {
			raf = 0;
			const parentCard = node.parentElement;
			if (!parentCard) return;
			const scrollerRect = scroller.getBoundingClientRect();
			const padTop = Number.parseFloat(getComputedStyle(scroller).paddingTop) || 0;
			const stickyY = scrollerRect.top + padTop;
			const nodeTop = node.getBoundingClientRect().top;
			const cardTop = parentCard.getBoundingClientRect().top;
			const isStuck = cardTop < stickyY - 1 && Math.abs(nodeTop - stickyY) <= 2;
			if (isStuck) {
				node.setAttribute('data-stuck', 'true');
			} else {
				node.removeAttribute('data-stuck');
			}
		}

		function onScroll() {
			if (!raf) raf = requestAnimationFrame(update);
		}

		update();
		scroller.addEventListener('scroll', onScroll, { passive: true });
		window.addEventListener('resize', onScroll, { passive: true });

		return {
			destroy() {
				if (raf) cancelAnimationFrame(raf);
				scroller.removeEventListener('scroll', onScroll);
				window.removeEventListener('resize', onScroll);
			}
		};
	}

	function mountFileDiff(
		node: HTMLElement,
		params: { fileDiff: FileDiffMetadata; diffStyle: 'unified' | 'split' }
	) {
		let instance: FileDiff | null = null;

		function render(p: { fileDiff: FileDiffMetadata; diffStyle: 'unified' | 'split' }) {
			instance?.cleanUp();
			node.innerHTML = '';
			instance = new FileDiff({
				theme: { dark: 'pierre-dark', light: 'pierre-light' },
				themeType: 'dark',
				diffStyle: p.diffStyle,
				disableFileHeader: true
			});
			instance.render({
				fileDiff: p.fileDiff,
				containerWrapper: node
			});
		}

		render(params);

		return {
			update(next: { fileDiff: FileDiffMetadata; diffStyle: 'unified' | 'split' }) {
				render(next);
			},
			destroy() {
				instance?.cleanUp();
				instance = null;
			}
		};
	}
</script>

{#if parsed.parseFailed}
	<pre class="whitespace-pre-wrap px-4 py-3 font-mono text-xs text-zinc-300">{patch}</pre>
{:else if parsed.files.length > 0}
	<div class="w-full">
		{#if parsed.files.length > 1}
			<div class="flex items-center justify-between border-b border-zinc-800 px-4 py-2 text-xs text-zinc-400">
				<span>{parsed.files.length} files changed</span>
				<button
					type="button"
					onclick={toggleAll}
					class="cursor-pointer rounded-md px-2 py-1 font-medium text-zinc-300 transition hover:bg-zinc-800 hover:text-white"
				>
					{allCollapsed ? 'Expand all' : 'Collapse all'}
				</button>
			</div>
		{/if}

		{#each parsed.files as file, idx (idx)}
			{@const isCollapsed = Boolean(collapsed[idx])}
			{@const stats = getLineStats(file)}
			<div class="border-b border-zinc-800 bg-zinc-950">
				<div
					use:trackSticky
					class="group sticky top-0 z-20 px-0 transition-[padding] duration-200 ease-out data-[stuck=true]:px-2.5"
				>
					<button
						type="button"
						onclick={() => toggleFile(idx)}
						aria-expanded={!isCollapsed}
						class="flex w-full cursor-pointer items-center justify-between gap-3 rounded-none border border-transparent bg-zinc-900 px-5 py-2 text-left text-xs transition-all duration-200 ease-out hover:bg-zinc-800/90 group-data-[stuck=true]:rounded-xl group-data-[stuck=true]:border-zinc-800/80 group-data-[stuck=true]:bg-zinc-900/75 group-data-[stuck=true]:px-2.5 group-data-[stuck=true]:shadow-md group-data-[stuck=true]:backdrop-blur-md group-data-[stuck=true]:hover:bg-zinc-900/90 {isCollapsed
							? ''
							: 'border-b-zinc-800'}"
					>
						<div class="flex min-w-0 items-center gap-2">
							{#if isCollapsed}
								<ChevronRightIcon class="size-3.5 shrink-0 text-zinc-400" />
							{:else}
								<ChevronDownIcon class="size-3.5 shrink-0 text-zinc-400" />
							{/if}
							<span class="truncate font-mono font-medium text-zinc-200">
								{#if file.prevName && file.prevName !== file.name}
									{file.prevName} → {file.name}
								{:else}
									{file.name}
								{/if}
							</span>
						</div>

						<div class="flex shrink-0 items-center gap-2 font-mono text-[11px]">
							{#if stats.additions > 0}
								<span class="text-emerald-400">+{stats.additions}</span>
							{/if}
							{#if stats.deletions > 0}
								<span class="text-rose-400">-{stats.deletions}</span>
							{/if}
						</div>
					</button>
				</div>

				{#if !isCollapsed}
					<div use:mountFileDiff={{ fileDiff: file, diffStyle }} class="w-full overflow-x-auto"></div>
				{/if}
			</div>
		{/each}
	</div>
{/if}
