<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { fromAction } from 'svelte/attachments';
	import { smoothCorners } from '@lisse/svelte';
	import EyeIcon from '@lucide/svelte/icons/eye';
	import EyeOffIcon from '@lucide/svelte/icons/eye-off';
	import ArrowLeftIcon from '@lucide/svelte/icons/arrow-left';
	import ArrowRightIcon from '@lucide/svelte/icons/arrow-right';
	import CircleAlertIcon from '@lucide/svelte/icons/circle-alert';
	import LoaderCircleIcon from '@lucide/svelte/icons/loader-circle';
	import { forgeApi, type AuthUser } from '#lib/api.js';

	let {
		serverOffline = false,
		dark = false,
		onAuthenticated,
		onRetry,
		onCancel
	}: {
		serverOffline?: boolean;
		dark?: boolean;
		onAuthenticated: (user: AuthUser) => void | Promise<void>;
		onRetry: () => Promise<void>;
		onCancel?: () => void;
	} = $props();

	let username = $state('');
	let password = $state('');
	let showPassword = $state(false);
	let busy = $state(false);
	let retrying = $state(false);
	let error = $state<string | null>(null);
	let lastError = $state('');

	// Interruptible, velocity-preserving spring for field rejection
	let shakeX = $state(0);
	let springPos = 0;
	let springVel = 0;
	let springRaf: number | null = null;
	let lastFrameTime = 0;

	const cornerConfig = () => ({
		corners: { radius: 12, smoothing: 0.6 }
	});

	const retryCornerConfig = () => ({
		corners: { radius: 12, smoothing: 0.6 },
		effects: {
			innerBorder: {
				width: 1,
				color: dark ? 'rgba(255, 255, 255, 0.14)' : 'oklch(0.922 0 0)',
				opacity: 1
			}
		}
	});

	function prefersReducedMotion(): boolean {
		return (
			typeof window !== 'undefined' &&
			window.matchMedia('(prefers-reduced-motion: reduce)').matches
		);
	}

	function stepSpring(now: number) {
		const dt = Math.min((now - lastFrameTime) / 1000, 0.032);
		lastFrameTime = now;

		const stiffness = 680;
		const damping = 24;
		const force = -stiffness * springPos - damping * springVel;
		springVel += force * dt;
		springPos += springVel * dt;

		if (Math.abs(springPos) < 0.05 && Math.abs(springVel) < 0.5) {
			springPos = 0;
			springVel = 0;
			shakeX = 0;
			springRaf = null;
			return;
		}

		shakeX = springPos;
		springRaf = requestAnimationFrame(stepSpring);
	}

	function triggerShake() {
		if (prefersReducedMotion()) return;
		springVel += springVel < 0 ? -180 : -260;
		if (springRaf === null) {
			lastFrameTime = performance.now();
			springRaf = requestAnimationFrame(stepSpring);
		}
	}

	onMount(() => {
		if (!onCancel) return;
		const onKeyDown = (e: KeyboardEvent) => {
			if (e.key === 'Escape' && !busy) {
				onCancel();
			}
		};
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	});

	onDestroy(() => {
		if (springRaf !== null) cancelAnimationFrame(springRaf);
	});

	function clearError() {
		if (error) error = null;
	}

	async function handleRetry() {
		if (retrying) return;
		retrying = true;
		try {
			await onRetry();
		} finally {
			retrying = false;
		}
	}

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		if (busy || serverOffline || !username.trim() || !password) return;
		busy = true;
		error = null;
		try {
			const res = await forgeApi.login(username.trim(), password);
			password = '';
			await onAuthenticated(res.user);
		} catch (err) {
			const msg = err instanceof Error ? err.message : 'Invalid username or password.';
			lastError = msg;
			error = msg;
			triggerShake();
		} finally {
			busy = false;
		}
	}
</script>

