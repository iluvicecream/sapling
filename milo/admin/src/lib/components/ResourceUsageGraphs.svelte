<script lang="ts">
	import type { MetricsSample, MetricsSnapshot } from '#lib/api.js';
	import CpuIcon from '@lucide/svelte/icons/cpu';
	import MemoryStickIcon from '@lucide/svelte/icons/memory-stick';
	import HardDriveIcon from '@lucide/svelte/icons/hard-drive';

	interface Props {
		metrics: MetricsSnapshot | null;
	}

	let { metrics }: Props = $props();

	let hoverIndex = $state<number | null>(null);
	let focusedService = $state<string | null>(null);

	const W = 320;
	const H = 120;
	const PAD_TOP = 10;
	const PAD_BOTTOM = 6;
	const PLOT_H = H - PAD_TOP - PAD_BOTTOM;

	const SERVICE_COLORS: Record<string, string> = {
		'milo-server': '#0ea5e9', // sky
		slapi: '#8b5cf6', // violet
		scs: '#10b981', // emerald
		git: '#f59e0b', // amber
		lfs: '#ec4899', // pink
		admin: '#06b6d4', // cyan
		forge: '#f97316' // orange
	};

	const FALLBACK_COLORS = ['#6366f1', '#14b8a6', '#eab308', '#ef4444', '#a855f7'];

	function serviceColor(name: string, idx: number): string {
		return SERVICE_COLORS[name] ?? FALLBACK_COLORS[idx % FALLBACK_COLORS.length];
	}

	function formatBytes(bytes: number): string {
		if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
		const units = ['B', 'KB', 'MB', 'GB', 'TB'];
		let idx = 0;
		let val = bytes;
		while (val >= 1024 && idx < units.length - 1) {
			val /= 1024;
			idx++;
		}
		return `${val >= 100 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
	}

	function formatTime(iso: string): string {
		if (!iso) return '';
		return new Date(iso).toLocaleTimeString([], {
			hour: '2-digit',
			minute: '2-digit',
			second: '2-digit'
		});
	}

	function buildLine(
		values: number[],
		maxScale: number
	): { line: string; area: string; points: { x: number; y: number }[] } {
		if (values.length === 0 || maxScale <= 0) return { line: '', area: '', points: [] };
		const n = values.length;
		const points = values.map((v, i) => {
			const ratio = Math.max(0, Math.min(1, v / maxScale));
			const x = n === 1 ? W : (i / (n - 1)) * W;
			const y = PAD_TOP + (1 - ratio) * PLOT_H;
			return { x, y };
		});

		if (points.length === 1) {
			const p = points[0];
			const line = `M 0 ${p.y.toFixed(1)} L ${W} ${p.y.toFixed(1)}`;
			const area = `${line} L ${W} ${H} L 0 ${H} Z`;
			return { line, area, points };
		}

		const line = points
			.map((p, i) => `${i === 0 ? 'M' : 'L'} ${p.x.toFixed(1)} ${p.y.toFixed(1)}`)
			.join(' ');
		const first = points[0];
		const last = points[points.length - 1];
		const area = `${line} L ${last.x.toFixed(1)} ${H} L ${first.x.toFixed(1)} ${H} Z`;
		return { line, area, points };
	}

	let history = $derived<MetricsSample[]>(metrics?.history ?? []);
	let activeSample = $derived<MetricsSample | null>(
		hoverIndex !== null && history[hoverIndex]
			? history[hoverIndex]
			: (metrics?.current ?? null)
	);

	// Ordered list of all service names observed across the rolling history window.
	let serviceNames = $derived.by(() => {
		const seen = new Set<string>();
		for (const sample of history) {
			for (const svc of sample.services ?? []) {
				seen.add(svc.name);
			}
		}
		const preferredOrder = ['milo-server', 'slapi', 'scs', 'git', 'lfs', 'admin', 'forge'];
		return Array.from(seen).sort((a, b) => {
			const ia = preferredOrder.indexOf(a);
			const ib = preferredOrder.indexOf(b);
			if (ia !== -1 && ib !== -1) return ia - ib;
			if (ia !== -1) return -1;
			if (ib !== -1) return 1;
			return a.localeCompare(b);
		});
	});

	function serviceValue(sample: MetricsSample, name: string, field: 'cpu_percent' | 'ram_bytes'): number {
		const found = sample.services?.find((s) => s.name === name);
		return found ? found[field] : 0;
	}

	// Auto-scale CPU & RAM based on the highest individual service line in the window.
	let cpuScale = $derived.by(() => {
		let peak = 0;
		for (const sample of history) {
			for (const svc of sample.services ?? []) {
				if (svc.cpu_percent > peak) peak = svc.cpu_percent;
			}
		}
		return Math.min(100, Math.max(10, Math.ceil((peak * 1.35) / 5) * 5));
	});

	let ramScale = $derived.by(() => {
		let peak = 0;
		for (const sample of history) {
			for (const svc of sample.services ?? []) {
				if (svc.ram_bytes > peak) peak = svc.ram_bytes;
			}
		}
		const minBytes = 32 * 1024 * 1024; // 32 MB minimum scale
		return Math.max(minBytes, peak * 1.35);
	});

	let storageScale = $derived.by(() => {
		const peak = history.reduce((m, s) => Math.max(m, s.storage_used_bytes), 0);
		const minBytes = 1024 * 1024; // 1 MB minimum scale
		return Math.max(minBytes, peak * 1.35);
	});

	let cpuSeries = $derived(
		serviceNames.map((name, idx) => ({
			name,
			color: serviceColor(name, idx),
			...buildLine(
				history.map((s) => serviceValue(s, name, 'cpu_percent')),
				cpuScale
			)
		}))
	);

	let ramSeries = $derived(
		serviceNames.map((name, idx) => ({
			name,
			color: serviceColor(name, idx),
			...buildLine(
				history.map((s) => serviceValue(s, name, 'ram_bytes')),
				ramScale
			)
		}))
	);

	let storageGraph = $derived(buildLine(history.map((s) => s.storage_used_bytes), storageScale));

	let legendItems = $derived(
		activeSample
			? serviceNames.map((name, idx) => ({
					name,
					color: serviceColor(name, idx),
					cpu: serviceValue(activeSample, name, 'cpu_percent'),
					ram: serviceValue(activeSample, name, 'ram_bytes')
				}))
			: []
	);

	function handlePointerMove(e: PointerEvent) {
		if (history.length < 2) return;
		const el = e.currentTarget as SVGSVGElement;
		const rect = el.getBoundingClientRect();
		const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
		hoverIndex = Math.round(ratio * (history.length - 1));
	}

	function handlePointerLeave() {
		hoverIndex = null;
	}

	function toggleFocus(name: string) {
		focusedService = focusedService === name ? null : name;
	}

	let activeX = $derived(
		hoverIndex !== null && history.length > 1 ? (hoverIndex / (history.length - 1)) * W : null
	);
</script>

<section class="space-y-3">
	<div class="flex flex-wrap items-center justify-between gap-2">
		<div>
			<h2 class="text-base font-semibold tracking-tight text-foreground">Milo Resource Usage</h2>
			<p class="text-xs text-muted-foreground">
				{#if activeSample}
					{hoverIndex !== null
						? `Sample at ${formatTime(activeSample.timestamp)}`
						: `Live usage across ${activeSample.process_count} Milo process${activeSample.process_count === 1 ? '' : 'es'} · updated ${formatTime(activeSample.timestamp)}`}
				{:else}
					Waiting for telemetry from milo-server...
				{/if}
			</p>
		</div>
	</div>

	<div class="grid gap-4 lg:grid-cols-3">
		<!-- Milo CPU (multi-line per service) -->
		<div class="rounded-xl border border-border bg-card p-4 text-card-foreground">
			<div class="flex items-center justify-between">
				<div class="flex items-center gap-2 text-xs font-medium text-muted-foreground">
					<CpuIcon class="size-4 text-sky-500" />
					<span>CPU</span>
				</div>
				<span class="text-xs text-muted-foreground">
					{activeSample ? `${activeSample.cpu_cores} cores` : '—'}
				</span>
			</div>

			<div class="mt-2 flex items-baseline gap-2">
				<span class="text-2xl font-semibold tabular-nums">
					{#if activeSample}
						{#if focusedService}
							{serviceValue(activeSample, focusedService, 'cpu_percent').toFixed(1)}%
						{:else}
							{activeSample.cpu_percent.toFixed(1)}%
						{/if}
					{:else}
						—
					{/if}
				</span>
				{#if focusedService}
					<span class="text-xs font-medium uppercase text-muted-foreground">{focusedService}</span>
				{:else}
					<span class="text-xs text-muted-foreground">total</span>
				{/if}
			</div>

			<div class="mt-3">
				<svg
					viewBox="0 0 {W} {H}"
					class="h-28 w-full overflow-visible"
					role="img"
					aria-label="Milo CPU usage per service over time"
					onpointermove={handlePointerMove}
					onpointerleave={handlePointerLeave}
				>
					<line x1="0" y1={PAD_TOP} x2={W} y2={PAD_TOP} class="stroke-border" stroke-dasharray="2 3" stroke-width="1" />
					<line x1="0" y1={PAD_TOP + PLOT_H / 2} x2={W} y2={PAD_TOP + PLOT_H / 2} class="stroke-border" stroke-dasharray="2 3" stroke-width="1" />
					<line x1="0" y1={PAD_TOP + PLOT_H} x2={W} y2={PAD_TOP + PLOT_H} class="stroke-border" stroke-width="1" />

					{#each cpuSeries as s (s.name)}
						{#if s.line}
							<path
								d={s.line}
								fill="none"
								stroke={s.color}
								stroke-width={focusedService === s.name ? 2.5 : 1.75}
								stroke-opacity={focusedService && focusedService !== s.name ? 0.18 : 0.95}
								stroke-linejoin="round"
								stroke-linecap="round"
								class="transition-opacity duration-150"
							/>
						{/if}
					{/each}

					{#if activeX !== null && hoverIndex !== null}
						<line x1={activeX} y1={PAD_TOP} x2={activeX} y2={H} class="stroke-muted-foreground/50" stroke-dasharray="2 2" stroke-width="1" />
						{#each cpuSeries as s (s.name)}
							{#if s.points[hoverIndex] && (!focusedService || focusedService === s.name)}
								<circle
									cx={s.points[hoverIndex].x}
									cy={s.points[hoverIndex].y}
									r="3.2"
									fill={s.color}
									class="stroke-card"
									stroke-width="1.5"
								/>
							{/if}
						{/each}
					{/if}
				</svg>
				<div class="mt-1 flex justify-between text-[10px] text-muted-foreground">
					<span>{history.length > 0 ? formatTime(history[0].timestamp) : ''}</span>
					<span>0–{cpuScale}% scale</span>
				</div>
			</div>
		</div>

		<!-- Milo RAM (multi-line per service) -->
		<div class="rounded-xl border border-border bg-card p-4 text-card-foreground">
			<div class="flex items-center justify-between">
				<div class="flex items-center gap-2 text-xs font-medium text-muted-foreground">
					<MemoryStickIcon class="size-4 text-violet-500" />
					<span>Memory (RAM)</span>
				</div>
				<span class="font-mono text-xs text-muted-foreground">
					{activeSample ? `${activeSample.ram_percent.toFixed(1)}% of host` : '—'}
				</span>
			</div>

			<div class="mt-2 flex items-baseline gap-2">
				<span class="text-2xl font-semibold tabular-nums">
					{#if activeSample}
						{#if focusedService}
							{formatBytes(serviceValue(activeSample, focusedService, 'ram_bytes'))}
						{:else}
							{formatBytes(activeSample.ram_used_bytes)}
						{/if}
					{:else}
						—
					{/if}
				</span>
				{#if focusedService}
					<span class="text-xs font-medium uppercase text-muted-foreground">{focusedService}</span>
				{:else}
					<span class="text-xs text-muted-foreground">total</span>
				{/if}
			</div>

			<div class="mt-3">
				<svg
					viewBox="0 0 {W} {H}"
					class="h-28 w-full overflow-visible"
					role="img"
					aria-label="Milo RAM usage per service over time"
					onpointermove={handlePointerMove}
					onpointerleave={handlePointerLeave}
				>
					<line x1="0" y1={PAD_TOP} x2={W} y2={PAD_TOP} class="stroke-border" stroke-dasharray="2 3" stroke-width="1" />
					<line x1="0" y1={PAD_TOP + PLOT_H / 2} x2={W} y2={PAD_TOP + PLOT_H / 2} class="stroke-border" stroke-dasharray="2 3" stroke-width="1" />
					<line x1="0" y1={PAD_TOP + PLOT_H} x2={W} y2={PAD_TOP + PLOT_H} class="stroke-border" stroke-width="1" />

					{#each ramSeries as s (s.name)}
						{#if s.line}
							<path
								d={s.line}
								fill="none"
								stroke={s.color}
								stroke-width={focusedService === s.name ? 2.5 : 1.75}
								stroke-opacity={focusedService && focusedService !== s.name ? 0.18 : 0.95}
								stroke-linejoin="round"
								stroke-linecap="round"
								class="transition-opacity duration-150"
							/>
						{/if}
					{/each}

					{#if activeX !== null && hoverIndex !== null}
						<line x1={activeX} y1={PAD_TOP} x2={activeX} y2={H} class="stroke-muted-foreground/50" stroke-dasharray="2 2" stroke-width="1" />
						{#each ramSeries as s (s.name)}
							{#if s.points[hoverIndex] && (!focusedService || focusedService === s.name)}
								<circle
									cx={s.points[hoverIndex].x}
									cy={s.points[hoverIndex].y}
									r="3.2"
									fill={s.color}
									class="stroke-card"
									stroke-width="1.5"
								/>
							{/if}
						{/each}
					{/if}
				</svg>
				<div class="mt-1 flex justify-between text-[10px] text-muted-foreground">
					<span>{history.length > 0 ? formatTime(history[0].timestamp) : ''}</span>
					<span>0–{formatBytes(ramScale)} scale</span>
				</div>
			</div>
		</div>

		<!-- Milo Storage -->
		<div class="rounded-xl border border-border bg-card p-4 text-card-foreground">
			<div class="flex items-center justify-between">
				<div class="flex items-center gap-2 text-xs font-medium text-muted-foreground">
					<HardDriveIcon class="size-4 text-emerald-500" />
					<span>Storage (Milo Data)</span>
				</div>
				<span class="font-mono text-xs text-muted-foreground">
					{activeSample && activeSample.storage_total_bytes > 0
						? `${formatBytes(activeSample.storage_total_bytes)} disk`
						: '—'}
				</span>
			</div>

			<div class="mt-2 flex items-baseline gap-2">
				<span class="text-2xl font-semibold tabular-nums">
					{activeSample ? formatBytes(activeSample.storage_used_bytes) : '—'}
				</span>
			</div>

			<div class="mt-3">
				<svg
					viewBox="0 0 {W} {H}"
					class="h-28 w-full overflow-visible"
					role="img"
					aria-label="Milo storage usage over time"
					onpointermove={handlePointerMove}
					onpointerleave={handlePointerLeave}
				>
					<defs>
						<linearGradient id="milo-storage-fill" x1="0" y1="0" x2="0" y2="1">
							<stop offset="0%" stop-color="#10b981" stop-opacity="0.28" />
							<stop offset="100%" stop-color="#10b981" stop-opacity="0.02" />
						</linearGradient>
					</defs>

					<line x1="0" y1={PAD_TOP} x2={W} y2={PAD_TOP} class="stroke-border" stroke-dasharray="2 3" stroke-width="1" />
					<line x1="0" y1={PAD_TOP + PLOT_H / 2} x2={W} y2={PAD_TOP + PLOT_H / 2} class="stroke-border" stroke-dasharray="2 3" stroke-width="1" />
					<line x1="0" y1={PAD_TOP + PLOT_H} x2={W} y2={PAD_TOP + PLOT_H} class="stroke-border" stroke-width="1" />

					{#if storageGraph.area}
						<path d={storageGraph.area} fill="url(#milo-storage-fill)" />
						<path d={storageGraph.line} fill="none" stroke="#10b981" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
					{/if}

					{#if activeX !== null && hoverIndex !== null && storageGraph.points[hoverIndex]}
						<line x1={activeX} y1={PAD_TOP} x2={activeX} y2={H} class="stroke-muted-foreground/50" stroke-dasharray="2 2" stroke-width="1" />
						<circle cx={storageGraph.points[hoverIndex].x} cy={storageGraph.points[hoverIndex].y} r="3.5" fill="#10b981" class="stroke-card" stroke-width="1.5" />
					{/if}
				</svg>
				<div class="mt-1 flex justify-between text-[10px] text-muted-foreground">
					<span>{history.length > 0 ? formatTime(history[0].timestamp) : ''}</span>
					<span>0–{formatBytes(storageScale)} scale</span>
				</div>
			</div>
		</div>
	</div>

	<!-- Color-coded interactive per-service legend -->
	{#if legendItems.length > 0}
		<div class="flex flex-wrap items-center gap-2">
			{#each legendItems as item (item.name)}
				<button
					type="button"
					onclick={() => toggleFocus(item.name)}
					class="inline-flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-1.5 text-xs transition {focusedService ===
					item.name
						? 'border-foreground bg-muted/60'
						: focusedService
							? 'border-border bg-card opacity-45 hover:opacity-80'
							: 'border-border bg-card hover:bg-muted/40'}"
				>
					<span class="size-2.5 shrink-0 rounded-full" style="background-color: {item.color}"></span>
					<span class="font-semibold uppercase tracking-wide text-foreground">{item.name}</span>
					<span class="font-mono text-muted-foreground">{item.cpu.toFixed(1)}%</span>
					<span class="text-muted-foreground/40">·</span>
					<span class="font-mono text-muted-foreground">{formatBytes(item.ram)}</span>
				</button>
			{/each}
		</div>
	{/if}
</section>
