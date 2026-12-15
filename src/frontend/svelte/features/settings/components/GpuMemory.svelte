<script lang="ts">
	import SettingItem from '@/ui/SettingItem.svelte';
	import Toggle from '@/ui/Toggle.svelte';
	import Range from '@/ui/Range.svelte';
	import { slide } from 'svelte/transition';
	import { settingsStore } from '@/features/settings/scripts/settings';
	import { t } from '@/core/i18n';
</script>

{#if $settingsStore}
	<SettingItem
		label={$t('settings.gpuMemory.pauseEnabled')}
		id="gpuMemoryPauseEnabled"
		description={$t('settings.gpuMemory.pauseEnabledDesc')}
	>
		<Toggle
			id="gpuMemoryPauseEnabled"
			bind:checked={$settingsStore.gpuMemoryPauseEnabled}
		/>
	</SettingItem>

	{#if $settingsStore.gpuMemoryPauseEnabled}
		<div
			transition:slide={{ duration: 300 }}
			style="display: flex; flex-direction: column; gap: 16px;"
		>
			<SettingItem
				label={$t('settings.gpuMemory.threshold')}
				id="gpuMemoryPauseThreshold"
				description={$t('settings.gpuMemory.thresholdDesc')}
			>
				<Range
					id="gpuMemoryPauseThreshold"
					bind:value={$settingsStore.gpuMemoryPauseThreshold}
					min={50}
					max={95}
					step={1}
				/>
			</SettingItem>
		</div>
	{/if}
{/if}