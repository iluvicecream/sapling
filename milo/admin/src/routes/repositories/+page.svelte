<script lang="ts">
	import { onMount } from 'svelte';
	import { miloApi, getApiBase, type RepoEntry } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import Trash2Icon from '@lucide/svelte/icons/trash-2';
	import XIcon from '@lucide/svelte/icons/x';

	let repos = $state<RepoEntry[]>([]);
	let liveScsRepos = $state<string[] | null>(null);
	let loading = $state(true);
	let connectionError = $state<string | null>(null);
	let actionNotice = $state<string | null>(null);

	let createOpen = $state(false);
	let newRepoName = $state('');
	let newRepoDesc = $state('');
	let newRepoScheme = $state<'HG' | 'GIT' | 'BONSAI'>('HG');
	let newRepoReadOnly = $state(false);
	let addingRepo = $state(false);
	let createError = $state<string | null>(null);

	let deleteTarget = $state<string | null>(null);
	let deleteConfirmInput = $state('');
	let deletingRepo = $state(false);

	let liveRepoSet = $derived(new Set(liveScsRepos ?? []));

	async function refreshRepos() {
		try {
			const [st, repoRes] = await Promise.all([miloApi.getStatus(), miloApi.listRepos()]);
			repos = repoRes.repos ?? [];
			connectionError = null;

			const scsSvc = st.services.find((s) => s.name === 'scs');
			if (scsSvc?.state === 'running') {
				try {
					const live = await miloApi.getLiveScsRepos();
					liveScsRepos = live.repos ?? [];
				} catch {
					liveScsRepos = null;
				}
			} else {
				liveScsRepos = null;
			}
		} catch (err) {
			connectionError = err instanceof Error ? err.message : 'Failed to connect to milo-server';
		} finally {
			loading = false;
		}
	}

	async function handleCreateRepo(e: SubmitEvent) {
		e.preventDefault();
		if (!newRepoName.trim()) return;
		addingRepo = true;
		createError = null;
		actionNotice = null;
		try {
			await miloApi.createRepo({
				name: newRepoName.trim(),
				description: newRepoDesc.trim() || undefined,
				readonly: newRepoReadOnly,
				default_commit_identity_scheme: newRepoScheme
			});
			newRepoName = '';
			newRepoDesc = '';
			newRepoScheme = 'HG';
			newRepoReadOnly = false;
			createOpen = false;
			actionNotice = 'Repository added and Mononoke config updated.';
			await refreshRepos();
		} catch (err) {
			createError = err instanceof Error ? err.message : String(err);
		} finally {
			addingRepo = false;
		}
	}

	async function confirmDeleteRepo() {
		if (!deleteTarget || deleteConfirmInput !== deleteTarget) return;
		const name = deleteTarget;
		deletingRepo = true;
		actionNotice = null;
		try {
			await miloApi.deleteRepo(name);
			deleteTarget = null;
			deleteConfirmInput = '';
			actionNotice = `Removed repository "${name}".`;
			await refreshRepos();
		} catch (err) {
			actionNotice = err instanceof Error ? err.message : String(err);
		} finally {
			deletingRepo = false;
		}
	}

	onMount(() => {
		refreshRepos();
		const timer = setInterval(refreshRepos, 5000);
		return () => clearInterval(timer);
	});
</script>

<svelte:head>
	<title>Repositories — Milo Admin</title>
	<meta name="description" content="Manage Mononoke repositories." />
</svelte:head>

