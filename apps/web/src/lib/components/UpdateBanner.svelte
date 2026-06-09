<script lang="ts">
	import { onMount } from 'svelte';
	import { browser } from '$app/environment';
	import * as api from '$lib/api/client';
	import type { VersionInfo } from '$lib/api/types';

	const DISMISS_KEY = 'mineos:dismissed-update';
	const RECHECK_INTERVAL_MS = 60 * 60 * 1000;

	let info = $state<VersionInfo | null>(null);
	let dismissedVersion = $state<string | null>(null);

	function readDismissed(): string | null {
		if (!browser) return null;
		try {
			return localStorage.getItem(DISMISS_KEY);
		} catch {
			return null;
		}
	}

	async function check() {
		const { data, error } = await api.getVersionInfo(fetch);
		if (error || !data || data.updateAvailable !== true) {
			info = null;
			return;
		}
		info = data;
	}

	function dismiss() {
		if (info?.latestVersion && browser) {
			try {
				localStorage.setItem(DISMISS_KEY, info.latestVersion);
			} catch {
				// ignore storage failures
			}
			dismissedVersion = info.latestVersion;
		}
	}

	onMount(() => {
		dismissedVersion = readDismissed();
		check();
		const interval = setInterval(check, RECHECK_INTERVAL_MS);
		return () => clearInterval(interval);
	});

	const visible = $derived(
		info?.updateAvailable === true && info.latestVersion !== dismissedVersion
	);
</script>

{#if visible && info}
	<div class="update-banner" role="status">
		<span class="badge">Update</span>
		<span class="message">
			MineOS {info.latestVersion} is available
			<span class="current">you're on {info.currentVersion}</span>
		</span>
		{#if info.releaseUrl}
			<a class="release-link" href={info.releaseUrl} target="_blank" rel="noopener">
				View release notes
			</a>
		{/if}
		<button class="close-btn" onclick={dismiss} aria-label="Dismiss update notification">
			×
		</button>
	</div>
{/if}

<style>
	.update-banner {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.6rem 1.25rem;
		background: var(--color-info-bg);
		border-bottom: 1px solid var(--color-info-border);
		color: var(--color-info-light);
		font-size: 0.875rem;
	}

	.badge {
		font-weight: 600;
		text-transform: uppercase;
		font-size: 0.7rem;
		letter-spacing: 0.05em;
		padding: 2px 8px;
		border-radius: 999px;
		background: var(--color-info);
		color: #0f1118;
		flex-shrink: 0;
	}

	.message {
		flex: 1;
		min-width: 0;
	}

	.current {
		color: var(--mc-text-muted, #9aa2c5);
		margin-left: 0.5rem;
		font-size: 0.8rem;
	}

	.release-link {
		color: var(--color-info-light);
		font-weight: 500;
		text-decoration: underline;
		white-space: nowrap;
		flex-shrink: 0;
	}

	.release-link:hover {
		color: var(--color-info);
	}

	.close-btn {
		background: transparent;
		border: none;
		color: var(--color-info-light);
		font-size: 1.25rem;
		line-height: 1;
		cursor: pointer;
		padding: 0 0.25rem;
		flex-shrink: 0;
	}

	.close-btn:hover {
		color: var(--color-info);
	}
</style>
