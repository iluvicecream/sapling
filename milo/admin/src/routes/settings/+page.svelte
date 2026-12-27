<script lang="ts">
	import { onMount } from 'svelte';
	import SunIcon from '@lucide/svelte/icons/sun';
	import MoonIcon from '@lucide/svelte/icons/moon';
	import MonitorIcon from '@lucide/svelte/icons/monitor';
	import SaveIcon from '@lucide/svelte/icons/save';
	import { miloApi, getApiBase, setApiBase, type MiloConfig } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';

	let theme = $state<'light' | 'dark' | 'system'>('system');
	let apiUrl = $state(getApiBase());
	let cfg = $state<MiloConfig | null>(null);
	let saving = $state(false);
	let message = $state<string | null>(null);
	let error = $state<string | null>(null);

	function applyTheme(next: 'light' | 'dark' | 'system') {
		theme = next;
		const root = document.documentElement;
		if (next === 'dark') {
			root.classList.add('dark');
		} else if (next === 'light') {
			root.classList.remove('dark');
		} else {
			const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
			root.classList.toggle('dark', prefersDark);
		}
	}

	async function loadConfig() {
		error = null;
		try {
			cfg = await miloApi.getConfig();
		} catch (err) {
			cfg = null;
			error = err instanceof Error ? err.message : 'Unable to load config from milo-server';
		}
	}

	function handleSaveApiUrl() {
		setApiBase(apiUrl);
		message = `API endpoint updated to ${getApiBase()}`;
		loadConfig();
	}

	async function handleSaveConfig(e: SubmitEvent) {
		e.preventDefault();
		if (!cfg) return;
		saving = true;
		message = null;
		error = null;
		try {
			cfg = await miloApi.updateConfig(cfg);
			message = 'Saved milo.json and regenerated Mononoke deployment configs.';
		} catch (err) {
			error = err instanceof Error ? err.message : String(err);
		} finally {
			saving = false;
		}
	}

	onMount(() => {
		loadConfig();
	});
</script>

<svelte:head>
	<title>Settings — Milo</title>
	<meta name="description" content="Manage your Milo workspace appearance." />
</svelte:head>

