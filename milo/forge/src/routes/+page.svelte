<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { forgeApi, getApiBase } from '#lib/api.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import FolderGit2Icon from '@lucide/svelte/icons/folder-git-2';
	import SearchIcon from '@lucide/svelte/icons/search';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';

	let repos = $state<string[]>([]);
	let query = $state('');
	let loading = $state(true);
	let error = $state<string | null>(null);

	let filtered = $derived(
		query.trim()
			? repos.filter((r) => r.toLowerCase().includes(query.trim().toLowerCase()))
			: repos
	);

	async function loadRepos() {
		loading = true;
		error = null;
		try {
			repos = await forgeApi.listRepos();
		} catch (err) {
			error = err instanceof Error ? err.message : 'Unable to reach SCS via milo-server';
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		loadRepos();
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
			<div class="p-8 text-center text-sm text-muted-foreground">
				{repos.length === 0 ? 'No repositories served by SCS yet.' : 'No matching repositories.'}
			</div>
		{:else}
			<ul class="divide-y divide-border">
				{#each filtered as repo (repo)}
					<li>
						<a
							href={resolve('/repos/[repo]', { repo })}
							class="flex items-center justify-between gap-4 px-4 py-3.5 transition-colors hover:bg-muted/40"
						>
							<div class="flex items-center gap-3">
								<FolderGit2Icon class="size-4 text-muted-foreground" />
								<span class="text-sm font-medium text-foreground">{repo}</span>
							</div>
							<ChevronRightIcon class="size-4 text-muted-foreground" />
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</div>

<button
	type="button"
	onclick={loadRepos}
	title="Refresh"
	aria-label="Refresh"
	class="fixed right-5 bottom-5 z-20 inline-flex size-10 cursor-pointer items-center justify-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-md backdrop-blur-md transition hover:bg-accent hover:text-foreground"
>
	<RefreshCwIcon class="size-4" strokeWidth={2.5} />
</button>
