<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { forgeApi, getApiBase, type AuthUser, type ForgeRepoMeta } from '#lib/api.js';
	import { forgeCache } from '#lib/cache.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import FolderGit2Icon from '@lucide/svelte/icons/folder-git-2';
	import SearchIcon from '@lucide/svelte/icons/search';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
	import LockIcon from '@lucide/svelte/icons/lock';
	import GlobeIcon from '@lucide/svelte/icons/globe';
	import LogInIcon from '@lucide/svelte/icons/log-in';

	let repos = $state<ForgeRepoMeta[]>(forgeCache.repoList ?? []);
	let user = $state<AuthUser | null>(null);
	let query = $state('');
	let loading = $state(forgeCache.repoList === null);
	let error = $state<string | null>(null);

	let filtered = $derived(
		query.trim()
			? repos.filter((r) => r.name.toLowerCase().includes(query.trim().toLowerCase()))
			: repos
	);

	async function loadRepos(forceSpinner = false) {
		if (forceSpinner || repos.length === 0) {
			loading = true;
		}
		error = null;
		try {
			const [meRes, meta] = await Promise.all([
				forgeApi.me().catch(() => ({ user: null })),
				forgeApi.listRepoMeta()
			]);
			user = meRes.user;
			repos = meta;
			forgeCache.repoList = meta;
			for (const m of meta) {
				forgeCache.repoMeta.set(m.name, m);
			}
		} catch (err) {
			error = err instanceof Error ? err.message : 'Unable to reach SCS via milo-server';
		} finally {
			loading = false;
		}
	}

	function openSignIn() {
		window.dispatchEvent(new CustomEvent('milo:open-login'));
	}

	onMount(() => {
		loadRepos();
		const onAuthChanged = () => loadRepos();
		window.addEventListener('milo:auth-changed', onAuthChanged);
		return () => window.removeEventListener('milo:auth-changed', onAuthChanged);
	});
</script>

<svelte:head>
	<title>Repositories — Milo Forge</title>
	<meta name="description" content="Browse Mononoke repositories." />
</svelte:head>

<div class="w-full space-y-5">
	<div class="flex flex-wrap items-center justify-between gap-4">
		<h1 class="text-2xl font-semibold tracking-tight text-foreground">Repositories</h1>

		<div class="relative w-full sm:w-64">
			<SearchIcon class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
			<Input bind:value={query} placeholder="Filter repositories..." class="pl-9" />
		</div>
	</div>

	{#if error}
		<div class="rounded-xl border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
			<p class="font-medium">Could not load repositories from {getApiBase()}</p>
			<p class="mt-1 text-xs opacity-90">{error}</p>
		</div>
	{/if}

	<div class="overflow-hidden rounded-xl border border-border bg-card text-card-foreground">
		{#if loading && repos.length === 0}
			<div class="p-8 text-center text-sm text-muted-foreground">Loading repositories...</div>
		{:else if filtered.length === 0}
			<div class="flex flex-col items-center gap-3 p-8 text-center text-sm text-muted-foreground">
				{#if repos.length === 0}
					<p>
						{user
							? 'No repositories available yet.'
							: 'No public repositories available. Sign in to browse private repositories.'}
					</p>
					{#if !user}
						<Button variant="outline" size="sm" onclick={openSignIn}>
							<LogInIcon class="size-3.5" />
							Sign in
						</Button>
					{/if}
				{:else}
					<p>No matching repositories.</p>
				{/if}
			</div>
		{:else}
			<ul class="divide-y divide-border">
				{#each filtered as repo (repo.name)}
					<li>
						<a
							href={resolve('/repos/[repo]', { repo: repo.name })}
							class="flex items-center justify-between gap-4 px-4 py-3.5 transition-colors hover:bg-muted/40"
						>
							<div class="min-w-0 flex-1">
								<div class="flex items-center gap-2.5">
									<FolderGit2Icon class="size-4 shrink-0 text-muted-foreground" />
									<span class="truncate text-sm font-medium text-foreground">{repo.name}</span>
									{#if repo.visibility === 'public'}
										<span class="inline-flex items-center gap-1 rounded-full border border-border px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
											<GlobeIcon class="size-2.5" />
											Public
										</span>
									{:else}
										<span class="inline-flex items-center gap-1 rounded-full border border-border px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
											<LockIcon class="size-2.5" />
											Private
										</span>
									{/if}
								</div>
								{#if repo.description}
									<p class="mt-0.5 truncate pl-6.5 text-xs text-muted-foreground">{repo.description}</p>
								{/if}
							</div>
							<ChevronRightIcon class="size-4 shrink-0 text-muted-foreground" />
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</div>

<button
	type="button"
	onclick={() => loadRepos(true)}
	title="Refresh"
	aria-label="Refresh"
	class="fixed right-5 bottom-5 z-20 inline-flex size-10 cursor-pointer items-center justify-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-md backdrop-blur-md transition hover:bg-accent hover:text-foreground"
>
	<RefreshCwIcon class="size-4" strokeWidth={2.5} />
</button>
