<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		ApiError,
		forgeApi,
		isMarkdownPath,
		isSvgPath,
		type BookmarkEntry,
		type CommitEntry,
		type FilePreview,
		type ForgeEndpoints,
		type ForgeRepoMeta
	} from '#lib/api.js';
	import { forgeCache } from '#lib/cache.js';
	import PierreFileTree from '#lib/components/PierreFileTree.svelte';
	import PierreFileViewer from '#lib/components/PierreFileViewer.svelte';
	import PierreDiffViewer from '#lib/components/PierreDiffViewer.svelte';
	import MarkdownViewer from '#lib/components/MarkdownViewer.svelte';
	import ImageViewer from '#lib/components/ImageViewer.svelte';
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
	import LinkIcon from '@lucide/svelte/icons/link';
	import LockIcon from '@lucide/svelte/icons/lock';
	import GlobeIcon from '@lucide/svelte/icons/globe';
	import LogInIcon from '@lucide/svelte/icons/log-in';
	import ShieldAlertIcon from '@lucide/svelte/icons/shield-alert';
	import EyeIcon from '@lucide/svelte/icons/eye';
	import XIcon from '@lucide/svelte/icons/x';

	let repo = $derived(page.params.repo ?? '');
	let urlCommit = $derived(page.url.searchParams.get('commit') ?? '');
	let urlTab = $derived(page.url.searchParams.get('tab'));

	let activeTab = $state<'code' | 'commits'>('code');
	let bookmarks = $state<BookmarkEntry[]>([]);
	let selectedBookmark = $state('');
	let filePaths = $state<string[]>([]);
	let selectedFilePath = $state<string | null>(null);
	let displayedFilePath = $state<string | null>(null);
	let filePreview = $state<FilePreview | null>(null);
	let fileViewMode = $state<'preview' | 'code'>('preview');
	let fileLoading = $state(false);
	let fileSlowLoading = $state(false);
	let fileAbort: AbortController | null = null;
	let fileSlowTimer: ReturnType<typeof setTimeout> | null = null;
	let repoInitSeq = 0;
	let commits = $state<CommitEntry[]>([]);

	let loading = $state(true);
	let error = $state<string | null>(null);
	let authRequired = $state(false);
	let accessDenied = $state(false);
	let repoMeta = $state<ForgeRepoMeta | null>(null);

	// Clone modal & endpoints
	let endpoints = $state<ForgeEndpoints>(
		forgeCache.endpoints ?? {
			slapi_url: 'mononoke://127.0.0.1:8443',
			git_url: 'https://127.0.0.1:8444/repos/git/ro',
			lfs_url: 'https://127.0.0.1:8445',
			git_enabled: true,
			lfs_enabled: true
		}
	);
	let cloneOpen = $state(false);
	let cloneMode = $state<'sapling' | 'edenfs' | 'git'>('sapling');
	let copiedClone = $state(false);
	let copiedLfs = $state(false);
	let copiedFile = $state(false);
	let copiedLink = $state(false);

	// Diff sheet (URL-driven via ?commit=<hash>)
	let diffOpen = $state(false);
	let diffCommit = $state<CommitEntry | null>(null);
	let diffText = $state('');
	let diffLoading = $state(false);
	let diffStyle = $state<'unified' | 'split'>('split');
	let diffRequestSeq = 0;

	let slCloneCommand = $derived(`sl clone ${endpoints.slapi_url}/${repo}`);
	let edenCloneCommand = $derived(`sl clone --eden ${endpoints.slapi_url}/${repo}`);
	let gitCloneCommand = $derived(`git clone ${endpoints.git_url}/${repo}.git`);
	let lfsConfigCommand = $derived(`git config lfs.url ${endpoints.lfs_url}/${repo}`);
	let cloneCommand = $derived(
		cloneMode === 'git'
			? gitCloneCommand
			: cloneMode === 'edenfs'
				? edenCloneCommand
				: slCloneCommand
	);
	let selectedFileDownloadUrl = $derived(
		displayedFilePath && selectedBookmark
			? forgeApi.getFileUrl(repo, { bookmark: selectedBookmark, path: displayedFilePath })
			: ''
	);
	let selectedFileName = $derived(displayedFilePath?.split('/').pop() ?? 'file');
	let isMarkdownFile = $derived(
		Boolean(displayedFilePath && filePreview?.kind === 'text' && isMarkdownPath(displayedFilePath))
	);
	let isSvgFile = $derived(
		Boolean(displayedFilePath && filePreview?.kind === 'text' && isSvgPath(displayedFilePath))
	);
	let hasPreviewToggle = $derived(isMarkdownFile || isSvgFile);

	function formatBytes(bytes: number | null): string {
		if (bytes === null || !Number.isFinite(bytes)) return '';
		if (bytes < 1024) return `${bytes} B`;
		if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
		return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
	}

	function arraysEqual(a: string[], b: string[]): boolean {
		if (a.length !== b.length) return false;
		for (let i = 0; i < a.length; i++) {
			if (a[i] !== b[i]) return false;
		}
		return true;
	}

	async function initRepo(targetRepo: string) {
		if (!targetRepo) return;
		const seq = ++repoInitSeq;
		fileAbort?.abort();
		if (fileSlowTimer) clearTimeout(fileSlowTimer);

		error = null;
		authRequired = false;
		accessDenied = false;
		fileLoading = false;
		fileSlowLoading = false;

		const initialTab: 'code' | 'commits' =
			page.url.searchParams.get('tab') === 'commits' || page.url.searchParams.has('commit')
				? 'commits'
				: 'code';
		activeTab = initialTab;

		// Hydrate immediately from SWR cache if we've visited this repo before (0ms, no blank flash).
		const cachedMeta = forgeCache.repoMeta.get(targetRepo) ?? null;
		const cachedBookmarks = forgeCache.bookmarks.get(targetRepo);
		repoMeta = cachedMeta;

		if (cachedBookmarks) {
			bookmarks = cachedBookmarks;
			const remembered = forgeCache.selectedBookmark.get(targetRepo);
			const preferred =
				cachedBookmarks.find((b) => b.name === remembered) ??
				cachedBookmarks.find((b) => b.name === 'main') ??
				cachedBookmarks.find((b) => b.name === 'master') ??
				cachedBookmarks[0];
			selectedBookmark = preferred?.name ?? '';

			if (selectedBookmark) {
				const bmKey = `${targetRepo}:${selectedBookmark}`;
				filePaths = forgeCache.filePaths.get(bmKey) ?? [];
				commits = forgeCache.commits.get(bmKey) ?? [];
				const last = forgeCache.lastFile.get(bmKey);
				const lastPreview = last ? forgeCache.filePreview.get(`${bmKey}:${last}`) : undefined;
				if (last && lastPreview) {
					selectedFilePath = last;
					displayedFilePath = last;
					filePreview = lastPreview;
				} else {
					selectedFilePath = null;
					displayedFilePath = null;
					filePreview = null;
				}
			} else {
				filePaths = [];
				commits = [];
				selectedFilePath = null;
				displayedFilePath = null;
				filePreview = null;
			}
			loading = false;
		} else {
			bookmarks = [];
			selectedBookmark = '';
			filePaths = [];
			commits = [];
			selectedFilePath = null;
			displayedFilePath = null;
			filePreview = null;
			loading = true;
		}

		// Background revalidate
		try {
			const [meta, bmList] = await Promise.all([
				forgeApi.getRepoMeta(targetRepo),
				forgeApi.listBookmarks(targetRepo)
			]);
			if (seq !== repoInitSeq) return;
			forgeCache.repoMeta.set(targetRepo, meta);
			forgeCache.bookmarks.set(targetRepo, bmList);
			repoMeta = meta;
			bookmarks = bmList;

			if (bmList.length > 0) {
				const remembered = forgeCache.selectedBookmark.get(targetRepo);
				const preferred =
					bmList.find((b) => b.name === remembered) ??
					bmList.find((b) => b.name === 'main') ??
					bmList.find((b) => b.name === 'master') ??
					bmList[0];
				selectedBookmark = preferred.name;
				forgeCache.selectedBookmark.set(targetRepo, preferred.name);
				if (initialTab === 'commits') {
					await loadCommits(targetRepo, preferred.name);
				} else {
					await loadRepoFiles(targetRepo, preferred.name);
				}
			} else {
				selectedBookmark = '';
				filePaths = [];
				commits = [];
			}
		} catch (err) {
			if (seq !== repoInitSeq) return;
			if (err instanceof ApiError && err.status === 401) {
				authRequired = true;
			} else if (err instanceof ApiError && err.status === 403) {
				accessDenied = true;
			} else {
				error = err instanceof Error ? err.message : 'Failed to load repository';
			}
		} finally {
			if (seq === repoInitSeq) {
				loading = false;
			}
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
		const bmKey = `${targetRepo}:${bookmark}`;
		const cachedPaths = forgeCache.filePaths.get(bmKey);
		const hasCache = cachedPaths !== undefined;

		if (hasCache) {
			filePaths = cachedPaths;
			const last = forgeCache.lastFile.get(bmKey);
			const defaultFile =
				(last && cachedPaths.includes(last) ? last : undefined) ??
				cachedPaths.find((p) => p.toLowerCase() === 'readme.md') ??
				cachedPaths.find((p) => !p.endsWith('/'));
			if (defaultFile && displayedFilePath !== defaultFile) {
				openFile(defaultFile, targetRepo, bookmark);
			}
		} else {
			fileAbort?.abort();
			if (fileSlowTimer) clearTimeout(fileSlowTimer);
			loading = true;
			filePaths = [];
			selectedFilePath = null;
			displayedFilePath = null;
			filePreview = null;
			fileLoading = false;
			fileSlowLoading = false;
		}
		error = null;

		try {
			let paths: string[] = [];
			try {
				paths = await forgeApi.listFiles(targetRepo, { bookmark });
			} catch {
				paths = await walkTree(targetRepo, bookmark);
			}
			if (targetRepo !== repo || bookmark !== selectedBookmark) return;

			forgeCache.filePaths.set(bmKey, paths);
			if (!arraysEqual(filePaths, paths)) {
				filePaths = paths;
			}

			const currentValid = selectedFilePath && paths.includes(selectedFilePath);
			if (!currentValid) {
				const last = forgeCache.lastFile.get(bmKey);
				const defaultFile =
					(last && paths.includes(last) ? last : undefined) ??
					paths.find((p) => p.toLowerCase() === 'readme.md') ??
					paths.find((p) => !p.endsWith('/'));
				if (defaultFile) {
					await openFile(defaultFile, targetRepo, bookmark);
				}
			}
		} catch (err) {
			if (!hasCache) {
				error = err instanceof Error ? err.message : 'Failed to load files';
				filePaths = [];
			}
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
		fileViewMode = 'preview';
		error = null;

		const bmKey = `${targetRepo}:${bookmark}`;
		forgeCache.lastFile.set(bmKey, path);
		const cacheKey = `${bmKey}:${path}`;
		const cached = forgeCache.filePreview.get(cacheKey);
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
				forgeCache.filePreview.set(cacheKey, preview);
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

	async function loadCommits(targetRepo = repo, bookmark = selectedBookmark) {
		if (!bookmark) return;
		const bmKey = `${targetRepo}:${bookmark}`;
		const cached = forgeCache.commits.get(bmKey);
		if (cached) {
			commits = cached;
		} else {
			loading = true;
		}
		error = null;
		try {
			const fresh = await forgeApi.getLog(targetRepo, { bookmark, limit: 30 });
			if (targetRepo !== repo || bookmark !== selectedBookmark) return;
			forgeCache.commits.set(bmKey, fresh);
			commits = fresh;
		} catch (err) {
			if (!cached) {
				error = err instanceof Error ? err.message : 'Failed to load commit log';
				commits = [];
			}
		} finally {
			loading = false;
		}
	}

	async function loadDiffById(targetRepo: string, commitId: string) {
		const seq = ++diffRequestSeq;
		diffOpen = true;
		const existing = commits.find((c) => c.id === commitId || c.id.startsWith(commitId));
		const diffKey = `${targetRepo}:${commitId}`;
		const cached = forgeCache.diffs.get(diffKey);

		if (cached) {
			diffCommit =
				cached.commit ?? existing ?? { id: commitId, author: '', date: '', message: '', parents: [] };
			diffText = cached.patch;
			diffLoading = false;
			return;
		}

		diffLoading = true;
		diffText = '';
		diffCommit = existing ?? { id: commitId, author: '', date: '', message: '', parents: [] };

		try {
			const [commitInfo, patch] = await Promise.all([
				forgeApi.getCommit(targetRepo, commitId).catch(() => existing ?? null),
				forgeApi.getDiff(targetRepo, commitId)
			]);
			if (seq !== diffRequestSeq) return;
			if (commitInfo) diffCommit = commitInfo;
			diffText = patch;
			forgeCache.diffs.set(diffKey, { commit: commitInfo, patch });
		} catch (err) {
			if (seq !== diffRequestSeq) return;
			diffText = `Error loading diff: ${err instanceof Error ? err.message : String(err)}`;
		} finally {
			if (seq === diffRequestSeq) {
				diffLoading = false;
			}
		}
	}

	function handleDiffOpenChange(open: boolean) {
		diffOpen = open;
		if (!open && urlCommit) {
			const target = `/repos/${encodeURIComponent(repo)}${activeTab === 'commits' ? '?tab=commits' : ''}`;
			goto(target);
		}
	}

	function selectBookmark(name: string) {
		if (name === selectedBookmark) return;
		selectedBookmark = name;
		forgeCache.selectedBookmark.set(repo, name);
		const bmKey = `${repo}:${name}`;
		commits = forgeCache.commits.get(bmKey) ?? [];
		if (activeTab === 'code') {
			loadRepoFiles(repo, name);
		} else {
			loadCommits(repo, name);
		}
	}

	function switchTab(tab: 'code' | 'commits') {
		activeTab = tab;
		const target = `/repos/${encodeURIComponent(repo)}${tab === 'commits' ? '?tab=commits' : ''}`;
		goto(target, { replaceState: true });
		if (tab === 'commits' && commits.length === 0 && selectedBookmark) {
			loadCommits();
		} else if (tab === 'code' && filePaths.length === 0 && selectedBookmark) {
			loadRepoFiles();
		}
	}

	async function copyText(text: string, which: 'clone' | 'lfs' | 'file' | 'link') {
		await navigator.clipboard.writeText(text);
		if (which === 'clone') {
			copiedClone = true;
			setTimeout(() => (copiedClone = false), 1500);
		} else if (which === 'lfs') {
			copiedLfs = true;
			setTimeout(() => (copiedLfs = false), 1500);
		} else if (which === 'file') {
			copiedFile = true;
			setTimeout(() => (copiedFile = false), 1500);
		} else {
			copiedLink = true;
			setTimeout(() => (copiedLink = false), 1500);
		}
	}

	$effect(() => {
		forgeApi
			.getEndpoints()
			.then((ep) => {
				forgeCache.endpoints = ep;
				endpoints = ep;
			})
			.catch(() => {});
	});

	$effect(() => {
		initRepo(repo);
	});

	$effect(() => {
		const onAuthChanged = () => initRepo(repo);
		window.addEventListener('milo:auth-changed', onAuthChanged);
		return () => window.removeEventListener('milo:auth-changed', onAuthChanged);
	});

	$effect(() => {
		const targetRepo = repo;
		const commitId = urlCommit;
		if (!targetRepo) return;
		if (commitId) {
			loadDiffById(targetRepo, commitId);
		} else {
			diffOpen = false;
		}
	});

	$effect(() => {
		if (urlTab === 'commits' && activeTab !== 'commits') {
			activeTab = 'commits';
			if (commits.length === 0 && selectedBookmark) loadCommits();
		}
	});
</script>

<svelte:head>
	<title>{repo} — Milo Forge</title>
</svelte:head>

<div class="flex min-h-0 flex-1 flex-col">
	<!-- Flush Repo Navigation Bar (no top border, bottom border only) -->
	<div class="flex h-12 shrink-0 items-center justify-between gap-4 border-b border-border px-5">
		<div class="flex h-full items-center gap-5">
			<div class="flex items-center gap-2">
				<span class="text-sm font-semibold tracking-tight text-foreground">{repo}</span>
				{#if repoMeta}
					<span class="inline-flex items-center gap-1 rounded-full border border-border px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
						{#if repoMeta.visibility === 'public'}
							<GlobeIcon class="size-2.5" />
							Public
						{:else}
							<LockIcon class="size-2.5" />
							Private
						{/if}
					</span>
				{/if}
			</div>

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
		{#if authRequired}
			<div class="flex flex-1 flex-col items-center justify-center p-8 text-center">
				<div class="flex size-11 items-center justify-center rounded-full border border-border bg-muted/40 text-muted-foreground">
					<LockIcon class="size-5" />
				</div>
				<h2 class="mt-4 text-base font-semibold text-foreground">Authentication required</h2>
				<p class="mt-1 max-w-sm text-sm text-muted-foreground">
					This repository is private or does not exist. Sign in to continue.
				</p>
				<Button
					class="mt-5"
					onclick={() => window.dispatchEvent(new CustomEvent('milo:open-login'))}
				>
					<LogInIcon class="size-4" />
					Sign in
				</Button>
			</div>
		{:else if accessDenied}
			<div class="flex flex-1 flex-col items-center justify-center p-8 text-center">
				<div class="flex size-11 items-center justify-center rounded-full border border-border bg-muted/40 text-muted-foreground">
					<ShieldAlertIcon class="size-5" />
				</div>
				<h2 class="mt-4 text-base font-semibold text-foreground">Access denied</h2>
				<p class="mt-1 max-w-sm text-sm text-muted-foreground">
					Your account does not have read permission for this private repository. Ask an administrator to grant access.
				</p>
			</div>
		{:else if error}
			<div class="mx-5 mt-4 rounded-xl border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
				{error}
			</div>
		{/if}

		{#if !authRequired && !accessDenied && !loading && bookmarks.length === 0}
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
		{:else if !authRequired && !accessDenied && activeTab === 'code'}
			<div class="flex min-h-0 flex-1 flex-col lg:flex-row">
				<aside class="flex h-64 shrink-0 flex-col overflow-hidden border-b border-border lg:h-full lg:w-64 lg:border-r lg:border-b-0">
					{#if loading && filePaths.length === 0}
						<div class="p-4 text-center text-xs text-muted-foreground">Loading tree...</div>
					{:else if filePaths.length === 0}
						<div class="p-4 text-center text-xs text-muted-foreground">No files in repository.</div>
					{:else if !authRequired && !accessDenied}
						<PierreFileTree paths={filePaths} onSelectFile={(p) => openFile(p)} />
					{/if}
				</aside>

				<div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background text-foreground">
					{#if displayedFilePath && filePreview}
						<div class="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border px-4 text-xs">
							<div class="flex min-w-0 items-center gap-2">
								<span class="truncate font-mono font-medium">{displayedFilePath}</span>
								{#if filePreview.size !== null}
									<span class="shrink-0 text-muted-foreground">{formatBytes(filePreview.size)}</span>
								{/if}
							</div>
							<div class="flex shrink-0 items-center gap-1.5">
								{#if hasPreviewToggle}
									<div class="inline-flex rounded-md border border-border bg-muted/40 p-0.5">
										<button
											type="button"
											onclick={() => (fileViewMode = 'preview')}
											class="inline-flex cursor-pointer items-center gap-1 rounded px-2 py-0.5 text-xs font-medium transition {fileViewMode ===
											'preview'
												? 'bg-background text-foreground shadow-xs'
												: 'text-muted-foreground hover:text-foreground'}"
										>
											<EyeIcon class="size-3" />
											Preview
										</button>
										<button
											type="button"
											onclick={() => (fileViewMode = 'code')}
											class="inline-flex cursor-pointer items-center gap-1 rounded px-2 py-0.5 text-xs font-medium transition {fileViewMode ===
											'code'
												? 'bg-background text-foreground shadow-xs'
												: 'text-muted-foreground hover:text-foreground'}"
										>
											<CodeIcon class="size-3" />
											Code
										</button>
									</div>
								{/if}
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
										{:else if !authRequired && !accessDenied}
											<CopyIcon class="size-3.5" />
											Copy
										{/if}
									</Button>
								{:else if !authRequired && !accessDenied}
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
						</div>

						{#if filePreview.kind === 'image'}
							<div
								class="min-h-0 flex-1 overflow-auto transition-opacity duration-150 {fileSlowLoading
									? 'opacity-60'
									: 'opacity-100'}"
							>
								<ImageViewer
									src={filePreview.url}
									alt={selectedFileName}
									downloadName={selectedFileName}
								/>
							</div>
						{:else if filePreview.kind === 'text' && isMarkdownFile && fileViewMode === 'preview'}
							<div
								class="min-h-0 flex-1 overflow-auto transition-opacity duration-150 {fileSlowLoading
									? 'opacity-60'
									: 'opacity-100'}"
							>
								<MarkdownViewer
									content={filePreview.content}
									{repo}
									bookmark={selectedBookmark}
									filePath={displayedFilePath}
									{filePaths}
									onSelectFile={(p) => openFile(p)}
								/>
							</div>
						{:else if filePreview.kind === 'text' && isSvgFile && fileViewMode === 'preview'}
							<div
								class="min-h-0 flex-1 overflow-auto transition-opacity duration-150 {fileSlowLoading
									? 'opacity-60'
									: 'opacity-100'}"
							>
								<ImageViewer
									src={selectedFileDownloadUrl}
									alt={selectedFileName}
									downloadName={selectedFileName}
								/>
							</div>
						{:else if filePreview.kind === 'text'}
							<div
								class="min-h-0 flex-1 overflow-auto transition-opacity duration-150 {fileSlowLoading
									? 'opacity-60'
									: 'opacity-100'}"
							>
								<PierreFileViewer name={displayedFilePath} contents={filePreview.content} />
							</div>
						{:else if !authRequired && !accessDenied}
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
		{:else if !authRequired && !accessDenied}
			<div class="flex-1 overflow-y-auto">
				{#if loading}
					<div class="p-6 text-center text-sm text-muted-foreground">Loading commits...</div>
				{:else if commits.length === 0}
					<div class="p-6 text-center text-sm text-muted-foreground">No commits found.</div>
				{:else if !authRequired && !accessDenied}
					<ul class="divide-y divide-border">
						{#each commits as c (c.id)}
							<li>
								<a
									href={`/repos/${encodeURIComponent(repo)}?tab=commits&commit=${encodeURIComponent(c.id)}`}
									data-sveltekit-noscroll
									class="flex w-full items-center justify-between gap-4 px-5 py-3 text-left transition hover:bg-muted/40"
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
								</a>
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
	<Dialog.Content class="overflow-hidden sm:max-w-lg">
		<Dialog.Header>
			<Dialog.Title class="truncate">Clone {repo}</Dialog.Title>
		</Dialog.Header>

		<div class="min-w-0 space-y-3">
			<div class="inline-flex rounded-lg border border-border bg-muted/40 p-0.5 text-xs">
				<button
					type="button"
					onclick={() => (cloneMode = 'sapling')}
					class="cursor-pointer rounded-md px-3 py-1 font-medium transition {cloneMode === 'sapling'
						? 'bg-background text-foreground shadow-xs'
						: 'text-muted-foreground hover:text-foreground'}"
				>
					Sapling
				</button>
				<button
					type="button"
					onclick={() => (cloneMode = 'edenfs')}
					class="cursor-pointer rounded-md px-3 py-1 font-medium transition {cloneMode === 'edenfs'
						? 'bg-background text-foreground shadow-xs'
						: 'text-muted-foreground hover:text-foreground'}"
				>
					EdenFS
				</button>
				{#if endpoints.git_enabled}
					<button
						type="button"
						onclick={() => (cloneMode = 'git')}
						class="cursor-pointer rounded-md px-3 py-1 font-medium transition {cloneMode === 'git'
							? 'bg-background text-foreground shadow-xs'
							: 'text-muted-foreground hover:text-foreground'}"
					>
						Git
					</button>
				{/if}
			</div>

			<div class="flex min-w-0 items-center justify-between gap-2 rounded-lg bg-zinc-950 px-3 py-2.5 font-mono text-xs text-zinc-100">
				<span class="min-w-0 flex-1 overflow-x-auto whitespace-nowrap">{cloneCommand}</span>
				<button
					type="button"
					onclick={() => copyText(cloneCommand, 'clone')}
					class="shrink-0 cursor-pointer text-zinc-400 hover:text-white"
					aria-label="Copy clone command"
				>
					{#if copiedClone}
						<CheckIcon class="size-4 text-emerald-400" />
					{:else}
						<CopyIcon class="size-4" />
					{/if}
				</button>
			</div>

			{#if cloneMode === 'git' && endpoints.lfs_enabled}
				<div class="min-w-0 space-y-1.5">
					<span class="text-xs font-medium text-muted-foreground">Git LFS endpoint</span>
					<div class="flex min-w-0 items-center justify-between gap-2 rounded-lg bg-zinc-950 px-3 py-2 font-mono text-xs text-zinc-100">
						<span class="min-w-0 flex-1 overflow-x-auto whitespace-nowrap">{lfsConfigCommand}</span>
						<button
							type="button"
							onclick={() => copyText(lfsConfigCommand, 'lfs')}
							class="shrink-0 cursor-pointer text-zinc-400 hover:text-white"
							aria-label="Copy LFS config command"
						>
							{#if copiedLfs}
								<CheckIcon class="size-4 text-emerald-400" />
							{:else}
								<CopyIcon class="size-4" />
							{/if}
						</button>
					</div>
				</div>
			{/if}

			<p class="text-xs text-muted-foreground">
				Need to authenticate? Run the{' '}
				<a
					href={`/setup?client=${cloneMode === 'git' ? 'git' : 'sapling'}&repo=${encodeURIComponent(repo)}`}
					onclick={() => (cloneOpen = false)}
					class="font-medium text-foreground underline underline-offset-2 hover:opacity-80"
				>
					Auth setup guide
				</a>{' '}
				to generate an access token and configure{' '}
				{#if cloneMode === 'git'}
					<code class="font-mono">~/.gitconfig</code>.
				{:else}
					<code class="font-mono">sapling.conf</code>.
				{/if}
			</p>
		</div>
	</Dialog.Content>
</Dialog.Root>

<!-- Commit Diff Side Sheet powered by @pierre/diffs -->
<Sheet.Root open={diffOpen} onOpenChange={handleDiffOpenChange}>
	<Sheet.Content
		side="right"
		showCloseButton={false}
		class="flex flex-col gap-0 border-zinc-800 bg-zinc-950 p-0 text-zinc-100 data-[side=right]:w-[96vw] data-[side=right]:sm:max-w-[92vw]"
	>
		<div class="flex shrink-0 items-center justify-between gap-4 border-b border-zinc-800 bg-zinc-950 px-4 py-2.5">
			<div class="flex min-w-0 items-center gap-2.5">
				<Sheet.Title
					class="shrink-0 rounded-full border border-zinc-800 bg-zinc-900 px-3 py-1 font-mono text-xs font-semibold text-zinc-100"
				>
					{(diffCommit?.id || urlCommit).slice(0, 12) || 'diff'}
				</Sheet.Title>

				<button
					type="button"
					onclick={() => {
						const id = diffCommit?.id || urlCommit;
						if (id) {
							copyText(
								`${window.location.origin}/repos/${encodeURIComponent(repo)}/commit/${encodeURIComponent(id)}`,
								'link'
							);
						}
					}}
					title="Copy commit link"
					aria-label="Copy commit link"
					class="inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-full border border-zinc-800 bg-zinc-900 text-zinc-300 transition hover:bg-zinc-800 hover:text-white"
				>
					{#if copiedLink}
						<CheckIcon class="size-3.5 text-emerald-400" />
					{:else if !authRequired && !accessDenied}
						<LinkIcon class="size-3.5" />
					{/if}
				</button>

				{#if diffCommit && (diffCommit.message || diffCommit.author)}
					<div class="min-w-0">
						<p class="truncate text-xs font-medium text-white">
							{diffCommit.message.split('\n')[0]}
						</p>
						<p class="truncate text-[11px] text-zinc-400">
							{diffCommit.author}{#if diffCommit.date} · {diffCommit.date}{/if}
						</p>
					</div>
				{/if}
			</div>

			<div class="flex shrink-0 items-center gap-2">
				<div class="inline-flex rounded-full border border-zinc-800 bg-zinc-900 p-0.5 text-[11px]">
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

				<Sheet.Close
					class="inline-flex size-8 items-center justify-center rounded-full border border-zinc-800 bg-zinc-900 text-zinc-300 transition hover:bg-zinc-800 hover:text-white"
					aria-label="Close"
				>
					<XIcon class="size-4" />
				</Sheet.Close>
			</div>
		</div>

		<div class="min-h-0 flex-1 overflow-hidden">
			{#if diffLoading}
				<div class="flex h-full items-center justify-center font-mono text-xs text-zinc-500">
					Loading diff...
				</div>
			{:else if !authRequired && !accessDenied}
				<PierreDiffViewer patch={diffText} {diffStyle} />
			{/if}
		</div>
	</Sheet.Content>
</Sheet.Root>
