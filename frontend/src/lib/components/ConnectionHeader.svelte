<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import {
    connectionState,
    lastGatewayError,
    wsRouter,
    isStaticHostingEnvironment
  } from '../websocket';
  import {
    loadSimulationScenario,
    activeScenarioKey,
    SIM_PRESET_CATALOG,
    type PresetScenarioKey
  } from '../simulation/fixtures';
  import { unitSystem, toggleUnitSystem } from '../stores/units';
  import { formatTelemetryModeLabel, formatZuluClock } from '../aviationTerminology';

  export let onOpenCustomPreset: () => void = () => {};
  export let onInspectPresetCode: (key: PresetScenarioKey) => void = () => {};

  function inspectActivePreset() {
    const activeKey = ($activeScenarioKey as PresetScenarioKey | null) ?? 'REAL_TEST_CASE_EC135';
    onInspectPresetCode(activeKey);
  }

  let zuluClock = formatZuluClock();
  let clockTimer: ReturnType<typeof setInterval> | null = null;

  onMount(() => {
    zuluClock = formatZuluClock();
    clockTimer = setInterval(() => {
      zuluClock = formatZuluClock();
    }, 1000);
  });

  onDestroy(() => {
    if (clockTimer) {
      clearInterval(clockTimer);
      clockTimer = null;
    }
  });

  let customUrl =
    typeof window !== 'undefined' && !isStaticHostingEnvironment()
      ? `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws`
      : 'ws://localhost:8080/ws';

  function toggleConnection() {
    if (
      $connectionState === 'CONNECTED' ||
      $connectionState === 'CONNECTING' ||
      $connectionState === 'RECONNECTING'
    ) {
      wsRouter.disconnect();
    } else {
      wsRouter.connect(customUrl, { userInitiated: true, autoReconnect: true });
    }
  }

  function dismissError() {
    lastGatewayError.set(null);
  }
</script>

