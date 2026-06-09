<script lang="ts">
	import { onMount } from 'svelte';
	import { browser } from '$app/environment';
	import * as api from '$lib/api/client';
	import { modal } from '$lib/stores/modal';
	import type { VersionInfo, UpdateStatus } from '$lib/api/types';

	const DISMISS_KEY = 'mineos:dismissed-update';
	const RECHECK_INTERVAL_MS = 60 * 60 * 1000;
	const STATUS_POLL_INTERVAL_MS = 4000;

	let info = $state<VersionInfo | null>(null);
	let dismissedVersion = $state<string | null>(null);
	let status = $state<UpdateStatus | null>(null);
	let requesting = $state(false);
	let showCompleted = $state(false);
	let failedDismissed = $state(false);

	let statusInterval: ReturnType<typeof setInterval> | null = null;

	function readDismissed(): string | null {
		if (!browser) return null;
		try {
			return localStorage.getItem(DISMISS_KEY);
		} catch {
			return null;
		}
	}

	const inProgress = $derived(status?.state === 'pending' || status?.state === 'in_progress');

	const mode = $derived.by(() => {
		if (inProgress) return 'in-progress';
		if (status?.state === 'failed' && !failedDismissed) return 'failed';
		if (showCompleted) return 'completed';
		if (info?.updateAvailable === true && info.latestVersion !== dismissedVersion) {
			return 'available';
		}
		return 'hidden';
	});

	async function checkVersion() {
		const { data, error } = await api.getVersionInfo(fetch);
		if (error || !data || data.updateAvailable !== true) {
			info = null;
			return;
		}
		info = data;
	}

	function stopStatusPoll() {
		if (statusInterval) {
			clearInterval(statusInterval);
			statusInterval = null;
		}
	}

	function startStatusPoll() {
		if (statusInterval) return;
		statusInterval = setInterval(pollStatus, STATUS_POLL_INTERVAL_MS);
	}

	async function pollStatus() {
		const { data, error } = await api.getUpdateStatus(fetch);
		if (error || !data) {
			// Transient failure (e.g. API restarting mid-update). Keep last state.
			return;
		}
		status = data;
		if (data.state === 'completed') {
			stopStatusPoll();
			showCompleted = true;
			checkVersion();
		} else if (data.state === 'failed') {
			stopStatusPoll();
			failedDismissed = false;
		} else if (data.state === 'idle') {
			stopStatusPoll();
		}
	}

	async function updateNow() {
		const confirmed = await modal.confirm(
			'This will stop all running Minecraft servers and restart MineOS to apply the update. The app may be briefly unavailable while it restarts. Continue?',
			'Update MineOS'
		);
		if (!confirmed) return;

		requesting = true;
		try {
			const { data, error } = await api.requestUpdate(fetch);
			if (data) {
				status = data;
				failedDismissed = false;
				showCompleted = false;
				startStatusPoll();
			} else if (error) {
				// 409 means an update is already in progress; just pick up its status.
				if (error.toLowerCase().includes('already')) {
					const { data: cur } = await api.getUpdateStatus(fetch);
					if (cur) {
						status = cur;
						failedDismissed = false;
						showCompleted = false;
						startStatusPoll();
					}
				} else {
					await modal.error(error, 'Update Failed');
				}
			}
		} finally {
			requesting = false;
		}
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

	function dismissCompleted() {
		showCompleted = false;
	}

	function dismissFailed() {
		failedDismissed = true;
	}

	onMount(() => {
		dismissedVersion = readDismissed();
		checkVersion();

		api.getUpdateStatus(fetch).then(({ data }) => {
			if (data) {
				status = data;
				if (data.state === 'pending' || data.state === 'in_progress') {
					startStatusPoll();
				}
			}
		});

		const versionInterval = setInterval(checkVersion, RECHECK_INTERVAL_MS);

		return () => {
			clearInterval(versionInterval);
			stopStatusPoll();
		};
	});
</script>

{#if mode === 'in-progress'}
	<div class="update-banner in-progress" role="status" aria-live="polite">
		<span class="spinner" aria-hidden="true"></span>
		<span class="message">
			{status?.message ||
				'Updating MineOS… this may take a few minutes; the app will restart.'}
		</span>
	</div>
{:else if mode === 'failed'}
	<div class="update-banner failed" role="alert">
		<span class="badge badge-error">Update failed</span>
		<span class="message">
			{status?.error || 'The update could not be completed.'}
		</span>
		<button class="text-btn" onclick={updateNow} disabled={requesting}>
			{requesting ? 'Starting…' : 'Try again'}
		</button>
		<button class="close-btn" onclick={dismissFailed} aria-label="Dismiss failed update notification">
			×
		</button>
	</div>
{:else if mode === 'completed'}
	<div class="update-banner completed" role="status">
		<span class="badge badge-success">Updated</span>
		<span class="message">MineOS has been updated.</span>
		<button class="close-btn" onclick={dismissCompleted} aria-label="Dismiss update confirmation">
			×
		</button>
	</div>
{:else if mode === 'available' && info}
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
		<button class="text-btn" onclick={updateNow} disabled={requesting} aria-label="Update MineOS now">
			{requesting ? 'Starting…' : 'Update now'}
		</button>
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

	.update-banner.failed {
		background: var(--color-error-bg);
		border-bottom-color: var(--color-error-border);
		color: var(--color-error-light);
	}

	.update-banner.completed {
		background: var(--color-success-bg);
		border-bottom-color: var(--color-success-border);
		color: var(--color-success-light);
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

	.badge-error {
		background: var(--color-error);
	}

	.badge-success {
		background: var(--color-success);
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

	.text-btn {
		background: transparent;
		border: 1px solid currentColor;
		color: inherit;
		font-weight: 600;
		font-size: 0.8rem;
		border-radius: 6px;
		padding: 3px 10px;
		cursor: pointer;
		white-space: nowrap;
		flex-shrink: 0;
	}

	.text-btn:hover:not(:disabled) {
		background: rgba(255, 255, 255, 0.1);
	}

	.text-btn:disabled {
		opacity: 0.6;
		cursor: not-allowed;
	}

	.close-btn {
		background: transparent;
		border: none;
		color: inherit;
		font-size: 1.25rem;
		line-height: 1;
		cursor: pointer;
		padding: 0 0.25rem;
		flex-shrink: 0;
	}

	.close-btn:hover {
		opacity: 0.75;
	}

	.spinner {
		width: 16px;
		height: 16px;
		border: 2px solid var(--color-info-border);
		border-top-color: var(--color-info);
		border-radius: 50%;
		flex-shrink: 0;
		animation: update-banner-spin 0.8s linear infinite;
	}

	@keyframes update-banner-spin {
		to {
			transform: rotate(360deg);
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.spinner {
			animation-duration: 2s;
		}
	}
</style>
