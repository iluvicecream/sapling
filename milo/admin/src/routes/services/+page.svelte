<script lang="ts">
	import { onMount } from 'svelte';
	import {
		miloApi,
		getApiBase,
		type StatusResponse,
		type LogEntry,
		type ServiceStatus
	} from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import PlayIcon from '@lucide/svelte/icons/play';
	import SquareIcon from '@lucide/svelte/icons/square';
	import RotateCwIcon from '@lucide/svelte/icons/rotate-cw';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import TerminalIcon from '@lucide/svelte/icons/terminal';
	import XIcon from '@lucide/svelte/icons/x';

	let status = $state<StatusResponse | null>(null);
	let loading = $state(true);
	let connectionError = $state<string | null>(null);
	let actionNotice = $state<string | null>(null);
	let busyServices = $state<Record<string, boolean>>({});

	// Side log sheet state
	let logSheetOpen = $state(false);
	let selectedLogService = $state<string | null>(null);
	let logs = $state<LogEntry[]>([]);
	let logStreamConnected = $state(false);
	let logContainer = $state<HTMLDivElement | null>(null);
	let eventSource: EventSource | null = null;

	async function refreshServices() {
		try {
			status = await miloApi.getStatus();
			connectionError = null;
		} catch (err) {
			connectionError = err instanceof Error ? err.message : 'Failed to connect to milo-server';
		} finally {
			loading = false;
		}
	}

	function closeLogStream() {
		if (eventSource) {
			eventSource.close();
			eventSource = null;
		}
		logStreamConnected = false;
	}

	function openLogs(serviceName: string) {
		closeLogStream();
		selectedLogService = serviceName;
		logs = [];
		logSheetOpen = true;

		const es = new EventSource(miloApi.logStreamUrl(serviceName), { withCredentials: true });
		es.onopen = () => {
			logStreamConnected = true;
		};
		es.onmessage = (ev) => {
			try {
				const entry = JSON.parse(ev.data) as LogEntry;
				logs = [...logs.slice(-499), entry];
				requestAnimationFrame(() => {
					if (logContainer) {
						logContainer.scrollTop = logContainer.scrollHeight;
					}
				});
			} catch {
				// ignore malformed lines
			}
		};
		es.onerror = () => {
			logStreamConnected = false;
		};
		eventSource = es;
	}

	function handleSheetOpenChange(open: boolean) {
		logSheetOpen = open;
		if (!open) {
			closeLogStream();
		}
	}

	async function controlService(name: string, action: 'start' | 'stop' | 'restart') {
		busyServices = { ...busyServices, [name]: true };
		actionNotice = null;
		try {
			if (action === 'start') await miloApi.startService(name);
			else if (action === 'stop') await miloApi.stopService(name);
			else await miloApi.restartService(name);
			await refreshServices();
		} catch (err) {
			actionNotice = `${name} ${action} failed: ${err instanceof Error ? err.message : String(err)}`;
		} finally {
			busyServices = { ...busyServices, [name]: false };
		}
	}

	function stateDotClass(state: ServiceStatus['state']): string {
		switch (state) {
			case 'running':
				return 'bg-emerald-500';
			case 'starting':
				return 'bg-amber-500 animate-pulse';
			case 'failed':
				return 'bg-destructive';
			default:
				return 'bg-muted-foreground/50';
		}
	}

	function formatTime(iso?: string): string {
		if (!iso) return '—';
		return new Date(iso).toLocaleTimeString();
	}

	onMount(() => {
		refreshServices();
		const timer = setInterval(refreshServices, 5000);
		return () => {
			clearInterval(timer);
			closeLogStream();
		};
	});
</script>

<svelte:head>
	<title>Services — Milo Admin</title>
	<meta name="description" content="Manage Mononoke SLAPI, SCS, Git, LFS, Admin, and Forge services." />
</svelte:head>

