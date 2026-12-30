<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import {
		miloApi,
		getApiBase,
		type RepoEntry,
		type RepoVisibility,
		type UserEntry
	} from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import Trash2Icon from '@lucide/svelte/icons/trash-2';
	import ShieldIcon from '@lucide/svelte/icons/shield';
	import ShieldCheckIcon from '@lucide/svelte/icons/shield-check';
	import InfoIcon from '@lucide/svelte/icons/info';
	import LockIcon from '@lucide/svelte/icons/lock';
	import GlobeIcon from '@lucide/svelte/icons/globe';
	import UserIcon from '@lucide/svelte/icons/user';
	import UserXIcon from '@lucide/svelte/icons/user-x';
	import XIcon from '@lucide/svelte/icons/x';

	let repos = $state<RepoEntry[]>([]);
	let users = $state<UserEntry[]>([]);
	let liveScsRepos = $state<string[] | null>(null);
	let loading = $state(true);
	let connectionError = $state<string | null>(null);
	let actionNotice = $state<string | null>(null);

	// Selection & tab state
	let selectedRepoName = $state<string>('');
	let activeTab = $state<'info' | 'acl'>('info');

	// Editable repo settings & ACL state
	let editDesc = $state('');
	let editVisibility = $state<RepoVisibility>('private');
	let editReadOnly = $state(false);
	let editReaders = $state<Set<string>>(new Set());
	let editWriters = $state<Set<string>>(new Set());
	let saving = $state(false);
	let saveError = $state<string | null>(null);

	// Create modal state
	let createOpen = $state(false);
	let newRepoName = $state('');
	let newRepoDesc = $state('');
	let newRepoScheme = $state<'HG' | 'GIT' | 'BONSAI'>('HG');
	let newRepoVisibility = $state<RepoVisibility>('private');
	let newRepoReadOnly = $state(false);
	let addingRepo = $state(false);
	let createError = $state<string | null>(null);

	// Delete modal state
	let deleteTarget = $state<string | null>(null);
	let deleteConfirmInput = $state('');
	let deletingRepo = $state(false);

	let liveRepoSet = $derived(new Set(liveScsRepos ?? []));
	let selectedRepo = $derived(repos.find((r) => r.name === selectedRepoName) ?? null);
	let adminUsers = $derived(users.filter((u) => u.role === 'admin'));
	let standardUsers = $derived(users.filter((u) => u.role !== 'admin'));

	function setsEqual(a: Set<string>, b: Iterable<string>): boolean {
		const other = new Set(b);
		if (a.size !== other.size) return false;
		for (const item of a) {
			if (!other.has(item)) return false;
		}
		return true;
	}

	let isDirty = $derived.by(() => {
		if (!selectedRepo) return false;
		const origVis: RepoVisibility = selectedRepo.visibility === 'public' ? 'public' : 'private';
		return (
			editDesc.trim() !== (selectedRepo.description ?? '').trim() ||
			editVisibility !== origVis ||
			editReadOnly !== selectedRepo.readonly ||
			!setsEqual(editReaders, selectedRepo.acl?.readers ?? []) ||
			!setsEqual(editWriters, selectedRepo.acl?.writers ?? [])
		);
	});

	function loadRepoIntoForm(repo: RepoEntry) {
		selectedRepoName = repo.name;
		editDesc = repo.description ?? '';
		editVisibility = repo.visibility === 'public' ? 'public' : 'private';
		editReadOnly = repo.readonly;
		editReaders = new Set(repo.acl?.readers ?? []);
		editWriters = new Set(repo.acl?.writers ?? []);
		saveError = null;
	}

	function syncUrl(repoName: string, tab: 'info' | 'acl') {
		const params = new URLSearchParams();
		if (repoName) params.set('repo', repoName);
		if (tab === 'acl') params.set('tab', 'acl');
		const qs = params.toString();
		goto(`${resolve('/repositories')}${qs ? `?${qs}` : ''}`, { replaceState: true });
	}

	function selectRepo(repo: RepoEntry) {
		loadRepoIntoForm(repo);
		actionNotice = null;
		syncUrl(repo.name, activeTab);
	}

	function selectTab(tab: 'info' | 'acl') {
		activeTab = tab;
		if (selectedRepoName) {
			syncUrl(selectedRepoName, tab);
		}
	}

	function toggleGuestRead() {
		editVisibility = editVisibility === 'public' ? 'private' : 'public';
	}

	function toggleReader(username: string) {
		const next = new Set(editReaders);
		if (next.has(username)) next.delete(username);
		else next.add(username);
		editReaders = next;
	}

	function toggleWriter(username: string) {
		const next = new Set(editWriters);
		if (next.has(username)) {
			next.delete(username);
		} else {
			next.add(username);
			const nextReaders = new Set(editReaders);
			nextReaders.add(username);
			editReaders = nextReaders;
		}
		editWriters = next;
	}

	function userHasWrite(username: string): boolean {
		return !editReadOnly && editWriters.has(username);
	}

	function userHasRead(username: string): boolean {
		return editVisibility === 'public' || editReaders.has(username) || editWriters.has(username);
	}

	async function refreshRepos(forceReloadForm = false) {
		try {
			const [st, repoRes, userRes] = await Promise.all([
				miloApi.getStatus(),
				miloApi.listRepos(),
				miloApi.listUsers().catch(() => ({ users: [] as UserEntry[] }))
			]);
			repos = repoRes.repos ?? [];
			users = userRes.users ?? [];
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

			const requestedRepo = page.url.searchParams.get('repo');
			const current =
				repos.find((r) => r.name === selectedRepoName) ??
				(requestedRepo ? repos.find((r) => r.name === requestedRepo) : undefined) ??
				repos[0];

			if (current) {
				if (current.name !== selectedRepoName || forceReloadForm) {
					loadRepoIntoForm(current);
				}
			} else {
				selectedRepoName = '';
			}
		} catch (err) {
			connectionError = err instanceof Error ? err.message : 'Failed to connect to milo-server';
		} finally {
			loading = false;
		}
	}

	async function handleSaveRepo(e: SubmitEvent) {
		e.preventDefault();
		if (!selectedRepo) return;
		saving = true;
		saveError = null;
		actionNotice = null;
		try {
			const updated = await miloApi.updateRepo(selectedRepo.name, {
				description: editDesc.trim(),
				visibility: editVisibility,
				readonly: editReadOnly,
				acl: {
					readers: Array.from(editReaders).sort(),
					writers: Array.from(editWriters).sort()
				}
			});
			repos = repos.map((r) => (r.name === updated.name ? updated : r));
			loadRepoIntoForm(updated);
			actionNotice = `Saved "${updated.name}" and regenerated Mononoke ACLs.`;
		} catch (err) {
			saveError = err instanceof Error ? err.message : String(err);
		} finally {
			saving = false;
		}
	}

	async function handleCreateRepo(e: SubmitEvent) {
		e.preventDefault();
		if (!newRepoName.trim()) return;
		addingRepo = true;
		createError = null;
		actionNotice = null;
		try {
			const created = await miloApi.createRepo({
				name: newRepoName.trim(),
				description: newRepoDesc.trim() || undefined,
				visibility: newRepoVisibility,
				readonly: newRepoReadOnly,
				default_commit_identity_scheme: newRepoScheme
			});
			newRepoName = '';
			newRepoDesc = '';
			newRepoScheme = 'HG';
			newRepoVisibility = 'private';
			newRepoReadOnly = false;
			createOpen = false;
			actionNotice = `Created "${created.name}" and updated Mononoke config & ACLs.`;
			await refreshRepos();
			const match = repos.find((r) => r.name === created.name);
			if (match) selectRepo(match);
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
			if (selectedRepoName === name) {
				selectedRepoName = '';
			}
			actionNotice = `Removed "${name}".`;
			await refreshRepos(true);
		} catch (err) {
			actionNotice = err instanceof Error ? err.message : String(err);
		} finally {
			deletingRepo = false;
		}
	}

	onMount(() => {
		if (page.url.searchParams.get('tab') === 'acl') {
			activeTab = 'acl';
		}
		refreshRepos();
		const timer = setInterval(() => refreshRepos(false), 5000);
		return () => clearInterval(timer);
	});
