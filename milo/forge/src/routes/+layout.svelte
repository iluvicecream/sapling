<script lang="ts">
	import './layout.css';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import AppSidebar from '#lib/components/app-sidebar.svelte';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { forgeApi, type AuthUser } from '#lib/api.js';
	import { forgeCache } from '#lib/cache.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	let dark = $state(false);
	let authLoading = $state(true);
	let user = $state<AuthUser | null>(null);
	let repos = $state<string[]>([]);
	let isRepoPage = $derived(page.url.pathname.startsWith('/repos/'));

	// Sign-in modal (guest access is enabled by default)
	let loginOpen = $state(false);
	let loginUser = $state('');
	let loginPass = $state('');
	let loginBusy = $state(false);
	let loginError = $state<string | null>(null);

	// First-run / required credential reset gate
	let resetUser = $state('');
	let resetPass = $state('');
	let resetConfirm = $state('');
	let resetBusy = $state(false);
	let resetError = $state<string | null>(null);

	function toggleTheme() {
		dark = !dark;
		document.documentElement.classList.toggle('dark', dark);
	}

	function notifyAuthChanged() {
		forgeCache.clear();
		if (typeof window !== 'undefined') {
			window.dispatchEvent(new CustomEvent('milo:auth-changed', { detail: { user } }));
		}
	}

	async function loadRepos() {
		try {
			repos = await forgeApi.listRepos();
		} catch {
			repos = [];
		}
	}

	async function handleLogin(e: SubmitEvent) {
		e.preventDefault();
		loginBusy = true;
		loginError = null;
		try {
			const res = await forgeApi.login(loginUser.trim(), loginPass);
			user = res.user;
			resetUser = res.user.username;
			loginPass = '';
			loginOpen = false;
			if (!res.user.must_reset_password) {
				await loadRepos();
			}
			notifyAuthChanged();
		} catch (err) {
			loginError = err instanceof Error ? err.message : 'Sign in failed';
		} finally {
			loginBusy = false;
		}
	}

	async function handleResetCredentials(e: SubmitEvent) {
		e.preventDefault();
		resetError = null;
		if (resetPass.length < 6) {
			resetError = 'Password must be at least 6 characters';
			return;
		}
		if (resetPass !== resetConfirm) {
			resetError = 'Passwords do not match';
			return;
		}
		resetBusy = true;
		try {
			const res = await forgeApi.resetCredentials(resetUser.trim(), resetPass);
			user = res.user;
			resetPass = '';
			resetConfirm = '';
			await loadRepos();
			notifyAuthChanged();
		} catch (err) {
			resetError = err instanceof Error ? err.message : 'Failed to update credentials';
		} finally {
			resetBusy = false;
		}
	}

	async function handleLogout() {
		try {
			await forgeApi.logout();
		} finally {
			user = null;
			await loadRepos();
			notifyAuthChanged();
		}
	}

	onMount(() => {
		dark =
			document.documentElement.classList.contains('dark') ||
			window.matchMedia('(prefers-color-scheme: dark)').matches;
		document.documentElement.classList.toggle('dark', dark);

		const onOpenLogin = () => {
			loginError = null;
			loginOpen = true;
		};
		window.addEventListener('milo:open-login', onOpenLogin);

		forgeApi
			.me()
			.then(async (res) => {
				user = res.user;
				if (res.user) {
					resetUser = res.user.username;
				}
				if (!res.user?.must_reset_password) {
					await loadRepos();
				}
			})
			.catch(async () => {
				user = null;
				await loadRepos();
			})
			.finally(() => {
				authLoading = false;
			});

		return () => {
			window.removeEventListener('milo:open-login', onOpenLogin);
		};
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#if authLoading}
	<div class="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
		Loading...
	</div>
{:else if user?.must_reset_password}
	<!-- Credential Reset Gate -->
	<div class="flex min-h-screen items-center justify-center bg-background p-4">
		<div class="w-full max-w-sm space-y-5 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm">
			<div>
				<h1 class="text-lg font-semibold text-foreground">Update your credentials</h1>
				<p class="mt-1 text-xs text-muted-foreground">
					Set a permanent password before accessing Milo Forge.
				</p>
			</div>

			{#if resetError}
				<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
					{resetError}
				</p>
			{/if}

			<form onsubmit={handleResetCredentials} class="space-y-4">
				<div class="space-y-1.5">
					<label for="forge-reset-user" class="text-xs font-medium text-muted-foreground">Username</label>
					<Input id="forge-reset-user" bind:value={resetUser} disabled={resetBusy} required />
				</div>
				<div class="space-y-1.5">
					<label for="forge-reset-pass" class="text-xs font-medium text-muted-foreground">New Password</label>
					<Input
						id="forge-reset-pass"
						type="password"
						bind:value={resetPass}
						placeholder="At least 6 characters"
						disabled={resetBusy}
						required
					/>
				</div>
				<div class="space-y-1.5">
					<label for="forge-reset-confirm" class="text-xs font-medium text-muted-foreground">Confirm Password</label>
					<Input
						id="forge-reset-confirm"
						type="password"
						bind:value={resetConfirm}
						disabled={resetBusy}
						required
					/>
				</div>
				<div class="flex items-center justify-between gap-2 pt-1">
					<Button type="button" variant="ghost" size="sm" onclick={handleLogout}>Sign out</Button>
					<Button type="submit" disabled={resetBusy || !resetPass || !resetConfirm}>
						{resetBusy ? 'Saving...' : 'Save & Continue'}
					</Button>
				</div>
			</form>
		</div>
	</div>
{:else}
	<Sidebar.Provider>
		<AppSidebar
			{user}
			{repos}
			{dark}
			onToggleTheme={toggleTheme}
			onOpenLogin={() => {
				loginError = null;
				loginOpen = true;
			}}
			onLogout={handleLogout}
		/>
		<Sidebar.Inset class={isRepoPage ? 'h-svh overflow-hidden' : ''}>
			<header
				class="sticky top-0 z-10 flex h-12 shrink-0 items-center gap-2 border-b border-border bg-background px-4 md:hidden"
			>
				<Sidebar.Trigger class="-ms-1" />
			</header>

			<div class={isRepoPage ? 'flex min-h-0 flex-1 flex-col overflow-hidden' : 'flex flex-1 flex-col gap-4 p-4 md:p-6'}>
				{@render children()}
			</div>
		</Sidebar.Inset>
	</Sidebar.Provider>
{/if}

<!-- Sign In Modal -->
<Dialog.Root bind:open={loginOpen}>
	<Dialog.Content class="sm:max-w-sm">
		<Dialog.Header>
			<Dialog.Title>Sign in to Milo Forge</Dialog.Title>
			<Dialog.Description>
				Sign in to access private repositories and generate your personal access token.
			</Dialog.Description>
		</Dialog.Header>

		{#if loginError}
			<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
				{loginError}
			</p>
		{/if}

		<form onsubmit={handleLogin} class="space-y-4">
			<div class="space-y-1.5">
				<label for="forge-user" class="text-xs font-medium text-muted-foreground">Username</label>
				<Input
					id="forge-user"
					bind:value={loginUser}
					autocomplete="username"
					disabled={loginBusy}
					required
				/>
			</div>

			<div class="space-y-1.5">
				<label for="forge-pass" class="text-xs font-medium text-muted-foreground">Password</label>
				<Input
					id="forge-pass"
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
	</Dialog.Content>
</Dialog.Root>
