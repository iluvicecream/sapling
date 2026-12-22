<script lang="ts">
	import { onMount } from 'svelte';
	import { miloApi, getApiBase, type UserEntry, type MintedCertResponse } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import Trash2Icon from '@lucide/svelte/icons/trash-2';
	import KeyRoundIcon from '@lucide/svelte/icons/key-round';
	import DownloadIcon from '@lucide/svelte/icons/download';
	import CopyIcon from '@lucide/svelte/icons/copy';
	import CheckIcon from '@lucide/svelte/icons/check';
	import XIcon from '@lucide/svelte/icons/x';

	let users = $state<UserEntry[]>([]);
	let loading = $state(true);
	let connectionError = $state<string | null>(null);
	let actionNotice = $state<string | null>(null);

	// Create user modal
	let createOpen = $state(false);
	let newUsername = $state('');
	let newPassword = $state('');
	let newRole = $state<'user' | 'admin'>('user');
	let creatingUser = $state(false);
	let createError = $state<string | null>(null);

	// Delete user modal
	let deleteTarget = $state<string | null>(null);
	let deleteConfirmInput = $state('');
	let deletingUser = $state(false);

	// Mint cert modal
	let mintTarget = $state<string | null>(null);
	let mintPassword = $state('');
	let mintTTLDays = $state(30);
	let minting = $state(false);
	let mintError = $state<string | null>(null);
	let minted = $state<MintedCertResponse | null>(null);
	let copiedConfig = $state(false);

	async function refreshUsers() {
		try {
			const res = await miloApi.listUsers();
			users = res.users ?? [];
			connectionError = null;
		} catch (err) {
			connectionError = err instanceof Error ? err.message : 'Failed to connect to milo-server';
		} finally {
			loading = false;
		}
	}

	async function handleCreateUser(e: SubmitEvent) {
		e.preventDefault();
		if (!newUsername.trim() || !newPassword) return;
		creatingUser = true;
		createError = null;
		actionNotice = null;
		try {
			await miloApi.createUser({
				username: newUsername.trim(),
				password: newPassword,
				role: newRole
			});
			newUsername = '';
			newPassword = '';
			newRole = 'user';
			createOpen = false;
			actionNotice = 'User created and Mononoke ACLs updated.';
			await refreshUsers();
		} catch (err) {
			createError = err instanceof Error ? err.message : String(err);
		} finally {
			creatingUser = false;
		}
	}

	async function confirmDeleteUser() {
		if (!deleteTarget || deleteConfirmInput !== deleteTarget) return;
		const name = deleteTarget;
		deletingUser = true;
		actionNotice = null;
		try {
			await miloApi.deleteUser(name);
			deleteTarget = null;
			deleteConfirmInput = '';
			actionNotice = `Removed user "${name}" and updated Mononoke ACLs.`;
			await refreshUsers();
		} catch (err) {
			actionNotice = err instanceof Error ? err.message : String(err);
		} finally {
			deletingUser = false;
		}
	}

	async function handleMintCert(e: SubmitEvent) {
		e.preventDefault();
		if (!mintTarget || !mintPassword) return;
		minting = true;
		mintError = null;
		try {
			minted = await miloApi.mintCert({
				username: mintTarget,
				password: mintPassword,
				ttl_days: Number(mintTTLDays) || 30
			});
			mintPassword = '';
		} catch (err) {
			mintError = err instanceof Error ? err.message : String(err);
		} finally {
			minting = false;
		}
	}

	function downloadText(filename: string, content: string) {
		const blob = new Blob([content], { type: 'application/x-pem-file' });
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = filename;
		a.click();
		URL.revokeObjectURL(url);
	}

	async function copySaplingConfig() {
		if (!minted) return;
		await navigator.clipboard.writeText(minted.sapling_config);
		copiedConfig = true;
		setTimeout(() => (copiedConfig = false), 1500);
	}

	onMount(() => {
		refreshUsers();
	});
</script>

<svelte:head>
	<title>Users — Milo Admin</title>
	<meta name="description" content="Manage Milo users and mint Sapling mTLS certificates." />
</svelte:head>