<div class="w-full space-y-6">
	<div>
		<h1 class="text-2xl font-semibold tracking-tight text-foreground">Settings</h1>
		<p class="mt-1 text-sm text-muted-foreground">Choose how milo looks on your device.</p>
	</div>

	<!-- Appearance -->
	<section class="max-w-xl space-y-4">
		<div>
			<h2 class="text-base font-medium text-foreground">Appearance</h2>
			<p class="text-sm text-muted-foreground">Select your preferred theme.</p>
		</div>

		<div class="rounded-xl border border-border bg-card p-5 text-card-foreground">
			<div class="grid grid-cols-3 gap-3">
				<button
					type="button"
					onclick={() => applyTheme('light')}
					class="flex cursor-pointer flex-col items-center gap-2 rounded-lg border p-3.5 text-sm font-medium transition {theme ===
					'light'
						? 'border-primary bg-primary/5 text-foreground'
						: 'border-border text-muted-foreground hover:bg-muted/50 hover:text-foreground'}"
				>
					<SunIcon class="size-4" />
					<span>Light</span>
				</button>

				<button
					type="button"
					onclick={() => applyTheme('dark')}
					class="flex cursor-pointer flex-col items-center gap-2 rounded-lg border p-3.5 text-sm font-medium transition {theme ===
					'dark'
						? 'border-primary bg-primary/5 text-foreground'
						: 'border-border text-muted-foreground hover:bg-muted/50 hover:text-foreground'}"
				>
					<MoonIcon class="size-4" />
					<span>Dark</span>
				</button>

				<button
					type="button"
					onclick={() => applyTheme('system')}
					class="flex cursor-pointer flex-col items-center gap-2 rounded-lg border p-3.5 text-sm font-medium transition {theme ===
					'system'
						? 'border-primary bg-primary/5 text-foreground'
						: 'border-border text-muted-foreground hover:bg-muted/50 hover:text-foreground'}"
				>
					<MonitorIcon class="size-4" />
					<span>System</span>
				</button>
			</div>
		</div>
	</section>

	<!-- Milo Server Connection -->
	<section class="max-w-2xl space-y-4">
		<div>
			<h2 class="text-base font-medium text-foreground">Milo Server</h2>
			<p class="text-sm text-muted-foreground">Control plane API endpoint and Mononoke service settings.</p>
		</div>

		<div class="space-y-4 rounded-xl border border-border bg-card p-5 text-card-foreground">
			<div class="flex items-end gap-2">
				<div class="flex-1 space-y-1.5">
					<label for="milo-api-url" class="text-xs font-medium text-muted-foreground">
						Control Plane URL
					</label>
					<Input id="milo-api-url" bind:value={apiUrl} placeholder="http://127.0.0.1:8080" />
				</div>
				<Button variant="outline" onclick={handleSaveApiUrl}>Connect</Button>
			</div>

			{#if message}
				<p class="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-600 dark:text-emerald-400">
					{message}
				</p>
			{/if}
			{#if error}
				<p class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
					{error}
				</p>
			{/if}

			{#if cfg}
				<form onsubmit={handleSaveConfig} class="space-y-4 border-t border-border pt-4">
					<div class="grid gap-3 sm:grid-cols-2">
						<div class="space-y-1.5">
							<label for="slapi-host" class="text-xs font-medium text-muted-foreground">SLAPI Host</label>
							<Input id="slapi-host" bind:value={cfg.services.slapi.host} />
						</div>
						<div class="space-y-1.5">
							<label for="slapi-port" class="text-xs font-medium text-muted-foreground">SLAPI Port</label>
							<Input id="slapi-port" type="number" bind:value={cfg.services.slapi.port} />
						</div>
						<div class="space-y-1.5">
							<label for="scs-host" class="text-xs font-medium text-muted-foreground">SCS Host (loopback)</label>
							<Input id="scs-host" bind:value={cfg.services.scs.host} />
						</div>
						<div class="space-y-1.5">
							<label for="scs-port" class="text-xs font-medium text-muted-foreground">SCS Port</label>
							<Input id="scs-port" type="number" bind:value={cfg.services.scs.port} />
						</div>
						<div class="space-y-1.5">
							<label for="git-host" class="text-xs font-medium text-muted-foreground">Git Server Host</label>
							<Input id="git-host" bind:value={cfg.services.git.host} />
						</div>
						<div class="space-y-1.5">
							<label for="git-port" class="text-xs font-medium text-muted-foreground">Git Server Port</label>
							<Input id="git-port" type="number" bind:value={cfg.services.git.port} />
						</div>
						<div class="space-y-1.5">
							<label for="lfs-host" class="text-xs font-medium text-muted-foreground">LFS Server Host</label>
							<Input id="lfs-host" bind:value={cfg.services.lfs.host} />
						</div>
						<div class="space-y-1.5">
							<label for="lfs-port" class="text-xs font-medium text-muted-foreground">LFS Server Port</label>
							<Input id="lfs-port" type="number" bind:value={cfg.services.lfs.port} />
						</div>
					</div>

					<div class="flex flex-wrap gap-5 text-sm">
						<label class="flex items-center gap-2 text-muted-foreground">
							<input type="checkbox" bind:checked={cfg.services.slapi.readonly} />
							SLAPI Read-only
						</label>
						<label class="flex items-center gap-2 text-muted-foreground">
							<input type="checkbox" bind:checked={cfg.services.git.readonly} />
							Git Read-only
						</label>
						<label class="flex items-center gap-2 text-muted-foreground">
							<input type="checkbox" bind:checked={cfg.services.lfs.readonly} />
							LFS Read-only
						</label>
					</div>

					<div class="space-y-2.5 border-t border-border pt-3">
						<p class="text-xs font-medium text-muted-foreground">Binary Paths</p>
						<div class="space-y-2">
							<Input bind:value={cfg.binaries.mononoke} placeholder="mononoke binary path" />
							<Input bind:value={cfg.binaries.scs_server} placeholder="scs_server binary path" />
							<Input bind:value={cfg.binaries.scsc} placeholder="scsc binary path" />
							<Input bind:value={cfg.binaries.git_server} placeholder="git_server binary path" />
							<Input bind:value={cfg.binaries.lfs_server} placeholder="lfs_server binary path" />
						</div>
					</div>

					<div class="flex justify-end">
						<Button type="submit" disabled={saving}>
							<SaveIcon class="size-3.5" />
							{saving ? 'Saving...' : 'Save & Apply Config'}
						</Button>
					</div>
				</form>
			{/if}
		</div>
	</section>
</div>