</script>

<svelte:head>
	<title>Repositories — Milo Admin</title>
	<meta name="description" content="Manage Mononoke repositories and ACLs." />
</svelte:head>

<div class="flex min-h-0 flex-1 flex-col lg:flex-row">
	<!-- Left Pane: Edge-to-Edge Repository List -->
	<aside class="flex h-56 shrink-0 flex-col border-b border-border lg:h-full lg:w-64 lg:border-r lg:border-b-0">
		<div class="flex h-12 shrink-0 items-center justify-between border-b border-border px-4">
			<span class="text-sm font-semibold tracking-tight text-foreground">
				Repositories
				{#if repos.length > 0}
					<span class="ml-1 font-normal text-muted-foreground">{repos.length}</span>
				{/if}
			</span>
			<div class="flex items-center gap-0.5">
				<button
					type="button"
					disabled={!!connectionError}
					onclick={() => {
						createError = null;
						createOpen = true;
					}}
					title="New repository"
					aria-label="New repository"
					class="inline-flex size-7 cursor-pointer items-center justify-center text-muted-foreground transition hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
				>
					<PlusIcon class="size-4" strokeWidth={2.25} />
				</button>
				<button
					type="button"
					onclick={() => refreshRepos(false)}
					title="Refresh"
					aria-label="Refresh"
					class="inline-flex size-7 cursor-pointer items-center justify-center text-muted-foreground transition hover:bg-accent hover:text-foreground"
				>
					<RefreshCwIcon class="size-3.5" strokeWidth={2.25} />
				</button>
			</div>
		</div>

		<div class="min-h-0 flex-1 overflow-y-auto">
			{#if loading && repos.length === 0}
				<div class="px-4 py-6 text-xs text-muted-foreground">Loading...</div>
			{:else if repos.length === 0}
				<div class="px-4 py-6 text-xs text-muted-foreground">No repositories.</div>
			{:else}
				<ul>
					{#each repos as repo (repo.name)}
						<li>
							<button
								type="button"
								onclick={() => selectRepo(repo)}
								class="flex w-full cursor-pointer items-center justify-between gap-2 px-4 py-2 text-left text-sm transition {repo.name ===
								selectedRepoName
									? 'bg-accent font-medium text-accent-foreground'
									: 'text-foreground hover:bg-muted/50'}"
							>
								<div class="flex min-w-0 items-center gap-2">
									{#if liveRepoSet.has(repo.name)}
										<span class="size-1.5 shrink-0 rounded-full bg-emerald-500" title="Live in SCS"></span>
									{/if}
									<span class="truncate">{repo.name}</span>
								</div>
								{#if repo.visibility === 'public'}
									<GlobeIcon class="size-3.5 shrink-0 text-sky-500" />
								{:else}
									<LockIcon class="size-3.5 shrink-0 text-muted-foreground/70" />
								{/if}
							</button>
						</li>
					{/each}
				</ul>
			{/if}
		</div>
	</aside>

	<!-- Right Pane: Edge-to-Edge Info / ACL -->
	<div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background">
		{#if connectionError}
			<div class="border-b border-destructive/40 bg-destructive/10 px-5 py-3 text-xs text-destructive">
				Cannot reach milo-server at {getApiBase()}: {connectionError}
			</div>
		{/if}

		{#if actionNotice}
			<div class="flex items-center justify-between border-b border-border bg-muted/40 px-5 py-2 text-xs text-foreground">
				<span>{actionNotice}</span>
				<button
					type="button"
					onclick={() => (actionNotice = null)}
					class="inline-flex size-5 cursor-pointer items-center justify-center text-muted-foreground hover:text-foreground"
					aria-label="Close"
				>
					<XIcon class="size-3.5" />
				</button>
			</div>
		{/if}

		{#if !selectedRepo}
			<div class="flex flex-1 items-center justify-center text-sm text-muted-foreground">
				{loading ? 'Loading repositories...' : 'Select a repository to view its info and ACL.'}
			</div>
		{:else}
			<!-- Top Bar: Repo Name + Tabs -->
			<div class="flex h-12 shrink-0 items-center justify-between gap-4 border-b border-border px-5">
				<div class="flex h-full items-center gap-5">
					<div class="flex items-center gap-2">
						<span class="text-sm font-semibold text-foreground">{selectedRepo.name}</span>
						<span class="text-xs text-muted-foreground">
							{selectedRepo.visibility === 'public' ? 'Public' : 'Private'}
						</span>
						{#if selectedRepo.readonly}
							<span class="text-xs text-amber-600 dark:text-amber-400">· Read-only</span>
						{/if}
					</div>

					<div class="flex h-full items-center gap-1" role="tablist">
						<button
							type="button"
							role="tab"
							aria-selected={activeTab === 'info'}
							onclick={() => selectTab('info')}
							class="relative inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-sm font-medium transition {activeTab ===
							'info'
								? 'text-foreground'
								: 'text-muted-foreground hover:text-foreground'}"
						>
							<InfoIcon class="size-3.5" />
							Info
							{#if activeTab === 'info'}
								<span class="absolute inset-x-0 bottom-0 h-0.5 bg-foreground"></span>
							{/if}
						</button>

						<button
							type="button"
							role="tab"
							aria-selected={activeTab === 'acl'}
							onclick={() => selectTab('acl')}
							class="relative inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-sm font-medium transition {activeTab ===
							'acl'
								? 'text-foreground'
								: 'text-muted-foreground hover:text-foreground'}"
						>
							<ShieldIcon class="size-3.5" />
							ACL
							{#if activeTab === 'acl'}
								<span class="absolute inset-x-0 bottom-0 h-0.5 bg-foreground"></span>
							{/if}
						</button>
					</div>
				</div>
			</div>

			{#if saveError}
				<div class="border-b border-destructive/40 bg-destructive/10 px-5 py-2.5 text-xs text-destructive">
					{saveError}
				</div>
			{/if}

			<!-- Scrollable Body -->
			<div class="min-h-0 flex-1 overflow-y-auto">
				{#if activeTab === 'info'}
					<form onsubmit={handleSaveRepo} class="divide-y divide-border">
						<!-- Metadata Strip -->
						<div class="grid grid-cols-2 gap-6 px-5 py-4 sm:grid-cols-4">
							<div>
								<div class="text-xs text-muted-foreground">Repo ID</div>
								<div class="mt-0.5 font-mono text-sm font-medium text-foreground">{selectedRepo.id}</div>
							</div>
							<div>
								<div class="text-xs text-muted-foreground">Commit Scheme</div>
								<div class="mt-0.5 font-mono text-sm font-medium text-foreground">
									{selectedRepo.default_commit_identity_scheme || 'HG'}
								</div>
							</div>
							<div>
								<div class="text-xs text-muted-foreground">Visibility</div>
								<div class="mt-0.5 text-sm font-medium text-foreground">
									{selectedRepo.visibility === 'public' ? 'Public' : 'Private'}
								</div>
							</div>
							<div>
								<div class="text-xs text-muted-foreground">SCS Status</div>
								<div class="mt-0.5 text-sm font-medium text-foreground">
									{liveRepoSet.has(selectedRepo.name) ? 'Live' : 'Not loaded'}
								</div>
							</div>
						</div>

						<!-- General Settings -->
						<div class="max-w-xl space-y-4 px-5 py-5">
							<div class="space-y-1.5">
								<label for="info-repo-desc" class="text-xs font-medium text-muted-foreground">
									Description
								</label>
								<Input
									id="info-repo-desc"
									bind:value={editDesc}
									placeholder="Optional repository description"
									disabled={saving}
								/>
							</div>

							<label class="flex cursor-pointer items-center gap-2 text-sm text-foreground">
								<input type="checkbox" bind:checked={editReadOnly} disabled={saving} />
								<span>Read-only <span class="text-xs text-muted-foreground">(blocks non-admin pushes)</span></span>
							</label>

							<div class="flex items-center gap-2 pt-1">
								<Button type="submit" size="sm" disabled={saving || !isDirty}>
									{saving ? 'Saving...' : 'Save'}
								</Button>
								{#if isDirty}
									<Button
										type="button"
										variant="ghost"
										size="sm"
										disabled={saving}
										onclick={() => selectedRepo && loadRepoIntoForm(selectedRepo)}
									>
										Reset
									</Button>
								{/if}
							</div>
						</div>

						<!-- Danger Zone -->
						<div class="flex flex-wrap items-center justify-between gap-4 px-5 py-5">
							<div>
								<div class="text-sm font-medium text-foreground">Remove repository</div>
								<p class="mt-0.5 text-xs text-muted-foreground">
									Remove <span class="font-mono text-foreground">{selectedRepo.name}</span> from Milo and regenerate Mononoke configs.
								</p>
							</div>
							<Button
								type="button"
								variant="ghost"
								size="sm"
								class="text-destructive hover:bg-destructive/10 hover:text-destructive"
								onclick={() => {
									deleteConfirmInput = '';
									deleteTarget = selectedRepo?.name ?? null;
								}}
							>
								<Trash2Icon class="size-3.5" />
								Remove
							</Button>
						</div>
					</form>
				{:else}
					<!-- ACL Tab -->
					<form onsubmit={handleSaveRepo} class="flex min-h-full flex-col">
						<!-- Visibility Row -->
						<div class="flex flex-wrap items-center justify-between gap-4 border-b border-border px-5 py-4">
							<div>
								<div class="text-sm font-medium text-foreground">Visibility</div>
								<p class="mt-0.5 text-xs text-muted-foreground">
									{editVisibility === 'public'
										? 'Public — anyone including guests can read this repository.'
										: 'Private — requires login and read permission (or admin role).'}
								</p>
							</div>
							<RadioGroup.Root
								bind:value={editVisibility}
								disabled={saving}
								class="flex items-center gap-5"
							>
								<label for="vis-private" class="flex cursor-pointer items-center gap-2 text-sm text-foreground">
									<RadioGroup.Item value="private" id="vis-private" />
									<span>Private</span>
								</label>
								<label for="vis-public" class="flex cursor-pointer items-center gap-2 text-sm text-foreground">
									<RadioGroup.Item value="public" id="vis-public" />
									<span>Public</span>
								</label>
							</RadioGroup.Root>
						</div>

						<!-- Edge-to-Edge Permissions Matrix -->
						<div class="flex-1 overflow-x-auto">
							<table class="w-full text-left text-sm">
								<thead>
									<tr class="border-b border-border bg-muted/30 text-xs font-medium text-muted-foreground">
										<th class="px-5 py-2.5">Principal</th>
										<th class="px-4 py-2.5">Role</th>
										<th class="px-4 py-2.5 text-center">Read</th>
										<th class="px-4 py-2.5 text-center">Write</th>
										<th class="px-5 py-2.5 text-right">Effective Access</th>
									</tr>
								</thead>
								<tbody class="divide-y divide-border">
									<!-- Guest Row -->
									<tr class="bg-muted/15">
										<td class="px-5 py-3">
											<div class="flex items-center gap-2.5">
												{#if editVisibility === 'public'}
													<GlobeIcon class="size-4 shrink-0 text-sky-500" />
												{:else}
													<UserXIcon class="size-4 shrink-0 text-muted-foreground" />
												{/if}
												<div>
													<div class="font-medium text-foreground">Guest</div>
													<div class="text-[11px] text-muted-foreground">
														Unauthenticated Forge, Git &amp; SLAPI visitors
													</div>
												</div>
											</div>
										</td>
										<td class="px-4 py-3 text-xs text-muted-foreground">unauthenticated</td>
										<td class="px-4 py-3 text-center">
											<input
												type="checkbox"
												checked={editVisibility === 'public'}
												disabled={saving}
												onchange={toggleGuestRead}
												aria-label="Guest read access (toggles public/private visibility)"
												title="Toggles repository visibility between Public and Private"
											/>
										</td>
										<td class="px-4 py-3 text-center">
											<input
												type="checkbox"
												checked={false}
												disabled
												aria-label="Guest write access (never allowed)"
												title="Guests can never push or write"
											/>
										</td>
										<td class="px-5 py-3 text-right text-xs">
											{#if editVisibility === 'public'}
												<span class="font-medium text-sky-600 dark:text-sky-400">Read-only (public)</span>
											{:else}
												<span class="text-muted-foreground">No access (login required)</span>
											{/if}
										</td>
									</tr>

									<!-- Admin Rows -->
									{#each adminUsers as u (u.username)}
										<tr>
											<td class="px-5 py-3">
												<div class="flex items-center gap-2.5">
													<ShieldCheckIcon class="size-4 shrink-0 text-emerald-500" />
													<span class="font-medium text-foreground">{u.username}</span>
												</div>
											</td>
											<td class="px-4 py-3 text-xs text-emerald-600 dark:text-emerald-400">admin</td>
											<td class="px-4 py-3 text-center">
												<input type="checkbox" checked disabled aria-label="{u.username} read access" />
											</td>
											<td class="px-4 py-3 text-center">
												<input type="checkbox" checked disabled aria-label="{u.username} write access" />
											</td>
											<td class="px-5 py-3 text-right text-xs font-medium text-emerald-600 dark:text-emerald-400">
												Full access (admin)
											</td>
										</tr>
									{/each}

									<!-- Standard User Rows -->
									{#each standardUsers as u (u.username)}
										<tr>
											<td class="px-5 py-3">
												<div class="flex items-center gap-2.5">
													<UserIcon class="size-4 shrink-0 text-muted-foreground" />
													<span class="font-medium text-foreground">{u.username}</span>
												</div>
											</td>
											<td class="px-4 py-3 text-xs text-muted-foreground">user</td>
											<td class="px-4 py-3 text-center">
												<input
													type="checkbox"
													checked={userHasRead(u.username)}
													disabled={saving || editVisibility === 'public' || editWriters.has(u.username)}
													onchange={() => toggleReader(u.username)}
													aria-label="{u.username} read access"
												/>
											</td>
											<td class="px-4 py-3 text-center">
												<input
													type="checkbox"
													checked={editWriters.has(u.username)}
													disabled={saving || editReadOnly}
													onchange={() => toggleWriter(u.username)}
													aria-label="{u.username} write access"
												/>
											</td>
											<td class="px-5 py-3 text-right text-xs">
												{#if userHasWrite(u.username)}
													<span class="font-medium text-emerald-600 dark:text-emerald-400">Read &amp; Write</span>
												{:else if userHasRead(u.username)}
													<span class="font-medium text-sky-600 dark:text-sky-400">
														{#if editReadOnly && editWriters.has(u.username)}
															Read-only (repo locked)
														{:else if editVisibility === 'public' && !editReaders.has(u.username)}
															Read-only (via public)
														{:else}
															Read-only
														{/if}
													</span>
												{:else}
													<span class="text-muted-foreground">No access</span>
												{/if}
											</td>
										</tr>
									{/each}
								</tbody>
							</table>

							{#if standardUsers.length === 0}
								<div class="border-t border-border px-5 py-3 text-xs text-muted-foreground">
									No standard users yet. Create users on the
									<a href={resolve('/users')} class="underline underline-offset-2 hover:text-foreground">Users</a>
									page to assign per-user ACLs.
								</div>
							{/if}
						</div>

						<!-- Sticky Bottom Save Bar -->
						<div class="flex shrink-0 items-center justify-between gap-3 border-t border-border px-5 py-3">
							<span class="text-xs text-muted-foreground">
								{isDirty ? `Unsaved changes for ${selectedRepo.name}.` : 'All changes saved.'}
							</span>
							<div class="flex items-center gap-2">
								<Button
									type="button"
									variant="ghost"
									size="sm"
									disabled={saving || !isDirty}
									onclick={() => selectedRepo && loadRepoIntoForm(selectedRepo)}
								>
									Reset
								</Button>
								<Button type="submit" size="sm" disabled={saving || !isDirty}>
									{saving ? 'Saving...' : 'Save ACL'}
								</Button>
							</div>
						</div>
					</form>
				{/if}
			</div>
		{/if}
	</div>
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
				<label for="repo-visibility" class="text-xs font-medium text-muted-foreground">Visibility</label>
				<select
					id="repo-visibility"
					bind:value={newRepoVisibility}
					disabled={addingRepo}
					class="h-9 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground"
				>
					<option value="private">Private (default — admins &amp; granted users only)</option>
					<option value="public">Public (anyone including guests can read)</option>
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
