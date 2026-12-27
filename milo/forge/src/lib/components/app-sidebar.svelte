<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import type { AuthUser } from '#lib/api.js';
	import HomeIcon from '@lucide/svelte/icons/home';
	import KeyRoundIcon from '@lucide/svelte/icons/key-round';
	import SunIcon from '@lucide/svelte/icons/sun';
	import MoonIcon from '@lucide/svelte/icons/moon';
	import LogInIcon from '@lucide/svelte/icons/log-in';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import UserIcon from '@lucide/svelte/icons/user';

	interface Props {
		user: AuthUser | null;
		repos: string[];
		dark: boolean;
		onToggleTheme: () => void;
		onOpenLogin: () => void;
		onLogout: () => void;
	}

	let { user, repos, dark, onToggleTheme, onOpenLogin, onLogout }: Props = $props();

	let logoWave = $state(false);
	let waveTimer: ReturnType<typeof setTimeout> | undefined;

	function triggerLogoWave() {
		if (waveTimer) clearTimeout(waveTimer);
		logoWave = false;
		requestAnimationFrame(() => {
			logoWave = true;
			waveTimer = setTimeout(() => {
				logoWave = false;
			}, 1800);
		});
	}
</script>

<Sidebar.Root collapsible="icon">
	<Sidebar.Header class="px-3 py-3 group-data-[collapsible=icon]:px-2">
		<div
			class="flex items-center justify-between gap-2 group-data-[collapsible=icon]:justify-center"
		>
			<!-- Expanded: logo + forge badge + inline trigger -->
			<a
				href={resolve('/')}
				onclick={triggerLogoWave}
				class="flex items-center gap-2 text-sidebar-foreground transition-transform duration-150 group-data-[collapsible=icon]:hidden hover:-rotate-1"
				aria-label="milo forge"
			>
				<svg
					class="h-8 w-auto shrink-0 text-sidebar-foreground {logoWave ? 'logo-wave' : ''}"
					viewBox="10 0 100 34"
					fill="none"
					xmlns="http://www.w3.org/2000/svg"
					aria-hidden="true"
				>
					<defs>
						<linearGradient
							id="milo-forge-wave"
							gradientUnits="userSpaceOnUse"
							x1="0"
							y1="0"
							x2="120"
							y2="0"
						>
							<stop offset="0%" stop-color="#4285F4" />
							<stop offset="25%" stop-color="#EA4335" />
							<stop offset="50%" stop-color="#FBBC05" />
							<stop offset="75%" stop-color="#34A853" />
							<stop offset="100%" stop-color="#4285F4" />
							<animateTransform
								attributeName="gradientTransform"
								type="translate"
								from="-100 0"
								to="100 0"
								dur="1.4s"
								repeatCount="indefinite"
							/>
						</linearGradient>
					</defs>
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
					<g
						stroke="url(#milo-forge-wave)"
						stroke-width="3.6"
						stroke-linecap="round"
						stroke-linejoin="round"
						class="transition-opacity duration-500 ease-in-out {logoWave
							? 'opacity-100'
							: 'opacity-0'}"
					>
						<path
							d="M18 28 C17.5 21.5 19.2 15 22.8 14.5 C26.4 14 27.8 20 28.4 26 C29.2 19.5 32.8 14 36.4 14.5 C40 15 41.2 21 41.6 26.5 C41.8 29.2 45 29.5 48.2 27"
						/>
						<path d="M55.8 17 C54.6 21.5 53.6 26.5 55.6 28.5 C57.3 30.2 59.8 28.8 61.8 26.2" />
						<circle cx="58.6" cy="9.2" r="2.7" fill="url(#milo-forge-wave)" stroke="none" />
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
			</a>

			<Sidebar.Trigger class="shrink-0 group-data-[collapsible=icon]:hidden" />

			<!-- Collapsed: monogram that reveals the toggle on hover/focus -->
			<div
				class="group/logo relative hidden size-8 items-center justify-center group-data-[collapsible=icon]:flex"
			>
				<svg
					class="size-7 shrink-0 text-sidebar-foreground transition-opacity duration-150 group-focus-within/logo:opacity-0 group-hover/logo:opacity-0"
					viewBox="0 0 36 36"
					fill="none"
					xmlns="http://www.w3.org/2000/svg"
					aria-hidden="true"
				>
					<path
						d="M4.5 25 C4 19 5.6 12.2 9 11.6 C12.4 11 13.8 17 14.4 22.8 C15.2 16 18.6 10.6 22 11.2 C25.4 11.8 26.6 18.2 26.8 23.2 C27 26.2 29.8 26.2 32 23.2"
						stroke="currentColor"
						stroke-width="3.4"
						stroke-linecap="round"
						stroke-linejoin="round"
					/>
					<circle cx="29.4" cy="8.2" r="2.2" fill="currentColor" />
				</svg>
				<Sidebar.Trigger
					class="absolute inset-0 m-auto opacity-0 transition-opacity duration-150 group-focus-within/logo:opacity-100 group-hover/logo:opacity-100"
				/>
			</div>
		</div>
	</Sidebar.Header>

	<Sidebar.Content>
		<Sidebar.Group>
			<Sidebar.GroupContent>
				<Sidebar.Menu>
					<Sidebar.MenuItem>
						<Sidebar.MenuButton isActive={page.url.pathname === '/'} tooltipContent="Home">
							{#snippet child({ props })}
								<a href={resolve('/')} {...props}>
									<HomeIcon />
									<span>Home</span>
								</a>
							{/snippet}
						</Sidebar.MenuButton>
					</Sidebar.MenuItem>
				</Sidebar.Menu>
			</Sidebar.GroupContent>
		</Sidebar.Group>

		<Sidebar.Group>
			<Sidebar.GroupLabel>Repository</Sidebar.GroupLabel>
			<Sidebar.GroupContent>
				<Sidebar.Menu>
					{#each repos as repo (repo)}
						<Sidebar.MenuItem>
							<Sidebar.MenuButton
								isActive={page.url.pathname === `/repos/${repo}`}
								tooltipContent={repo}
							>
								{#snippet child({ props })}
									<a href={resolve('/repos/[repo]', { repo })} {...props}>
										<span class="truncate font-medium">{repo}</span>
									</a>
								{/snippet}
							</Sidebar.MenuButton>
						</Sidebar.MenuItem>
					{/each}
				</Sidebar.Menu>
			</Sidebar.GroupContent>
		</Sidebar.Group>

		<Sidebar.Group class="mt-auto">
			<Sidebar.GroupContent>
				<Sidebar.Menu>
					{#if user}
						<Sidebar.MenuItem>
							<Sidebar.MenuButton
								isActive={page.url.pathname === '/setup'}
								tooltipContent="Auth Setup"
							>
								{#snippet child({ props })}
									<a href={resolve('/setup')} {...props}>
										<KeyRoundIcon />
										<span>Auth Setup</span>
									</a>
								{/snippet}
							</Sidebar.MenuButton>
						</Sidebar.MenuItem>
					{/if}

					<Sidebar.MenuItem>
						<Sidebar.MenuButton
							tooltipContent={dark ? 'Light Mode' : 'Dark Mode'}
							onclick={onToggleTheme}
						>
							{#if dark}
								<SunIcon />
								<span>Light Mode</span>
							{:else}
								<MoonIcon />
								<span>Dark Mode</span>
							{/if}
						</Sidebar.MenuButton>
					</Sidebar.MenuItem>
				</Sidebar.Menu>
			</Sidebar.GroupContent>
		</Sidebar.Group>
	</Sidebar.Content>

	<Sidebar.Footer class="border-t border-sidebar-border p-2">
		{#if user}
			<div class="flex items-center justify-between gap-2 px-1 group-data-[collapsible=icon]:justify-center">
				<div class="flex min-w-0 items-center gap-2 text-sidebar-foreground/80 group-data-[collapsible=icon]:hidden">
					<UserIcon class="size-4 shrink-0 text-sidebar-foreground/60" />
					<span class="truncate text-xs font-medium">
						{user.username}
					</span>
				</div>
				<button
					type="button"
					onclick={onLogout}
					title="Sign out"
					aria-label="Sign out"
					class="inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md text-sidebar-foreground/70 transition hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
				>
					<LogOutIcon class="size-4" strokeWidth={2.5} />
				</button>
			</div>
		{:else}
			<Sidebar.Menu>
				<Sidebar.MenuItem>
					<Sidebar.MenuButton tooltipContent="Sign in" onclick={onOpenLogin}>
						<LogInIcon />
						<span>Sign in</span>
					</Sidebar.MenuButton>
				</Sidebar.MenuItem>
			</Sidebar.Menu>
		{/if}
	</Sidebar.Footer>

	<Sidebar.Rail />
</Sidebar.Root>

<style>
	.logo-wave {
		animation: milo-wave 0.65s ease-in-out;
	}

	@keyframes milo-wave {
		0% {
			transform: scale(1) rotate(0deg);
		}
		25% {
			transform: scale(1.06) rotate(-3deg);
		}
		50% {
			transform: scale(1.04) rotate(2deg);
		}
		75% {
			transform: scale(1.02) rotate(-1deg);
		}
		100% {
			transform: scale(1) rotate(0deg);
		}
	}
</style>
