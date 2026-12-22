<script lang="ts">
	import './layout.css';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import AppSidebar from '#lib/components/app-sidebar.svelte';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import { forgeApi, type AuthUser, type MintedCertResponse } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import DownloadIcon from '@lucide/svelte/icons/download';
	import CopyIcon from '@lucide/svelte/icons/copy';
	import CheckIcon from '@lucide/svelte/icons/check';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	let dark = $state(false);
	let authLoading = $state(true);
	let user = $state<AuthUser | null>(null);
	let repos = $state<string[]>([]);
	let isRepoPage = $derived(page.url.pathname.startsWith('/repos/'));

	// Sign-in gate
	let loginUser = $state('');
	let loginPass = $state('');
	let loginBusy = $state(false);
	let loginError = $state<string | null>(null);

	// Self-service cert mint modal
	let certOpen = $state(false);
	let certBusy = $state(false);
	let certError = $state<string | null>(null);
	let minted = $state<MintedCertResponse | null>(null);
	let copied = $state(false);

	function toggleTheme() {
		dark = !dark;
		document.documentElement.classList.toggle('dark', dark);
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
			loginPass = '';
			await loadRepos();
		} catch (err) {
			loginError = err instanceof Error ? err.message : 'Sign in failed';
		} finally {
			loginBusy = false;
		}
	}

	async function handleLogout() {
		try {
			await forgeApi.logout();
		} finally {
			user = null;
			repos = [];
		}
	}

	async function openMintCert() {
		certOpen = true;
		certBusy = true;
		certError = null;
		minted = null;
		try {
			minted = await forgeApi.mintCert({ ttl_days: 30 });
		} catch (err) {
			certError = err instanceof Error ? err.message : 'Failed to mint certificate';
		} finally {
			certBusy = false;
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

	async function copyConfig() {
		if (!minted) return;
		await navigator.clipboard.writeText(minted.sapling_config);
		copied = true;
		setTimeout(() => (copied = false), 1500);
	}

	onMount(() => {
		dark =
			document.documentElement.classList.contains('dark') ||
			window.matchMedia('(prefers-color-scheme: dark)').matches;
		document.documentElement.classList.toggle('dark', dark);

		forgeApi
			.me()
			.then(async (res) => {
				user = res.user;
				if (res.user) {
					await loadRepos();
				}
			})
			.catch(() => {
				user = null;
				repos = [];
			})
			.finally(() => {
				authLoading = false;
			});
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#if authLoading}
	<div class="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
		Loading...
	</div>
{:else if !user}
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
					forge
				</span>
			</div>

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
		</div>
	</div>
{:else}
	<Sidebar.Provider>
		<AppSidebar
			{user}
			{repos}
			{dark}
			onToggleTheme={toggleTheme}
			onOpenLogin={() => {}}
			onOpenMintCert={openMintCert}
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

<!-- Self-Service Sapling mTLS Cert Modal -->
<Dialog.Root bind:open={certOpen}>
	<Dialog.Content class="sm:max-w-lg">
		<Dialog.Header>
			<Dialog.Title>Sapling mTLS Certificate</Dialog.Title>
		</Dialog.Header>

		{#if certBusy}
			<p class="py-6 text-center text-sm text-muted-foreground">Minting certificate...</p>
		{:else if certError}
			<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
				{certError}
			</p>
		{:else if minted}
			<div class="space-y-4">
				<div class="text-xs text-muted-foreground">
					Subject: <code class="font-mono text-foreground">{minted.subject}</code> · Expires{' '}
					{new Date(minted.expires_at).toLocaleDateString()}
				</div>

				<div class="grid grid-cols-3 gap-2">
					<Button variant="outline" size="sm" onclick={() => minted && downloadText('ca.crt', minted.ca_pem)}>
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
						<Button variant="ghost" size="sm" onclick={copyConfig}>
							{#if copied}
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
