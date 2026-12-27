<script lang="ts">
	import ImageOffIcon from '@lucide/svelte/icons/image-off';
	import DownloadIcon from '@lucide/svelte/icons/download';
	import Maximize2Icon from '@lucide/svelte/icons/maximize-2';
	import Minimize2Icon from '@lucide/svelte/icons/minimize-2';

	interface Props {
		src: string;
		alt: string;
		downloadName: string;
	}

	let { src, alt, downloadName }: Props = $props();

	let naturalWidth = $state<number | null>(null);
	let naturalHeight = $state<number | null>(null);
	let loadError = $state(false);
	let actualSize = $state(false);

	$effect(() => {
		// Reset state when switching images
		void src;
		naturalWidth = null;
		naturalHeight = null;
		loadError = false;
		actualSize = false;
	});

	function handleLoad(e: Event) {
		const img = e.currentTarget as HTMLImageElement;
		naturalWidth = img.naturalWidth || null;
		naturalHeight = img.naturalHeight || null;
		loadError = false;
	}

	function handleError() {
		loadError = true;
	}
</script>

<div class="flex min-h-full flex-col items-center justify-center p-6">
	{#if loadError}
		<div class="flex flex-col items-center justify-center py-12 text-center">
			<ImageOffIcon class="size-8 text-muted-foreground" strokeWidth={1.75} />
			<h3 class="mt-3 text-sm font-semibold text-foreground">Unable to render image</h3>
			<p class="mt-1 text-xs text-muted-foreground">
				The image could not be decoded by your browser. Download the raw file to inspect it locally.
			</p>
			<a
				href={src}
				download={downloadName}
				class="mt-4 inline-flex h-8 items-center gap-1.5 rounded-lg bg-zinc-900 px-3.5 text-xs font-medium text-white transition hover:bg-zinc-800 dark:bg-zinc-100 dark:text-zinc-950 dark:hover:bg-zinc-200"
			>
				<DownloadIcon class="size-3.5" />
				Download {downloadName}
			</a>
		</div>
	{:else}
		<div
			class="image-checkerboard relative flex max-w-full items-center justify-center overflow-auto rounded-xl border border-border p-6"
		>
			<img
				{src}
				{alt}
				onload={handleLoad}
				onerror={handleError}
				class={actualSize
					? 'max-w-none'
					: 'max-h-[70vh] max-w-full object-contain'}
			/>
		</div>

		{#if naturalWidth && naturalHeight}
			<div class="mt-3 flex items-center gap-3 text-xs text-muted-foreground">
				<span class="font-mono">{naturalWidth} × {naturalHeight} px</span>
				<button
					type="button"
					onclick={() => (actualSize = !actualSize)}
					class="inline-flex cursor-pointer items-center gap-1 rounded-md border border-border px-2 py-1 text-xs font-medium text-foreground transition hover:bg-muted"
				>
					{#if actualSize}
						<Minimize2Icon class="size-3" />
						Fit to view
					{:else}
						<Maximize2Icon class="size-3" />
						Actual size
					{/if}
				</button>
			</div>
		{/if}
	{/if}
</div>

<style>
	.image-checkerboard {
		background-color: var(--muted);
		background-image:
			linear-gradient(45deg, color-mix(in oklch, var(--foreground) 6%, transparent) 25%, transparent 25%),
			linear-gradient(-45deg, color-mix(in oklch, var(--foreground) 6%, transparent) 25%, transparent 25%),
			linear-gradient(45deg, transparent 75%, color-mix(in oklch, var(--foreground) 6%, transparent) 75%),
			linear-gradient(-45deg, transparent 75%, color-mix(in oklch, var(--foreground) 6%, transparent) 75%);
		background-size: 16px 16px;
		background-position:
			0 0,
			0 8px,
			8px -8px,
			-8px 0;
	}
</style>