<div class="apple-surface relative flex min-h-screen flex-col bg-background text-foreground">
	{#if onCancel}
		<div class="fixed top-5 left-5 z-10">
			<button
				type="button"
				onclick={onCancel}
				disabled={busy}
				aria-label="Back"
				class="btn-tactile flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors duration-150 hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
			>
				<ArrowLeftIcon class="size-4" />
			</button>
		</div>
	{/if}

	<main class="flex flex-1 items-center justify-center px-6 pb-16">
		<div class="minimal-enter w-full max-w-[320px]">
			<div class="mb-9">
				<div class="inline-flex items-center gap-2 select-none">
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
						class="mt-1 rounded-[3px] bg-foreground px-1.5 py-0.5 text-[10px] leading-none font-semibold tracking-wider text-background uppercase"
					>
						forge
					</span>
				</div>
			</div>

			<form onsubmit={handleSubmit} class="flex flex-col gap-6" novalidate>
				<div class="grid">
					<!-- Login fields + error slot: defines the exact height for both Login and Offline states -->
					<div
						class="col-start-1 row-start-1 flex flex-col gap-6 {serverOffline
							? 'pointer-events-none invisible'
							: ''}"
						aria-hidden={serverOffline}
						inert={serverOffline}
					>
						<div
							class="flex flex-col gap-5"
							style={shakeX !== 0 ? `transform: translate3d(${shakeX.toFixed(2)}px, 0, 0);` : undefined}
						>
							<div class="field-group">
								<label for="forge-user" class="sr-only">Username</label>
								<div class="field-underline relative">
									<input
										id="forge-user"
										type="text"
										bind:value={username}
										oninput={clearError}
										placeholder="Username"
										autocomplete="username"
										disabled={busy}
										required
										class="h-10 w-full border-0 bg-transparent px-0 text-[15px] leading-snug tracking-[-0.005em] text-foreground placeholder:text-muted-foreground/60 focus:outline-none disabled:opacity-50"
									/>
									<span class="field-rule" aria-hidden="true"></span>
									<span class="field-focus-rule" aria-hidden="true"></span>
								</div>
							</div>

							<div class="field-group" data-invalid={error ? '' : undefined}>
								<label for="forge-pass" class="sr-only">Password</label>
								<div class="field-underline relative">
									<input
										id="forge-pass"
										type={showPassword ? 'text' : 'password'}
										bind:value={password}
										oninput={clearError}
										placeholder="Password"
										autocomplete="current-password"
										aria-invalid={error ? 'true' : undefined}
										disabled={busy}
										required
										class="h-10 w-full border-0 bg-transparent pr-9 pl-0 text-[15px] leading-snug tracking-[-0.005em] text-foreground placeholder:text-muted-foreground/60 focus:outline-none disabled:opacity-50"
									/>
									<button
										type="button"
										onmousedown={(e) => e.preventDefault()}
										onclick={() => (showPassword = !showPassword)}
										aria-label={showPassword ? 'Hide password' : 'Show password'}
										aria-pressed={showPassword}
										data-visible={showPassword ? '' : undefined}
										class="eye-toggle absolute -right-2 top-1/2 flex size-8 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground"
									>
										<span class="relative block size-4" aria-hidden="true">
											<span class="eye-icon eye-icon-show">
												<EyeIcon class="size-4" />
											</span>
											<span class="eye-icon eye-icon-hide">
												<EyeOffIcon class="size-4" />
											</span>
										</span>
									</button>
									<span class="field-rule" aria-hidden="true"></span>
									<span class="field-focus-rule" aria-hidden="true"></span>
								</div>
							</div>
						</div>

						<!-- Reserved error slot to avoid layout shift -->
						<div class="min-h-[18px]" aria-live="polite">
							<p
								class="error-msg text-xs leading-[1.45] tracking-[-0.006em] text-destructive"
								data-visible={error ? '' : undefined}
								aria-hidden={!error}
							>
								{error ?? lastError}
							</p>
						</div>
					</div>

					{#if serverOffline}
						<div class="minimal-enter col-start-1 row-start-1 flex flex-col justify-center gap-3" role="alert">
							<CircleAlertIcon class="size-7 text-destructive" strokeWidth={1.75} />
							<div class="space-y-0.5 text-[15px] leading-[1.45] tracking-[-0.01em]">
								<p class="font-medium text-foreground">Could not connect to the server.</p>
								<p class="text-muted-foreground">That's all we know.</p>
							</div>
						</div>
					{/if}
				</div>

				<!-- Dedicated wrapper isolates Lisse's sibling SVG overlay from flex layout -->
				<div class="relative">
					{#if serverOffline}
						<button
							type="button"
							onclick={handleRetry}
							disabled={retrying}
							data-busy={retrying ? '' : undefined}
							{@attach fromAction(smoothCorners, retryCornerConfig)}
							class="btn-swap btn-tactile relative inline-flex h-10 w-full items-center justify-center bg-background px-4 text-sm font-medium tracking-[-0.01em] text-foreground disabled:pointer-events-none disabled:opacity-50"
						>
							<span class="btn-label btn-label-idle inline-flex items-center gap-2" aria-hidden={retrying}>
								<span>Retry</span>
							</span>
							<span class="btn-label btn-label-busy inline-flex items-center gap-2" aria-hidden={!retrying}>
								<LoaderCircleIcon class="size-4 animate-spin" />
								<span>Checking</span>
							</span>
						</button>
					{:else}
						<button
							type="submit"
							disabled={busy || !username.trim() || !password}
							data-busy={busy ? '' : undefined}
							{@attach fromAction(smoothCorners, cornerConfig)}
							class="btn-swap btn-tactile btn-primary group relative inline-flex h-10 w-full items-center justify-center bg-foreground px-4 text-sm font-medium tracking-[-0.01em] text-background disabled:pointer-events-none disabled:opacity-35"
						>
							<span class="btn-label btn-label-idle inline-flex items-center gap-2" aria-hidden={busy}>
								<span>Continue</span>
								<span class="btn-arrow inline-flex">
									<ArrowRightIcon class="size-3.5" />
								</span>
							</span>
							<span class="btn-label btn-label-busy inline-flex items-center gap-2" aria-hidden={!busy}>
								<LoaderCircleIcon class="size-4 animate-spin" />
								<span>Signing in</span>
							</span>
						</button>
					{/if}
				</div>
			</form>
		</div>
	</main>
</div>

<style>
	.apple-surface {
		font-optical-sizing: auto;
		-webkit-font-smoothing: antialiased;
	}

	.minimal-enter {
		animation: minimalIn 220ms cubic-bezier(0.23, 1, 0.32, 1) both;
	}

	@keyframes minimalIn {
		from {
			opacity: 0;
			transform: translateY(6px);
		}
		to {
			opacity: 1;
			transform: translateY(0);
		}
	}

	.field-rule {
		position: absolute;
		right: 0;
		bottom: 0;
		left: 0;
		height: 1px;
		background: var(--border);
		transition: background-color 150ms ease;
	}

	.field-focus-rule {
		position: absolute;
		right: 0;
		bottom: 0;
		left: 0;
		height: 1.5px;
		background: var(--foreground);
		transform: scaleX(0);
		transform-origin: center;
		transition:
			transform 220ms cubic-bezier(0.23, 1, 0.32, 1),
			background-color 150ms ease;
	}

	.field-underline:focus-within .field-focus-rule {
		transform: scaleX(1);
	}

	.field-group[data-invalid] .field-rule,
	.field-group[data-invalid] .field-focus-rule {
		background: var(--destructive);
	}

	.field-group[data-invalid] .field-focus-rule {
		transform: scaleX(1);
	}

	.btn-tactile {
		touch-action: manipulation;
		transition:
			background-color 150ms ease,
			opacity 150ms ease,
			transform 220ms cubic-bezier(0.23, 1, 0.32, 1);
	}

	.btn-tactile:active {
		transform: scale(0.97);
		transition:
			background-color 100ms ease-out,
			opacity 100ms ease-out,
			transform 100ms ease-out;
	}

	@media (hover: hover) and (pointer: fine) {
		.btn-tactile:not(.btn-primary):hover {
			background-color: var(--muted);
		}
		.btn-primary:hover {
			opacity: 0.9;
		}
	}

	.error-msg {
		--ease-out: cubic-bezier(0.23, 1, 0.32, 1);
		opacity: 0;
		transform: translateY(-4px);
		filter: blur(2px);
		pointer-events: none;
		transition:
			opacity 140ms var(--ease-out),
			transform 140ms var(--ease-out),
			filter 140ms var(--ease-out);
	}

	.error-msg[data-visible] {
		opacity: 1;
		transform: translateY(0);
		filter: blur(0px);
		pointer-events: auto;
		transition:
			opacity 180ms var(--ease-out) 45ms,
			transform 180ms var(--ease-out) 45ms,
			filter 180ms var(--ease-out) 45ms;
	}

	.btn-swap {
		--ease-out: cubic-bezier(0.23, 1, 0.32, 1);
	}

	.btn-label {
		position: absolute;
		inset: 0;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		transition:
			opacity 150ms var(--ease-out),
			transform 150ms var(--ease-out),
			filter 150ms var(--ease-out);
	}

	.btn-label-idle {
		opacity: 1;
		transform: scale(1);
		filter: blur(0px);
	}

	.btn-label-busy {
		opacity: 0;
		transform: scale(0.96);
		filter: blur(2px);
		pointer-events: none;
	}

	.btn-swap[data-busy] .btn-label-idle {
		opacity: 0;
		transform: scale(0.96);
		filter: blur(2px);
		pointer-events: none;
	}

	.btn-swap[data-busy] .btn-label-busy {
		opacity: 1;
		transform: scale(1);
		filter: blur(0px);
		pointer-events: auto;
	}

	.btn-arrow {
		transition: transform 150ms var(--ease-out);
	}

	@media (hover: hover) and (pointer: fine) {
		.btn-swap:hover .btn-arrow {
			transform: translateX(2px);
		}
	}

	.eye-toggle {
		--ease-out: cubic-bezier(0.23, 1, 0.32, 1);
		touch-action: manipulation;
		transition:
			color 150ms ease,
			transform 200ms var(--ease-out);
	}

	@media (hover: hover) and (pointer: fine) {
		.eye-toggle:hover {
			color: var(--foreground);
		}
	}

	.eye-toggle:active {
		transform: scale(0.94);
		transition:
			color 100ms ease-out,
			transform 100ms ease-out;
	}

	.eye-icon {
		position: absolute;
		inset: 0;
		display: flex;
		align-items: center;
		justify-content: center;
		transition:
			opacity 180ms var(--ease-out),
			transform 180ms var(--ease-out),
			filter 180ms var(--ease-out);
	}

	.eye-icon-show {
		opacity: 1;
		transform: scale(1);
		filter: blur(0px);
	}

	.eye-icon-hide {
		opacity: 0;
		transform: scale(0.88);
		filter: blur(2px);
	}

	.eye-toggle[data-visible] .eye-icon-show {
		opacity: 0;
		transform: scale(0.88);
		filter: blur(2px);
	}

	.eye-toggle[data-visible] .eye-icon-hide {
		opacity: 1;
		transform: scale(1);
		filter: blur(0px);
	}

	@media (prefers-reduced-motion: reduce) {
		.minimal-enter {
			animation: none;
		}
		.field-focus-rule {
			transition: background-color 150ms ease;
		}
		.error-msg,
		.error-msg[data-visible] {
			transform: none;
			filter: none;
			transition: opacity 150ms ease-out;
		}
		.btn-label {
			transition: opacity 120ms ease-out;
		}
		.btn-label-idle,
		.btn-label-busy,
		.btn-swap[data-busy] .btn-label-idle,
		.btn-swap[data-busy] .btn-label-busy {
			transform: none;
			filter: none;
		}
		.btn-arrow {
			transition: none;
		}
		.btn-tactile,
		.btn-tactile:active {
			transform: none;
			transition:
				background-color 150ms ease,
				opacity 150ms ease;
		}
		.eye-toggle,
		.eye-toggle:active {
			transform: none;
			transition: color 150ms ease;
		}
		.eye-icon {
			transition: opacity 150ms ease-out;
		}
		.eye-icon-show,
		.eye-icon-hide,
		.eye-toggle[data-visible] .eye-icon-show,
		.eye-toggle[data-visible] .eye-icon-hide {
			transform: none;
			filter: none;
		}
	}
</style>