<header class="telemetry-bar">
  <div class="brand-cluster">
    <span class="sys-id">TRAUMATEAM // HAA-135.L</span>
    <span class="status-pill status-{$connectionState}" data-testid="telemetry-mode">
      <span class="dot"></span>
      {formatTelemetryModeLabel($connectionState)}
    </span>
    <span class="metric zulu-clock" data-testid="zulu-clock" title="UTC / Zulu Time">
      ZULU: <strong>{zuluClock}</strong>
    </span>
    <button
      type="button"
      class="efb-touch unit-toggle-btn"
      class:imperial={$unitSystem === 'LBS_IN'}
      data-testid="unit-toggle"
      aria-pressed={$unitSystem === 'LBS_IN'}
      on:click={toggleUnitSystem}
      title="Toggle cockpit weight, fuel & CG display units between KG/MM and LBS/IN"
    >
      UNITS: <strong>{$unitSystem === 'LBS_IN' ? 'LBS/IN' : 'KG/MM'}</strong>
    </button>
  </div>

  <div class="controls-cluster">
    <div class="preset-group" data-testid="sim-presets-bar">
      <span class="group-label">SIM PRESETS:</span>
      {#each SIM_PRESET_CATALOG as preset}
        <div
          class="preset-chip"
          class:preset-chip-gold={preset.variant === 'gold'}
          class:preset-chip-danger={preset.variant === 'danger'}
          class:chip-active={$activeScenarioKey === preset.key}
          data-testid="chip-{preset.key}"
        >
          <button
            type="button"
            class="efb-touch chip-main"
            class:gold-preset-btn={preset.variant === 'gold'}
            class:highda-preset-btn={preset.variant === 'danger'}
            class:preset-active={$activeScenarioKey === preset.key}
            data-testid={preset.testId}
            on:click={() => loadSimulationScenario(wsRouter, preset.key)}
            title={preset.tooltip}
          >
            {preset.label}
          </button>
          <button
            type="button"
            class="efb-touch chip-code-btn"
            class:chip-code-gold={preset.variant === 'gold'}
            data-testid="inspect-code-{preset.key}"
            aria-label="Inspect ingestion code for {preset.label}"
            title="Inspect canonical ingestion JSON & API snippet for {preset.label}"
            on:click={() => onInspectPresetCode(preset.key)}
          >
            &#123;&#125;
          </button>
        </div>
      {/each}
      <button
        type="button"
        class="efb-touch view-code-btn"
        data-testid="view-active-case-code"
        on:click={inspectActivePreset}
        title="Inspect canonical ingestion JSON & API snippet for the currently active case"
      >
        &#123; &#125; VIEW CASE CODE
      </button>
      <button
        type="button"
        class="efb-touch custom-preset-btn"
        on:click={onOpenCustomPreset}
        title="Upload custom weather/hazard/kinematics JSON or build your own simulation preset"
      >
        + CUSTOM / UPLOAD DATA
      </button>
    </div>

    <div class="ws-group">
      <input
        type="text"
        bind:value={customUrl}
        aria-label="WebSocket Gateway URL"
        class="efb-touch ws-url-input"
      />
      <button type="button" class="efb-touch" on:click={toggleConnection}>
        {$connectionState === 'CONNECTED' || $connectionState === 'RECONNECTING' ? 'DISCONNECT' : 'LIVE WS'}
      </button>
    </div>
  </div>
  {#if $lastGatewayError}
    <button
      type="button"
      class="efb-touch gateway-error-pill"
      on:click={dismissError}
      title="Click to dismiss notice"
    >
      NOTICE: {$lastGatewayError} ×
    </button>
  {/if}
</header>

<style>
  .telemetry-bar {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
    background: var(--bg-panel);
    border-bottom: 1px solid var(--border-strong);
  }

  .brand-cluster,
  .controls-cluster,
  .preset-group,
  .ws-group {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .sys-id {
    font-weight: 800;
    letter-spacing: 0.08em;
    color: var(--text-primary);
    padding-right: 6px;
    border-right: 1px solid var(--border-strong);
  }

  .status-pill {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    min-height: 30px;
    padding: 4px 8px;
    font-size: 10px;
    font-weight: 700;
    border: 1px solid var(--border-strong);
  }

  .dot {
    width: 6px;
    height: 6px;
    background: currentColor;
  }

  .status-CONNECTED {
    color: var(--color-go);
    border-color: var(--color-go);
    background: var(--color-go-bg);
  }

  .status-CONNECTING,
  .status-RECONNECTING {
    color: var(--color-caution);
    border-color: var(--color-caution);
    background: var(--color-caution-bg);
  }

  .status-DISCONNECTED,
  .status-ERROR {
    color: var(--text-secondary);
    border-color: var(--border-strong);
  }

  .status-STATIC_SIM {
    color: var(--color-info);
    border-color: var(--color-info);
    background: var(--color-info-bg);
  }

  .metric {
    font-size: 11px;
    color: var(--text-secondary);
    padding-left: 8px;
    border-left: 1px solid var(--border-hairline);
  }

  .zulu-clock strong {
    color: var(--color-info);
    font-weight: 800;
    letter-spacing: 0.04em;
  }

  .unit-toggle-btn {
    border-color: var(--color-info);
    color: var(--color-info);
    background: var(--color-info-bg);
    font-size: 10px;
    letter-spacing: 0.06em;
  }

  .unit-toggle-btn.imperial {
    border-color: var(--color-caution);
    color: var(--color-caution);
    background: var(--color-caution-bg);
  }

  .unit-toggle-btn strong {
    font-weight: 800;
  }

  .group-label {
    font-size: 10px;
    color: var(--text-muted);
    letter-spacing: 0.06em;
  }

  .preset-active {
    border-color: var(--color-go);
    box-shadow: inset 0 0 0 1px var(--color-go);
    color: var(--color-go);
    background: var(--color-go-bg);
  }

  .ws-url-input {
    width: 170px;
    font-size: 11px;
  }

  .gateway-error-pill {
    padding: 4px 10px;
    background: var(--color-caution-bg);
    border: 1px solid var(--color-caution);
    color: var(--color-caution);
    font-size: 10px;
    max-width: 260px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .custom-preset-btn {
    color: var(--color-go);
    border-color: var(--color-go);
    background: var(--color-go-bg);
  }

  .custom-preset-btn:hover {
    background: var(--color-go);
    color: #000;
  }

  .preset-chip {
    display: inline-flex;
    align-items: stretch;
    border: 1px solid var(--border-strong);
    background: var(--bg-void);
  }

  .preset-chip.chip-active {
    border-color: var(--color-go);
    box-shadow: inset 0 0 0 1px var(--color-go);
  }

  .preset-chip-gold {
    border-color: rgba(255, 196, 0, 0.78);
    background: rgba(255, 196, 0, 0.09);
  }

  .preset-chip-gold.chip-active {
    border-color: var(--color-caution);
    box-shadow: inset 0 0 0 1px var(--color-caution);
    background: rgba(255, 196, 0, 0.18);
  }

  .preset-chip-danger {
    border-color: rgba(255, 23, 68, 0.55);
  }

  .preset-chip-danger.chip-active {
    border-color: var(--color-nogo);
    box-shadow: inset 0 0 0 1px var(--color-nogo);
  }

  .chip-main {
    border: none;
    background: transparent;
    padding-right: 6px;
  }

  .chip-main.preset-active {
    box-shadow: none;
    border: none;
  }

  .chip-code-btn {
    border: none;
    border-left: 1px solid var(--border-hairline);
    background: rgba(255, 255, 255, 0.02);
    color: var(--text-muted);
    padding: 0 5px;
    min-width: 24px;
    font-size: 9px;
    font-weight: 800;
    letter-spacing: -0.02em;
  }

  .chip-code-btn:hover {
    color: var(--color-info);
    background: rgba(0, 229, 255, 0.12);
  }

  .chip-code-gold {
    border-left-color: rgba(255, 196, 0, 0.45);
    color: rgba(255, 196, 0, 0.85);
  }

  .chip-code-gold:hover {
    color: #05080c;
    background: #ffc400;
  }

  .gold-preset-btn {
    color: var(--color-caution);
    font-weight: 800;
  }

  .gold-preset-btn.preset-active {
    color: var(--color-caution);
    background: transparent;
  }

  .highda-preset-btn {
    color: var(--color-nogo);
  }

  .highda-preset-btn.preset-active {
    color: var(--color-nogo);
    background: var(--color-nogo-bg);
  }

  .highda-preset-btn:hover {
    background: var(--color-nogo);
    color: #fff;
  }

  .view-code-btn {
    color: var(--color-info);
    border-color: rgba(0, 229, 255, 0.55);
    background: rgba(0, 229, 255, 0.08);
    font-weight: 700;
  }

  .view-code-btn:hover {
    background: var(--color-info);
    color: #05080c;
  }
</style>
