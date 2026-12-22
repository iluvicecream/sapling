<script lang="ts">
	import { page } from '$app/state';
	import {
		forgeApi,
		type BookmarkEntry,
		type CommitEntry,
		type FilePreview
	} from '#lib/api.js';
	import PierreFileTree from '#lib/components/PierreFileTree.svelte';
	import PierreFileViewer from '#lib/components/PierreFileViewer.svelte';
	import PierreDiffViewer from '#lib/components/PierreDiffViewer.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import GitBranchIcon from '@lucide/svelte/icons/git-branch';
	import GitCommitHorizontalIcon from '@lucide/svelte/icons/git-commit-horizontal';
	import CodeIcon from '@lucide/svelte/icons/code';
	import TerminalIcon from '@lucide/svelte/icons/terminal';
	import CopyIcon from '@lucide/svelte/icons/copy';
	import CheckIcon from '@lucide/svelte/icons/check';
	import DownloadIcon from '@lucide/svelte/icons/download';
	import FileCodeIcon from '@lucide/svelte/icons/file-code';
	import XIcon from '@lucide/svelte/icons/x';

	let repo = $derived(page.params.repo ?? '');

	let activeTab = $state<'code' | 'commits'>('code');
	let bookmarks = $state<BookmarkEntry[]>([]);
	let selectedBookmark = $state('');
	let filePaths = $state<string[]>([]);
	let selectedFilePath = $state<string | null>(null);
	let displayedFilePath = $state<string | null>(null);
	let filePreview = $state<FilePreview | null>(null);
	let fileLoading = $state(false);
	let fileSlowLoading = $state(false);
	let fileAbort: AbortController | null = null;
	let fileSlowTimer: ReturnType<typeof setTimeout> | null = null;
	const fileCache = new Map<string, FilePreview>();
	let commits = $state<CommitEntry[]>([]);

	let loading = $state(true);
	let error = $state<string | null>(null);

	// Clone modal
	let cloneOpen = $state(false);
	let copiedClone = $state(false);
	let copiedFile = $state(false);

	// Diff sheet
	let diffOpen = $state(false);
	let diffCommit = $state<CommitEntry | null>(null);
	let diffText = $state('');
	let diffLoading = $state(false);
	let diffStyle = $state<'unified' | 'split'>('split');

	let cloneCommand = $derived(`sl clone mononoke://127.0.0.1:8443/${repo}`);
	let selectedFileDownloadUrl = $derived(
		displayedFilePath && selectedBookmark
			? forgeApi.getFileUrl(repo, { bookmark: selectedBookmark, path: displayedFilePath })
			: ''
	);
	let selectedFileName = $derived(displayedFilePath?.split('/').pop() ?? 'file');

	function formatBytes(bytes: number | null): string {
		if (bytes === null || !Number.isFinite(bytes)) return '';
		if (bytes < 1024) return `${bytes} B`;
		if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
		return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
	}

	async function initRepo(targetRepo: string) {
		if (!targetRepo) return;
		fileAbort?.abort();
		if (fileSlowTimer) clearTimeout(fileSlowTimer);
		fileCache.clear();
		loading = true;
		error = null;
		selectedFilePath = null;
		displayedFilePath = null;
		filePreview = null;
		fileLoading = false;
		fileSlowLoading = false;
		filePaths = [];
		commits = [];
		activeTab = 'code';
		try {
			bookmarks = await forgeApi.listBookmarks(targetRepo);
			if (bookmarks.length > 0) {
				const preferred =
					bookmarks.find((b) => b.name === 'main') ??
					bookmarks.find((b) => b.name === 'master') ??
					bookmarks[0];
				selectedBookmark = preferred.name;
				await loadRepoFiles(targetRepo, preferred.name);
			} else {
				selectedBookmark = '';
				filePaths = [];
				commits = [];
			}
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load repository';
		} finally {
			loading = false;
		}
	}

	async function walkTree(targetRepo: string, bookmark: string): Promise<string[]> {
		const result: string[] = [];
		const queue: string[] = [''];
		const seen = new Set<string>(['']);
		while (queue.length > 0) {
			const batch = queue.splice(0, 8);
			const lists = await Promise.all(
				batch.map((dir) =>
					forgeApi
						.listTree(targetRepo, { bookmark, path: dir || undefined })
						.then((entries) => ({ dir, entries }))
						.catch(() => ({ dir, entries: [] }))
				)
			);
			for (const { dir, entries } of lists) {
				for (const entry of entries) {
					const fullPath = dir ? `${dir}/${entry.name}` : entry.name;
					if (entry.type === 'tree') {
						if (!seen.has(fullPath)) {
							seen.add(fullPath);
							queue.push(fullPath);
						}
					} else {
						result.push(fullPath);
					}
				}
			}
		}
		return result.sort((a, b) => a.localeCompare(b));
	}

	async function loadRepoFiles(targetRepo = repo, bookmark = selectedBookmark) {
		if (!bookmark) return;
		fileAbort?.abort();
		if (fileSlowTimer) clearTimeout(fileSlowTimer);
		fileCache.clear();
		loading = true;
		error = null;
		selectedFilePath = null;
		displayedFilePath = null;
		filePreview = null;
		fileLoading = false;
		fileSlowLoading = false;
		try {
			let paths: string[] = [];
			try {
				paths = await forgeApi.listFiles(targetRepo, { bookmark });
			} catch {
				paths = await walkTree(targetRepo, bookmark);
			}
			filePaths = paths;

			const defaultFile =
				paths.find((p) => p.toLowerCase() === 'readme.md') ??
				paths.find((p) => !p.endsWith('/'));
			if (defaultFile) {
				await openFile(defaultFile, targetRepo, bookmark);
			}
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load files';
			filePaths = [];
		} finally {
			loading = false;
		}
	}

	async function openFile(path: string, targetRepo = repo, bookmark = selectedBookmark) {
		if (!bookmark || !path || path.endsWith('/')) return;
		fileAbort?.abort();
		if (fileSlowTimer) {
			clearTimeout(fileSlowTimer);
			fileSlowTimer = null;
		}

		selectedFilePath = path;
		error = null;

		const cacheKey = `${targetRepo}:${bookmark}:${path}`;
		const cached = fileCache.get(cacheKey);
		if (cached) {
			displayedFilePath = path;
			filePreview = cached;
			fileLoading = false;
			fileSlowLoading = false;
			return;
		}

		const controller = new AbortController();
		fileAbort = controller;
		fileLoading = true;
		fileSlowLoading = false;
		fileSlowTimer = setTimeout(() => {
			if (fileAbort === controller) {
				fileSlowLoading = true;
			}
		}, 150);

		try {
			const preview = await forgeApi.getFilePreview(
				targetRepo,
				{ bookmark, path },
				controller.signal
			);
			if (fileAbort === controller) {
				fileCache.set(cacheKey, preview);
				displayedFilePath = path;
				filePreview = preview;
			}
		} catch (err) {
			if (controller.signal.aborted) return;
			error = err instanceof Error ? err.message : 'Failed to read file';
		} finally {
			if (fileAbort === controller) {
				if (fileSlowTimer) {
					clearTimeout(fileSlowTimer);
					fileSlowTimer = null;
				}
				fileLoading = false;
				fileSlowLoading = false;
			}
		}
	}

	async function loadCommits() {
		if (!selectedBookmark) return;
		loading = true;
		error = null;
		try {
			commits = await forgeApi.getLog(repo, { bookmark: selectedBookmark, limit: 30 });
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load commit log';
			commits = [];
		} finally {
			loading = false;
		}
	}

	async function openDiff(c: CommitEntry) {
		diffCommit = c;
		diffText = '';
		diffOpen = true;
		diffLoading = true;
		try {
			diffText = await forgeApi.getDiff(repo, c.id);
		} catch (err) {
			diffText = `Error loading diff: ${err instanceof Error ? err.message : String(err)}`;
		} finally {
			diffLoading = false;
		}
	}

	function selectBookmark(name: string) {
		if (name === selectedBookmark) return;
		selectedBookmark = name;
		commits = [];
		if (activeTab === 'code') {
			loadRepoFiles();
		} else {
			loadCommits();
		}
	}

	function switchTab(tab: 'code' | 'commits') {
		activeTab = tab;
		if (tab === 'commits' && commits.length === 0 && selectedBookmark) {
			loadCommits();
		}
	}

	async function copyText(text: string, which: 'clone' | 'file') {
		await navigator.clipboard.writeText(text);
		if (which === 'clone') {
			copiedClone = true;
			setTimeout(() => (copiedClone = false), 1500);
		} else {
			copiedFile = true;
			setTimeout(() => (copiedFile = false), 1500);
		}
	}

	$effect(() => {
		initRepo(repo);
	});
