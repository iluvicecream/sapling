<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { miloApi, getApiBase, type MetricsSnapshot, type StatusResponse } from '#lib/api.js';
	import ResourceUsageGraphs from '#lib/components/ResourceUsageGraphs.svelte';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import TerminalIcon from '@lucide/svelte/icons/terminal';
	import ServerIcon from '@lucide/svelte/icons/server';
	import DatabaseIcon from '@lucide/svelte/icons/database';
	import ActivityIcon from '@lucide/svelte/icons/activity';
	import ArrowRightIcon from '@lucide/svelte/icons/arrow-right';

	let status = $state<StatusResponse | null>(null);
	let metrics = $state<MetricsSnapshot | null>(null);
	let liveScsRepos = $state<string[] | null>(null);
	let connectionError = $state<string | null>(null);

	let runningCount = $derived(
		status ? status.services.filter((s) => s.state === 'running').length : 0
	);
	let totalServices = $derived(status ? status.services.length : 6);

	async function refreshMetrics() {
		try {
			metrics = await miloApi.getMetrics();
		} catch {
			// Keep previous metrics snapshot if polling briefly fails
		}
	}

	async function refreshAll() {
		try {
			const [st, m] = await Promise.all([
				miloApi.getStatus(),
				miloApi.getMetrics().catch(() => metrics)
			]);
			status = st;
			if (m) metrics = m;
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
		}
	}

	onMount(() => {
		refreshAll();
		const statusTimer = setInterval(refreshAll, 5000);
		const metricsTimer = setInterval(refreshMetrics, 2000);
		return () => {
			clearInterval(statusTimer);
			clearInterval(metricsTimer);
		};
	});
</script>

<svelte:head>
	<title>Home — Milo Admin</title>
	<meta name="description" content="Mononoke control plane overview." />
</svelte:head>

<div class="w-full space-y-6">
	<div class="flex flex-wrap items-center justify-between gap-4">
		<h1 class="text-2xl font-semibold tracking-tight text-foreground">Mononoke Control Plane</h1>
	</div>

	{#if connectionError}
		<div class="rounded-xl border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
			<p class="font-medium">Cannot reach milo-server at {getApiBase()}</p>
			<p class="mt-1 text-xs opacity-90">
				{connectionError}. Start it with <code class="rounded bg-background/60 px-1 py-0.5">cd milo/server && ./bin/milo-server</code>
			</p>
		</div>
	{/if}

	<div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
		<a
			href={resolve('/services')}
			class="group rounded-xl border border-border bg-card p-4 text-card-foreground transition hover:border-primary/40"
		>
			<div class="flex items-center justify-between text-xs font-medium text-muted-foreground">
				<span>Services Running</span>
				<ServerIcon class="size-4" />
			</div>
			<div class="mt-2 flex items-baseline justify-between">
				<div class="text-2xl font-semibold">
					{runningCount} <span class="text-sm font-normal text-muted-foreground">/ {totalServices}</span>
				</div>
				<span class="inline-flex items-center gap-1 text-xs text-muted-foreground group-hover:text-foreground">
					Manage <ArrowRightIcon class="size-3" />
				</span>
			</div>
		</a>

		<a
			href={resolve('/repositories')}
			class="group rounded-xl border border-border bg-card p-4 text-card-foreground transition hover:border-primary/40"
		>
			<div class="flex items-center justify-between text-xs font-medium text-muted-foreground">
				<span>Repositories</span>
				<DatabaseIcon class="size-4" />
			</div>
			<div class="mt-2 flex items-baseline justify-between">
				<div class="text-2xl font-semibold">{status?.repo_count ?? 0}</div>
				<span class="inline-flex items-center gap-1 text-xs text-muted-foreground group-hover:text-foreground">
					Manage <ArrowRightIcon class="size-3" />
				</span>
			</div>
		</a>

		<div class="rounded-xl border border-border bg-card p-4 text-card-foreground">
			<div class="flex items-center justify-between text-xs font-medium text-muted-foreground">
				<span>SCS Live Check</span>
				<ActivityIcon class="size-4" />
			</div>
			<div class="mt-2 text-2xl font-semibold">
				{#if liveScsRepos !== null}
					<span class="text-emerald-600 dark:text-emerald-400">Online</span>
				{:else}
					<span class="text-muted-foreground">Idle</span>
				{/if}
			</div>
			<p class="mt-0.5 text-xs text-muted-foreground">
				{liveScsRepos !== null ? `${liveScsRepos.length} repo(s) active in SCS` : 'Start SCS to query live repos'}
			</p>
		</div>

		<div class="rounded-xl border border-border bg-card p-4 text-card-foreground">
			<div class="flex items-center justify-between text-xs font-medium text-muted-foreground">
				<span>Deployment</span>
				<TerminalIcon class="size-4" />
			</div>
			<div class="mt-2 text-2xl font-semibold">{status?.deployment_name ?? '—'}</div>
			<p class="mt-0.5 truncate text-xs text-muted-foreground" title={status?.data_dir}>
				{status?.data_dir ?? ''}
			</p>
		</div>
	</div>

	<ResourceUsageGraphs {metrics} />
</div>

<button
	type="button"
	onclick={refreshAll}
	title="Refresh"
	aria-label="Refresh"
	class="fixed top-4 right-5 z-20 inline-flex size-10 cursor-pointer items-center justify-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-md backdrop-blur-md transition hover:bg-accent hover:text-foreground"
>
	<RefreshCwIcon class="size-4" strokeWidth={2.5} />
</button>