<div class="w-full space-y-6">
	<div class="flex flex-wrap items-center justify-between gap-4">
		<h1 class="text-2xl font-semibold tracking-tight text-foreground">Repositories</h1>
	</div>

	{#if connectionError}
		<div class="rounded-xl border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
			<p class="font-medium">Cannot reach milo-server at {getApiBase()}</p>
			<p class="mt-1 text-xs opacity-90">{connectionError}</p>
		</div>
	{/if}

	{#if actionNotice}
		<div class="flex items-center justify-between rounded-xl border border-border bg-muted/50 px-4 py-2.5 text-sm text-foreground">
			<span>{actionNotice}</span>
			<button
				type="button"
				onclick={() => (actionNotice = null)}
				class="inline-flex size-6 items-center justify-center rounded-md text-muted-foreground transition hover:bg-accent hover:text-foreground"
				aria-label="Close"
			>
				<XIcon class="size-4" strokeWidth={2.5} />
			</button>
		</div>
	{/if}

	<!-- Repositories List -->
	<div class="overflow-hidden rounded-xl border border-border bg-card text-card-foreground">
		{#if loading && repos.length === 0}
			<div class="p-6 text-center text-sm text-muted-foreground">Loading repositories...</div>
		{:else if repos.length === 0}
			<div class="p-6 text-center text-sm text-muted-foreground">No repositories configured.</div>
		{:else}
			<ul class="divide-y divide-border">
				{#each repos as repo (repo.name)}
					<li class="flex items-center justify-between gap-4 px-4 py-3.5 transition-colors hover:bg-muted/30">
						<div class="min-w-0">
							<div class="flex items-center gap-2">
								<span class="text-sm font-medium">{repo.name}</span>
								<span class="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
									id:{repo.id}
								</span>
								<span class="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
									{repo.default_commit_identity_scheme || 'HG'}
								</span>
								{#if repo.readonly}
									<span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[11px] text-amber-600 dark:text-amber-400">
										readonly
									</span>
								{/if}
								{#if liveRepoSet.has(repo.name)}
									<span class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[11px] text-emerald-600 dark:text-emerald-400">
										live in SCS
									</span>
								{/if}
							</div>
							{#if repo.description}
								<p class="mt-0.5 truncate text-xs text-muted-foreground">{repo.description}</p>
							{/if}
						</div>

						<Button
							variant="ghost"
							size="icon-sm"
							class="text-muted-foreground hover:text-destructive"
							onclick={() => {
								deleteConfirmInput = '';
								deleteTarget = repo.name;
							}}
							title="Remove repository"
							aria-label="Remove {repo.name}"
						>
							<Trash2Icon class="size-4" strokeWidth={2.5} />
						</Button>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</div>

<!-- Floating Top-Right Actions -->
<div class="fixed top-4 right-5 z-20 flex items-center gap-2">
	<button
		type="button"
		disabled={!!connectionError}
		onclick={() => {
			createError = null;
			createOpen = true;
		}}
		class="inline-flex h-10 cursor-pointer items-center gap-1.5 rounded-full border border-border bg-card/85 px-4 text-sm font-medium text-foreground shadow-md backdrop-blur-md transition hover:bg-accent disabled:pointer-events-none disabled:opacity-50"
	>
		<PlusIcon class="size-4" strokeWidth={2.5} />
		New
	</button>

	<button
		type="button"
		onclick={refreshRepos}
		title="Refresh"
		aria-label="Refresh"
		class="inline-flex size-10 cursor-pointer items-center justify-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-md backdrop-blur-md transition hover:bg-accent hover:text-foreground"
	>
		<RefreshCwIcon class="size-4" strokeWidth={2.5} />
	</button>
</div>

<!-- Create Repository Modal -->
<Dialog.Root bind:open={createOpen}>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>New Repository</Dialog.Title>
		</Dialog.Header>

		<form onsubmit={handleCreateRepo} class="space-y-4">
			{#if createError}
				<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
					{createError}
				</p>
			{/if}

			<div class="space-y-1.5">
				<label for="repo-name" class="text-xs font-medium text-muted-foreground">Name</label>
				<Input
					id="repo-name"
					bind:value={newRepoName}
					placeholder="e.g. myrepo"
					disabled={addingRepo}
					required
				/>
			</div>

			<div class="space-y-1.5">
				<label for="repo-scheme" class="text-xs font-medium text-muted-foreground">Commit Scheme</label>
				<select
					id="repo-scheme"
					bind:value={newRepoScheme}
					disabled={addingRepo}
					class="h-9 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground"
				>
					<option value="HG">HG (Sapling)</option>
					<option value="GIT">GIT</option>
					<option value="BONSAI">BONSAI</option>
				</select>
			</div>

			<div class="space-y-1.5">
				<label for="repo-desc" class="text-xs font-medium text-muted-foreground">Description</label>
				<Input
					id="repo-desc"
					bind:value={newRepoDesc}
					placeholder="Optional"
					disabled={addingRepo}
				/>
			</div>

			<label class="flex items-center gap-2 text-sm text-muted-foreground">
				<input type="checkbox" bind:checked={newRepoReadOnly} disabled={addingRepo} />
				Read-only
			</label>

			<Dialog.Footer>
				<Button type="submit" disabled={addingRepo || !newRepoName.trim()}>
					{addingRepo ? 'Creating...' : 'Create'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<!-- Confirm Delete Modal -->
<Dialog.Root
	open={deleteTarget !== null}
	onOpenChange={(open) => {
		if (!open && !deletingRepo) {
			deleteTarget = null;
			deleteConfirmInput = '';
		}
	}}
>
	<Dialog.Content class="sm:max-w-sm">
		<Dialog.Header>
			<Dialog.Title>Remove Repository</Dialog.Title>
			<Dialog.Description>
				Type <span class="font-mono font-medium text-foreground">{deleteTarget}</span> to confirm removing this repository.
			</Dialog.Description>
		</Dialog.Header>

		<form
			onsubmit={(e) => {
				e.preventDefault();
				confirmDeleteRepo();
			}}
			class="space-y-4"
		>
			<Input
				bind:value={deleteConfirmInput}
				placeholder={deleteTarget ?? ''}
				disabled={deletingRepo}
				autocomplete="off"
			/>

			<Dialog.Footer>
				<Button
					type="submit"
					class="bg-red-600 text-white hover:bg-red-700"
					disabled={deletingRepo || deleteConfirmInput !== deleteTarget}
				>
					{deletingRepo ? 'Removing...' : 'Remove'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
