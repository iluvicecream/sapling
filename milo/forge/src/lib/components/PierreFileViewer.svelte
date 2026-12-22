<script lang="ts">
	import { File as PierreFile } from '@pierre/diffs';

	interface Props {
		name: string;
		contents: string;
	}

	let { name, contents }: Props = $props();
	let container = $state<HTMLDivElement | null>(null);

	$effect(() => {
		const el = container;
		const fileName = name;
		const fileContents = contents;
		if (!el) return;

		el.innerHTML = '';
		const isDark = document.documentElement.classList.contains('dark');
		const viewer = new PierreFile({
			theme: { dark: 'pierre-dark', light: 'pierre-light' },
			themeType: isDark ? 'dark' : 'light',
			disableFileHeader: true
		});
		viewer.render({
			file: { name: fileName, contents: fileContents },
			containerWrapper: el
		});

		return () => {
			viewer.cleanUp();
		};
	});
</script>

<div bind:this={container} class="w-full overflow-x-auto"></div>
