<script lang="ts">
	import './layout.css';
	import { onMount } from 'svelte';
	import favicon from '#lib/assets/favicon.svg';
	import AppSidebar from '#lib/components/app-sidebar.svelte';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { authState } from '#lib/auth.svelte.js';
	import { getApiBase } from '#lib/api.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	// Login form state
	let loginUser = $state('admin');
	let loginPass = $state('');
	let loginBusy = $state(false);
	let loginError = $state<string | null>(null);

	// Reset credentials form state
	let resetUser = $state('');
	let resetPass = $state('');
	let resetConfirm = $state('');
	let resetBusy = $state(false);
	let resetError = $state<string | null>(null);

	async function handleLogin(e: SubmitEvent) {
		e.preventDefault();
		loginBusy = true;
		loginError = null;
		try {
			await authState.login(loginUser.trim(), loginPass);
			loginPass = '';
			if (authState.user?.must_reset_password) {
				resetUser = authState.user.username;
			}
		} catch (err) {
			loginError = err instanceof Error ? err.message : 'Sign in failed';
		} finally {
			loginBusy = false;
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
	<div class="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
		Loading...
	</div>
{:else if !authState.user}
	<!-- Sign In Gate -->
	<div class="flex min-h-screen items-center justify-center bg-background p-4">
		<div class="w-full max-w-sm space-y-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm">
			<div class="flex items-center gap-2">
				<svg
					class="h-8 w-auto shrink-0 text-foreground"
					viewBox="10 0 100 34"
					fill="none"
					xmlns="http://www.w3.org/2000/svg"
					aria-label="milo"
				>
					<g
						stroke="currentColor"
						stroke-width="3.6"
						stroke-linecap="round"
						stroke-linejoin="round"
					>
						<path
							d="M18 28 C17.5 21.5 19.2 15 22.8 14.5 C26.4 14 27.8 20 28.4 26 C29.2 19.5 32.8 14 36.4 14.5 C40 15 41.2 21 41.6 26.5 C41.8 29.2 45 29.5 48.2 27"
						/>
						<path d="M55.8 17 C54.6 21.5 53.6 26.5 55.6 28.5 C57.3 30.2 59.8 28.8 61.8 26.2" />
						<circle cx="58.6" cy="9.2" r="2.7" fill="currentColor" stroke="none" />
						<path
							d="M66.2 27.4 C70.8 21.2 78.2 11 77.2 6 C76.2 2 71.6 3.5 70 10 C68 17.8 67.5 26 70.6 28.8 C73.2 31 77 29.5 80 25.8"
						/>
						<path
							d="M96.8 18.6 C92.8 15.2 84.5 17.4 83.4 23 C82.4 28.2 87 30.8 92.6 29 C97.6 27.4 99.6 21.4 95.6 17.4 C93.6 15.4 98.8 14.8 103.2 16.6"
						/>
					</g>
				</svg>
				<span
					class="mt-1.5 rounded-[3px] bg-black px-1.5 py-0.5 text-[10px] leading-none font-semibold uppercase tracking-wider text-white"
				>
					admin
				</span>
			</div>

			{#if authState.serverOffline}
				<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
					Cannot reach milo-server at {getApiBase()}.
				</p>
			{/if}

			{#if loginError}
				<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
					{loginError}
				</p>
			{/if}

			<form onsubmit={handleLogin} class="space-y-4">
				<div class="space-y-1.5">
					<label for="login-user" class="text-xs font-medium text-muted-foreground">Username</label>
					<Input
						id="login-user"
						bind:value={loginUser}
						autocomplete="username"
						disabled={loginBusy}
						required
					/>
				</div>

				<div class="space-y-1.5">
					<label for="login-pass" class="text-xs font-medium text-muted-foreground">Password</label>
					<Input
						id="login-pass"
						type="password"
						bind:value={loginPass}
						autocomplete="current-password"
						disabled={loginBusy}
						required
					/>
				</div>

				<Button type="submit" class="w-full" disabled={loginBusy || !loginUser.trim() || !loginPass}>
					{loginBusy ? 'Signing in...' : 'Sign in'}
				</Button>
			</form>
		</div>
	</div>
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
		<Sidebar.Inset>
			<header
				class="sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b border-border bg-background px-4 md:hidden"
			>
				<Sidebar.Trigger class="-ms-1" />
			</header>

			<div class="flex flex-1 flex-col gap-4 p-4 md:p-6">
				{@render children()}
			</div>
		</Sidebar.Inset>
	</Sidebar.Provider>
{/if}