</script>

<svelte:head>
	<title>{repo} — Milo Forge</title>
</svelte:head>

<div class="flex min-h-0 flex-1 flex-col">
	<!-- Flush Repo Navigation Bar (no top border, bottom border only) -->
	<div class="flex h-12 shrink-0 items-center justify-between gap-4 border-b border-border px-5">
		<div class="flex h-full items-center gap-5">
			<span class="text-sm font-semibold tracking-tight text-foreground">{repo}</span>

			<nav class="flex h-full items-center gap-1" aria-label="Repository sections">
				<button
					type="button"
					onclick={() => switchTab('code')}
					class="relative inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-sm font-medium transition {activeTab ===
					'code'
						? 'text-foreground'
						: 'text-muted-foreground hover:text-foreground'}"
				>
					<CodeIcon class="size-4" />
					<span>Code</span>
					{#if activeTab === 'code'}
						<span class="absolute inset-x-0 bottom-0 h-0.5 bg-foreground"></span>
					{/if}
				</button>

				<button
					type="button"
					onclick={() => switchTab('commits')}
					class="relative inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-sm font-medium transition {activeTab ===
					'commits'
						? 'text-foreground'
						: 'text-muted-foreground hover:text-foreground'}"
				>
					<GitCommitHorizontalIcon class="size-4" />
					<span>Commits</span>
					{#if activeTab === 'commits'}
						<span class="absolute inset-x-0 bottom-0 h-0.5 bg-foreground"></span>
					{/if}
				</button>
			</nav>
		</div>

		<div class="flex items-center gap-2">
			{#if bookmarks.length > 0}
				<DropdownMenu.Root>
					<DropdownMenu.Trigger
						class="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-border bg-muted/40 px-2.5 text-xs font-medium text-foreground transition hover:bg-muted"
					>
						<GitBranchIcon class="size-3.5 shrink-0 text-muted-foreground" />
						<span class="max-w-36 truncate">{selectedBookmark}</span>
						<ChevronDownIcon class="size-3.5 shrink-0 text-muted-foreground" />
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="end" class="min-w-44">
						<DropdownMenu.Label class="text-xs text-muted-foreground">Bookmarks</DropdownMenu.Label>
						<DropdownMenu.Separator />
						{#each bookmarks as bm (bm.name)}
							<DropdownMenu.Item
								onclick={() => selectBookmark(bm.name)}
								class="flex cursor-pointer items-center justify-between gap-2 text-xs"
							>
								<span class="truncate font-medium">{bm.name}</span>
								{#if bm.name === selectedBookmark}
									<CheckIcon class="size-3.5 shrink-0 text-foreground" />
								{/if}
							</DropdownMenu.Item>
						{/each}
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			{/if}

			<button
				type="button"
				onclick={() => (cloneOpen = true)}
				class="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg bg-zinc-900 px-3 text-xs font-medium text-white shadow-xs transition hover:bg-zinc-800 dark:bg-zinc-100 dark:text-zinc-950 dark:hover:bg-zinc-200"
			>
				<CodeIcon class="size-3.5" />
				<span>Code</span>
			</button>
		</div>
	</div>

	<!-- Body -->
	<div class="flex min-h-0 flex-1 flex-col">
		{#if error}
			<div class="mx-5 mt-4 rounded-xl border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
				{error}
			</div>
		{/if}

		{#if !loading && bookmarks.length === 0}
			<div class="flex-1 overflow-y-auto p-6">
				<div class="mx-auto flex max-w-xl flex-col items-center py-16 text-center">
					<TerminalIcon class="size-8 text-muted-foreground" strokeWidth={2} />
					<h2 class="mt-4 text-lg font-semibold text-foreground">This repository is empty</h2>
					<p class="mt-1 text-sm text-muted-foreground">
						Get started by pushing code from your local machine.
					</p>
					<pre class="mt-6 w-full overflow-x-auto rounded-xl border border-border bg-zinc-950 p-4 text-left font-mono text-xs text-zinc-100">{cloneCommand}
cd {repo}
echo "# {repo}" > README.md
sl commit -A -m "Initial commit"
sl push --to main --create</pre>
				</div>
			</div>
		{:else if activeTab === 'code'}
			<div class="flex min-h-0 flex-1 flex-col lg:flex-row">
				<aside class="flex h-64 shrink-0 flex-col overflow-hidden border-b border-border lg:h-full lg:w-64 lg:border-r lg:border-b-0">
					{#if loading && filePaths.length === 0}
						<div class="p-4 text-center text-xs text-muted-foreground">Loading tree...</div>
					{:else if filePaths.length === 0}
						<div class="p-4 text-center text-xs text-muted-foreground">No files in repository.</div>
					{:else}
						<PierreFileTree paths={filePaths} onSelectFile={(p) => openFile(p)} />
					{/if}
				</aside>

				<div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background text-foreground">
					{#if displayedFilePath && filePreview}
						<div class="flex h-10 shrink-0 items-center justify-between border-b border-border px-4 text-xs">
							<div class="flex min-w-0 items-center gap-2">
								<span class="truncate font-mono font-medium">{displayedFilePath}</span>
								{#if filePreview.size !== null}
									<span class="shrink-0 text-muted-foreground">{formatBytes(filePreview.size)}</span>
								{/if}
							</div>
							{#if filePreview.kind === 'text'}
								<Button
									variant="ghost"
									size="sm"
									onclick={() =>
										copyText(filePreview?.kind === 'text' ? filePreview.content : '', 'file')}
								>
									{#if copiedFile}
										<CheckIcon class="size-3.5 text-emerald-500" />
										Copied
									{:else}
										<CopyIcon class="size-3.5" />
										Copy
									{/if}
								</Button>
							{:else}
								<a
									href={selectedFileDownloadUrl}
									download={selectedFileName}
									class="inline-flex h-7 items-center gap-1.5 rounded-md px-2.5 text-xs font-medium text-foreground transition hover:bg-accent"
								>
									<DownloadIcon class="size-3.5" />
									Download
								</a>
							{/if}
						</div>

						{#if filePreview.kind === 'text'}
							<div
								class="min-h-0 flex-1 overflow-auto transition-opacity duration-150 {fileSlowLoading
									? 'opacity-60'
									: 'opacity-100'}"
							>
								<PierreFileViewer name={displayedFilePath} contents={filePreview.content} />
							</div>
						{:else}
							<div
								class="flex flex-1 flex-col items-center justify-center p-8 text-center transition-opacity duration-150 {fileSlowLoading
									? 'opacity-60'
									: 'opacity-100'}"
							>
								<FileCodeIcon class="size-8 text-muted-foreground" strokeWidth={1.75} />
								<h3 class="mt-3 text-sm font-semibold text-foreground">
									{filePreview.kind === 'binary'
										? `${filePreview.label} cannot be displayed`
										: 'This file is too large to preview'}
								</h3>
								<p class="mt-1 text-xs text-muted-foreground">
									{#if filePreview.size !== null}
										{formatBytes(filePreview.size)} ·
									{/if}
									Download the raw file to inspect it locally.
								</p>
								<a
									href={selectedFileDownloadUrl}
									download={selectedFileName}
									class="mt-4 inline-flex h-8 items-center gap-1.5 rounded-lg bg-zinc-900 px-3.5 text-xs font-medium text-white transition hover:bg-zinc-800 dark:bg-zinc-100 dark:text-zinc-950 dark:hover:bg-zinc-200"
								>
									<DownloadIcon class="size-3.5" />
									Download {selectedFileName}
								</a>
							</div>
						{/if}
					{:else if fileSlowLoading}
						<div class="p-8 text-center text-sm text-muted-foreground">Loading {selectedFilePath}...</div>
					{:else if !fileLoading}
						<div class="p-8 text-center text-sm text-muted-foreground">
							Select a file from the tree to view its contents.
						</div>
					{/if}
				</div>
			</div>
		{:else}
			<div class="flex-1 overflow-y-auto">
				{#if loading}
					<div class="p-6 text-center text-sm text-muted-foreground">Loading commits...</div>
				{:else if commits.length === 0}
					<div class="p-6 text-center text-sm text-muted-foreground">No commits found.</div>
				{:else}
					<ul class="divide-y divide-border">
						{#each commits as c (c.id)}
							<li>
								<button
									type="button"
									onclick={() => openDiff(c)}
									class="flex w-full cursor-pointer items-center justify-between gap-4 px-5 py-3 text-left transition hover:bg-muted/40"
								>
									<div class="min-w-0 flex-1">
										<p class="truncate text-sm font-medium text-foreground">
											{c.message.split('\n')[0] || '(no commit message)'}
										</p>
										<p class="mt-0.5 text-xs text-muted-foreground">
											{c.author} {#if c.date}· {c.date}{/if}
										</p>
									</div>
									<code class="shrink-0 rounded bg-muted px-2 py-0.5 font-mono text-xs text-muted-foreground">
										{c.id.slice(0, 12)}
									</code>
								</button>
							</li>
						{/each}
					</ul>
				{/if}
			</div>
		{/if}
	</div>
</div>

<!-- Clone Modal -->
<Dialog.Root bind:open={cloneOpen}>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>Clone {repo}</Dialog.Title>
		</Dialog.Header>

		<div class="space-y-3">
			<div class="flex items-center justify-between gap-2 rounded-lg bg-zinc-950 px-3 py-2.5 font-mono text-xs text-zinc-100">
				<span class="truncate">{cloneCommand}</span>
				<button
					type="button"
					onclick={() => copyText(cloneCommand, 'clone')}
					class="shrink-0 text-zinc-400 hover:text-white"
					aria-label="Copy clone command"
				>
					{#if copiedClone}
						<CheckIcon class="size-4 text-emerald-400" />
					{:else}
						<CopyIcon class="size-4" />
					{/if}
				</button>
			</div>
			<p class="text-xs text-muted-foreground">
				Sign in from the sidebar and click <strong>Sapling Cert</strong> to mint your mTLS client certificate and generate <code class="font-mono">sapling.conf</code>.
			</p>
		</div>
	</Dialog.Content>
</Dialog.Root>

<!-- Commit Diff Side Sheet powered by @pierre/diffs -->
<Sheet.Root bind:open={diffOpen}>
	<Sheet.Content
		side="right"
		showCloseButton={false}
		class="flex flex-col gap-0 border-zinc-800 bg-zinc-950 p-0 text-zinc-100 data-[side=right]:w-[92vw] data-[side=right]:sm:max-w-5xl"
	>
		<div class="pointer-events-none absolute inset-x-0 top-0 z-10 h-18" aria-hidden="true">
			<div
				class="absolute inset-0 backdrop-blur-[1px] [mask-image:linear-gradient(to_bottom,black_0%,black_65%,transparent_100%)]"
			></div>
			<div
				class="absolute inset-0 backdrop-blur-[3px] [mask-image:linear-gradient(to_bottom,black_0%,black_50%,transparent_85%)]"
			></div>
			<div
				class="absolute inset-0 backdrop-blur-[6px] [mask-image:linear-gradient(to_bottom,black_0%,black_35%,transparent_70%)]"
			></div>
			<div
				class="absolute inset-0 backdrop-blur-[12px] [mask-image:linear-gradient(to_bottom,black_0%,black_20%,transparent_55%)]"
			></div>
			<div
				class="absolute inset-0 bg-gradient-to-b from-zinc-950/90 via-zinc-950/55 to-transparent"
			></div>
		</div>
		<div class="pointer-events-none absolute inset-x-0 top-0 z-30 flex items-center justify-between p-3">
			<div class="pointer-events-auto flex items-center gap-2">
				<Sheet.Title
					class="rounded-full border border-zinc-800 bg-zinc-900/85 px-3 py-1 font-mono text-xs font-semibold text-zinc-100 shadow-md backdrop-blur-md"
				>
					{diffCommit?.id.slice(0, 12) ?? 'diff'}
				</Sheet.Title>

				<div class="inline-flex rounded-full border border-zinc-800 bg-zinc-900/85 p-0.5 text-[11px] shadow-md backdrop-blur-md">
					<button
						type="button"
						onclick={() => (diffStyle = 'split')}
						class="rounded-full px-2.5 py-0.5 font-medium transition {diffStyle === 'split'
							? 'bg-zinc-700 text-white'
							: 'text-zinc-400 hover:text-zinc-200'}"
					>
						Split
					</button>
					<button
						type="button"
						onclick={() => (diffStyle = 'unified')}
						class="rounded-full px-2.5 py-0.5 font-medium transition {diffStyle === 'unified'
							? 'bg-zinc-700 text-white'
							: 'text-zinc-400 hover:text-zinc-200'}"
					>
						Unified
					</button>
				</div>
			</div>

			<Sheet.Close
				class="pointer-events-auto inline-flex size-8 items-center justify-center rounded-full border border-zinc-800 bg-zinc-900/85 text-zinc-300 shadow-md backdrop-blur-md transition hover:bg-zinc-800 hover:text-white"
				aria-label="Close"
			>
				<XIcon class="size-4" />
			</Sheet.Close>
		</div>

		<div class="min-h-0 flex-1 overflow-y-auto pt-14 pb-4">
			{#if diffCommit}
				<div class="border-b border-zinc-800 px-4 pb-3">
					<p class="text-sm font-medium text-white">{diffCommit.message}</p>
					<p class="mt-1 text-xs text-zinc-400">{diffCommit.author} · {diffCommit.date}</p>
				</div>
			{/if}

			{#if diffLoading}
				<p class="px-4 py-4 font-mono text-xs text-zinc-500">Loading diff...</p>
			{:else}
				<PierreDiffViewer patch={diffText} {diffStyle} />
			{/if}
		</div>
	</Sheet.Content>
</Sheet.Root>
