<script lang="ts">
	import { FileDiff, parsePatchFiles, type FileDiffMetadata } from '@pierre/diffs';
	import { FileTree, type GitStatus, type GitStatusEntry } from '@pierre/trees';
	import SearchIcon from '@lucide/svelte/icons/search';
	import XIcon from '@lucide/svelte/icons/x';

	interface Props {
		patch: string;
		diffStyle?: 'unified' | 'split';
	}

	let { patch, diffStyle = 'split' }: Props = $props();

	interface FileEntry {
		index: number;
		file: FileDiffMetadata;
		name: string;
		additions: number;
		deletions: number;
		gitStatus: GitStatus;
		statusLabel: string;
		statusClass: string;
	}

	interface ParsedResult {
		files: FileEntry[];
		parseFailed: boolean;
	}

	function getStatusMeta(type: FileDiffMetadata['type']): {
		gitStatus: GitStatus;
		statusLabel: string;
		statusClass: string;
	} {
		switch (type) {
			case 'new':
				return {
					gitStatus: 'added',
					statusLabel: 'New',
					statusClass: 'bg-emerald-500/15 text-emerald-400'
				};
			case 'deleted':
				return {
					gitStatus: 'deleted',
					statusLabel: 'Deleted',
					statusClass: 'bg-rose-500/15 text-rose-400'
				};
			case 'rename-pure':
			case 'rename-changed':
				return {
					gitStatus: 'renamed',
					statusLabel: 'Renamed',
					statusClass: 'bg-sky-500/15 text-sky-400'
				};
			default:
				return {
					gitStatus: 'modified',
					statusLabel: 'Modified',
					statusClass: 'bg-amber-500/15 text-amber-400'
				};
		}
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

	let parsed = $derived.by<ParsedResult>(() => {
		if (!patch.trim()) return { files: [], parseFailed: false };
		try {
			const patches = parsePatchFiles(patch);
			const files: FileEntry[] = [];
			let index = 0;
			for (const p of patches) {
				for (const f of p.files) {
					const { additions, deletions } = getLineStats(f);
					const meta = getStatusMeta(f.type);
					files.push({
						index: index++,
						file: f,
						name: f.name,
						additions,
						deletions,
						...meta
					});
				}
			}
			return { files, parseFailed: false };
		} catch {
			return { files: [], parseFailed: true };
		}
	});

	let filterQuery = $state('');
	let selectedPath = $state<string | null>(null);
	let treeContainer = $state<HTMLDivElement | null>(null);

	$effect(() => {
		const files = parsed.files;
		filterQuery = '';
		selectedPath = files[0]?.name ?? null;
	});

	let filteredFiles = $derived.by(() => {
		const q = filterQuery.trim().toLowerCase();
		if (!q) return parsed.files;
		return parsed.files.filter(
			(f) =>
				f.name.toLowerCase().includes(q) ||
				(f.file.prevName && f.file.prevName.toLowerCase().includes(q))
		);
	});

	let selectedEntry = $derived(
		parsed.files.find((f) => f.name === selectedPath) ?? filteredFiles[0] ?? null
	);

	$effect(() => {
		const el = treeContainer;
		const currentFiles = filteredFiles;
		if (!el) return;

		el.innerHTML = '';
		if (currentFiles.length === 0) return;

		const byPath = new Map<string, FileEntry>();
		const paths: string[] = [];
		const gitStatus: GitStatusEntry[] = [];
		for (const entry of currentFiles) {
			byPath.set(entry.name, entry);
			paths.push(entry.name);
			gitStatus.push({ path: entry.name, status: entry.gitStatus });
		}

		const tree = new FileTree({
			paths,
			gitStatus,
			search: false,
			flattenEmptyDirectories: true,
			initialExpansion: 'open',
			renderRowDecoration: ({ item }) => {
				if (item.kind !== 'file') return null;
				const entry = byPath.get(item.path);
				if (!entry) return null;

				const parts: Array<{ text: string; color?: string }> = [];
				if (entry.additions > 0) {
					parts.push({ text: `+${entry.additions}`, color: '#34d399' });
				}
				if (entry.deletions > 0) {
					parts.push({ text: `-${entry.deletions}`, color: '#fb7185' });
				}
				if (parts.length === 0) {
					if (entry.file.hunks.length === 0) {
						return {
							text: 'bin',
							parts: [{ text: 'bin', color: '#71717a' }]
						};
					}
					return null;
				}
				return {
					text: parts.map((p) => p.text).join(' '),
					parts
				};
			},
			onSelectionChange: (selected) => {
				const first = selected[0];
				if (first && byPath.has(first)) {
					selectedPath = first;
				}
			}
		});
		tree.render({ containerWrapper: el });

		return () => {
			tree.cleanUp();
		};
	});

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
	<div class="h-full overflow-auto p-4">
		<pre class="whitespace-pre-wrap font-mono text-xs text-zinc-300">{patch}</pre>
	</div>
{:else if parsed.files.length === 0}
	<div class="flex h-full items-center justify-center p-8 text-xs text-zinc-500">
		No file changes in this commit.
	</div>
{:else}
	<div class="flex h-full min-h-0 w-full flex-col lg:flex-row">
		<!-- Left Changed Files Tree powered by @pierre/trees -->
		<aside class="flex h-56 shrink-0 flex-col border-b border-zinc-800 bg-zinc-950 lg:h-full lg:w-80 lg:border-r lg:border-b-0">
			<div class="flex h-10 shrink-0 items-center gap-2 border-b border-zinc-800 px-3">
				<SearchIcon class="size-3.5 shrink-0 text-zinc-500" />
				<input
					type="text"
					bind:value={filterQuery}
					placeholder="Filter changed files..."
					aria-label="Filter changed files"
					class="h-full w-full bg-transparent text-xs text-zinc-100 placeholder:text-zinc-500 focus:outline-none"
				/>
				{#if filterQuery}
					<button
						type="button"
						onclick={() => (filterQuery = '')}
						class="inline-flex size-4 shrink-0 items-center justify-center rounded text-zinc-500 hover:text-zinc-200"
						aria-label="Clear filter"
					>
						<XIcon class="size-3" />
					</button>
				{:else}
					<span class="shrink-0 rounded bg-zinc-900 px-1.5 py-0.5 font-mono text-[10px] text-zinc-400">
						{parsed.files.length}
					</span>
				{/if}
			</div>

			<div class="relative min-h-0 flex-1">
				{#if filteredFiles.length === 0}
					<div class="px-3 py-6 text-center text-xs text-zinc-500">No matching files</div>
				{/if}
				<div
					bind:this={treeContainer}
					class={[
						'pierre-tree-host-dark h-full w-full overflow-hidden py-1',
						filteredFiles.length === 0 && 'hidden'
					]}
				></div>
			</div>
		</aside>

		<!-- Right Selected File Diff -->
		<div class="flex min-h-0 min-w-0 flex-1 flex-col bg-zinc-950">
			{#if selectedEntry}
				<div class="flex h-10 shrink-0 items-center justify-between gap-3 border-b border-zinc-800 bg-zinc-900/60 px-4 text-xs">
					<div class="flex min-w-0 items-center gap-2">
						<span
							class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] font-semibold {selectedEntry.statusClass}"
						>
							{selectedEntry.statusLabel}
						</span>
						<span class="truncate font-mono font-medium text-zinc-100">
							{#if selectedEntry.file.prevName && selectedEntry.file.prevName !== selectedEntry.name}
								{selectedEntry.file.prevName} → {selectedEntry.name}
							{:else}
								{selectedEntry.name}
							{/if}
						</span>
					</div>

					<div class="flex shrink-0 items-center gap-2 font-mono text-[11px]">
						{#if selectedEntry.additions > 0}
							<span class="text-emerald-400">+{selectedEntry.additions}</span>
						{/if}
						{#if selectedEntry.deletions > 0}
							<span class="text-rose-400">-{selectedEntry.deletions}</span>
						{/if}
					</div>
				</div>

				<div class="min-h-0 flex-1 overflow-auto">
					{#if selectedEntry.file.hunks.length === 0}
						<div class="flex h-full items-center justify-center p-8 text-xs text-zinc-500">
							{#if selectedEntry.file.type === 'rename-pure'}
								File renamed without content changes.
							{:else}
								Binary file or empty diff cannot be displayed.
							{/if}
						</div>
					{:else}
						<div
							use:mountFileDiff={{ fileDiff: selectedEntry.file, diffStyle }}
							class="w-full overflow-x-auto"
						></div>
					{/if}
				</div>
			{/if}
		</div>
	</div>
{/if}
