<script lang="ts">
	import './layout.css';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import AdminLoginGate from '#lib/components/AdminLoginGate.svelte';
	import AppSidebar from '#lib/components/app-sidebar.svelte';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import LoaderCircleIcon from '@lucide/svelte/icons/loader-circle';
	import { authState } from '#lib/auth.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	// Reset credentials form state
	let resetUser = $state('');
	let resetPass = $state('');
	let resetConfirm = $state('');
	let resetBusy = $state(false);
	let resetError = $state<string | null>(null);

	function handleAuthenticated() {
		if (authState.user?.must_reset_password) {
			resetUser = authState.user.username;
		}
	}

	async function handleReset(e: SubmitEvent) {
		e.preventDefault();
		resetError = null;
		if (resetPass.length < 6) {
			resetError = 'Password must be at least 6 characters.';
			return;
		}
		if (resetPass !== resetConfirm) {
			resetError = 'Passwords do not match.';
			return;
		}
		resetBusy = true;
		try {
			await authState.resetCredentials(resetUser.trim(), resetPass);
			resetPass = '';
			resetConfirm = '';
		} catch (err) {
			resetError = err instanceof Error ? err.message : 'Failed to reset credentials';
		} finally {
			resetBusy = false;
		}
	}

	onMount(() => {
		authState.refresh().then(() => {
			if (authState.user?.must_reset_password) {
				resetUser = authState.user.username;
			}
		});
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#if authState.loading}
	<div class="flex min-h-screen items-center justify-center bg-background" role="status" aria-label="Loading">
		<LoaderCircleIcon class="size-5 animate-spin text-muted-foreground" strokeWidth={1.75} />
	</div>
{:else if !authState.user}
	<AdminLoginGate onAuthenticated={handleAuthenticated} />
{:else if authState.user.must_reset_password}
	<!-- Forced First-Run Credential Reset Gate -->
	<div class="flex min-h-screen items-center justify-center bg-background p-4">
		<div class="w-full max-w-sm space-y-5 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm">
			<div>
				<h1 class="text-lg font-semibold tracking-tight">Reset Admin Credentials</h1>
				<p class="mt-1 text-xs text-muted-foreground">
					Set a new username and password before accessing the dashboard.
				</p>
			</div>

			{#if resetError}
				<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
					{resetError}
				</p>
			{/if}

			<form onsubmit={handleReset} class="space-y-4">
				<div class="space-y-1.5">
					<label for="reset-user" class="text-xs font-medium text-muted-foreground">Username</label>
					<Input
						id="reset-user"
						bind:value={resetUser}
						placeholder="admin"
						autocomplete="username"
						disabled={resetBusy}
						required
					/>
				</div>

				<div class="space-y-1.5">
					<label for="reset-pass" class="text-xs font-medium text-muted-foreground">New Password</label>
					<Input
						id="reset-pass"
						type="password"
						bind:value={resetPass}
						placeholder="At least 6 characters"
						autocomplete="new-password"
						disabled={resetBusy}
						required
					/>
				</div>

				<div class="space-y-1.5">
					<label for="reset-confirm" class="text-xs font-medium text-muted-foreground">Confirm Password</label>
					<Input
						id="reset-confirm"
						type="password"
						bind:value={resetConfirm}
						autocomplete="new-password"
						disabled={resetBusy}
						required
					/>
				</div>

				<Button type="submit" class="w-full" disabled={resetBusy || !resetPass || !resetConfirm}>
					{resetBusy ? 'Saving...' : 'Save & Continue'}
				</Button>
			</form>

			<div class="text-center">
				<button
					type="button"
					onclick={() => authState.logout()}
					class="text-xs text-muted-foreground hover:text-foreground"
				>
					Sign out
				</button>
			</div>
		</div>
	</div>
{:else if authState.user.role !== 'admin'}
	<div class="flex min-h-screen items-center justify-center bg-background p-4">
		<div class="w-full max-w-sm space-y-4 rounded-xl border border-border bg-card p-6 text-center text-card-foreground">
			<p class="text-sm font-medium">Admin role required</p>
			<p class="text-xs text-muted-foreground">
				Signed in as <code class="font-mono">{authState.user.username}</code> ({authState.user.role}).
			</p>
			<Button variant="outline" size="sm" onclick={() => authState.logout()}>Sign out</Button>
		</div>
	</div>
{:else}
	<Sidebar.Provider>
		<AppSidebar />
		<Sidebar.Inset class={page.url.pathname === '/repositories' ? 'h-svh overflow-hidden' : ''}>
			<header
				class="sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b border-border bg-background px-4 md:hidden"
			>
				<Sidebar.Trigger class="-ms-1" />
			</header>

			{#if page.url.pathname === '/repositories'}
				<div class="flex min-h-0 flex-1 flex-col overflow-hidden">
					{@render children()}
				</div>
			{:else}
				<div class="flex flex-1 flex-col gap-4 p-4 md:p-6">
					{@render children()}
				</div>
			{/if}
		</Sidebar.Inset>
	</Sidebar.Provider>
{/if}
