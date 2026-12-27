<script lang="ts">
	import { marked } from 'marked';
	import DOMPurify from 'dompurify';
	import { forgeApi } from '#lib/api.js';

	interface Props {
		content: string;
		repo: string;
		bookmark: string;
		filePath: string;
		filePaths?: string[];
		onSelectFile?: (path: string) => void;
	}

	let { content, repo, bookmark, filePath, filePaths = [], onSelectFile }: Props = $props();
	let container = $state<HTMLElement | null>(null);

	function isExternalUrl(url: string): boolean {
		return /^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(url);
	}

	function resolveRepoPath(baseFilePath: string, relativeRef: string): string {
		const cleaned = relativeRef.split('#')[0].split('?')[0];
		const baseParts = baseFilePath.split('/').slice(0, -1);
		const refParts = cleaned.startsWith('/') ? cleaned.slice(1).split('/') : [...baseParts, ...cleaned.split('/')];
		const stack: string[] = [];
		for (const part of refParts) {
			if (!part || part === '.') continue;
			if (part === '..') {
				stack.pop();
			} else {
				stack.push(part);
			}
		}
		return stack.join('/');
	}

	function slugify(text: string): string {
		return text
			.toLowerCase()
			.trim()
			.replace(/<[^>]+>/g, '')
			.replace(/[^\w\s-]/g, '')
			.replace(/\s+/g, '-');
	}

	let renderedHtml = $derived.by(() => {
		const rawHtml = marked.parse(content, {
			gfm: true,
			breaks: false,
			async: false
		}) as string;

		const sanitized = DOMPurify.sanitize(rawHtml, {
			USE_PROFILES: { html: true },
			ADD_ATTR: ['target', 'rel', 'align']
		});

		if (typeof DOMParser === 'undefined') return sanitized;

		const doc = new DOMParser().parseFromString(sanitized, 'text/html');

		// Add heading IDs for in-document anchor links
		const usedIds = new Map<string, number>();
		for (const heading of doc.querySelectorAll('h1, h2, h3, h4, h5, h6')) {
			if (!heading.id) {
				const base = slugify(heading.textContent ?? '');
				if (base) {
					const count = usedIds.get(base) ?? 0;
					usedIds.set(base, count + 1);
					heading.id = count === 0 ? base : `${base}-${count}`;
				}
			}
		}

		// Rewrite relative image URLs to Milo Forge file endpoint
		for (const img of doc.querySelectorAll('img')) {
			const src = img.getAttribute('src')?.trim();
			if (!src) continue;
			if (!isExternalUrl(src) && !src.startsWith('data:')) {
				const resolved = resolveRepoPath(filePath, src);
				if (resolved) {
					img.setAttribute('src', forgeApi.getFileUrl(repo, { bookmark, path: resolved }));
				}
			}
			img.setAttribute('loading', 'lazy');
		}

		// Handle external vs relative links
		for (const anchor of doc.querySelectorAll('a')) {
			const href = anchor.getAttribute('href')?.trim();
			if (!href) continue;
			if (isExternalUrl(href)) {
				anchor.setAttribute('target', '_blank');
				anchor.setAttribute('rel', 'noopener noreferrer');
			} else if (!href.startsWith('#')) {
				const resolved = resolveRepoPath(filePath, href);
				if (resolved) {
					anchor.setAttribute('data-repo-path', resolved);
				}
			}
		}

		// Style task list checkboxes cleanly
		for (const input of doc.querySelectorAll('input[type="checkbox"]')) {
			input.setAttribute('disabled', 'true');
		}

		return doc.body.innerHTML;
	});

	function handleClick(event: MouseEvent) {
		const target = event.target as HTMLElement | null;
		const anchor = target?.closest('a');
		if (!anchor) return;

		const href = anchor.getAttribute('href')?.trim() ?? '';
		if (href.startsWith('#')) {
			event.preventDefault();
			const id = decodeURIComponent(href.slice(1));
			const el = container?.querySelector(`[id="${CSS.escape(id)}"]`);
			el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
			return;
		}

		const repoPath = anchor.getAttribute('data-repo-path');
		if (repoPath && onSelectFile) {
			if (filePaths.length === 0 || filePaths.includes(repoPath)) {
				event.preventDefault();
				onSelectFile(repoPath);
			}
		}
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<article
	bind:this={container}
	onclick={handleClick}
	class="milo-markdown mx-auto w-full max-w-4xl px-8 py-6 text-sm leading-relaxed text-foreground"
>
	{@html renderedHtml}
</article>

<style>
	.milo-markdown :global(h1),
	.milo-markdown :global(h2),
	.milo-markdown :global(h3),
	.milo-markdown :global(h4),
	.milo-markdown :global(h5),
	.milo-markdown :global(h6) {
		font-weight: 600;
		line-height: 1.3;
		margin-top: 1.5em;
		margin-bottom: 0.6em;
		letter-spacing: -0.015em;
		color: var(--foreground);
	}

	.milo-markdown :global(h1:first-child),
	.milo-markdown :global(h2:first-child),
	.milo-markdown :global(h3:first-child) {
		margin-top: 0;
	}

	.milo-markdown :global(h1) {
		font-size: 1.75rem;
		padding-bottom: 0.35em;
		border-bottom: 1px solid var(--border);
	}

	.milo-markdown :global(h2) {
		font-size: 1.35rem;
		padding-bottom: 0.3em;
		border-bottom: 1px solid var(--border);
	}

	.milo-markdown :global(h3) {
		font-size: 1.125rem;
	}

	.milo-markdown :global(h4) {
		font-size: 1rem;
	}

	.milo-markdown :global(p) {
		margin-top: 0;
		margin-bottom: 1em;
	}

	.milo-markdown :global(a) {
		color: var(--foreground);
		text-decoration: underline;
		text-underline-offset: 3px;
		text-decoration-color: var(--muted-foreground);
	}

	.milo-markdown :global(a:hover) {
		text-decoration-color: var(--foreground);
	}

	.milo-markdown :global(ul),
	.milo-markdown :global(ol) {
		margin-top: 0;
		margin-bottom: 1em;
		padding-left: 1.75em;
	}

	.milo-markdown :global(ul) {
		list-style-type: disc;
	}

	.milo-markdown :global(ol) {
		list-style-type: decimal;
	}

	.milo-markdown :global(li) {
		margin-bottom: 0.25em;
	}

	.milo-markdown :global(li:has(> input[type='checkbox'])) {
		list-style-type: none;
		margin-left: -1.25em;
	}

	.milo-markdown :global(input[type='checkbox']) {
		margin-right: 0.5em;
		vertical-align: middle;
	}

	.milo-markdown :global(blockquote) {
		margin: 0 0 1em 0;
		padding: 0.25em 1em;
		border-left: 3px solid var(--border);
		color: var(--muted-foreground);
	}

	.milo-markdown :global(blockquote > :last-child) {
		margin-bottom: 0;
	}

	.milo-markdown :global(code) {
		font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
		font-size: 0.85em;
		padding: 0.15em 0.35em;
		border-radius: 0.375rem;
		background-color: var(--muted);
	}

	.milo-markdown :global(pre) {
		margin: 0 0 1em 0;
		padding: 0.875rem 1rem;
		overflow-x: auto;
		border-radius: 0.5rem;
		border: 1px solid var(--border);
		background-color: var(--muted);
		line-height: 1.5;
	}

	.milo-markdown :global(pre code) {
		padding: 0;
		background-color: transparent;
		border-radius: 0;
		font-size: 0.8125rem;
	}

	.milo-markdown :global(hr) {
		margin: 1.5em 0;
		border: 0;
		border-top: 1px solid var(--border);
	}

	.milo-markdown :global(table) {
		width: 100%;
		border-collapse: collapse;
		margin-bottom: 1em;
		display: block;
		overflow-x: auto;
	}

	.milo-markdown :global(th),
	.milo-markdown :global(td) {
		border: 1px solid var(--border);
		padding: 0.45rem 0.75rem;
		text-align: left;
	}

	.milo-markdown :global(th) {
		font-weight: 600;
		background-color: var(--muted);
	}

	.milo-markdown :global(img) {
		max-width: 100%;
		height: auto;
		border-radius: 0.5rem;
		margin: 0.5em 0;
	}
</style>