<div class="w-full space-y-6">
	<div class="flex flex-wrap items-center justify-between gap-4">
		<h1 class="text-2xl font-semibold tracking-tight text-foreground">Services</h1>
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

	<!-- Services List -->
	<div class="overflow-hidden rounded-xl border border-border bg-card text-card-foreground">
		{#if loading && !status}
			<div class="p-6 text-center text-sm text-muted-foreground">Loading services...</div>
		{:else if (status?.services ?? []).length === 0}
			<div class="p-6 text-center text-sm text-muted-foreground">No services available.</div>
		{:else}
			<ul class="divide-y divide-border">
				{#each status?.services ?? [] as svc (svc.name)}
					<li class="flex flex-wrap items-center justify-between gap-4 px-4 py-3.5 transition-colors hover:bg-muted/30">
						<div class="min-w-0 flex-1">
							<div class="flex items-center gap-2.5">
								<span class="size-2 shrink-0 rounded-full {stateDotClass(svc.state)}"></span>
								<span class="text-sm font-semibold uppercase tracking-wide">{svc.name}</span>
							</div>
							<div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 pl-4.5 font-mono text-xs text-muted-foreground">
								<span>{svc.address || 'No address'}</span>
								{#if svc.started_at}<span>· started {formatTime(svc.started_at)}</span>{/if}
							</div>
							{#if svc.last_error}
								<p class="mt-1 truncate pl-4.5 text-xs text-destructive" title={svc.last_error}>
									{svc.last_error}
								</p>
							{/if}
						</div>

						<div class="flex shrink-0 items-center gap-1">
							{#if svc.state === 'running' || svc.state === 'starting'}
								<Button
									variant="ghost"
									size="icon-sm"
									class="text-muted-foreground hover:text-foreground"
									disabled={busyServices[svc.name]}
									onclick={() => controlService(svc.name, 'restart')}
									title="Restart"
									aria-label="Restart {svc.name}"
								>
									<RotateCwIcon class="size-4" strokeWidth={2.5} />
								</Button>
								<Button
									variant="ghost"
									size="icon-sm"
									class="text-muted-foreground hover:text-destructive"
									disabled={busyServices[svc.name]}
									onclick={() => controlService(svc.name, 'stop')}
									title="Stop"
									aria-label="Stop {svc.name}"
								>
									<SquareIcon class="size-4" strokeWidth={2.5} />
								</Button>
							{:else}
								<Button
									variant="ghost"
									size="icon-sm"
									class="text-muted-foreground hover:text-emerald-600 dark:hover:text-emerald-400"
									disabled={busyServices[svc.name]}
									onclick={() => controlService(svc.name, 'start')}
									title="Start"
									aria-label="Start {svc.name}"
								>
									<PlayIcon class="size-4" strokeWidth={2.5} />
								</Button>
							{/if}

							<Button
								variant="ghost"
								size="icon-sm"
								class={logSheetOpen && selectedLogService === svc.name
									? 'bg-accent text-foreground'
									: 'text-muted-foreground hover:text-foreground'}
								onclick={() => openLogs(svc.name)}
								title="Logs"
								aria-label="Logs for {svc.name}"
							>
								<TerminalIcon class="size-4" strokeWidth={2.5} />
							</Button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</div>

<!-- Side Log Drawer -->
<button
	type="button"
	onclick={refreshServices}
	title="Refresh"
	aria-label="Refresh"
	class="fixed top-4 right-5 z-20 inline-flex size-10 cursor-pointer items-center justify-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-md backdrop-blur-md transition hover:bg-accent hover:text-foreground"
>
	<RefreshCwIcon class="size-4" strokeWidth={2.5} />
</button>

<Sheet.Root open={logSheetOpen} onOpenChange={handleSheetOpenChange}>
	<Sheet.Content
		side="right"
		showCloseButton={false}
		class="flex flex-col gap-0 border-zinc-800 bg-zinc-950 p-0 text-zinc-100 data-[side=right]:w-[92vw] data-[side=right]:sm:max-w-4xl"
	>
		<div class="pointer-events-none absolute inset-x-0 top-0 z-10 h-18" aria-hidden="true">
			<div
				class="absolute inset-0 backdrop-blur-[1px] [mask-image:linear-gradient(to_bottom,black_0%,black_65%,transparent_100%)]"
			></div>
			<div
				class="absolute inset-0 backdrop-blur-[3px] [mask-image:linear-gradient(to_bottom,black_0%,black_50%,transparent_85%)]"
			></div>
			<div
				class="absolute inset-0 backdrop-blur-[6px] [mask-image:linear-gradient(to_bottom,black_0%,black_35%,transparent_70%)]"
			></div>
			<div
				class="absolute inset-0 backdrop-blur-[12px] [mask-image:linear-gradient(to_bottom,black_0%,black_20%,transparent_55%)]"
			></div>
			<div
				class="absolute inset-0 bg-gradient-to-b from-zinc-950/90 via-zinc-950/45 to-transparent"
			></div>
		</div>
		<div class="pointer-events-none absolute inset-x-0 top-0 z-20 flex items-center justify-between p-3">
			<Sheet.Title
				class="pointer-events-auto rounded-full border border-zinc-800 bg-zinc-900/85 px-3 py-1 text-xs font-semibold uppercase tracking-wide text-zinc-100 shadow-md backdrop-blur-md"
			>
				{selectedLogService ?? ''}
			</Sheet.Title>

			<Sheet.Close
				class="pointer-events-auto inline-flex size-8 items-center justify-center rounded-full border border-zinc-800 bg-zinc-900/85 text-zinc-300 shadow-md backdrop-blur-md transition hover:bg-zinc-800 hover:text-white"
				aria-label="Close"
			>
				<XIcon class="size-4" />
			</Sheet.Close>
		</div>

		<div
			bind:this={logContainer}
			class="flex-1 overflow-y-auto bg-zinc-950 px-4 pt-14 pb-4 font-mono text-xs leading-relaxed text-zinc-100"
		>
			{#if logs.length === 0}
				<p class="text-zinc-500">No log entries yet for {selectedLogService}.</p>
			{:else}
				{#each logs as entry, i (i)}
					<div class="whitespace-pre-wrap break-all">
						<span class="text-zinc-500">{formatTime(entry.timestamp)}</span>
						<span
							class={entry.stream === 'stderr'
								? 'text-amber-300'
								: entry.stream === 'system'
									? 'text-sky-400'
									: 'text-zinc-200'}
						>
							[{entry.stream}]
						</span>
						<span>{entry.line}</span>
					</div>
				{/each}
			{/if}
		</div>
	</Sheet.Content>
</Sheet.Root>