<div class="w-full space-y-6">
	<div class="flex flex-wrap items-center justify-between gap-4">
		<h1 class="text-2xl font-semibold tracking-tight text-foreground">Users</h1>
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

	<!-- Users List -->
	<div class="overflow-hidden rounded-xl border border-border bg-card text-card-foreground">
		{#if loading && users.length === 0}
			<div class="p-6 text-center text-sm text-muted-foreground">Loading users...</div>
		{:else if users.length === 0}
			<div class="p-6 text-center text-sm text-muted-foreground">No users yet.</div>
		{:else}
			<ul class="divide-y divide-border">
				{#each users as user (user.username)}
					<li class="flex items-center justify-between gap-4 px-4 py-3.5 transition-colors hover:bg-muted/30">
						<div class="min-w-0">
							<div class="flex items-center gap-2">
								<span class="text-sm font-medium">{user.username}</span>
								<span
									class="rounded px-1.5 py-0.5 text-[11px] font-medium uppercase {user.role === 'admin'
										? 'bg-black text-white dark:bg-white dark:text-black'
										: 'bg-muted text-muted-foreground'}"
								>
									{user.role}
								</span>
							</div>
							<p class="mt-0.5 truncate font-mono text-xs text-muted-foreground">
								{user.identity}
							</p>
						</div>

						<div class="flex shrink-0 items-center gap-1">
							<Button
								variant="ghost"
								size="icon-sm"
								class="text-muted-foreground hover:text-foreground"
								onclick={() => {
									mintTarget = user.username;
									mintPassword = '';
									mintError = null;
									minted = null;
								}}
								title="Mint client certificate"
								aria-label="Mint certificate for {user.username}"
							>
								<KeyRoundIcon class="size-4" strokeWidth={2.5} />
							</Button>

							<Button
								variant="ghost"
								size="icon-sm"
								class="text-muted-foreground hover:text-destructive"
								onclick={() => {
									deleteConfirmInput = '';
									deleteTarget = user.username;
								}}
								title="Remove user"
								aria-label="Remove {user.username}"
							>
								<Trash2Icon class="size-4" strokeWidth={2.5} />
							</Button>
						</div>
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
		onclick={refreshUsers}
		title="Refresh"
		aria-label="Refresh"
		class="inline-flex size-10 cursor-pointer items-center justify-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-md backdrop-blur-md transition hover:bg-accent hover:text-foreground"
	>
		<RefreshCwIcon class="size-4" strokeWidth={2.5} />
	</button>
</div>

<!-- Create User Modal -->
<Dialog.Root bind:open={createOpen}>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>New User</Dialog.Title>
		</Dialog.Header>

		<form onsubmit={handleCreateUser} class="space-y-4">
			{#if createError}
				<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
					{createError}
				</p>
			{/if}

			<div class="space-y-1.5">
				<label for="user-name" class="text-xs font-medium text-muted-foreground">Username</label>
				<Input
					id="user-name"
					bind:value={newUsername}
					placeholder="e.g. alice"
					disabled={creatingUser}
					autocomplete="off"
					required
				/>
			</div>

			<div class="space-y-1.5">
				<label for="user-pass" class="text-xs font-medium text-muted-foreground">Password</label>
				<Input
					id="user-pass"
					type="password"
					bind:value={newPassword}
					placeholder="At least 4 characters"
					disabled={creatingUser}
					required
				/>
			</div>

			<div class="space-y-1.5">
				<label for="user-role" class="text-xs font-medium text-muted-foreground">Role</label>
				<select
					id="user-role"
					bind:value={newRole}
					disabled={creatingUser}
					class="h-9 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground"
				>
					<option value="user">User (read/write)</option>
					<option value="admin">Admin (full access)</option>
				</select>
			</div>

			<Dialog.Footer>
				<Button type="submit" disabled={creatingUser || !newUsername.trim() || !newPassword}>
					{creatingUser ? 'Creating...' : 'Create'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<!-- Mint Client Certificate Modal -->
<Dialog.Root
	open={mintTarget !== null}
	onOpenChange={(open) => {
		if (!open && !minting) {
			mintTarget = null;
			minted = null;
			mintPassword = '';
		}
	}}
>
	<Dialog.Content class="sm:max-w-lg">
		<Dialog.Header>
			<Dialog.Title>Mint Client Certificate — {mintTarget}</Dialog.Title>
		</Dialog.Header>

		{#if !minted}
			<form onsubmit={handleMintCert} class="space-y-4">
				{#if mintError}
					<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
						{mintError}
					</p>
				{/if}

				<div class="space-y-1.5">
					<label for="mint-pass" class="text-xs font-medium text-muted-foreground">
						Password for {mintTarget}
					</label>
					<Input
						id="mint-pass"
						type="password"
						bind:value={mintPassword}
						placeholder="Enter user password"
						disabled={minting}
						required
					/>
				</div>

				<div class="space-y-1.5">
					<label for="mint-ttl" class="text-xs font-medium text-muted-foreground">Valid for (days)</label>
					<Input id="mint-ttl" type="number" min="1" max="365" bind:value={mintTTLDays} disabled={minting} />
				</div>

				<Dialog.Footer>
					<Button type="submit" disabled={minting || !mintPassword}>
						{minting ? 'Minting...' : 'Mint Certificate'}
					</Button>
				</Dialog.Footer>
			</form>
		{:else}
			<div class="space-y-4">
				<div class="text-xs text-muted-foreground">
					Subject: <code class="font-mono text-foreground">{minted.subject}</code> · Expires{' '}
					{new Date(minted.expires_at).toLocaleDateString()}
				</div>

				<div class="grid grid-cols-3 gap-2">
					<Button
						variant="outline"
						size="sm"
						onclick={() => minted && downloadText('ca.crt', minted.ca_pem)}
					>
						<DownloadIcon class="size-3.5" />
						ca.crt
					</Button>
					<Button
						variant="outline"
						size="sm"
						onclick={() => minted && downloadText(`${minted.username}.crt`, minted.cert_pem)}
					>
						<DownloadIcon class="size-3.5" />
						{minted.username}.crt
					</Button>
					<Button
						variant="outline"
						size="sm"
						onclick={() => minted && downloadText(`${minted.username}.key`, minted.key_pem)}
					>
						<DownloadIcon class="size-3.5" />
						{minted.username}.key
					</Button>
				</div>

				<div class="space-y-1.5">
					<div class="flex items-center justify-between">
						<span class="text-xs font-medium text-muted-foreground">~/.config/sapling/sapling.conf</span>
						<Button variant="ghost" size="sm" onclick={copySaplingConfig}>
							{#if copiedConfig}
								<CheckIcon class="size-3.5 text-emerald-500" />
								Copied
							{:else}
								<CopyIcon class="size-3.5" />
								Copy
							{/if}
						</Button>
					</div>
					<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{minted.sapling_config}</pre>
				</div>
			</div>
		{/if}
	</Dialog.Content>
</Dialog.Root>

<!-- Confirm Delete User Modal -->
<Dialog.Root
	open={deleteTarget !== null}
	onOpenChange={(open) => {
		if (!open && !deletingUser) {
			deleteTarget = null;
			deleteConfirmInput = '';
		}
	}}
>
	<Dialog.Content class="sm:max-w-sm">
		<Dialog.Header>
			<Dialog.Title>Remove User</Dialog.Title>
			<Dialog.Description>
				Type <span class="font-mono font-medium text-foreground">{deleteTarget}</span> to confirm removing this user.
			</Dialog.Description>
		</Dialog.Header>

		<form
			onsubmit={(e) => {
				e.preventDefault();
				confirmDeleteUser();
			}}
			class="space-y-4"
		>
			<Input
				bind:value={deleteConfirmInput}
				placeholder={deleteTarget ?? ''}
				disabled={deletingUser}
				autocomplete="off"
			/>

			<Dialog.Footer>
				<Button
					type="submit"
					class="bg-red-600 text-white hover:bg-red-700"
					disabled={deletingUser || deleteConfirmInput !== deleteTarget}
				>
					{deletingUser ? 'Removing...' : 'Remove'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
