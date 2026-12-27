<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import {
		forgeApi,
		type AuthUser,
		type ForgeEndpoints,
		type MintedTokenResponse
	} from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import CheckIcon from '@lucide/svelte/icons/check';
	import CopyIcon from '@lucide/svelte/icons/copy';
	import KeyRoundIcon from '@lucide/svelte/icons/key-round';
	import TerminalIcon from '@lucide/svelte/icons/terminal';
	import ArrowRightIcon from '@lucide/svelte/icons/arrow-right';
	import ArrowLeftIcon from '@lucide/svelte/icons/arrow-left';
	import LogInIcon from '@lucide/svelte/icons/log-in';
	import LockIcon from '@lucide/svelte/icons/lock';

	type ClientChoice = 'both' | 'sapling' | 'git';

	let user = $state<AuthUser | null>(null);
	let authChecked = $state(false);
	let endpoints = $state<ForgeEndpoints>({
		slapi_url: 'mononoke://127.0.0.1:8443',
		git_url: 'https://127.0.0.1:8444/repos/git/ro',
		lfs_url: 'https://127.0.0.1:8445',
		git_enabled: true,
		lfs_enabled: true
	});

	// Wizard state
	let step = $state<1 | 2 | 3>(1);
	let clientChoice = $state<ClientChoice>('both');
	let ttlDays = $state<number>(30);
	let selectedRepo = $state('');

	// Token minting state
	let minting = $state(false);
	let mintError = $state<string | null>(null);
	let minted = $state<MintedTokenResponse | null>(null);

	// Copy feedback keyed by snippet id
	let copiedKey = $state<string | null>(null);
	let copyTimer: ReturnType<typeof setTimeout> | null = null;

	const steps = [
		{ id: 1 as const, label: 'Generate Token' },
		{ id: 2 as const, label: 'Configure Client' },
		{ id: 3 as const, label: 'Verify & Clone' }
	];

	const ttlOptions = [
		{ days: 7, label: '7 days' },
		{ days: 30, label: '30 days' },
		{ days: 90, label: '90 days' },
		{ days: 365, label: '1 year' }
	];

	let showSapling = $derived(clientChoice === 'both' || clientChoice === 'sapling');
	let showGit = $derived(clientChoice === 'both' || clientChoice === 'git');
	const targetRepo = '<your repo name>';

	let saplingInstallCmd = $derived.by(() => {
		if (!minted) return '';
		return `mkdir -p ~/Library/Preferences/sapling && cat <<'EOF' >> ~/Library/Preferences/sapling/sapling.conf\n${minted.sapling_config.trim()}\nEOF`;
	});

	let gitInstallCmd = $derived.by(() => {
		if (!minted?.git_config) return '';
		return `cat <<'EOF' >> ~/.gitconfig\n${minted.git_config.trim()}\nEOF`;
	});

	let slCloneCmd = $derived(`sl clone ${endpoints.slapi_url}/${targetRepo}`);
	let gitCloneCmd = $derived(`git clone ${endpoints.git_url}/${targetRepo}.git`);
	let lfsConfigCmd = $derived(`git config lfs.url ${endpoints.lfs_url}/${targetRepo}`);
	let curlVerifyCmd = $derived.by(() => {
		const tok = minted?.token ?? '<your-token>';
		if (showGit && endpoints.git_enabled) {
			return `curl -H "Authorization: Bearer ${tok}" "${endpoints.git_url}/${targetRepo}.git/info/refs?service=git-upload-pack"`;
		}
		const slapiHttps = endpoints.slapi_url.replace(/^mononoke:\/\//, 'https://');
		return `curl -H "Authorization: Bearer ${tok}" "${slapiHttps}/health_check"`;
	});

	async function copyText(key: string, text: string) {
		await navigator.clipboard.writeText(text);
		copiedKey = key;
		if (copyTimer) clearTimeout(copyTimer);
		copyTimer = setTimeout(() => {
			if (copiedKey === key) copiedKey = null;
		}, 1600);
	}

	async function handleMintToken(advance = false) {
		minting = true;
		mintError = null;
		try {
			minted = await forgeApi.mintToken({ ttl_days: ttlDays });
			if (advance) step = 2;
		} catch (err) {
			mintError = err instanceof Error ? err.message : 'Failed to generate access token';
		} finally {
			minting = false;
		}
	}

	function goToStep(target: 1 | 2 | 3) {
		if (target > 1 && !minted) return;
		step = target;
	}

	function refreshSetupContext() {
		Promise.all([
			forgeApi.me().catch(() => ({ user: null })),
			forgeApi.getEndpoints().catch(() => null)
		]).then(([meRes, ep]) => {
			user = meRes.user;
			authChecked = true;
			if (ep) {
				endpoints = ep;
				if (!ep.git_enabled && clientChoice === 'both') {
					clientChoice = 'sapling';
				}
			}
		});
	}

	onMount(() => {
		const urlClient = page.url.searchParams.get('client');
		if (urlClient === 'git' || urlClient === 'sapling' || urlClient === 'both') {
			clientChoice = urlClient;
		}
		const urlRepo = page.url.searchParams.get('repo');
		if (urlRepo) {
			selectedRepo = urlRepo;
		}

		refreshSetupContext();
		const onAuthChanged = () => refreshSetupContext();
		window.addEventListener('milo:auth-changed', onAuthChanged);
		return () => window.removeEventListener('milo:auth-changed', onAuthChanged);
	});
</script>

<svelte:head>
	<title>Auth Setup — Milo Forge</title>
</svelte:head>

<div class="mx-auto w-full max-w-3xl space-y-6 py-2">
	<!-- Header -->
	<div>
		<h1 class="text-2xl font-semibold tracking-tight text-foreground">Auth Setup</h1>
		<p class="mt-1 text-sm text-muted-foreground">
			Generate a personal access token and configure Sapling or Git to authenticate with Milo.
		</p>
	</div>

	{#if authChecked && !user}
		<div class="flex flex-col items-center py-12 text-center">
			<div class="flex size-11 items-center justify-center rounded-full border border-border bg-muted/40 text-muted-foreground">
				<LockIcon class="size-5" />
			</div>
			<h2 class="mt-4 text-base font-semibold text-foreground">Sign in required</h2>
			<p class="mt-1 max-w-sm text-sm text-muted-foreground">
				Sign in to generate a personal access token for your Milo account.
			</p>
			<Button
				class="mt-5"
				onclick={() => window.dispatchEvent(new CustomEvent('milo:open-login'))}
			>
				<LogInIcon class="size-4" />
				Sign in
			</Button>
		</div>
	{:else}
		<!-- Progress Bar Stepper -->
		<nav aria-label="Setup steps" class="py-2">
			<ol class="flex items-start">
				{#each steps as s, i (s.id)}
					<li class="flex flex-1 flex-col items-center">
						<div class="flex w-full items-center">
							<div
								class="h-0.5 flex-1 transition-colors {i === 0
									? 'bg-transparent'
									: step >= s.id
										? 'bg-foreground'
										: 'bg-border'}"
							></div>

							<button
								type="button"
								disabled={s.id > 1 && !minted}
								onclick={() => goToStep(s.id)}
								aria-current={step === s.id ? 'step' : undefined}
								class="relative z-10 inline-flex size-8 shrink-0 items-center justify-center rounded-full border-2 text-xs font-semibold transition {step >
								s.id
									? 'cursor-pointer border-foreground bg-foreground text-background'
									: step === s.id
										? 'cursor-pointer border-foreground bg-background text-foreground ring-4 ring-foreground/10'
										: s.id > 1 && !minted
											? 'cursor-not-allowed border-border bg-background text-muted-foreground/50'
											: 'cursor-pointer border-border bg-background text-muted-foreground hover:border-foreground/50 hover:text-foreground'}"
							>
								{#if step > s.id}
									<CheckIcon class="size-3.5" strokeWidth={3} />
								{:else}
									{s.id}
								{/if}
							</button>

							<div
								class="h-0.5 flex-1 transition-colors {i === steps.length - 1
									? 'bg-transparent'
									: step > s.id
										? 'bg-foreground'
										: 'bg-border'}"
							></div>
						</div>

						<span
							class="mt-2 text-center text-xs font-medium transition-colors {step === s.id
								? 'text-foreground'
								: step > s.id
									? 'text-foreground/80'
									: 'text-muted-foreground'}"
						>
							{s.label}
						</span>
					</li>
				{/each}
			</ol>
		</nav>

		<!-- Step Content -->
		<div class="pt-2">
			{#if step === 1}
				<div class="space-y-6">
					<div>
						<h2 class="text-base font-semibold text-foreground">1. Choose your client &amp; generate a token</h2>
						<p class="mt-1 text-sm text-muted-foreground">
							Milo authenticates pushes and private repository clones using signed access tokens.
						</p>
					</div>

					<!-- Client Selector -->
					<div class="space-y-2">
						<span class="text-xs font-medium text-muted-foreground">Which client are you setting up?</span>
						<div class="grid gap-2.5 sm:grid-cols-3">
							<button
								type="button"
								onclick={() => (clientChoice = 'both')}
								class="cursor-pointer rounded-lg border p-3.5 text-left transition {clientChoice === 'both'
									? 'border-foreground bg-muted/40'
									: 'border-border hover:bg-muted/30'}"
							>
								<p class="text-sm font-medium text-foreground">Sapling &amp; Git</p>
								<p class="mt-0.5 text-xs text-muted-foreground">
									Configure both <code class="font-mono">sl</code> and <code class="font-mono">git</code>
								</p>
							</button>
							<button
								type="button"
								onclick={() => (clientChoice = 'sapling')}
								class="cursor-pointer rounded-lg border p-3.5 text-left transition {clientChoice === 'sapling'
									? 'border-foreground bg-muted/40'
									: 'border-border hover:bg-muted/30'}"
							>
								<p class="text-sm font-medium text-foreground">Sapling only</p>
								<p class="mt-0.5 text-xs text-muted-foreground">
									Bearer token in <code class="font-mono">sapling.conf</code>
								</p>
							</button>
							<button
								type="button"
								disabled={!endpoints.git_enabled}
								onclick={() => (clientChoice = 'git')}
								class="rounded-lg border p-3.5 text-left transition {!endpoints.git_enabled
									? 'cursor-not-allowed border-border/50 opacity-50'
									: clientChoice === 'git'
										? 'cursor-pointer border-foreground bg-muted/40'
										: 'cursor-pointer border-border hover:bg-muted/30'}"
							>
								<p class="text-sm font-medium text-foreground">Git &amp; LFS only</p>
								<p class="mt-0.5 text-xs text-muted-foreground">
									HTTPS token auth via <code class="font-mono">~/.gitconfig</code>
								</p>
							</button>
						</div>
					</div>

					<!-- TTL Selector -->
					<div class="space-y-2">
						<span class="text-xs font-medium text-muted-foreground">Token validity</span>
						<div class="flex flex-wrap gap-2">
							{#each ttlOptions as opt (opt.days)}
								<button
									type="button"
									onclick={() => (ttlDays = opt.days)}
									class="cursor-pointer rounded-lg border px-3 py-1.5 text-xs font-medium transition {ttlDays ===
									opt.days
										? 'border-foreground bg-foreground text-background'
										: 'border-border bg-background text-muted-foreground hover:text-foreground'}"
								>
									{opt.label}
								</button>
							{/each}
						</div>
					</div>

					{#if mintError}
						<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
							{mintError}
						</p>
					{/if}

					<div class="flex items-center justify-end gap-2 pt-2">
						{#if minted}
							<Button onclick={() => (step = 2)}>
								Continue to Configure
								<ArrowRightIcon class="size-4" />
							</Button>
						{:else}
							<Button disabled={minting} onclick={() => handleMintToken(true)}>
								<KeyRoundIcon class="size-4" />
								{minting ? 'Generating token...' : 'Generate Token & Continue'}
							</Button>
						{/if}
					</div>
				</div>
			{:else if step === 2 && minted}
				<div class="space-y-6">
					<div>
						<h2 class="text-base font-semibold text-foreground">2. Configure your client</h2>
						<p class="mt-1 text-sm text-muted-foreground">
							Your token expires {new Date(minted.expires_at).toLocaleDateString()}. Copy it now — you can also paste it whenever Git asks for a password.
						</p>
					</div>

					<!-- Raw Access Token -->
					<div class="space-y-1.5">
						<div class="flex items-center justify-between">
							<span class="text-xs font-medium text-muted-foreground">Access Token</span>
							<Button variant="ghost" size="sm" onclick={() => minted && copyText('raw-token', minted.token)}>
								{#if copiedKey === 'raw-token'}
									<CheckIcon class="size-3.5 text-emerald-500" />
									Copied
								{:else}
									<CopyIcon class="size-3.5" />
									Copy token
								{/if}
							</Button>
						</div>
						<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{minted.token}</pre>
					</div>

					{#if showSapling}
						<div class="space-y-2.5 rounded-lg border border-border bg-muted/20 p-4">
							<div class="flex flex-wrap items-center justify-between gap-2">
								<div>
									<h3 class="text-sm font-semibold text-foreground">Sapling</h3>
									<p class="text-xs text-muted-foreground">
										Add to <code class="font-mono">~/Library/Preferences/sapling/sapling.conf</code> (macOS) or <code class="font-mono">~/.config/sapling/sapling.conf</code> (Linux)
									</p>
								</div>
								<div class="flex items-center gap-1.5">
									<Button variant="outline" size="sm" onclick={() => copyText('sl-cmd', saplingInstallCmd)}>
										{#if copiedKey === 'sl-cmd'}
											<CheckIcon class="size-3.5 text-emerald-500" />
											Copied command
										{:else}
											<TerminalIcon class="size-3.5" />
											Copy append command
										{/if}
									</Button>
									<Button variant="ghost" size="sm" onclick={() => minted && copyText('sl-cfg', minted.sapling_config)}>
										{#if copiedKey === 'sl-cfg'}
											<CheckIcon class="size-3.5 text-emerald-500" />
											Copied
										{:else}
											<CopyIcon class="size-3.5" />
											Copy snippet
										{/if}
									</Button>
								</div>
							</div>
							<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{minted.sapling_config}</pre>
						</div>
					{/if}

					{#if showGit && minted.git_config}
						<div class="space-y-2.5 rounded-lg border border-border bg-muted/20 p-4">
							<div class="flex flex-wrap items-center justify-between gap-2">
								<div>
									<h3 class="text-sm font-semibold text-foreground">Git &amp; Git LFS</h3>
									<p class="text-xs text-muted-foreground">
										Append to <code class="font-mono">~/.gitconfig</code> (use your Access Token or Milo password when Git prompts)
									</p>
								</div>
								<div class="flex items-center gap-1.5">
									<Button variant="outline" size="sm" onclick={() => copyText('git-cmd', gitInstallCmd)}>
										{#if copiedKey === 'git-cmd'}
											<CheckIcon class="size-3.5 text-emerald-500" />
											Copied command
										{:else}
											<TerminalIcon class="size-3.5" />
											Copy append command
										{/if}
									</Button>
									<Button variant="ghost" size="sm" onclick={() => minted?.git_config && copyText('git-cfg', minted.git_config)}>
										{#if copiedKey === 'git-cfg'}
											<CheckIcon class="size-3.5 text-emerald-500" />
											Copied
										{:else}
											<CopyIcon class="size-3.5" />
											Copy snippet
										{/if}
									</Button>
								</div>
							</div>
							<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{minted.git_config}</pre>
						</div>
					{/if}

					<div class="flex items-center justify-between pt-2">
						<Button variant="ghost" onclick={() => (step = 1)}>
							<ArrowLeftIcon class="size-4" />
							Back
						</Button>
						<Button onclick={() => (step = 3)}>
							Continue to Verify
							<ArrowRightIcon class="size-4" />
						</Button>
					</div>
				</div>
			{:else if step === 3 && minted}
				<div class="space-y-5">
					<div>
						<h2 class="text-base font-semibold text-foreground">3. Verify &amp; clone a repository</h2>
						<p class="mt-1 text-sm text-muted-foreground">
							Test your access token and clone a repository to confirm everything works.
						</p>
					</div>

					<!-- Quick token check -->
					<div class="space-y-1.5">
						<div class="flex items-center justify-between">
							<span class="text-xs font-medium text-muted-foreground">Quick token check</span>
							<Button variant="ghost" size="sm" onclick={() => copyText('verify-curl', curlVerifyCmd)}>
								{#if copiedKey === 'verify-curl'}
									<CheckIcon class="size-3.5 text-emerald-500" />
									Copied
								{:else}
									<CopyIcon class="size-3.5" />
									Copy
								{/if}
							</Button>
						</div>
						<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{curlVerifyCmd}</pre>
					</div>

					<!-- Clone commands -->
					{#if showSapling}
						<div class="space-y-1.5">
							<div class="flex items-center justify-between">
								<span class="text-xs font-medium text-muted-foreground">Clone with Sapling</span>
								<Button variant="ghost" size="sm" onclick={() => copyText('verify-sl', slCloneCmd)}>
									{#if copiedKey === 'verify-sl'}
										<CheckIcon class="size-3.5 text-emerald-500" />
										Copied
									{:else}
										<CopyIcon class="size-3.5" />
										Copy
									{/if}
								</Button>
							</div>
							<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{slCloneCmd}</pre>
						</div>
					{/if}

					{#if showGit && endpoints.git_enabled}
						<div class="space-y-1.5">
							<div class="flex items-center justify-between">
								<span class="text-xs font-medium text-muted-foreground">Clone with Git</span>
								<Button variant="ghost" size="sm" onclick={() => copyText('verify-git', gitCloneCmd)}>
									{#if copiedKey === 'verify-git'}
										<CheckIcon class="size-3.5 text-emerald-500" />
										Copied
									{:else}
										<CopyIcon class="size-3.5" />
										Copy
									{/if}
								</Button>
							</div>
							<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{gitCloneCmd}</pre>
						</div>

						{#if endpoints.lfs_enabled}
							<div class="space-y-1.5">
								<div class="flex items-center justify-between">
									<span class="text-xs font-medium text-muted-foreground">Enable Git LFS inside the cloned repo</span>
									<Button variant="ghost" size="sm" onclick={() => copyText('verify-lfs', lfsConfigCmd)}>
										{#if copiedKey === 'verify-lfs'}
											<CheckIcon class="size-3.5 text-emerald-500" />
											Copied
										{:else}
											<CopyIcon class="size-3.5" />
											Copy
										{/if}
									</Button>
								</div>
								<pre class="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-xs text-zinc-100">{lfsConfigCmd}</pre>
							</div>
						{/if}
					{/if}

					<div class="flex items-center justify-between pt-2">
						<Button variant="ghost" onclick={() => (step = 2)}>
							<ArrowLeftIcon class="size-4" />
							Back
						</Button>
						<a
							href={selectedRepo ? resolve('/repos/[repo]', { repo: selectedRepo }) : resolve('/')}
							class="inline-flex h-9 items-center gap-1.5 rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition hover:bg-primary/90"
						>
							<CheckIcon class="size-4" />
							Done
						</a>
					</div>
				</div>
			{/if}
		</div>
	{/if}
</div>
