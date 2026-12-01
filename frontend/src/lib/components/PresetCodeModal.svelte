<script lang="ts">
  import {
    SIM_PRESET_CATALOG,
    getPresetMeta,
    buildPresetIngestionDocument,
    buildPresetSourceSpec,
    buildPresetApiSnippets,
    type PresetScenarioKey
  } from '../simulation/fixtures';

  export let isOpen = false;
  export let presetKey: PresetScenarioKey = 'REAL_TEST_CASE_EC135';
  export let onClose: () => void = () => {};
  export let onForkInCustomUpload: (jsonText: string) => void = () => {};

  let activeTab: 'json' | 'spec' | 'api' = 'json';
  let copiedState: 'none' | 'json' | 'curl' | 'ws' = 'none';
  let copyTimer: ReturnType<typeof setTimeout> | null = null;

  $: meta = getPresetMeta(presetKey);
  $: ingestionDoc = buildPresetIngestionDocument(presetKey);
  $: formattedJson = JSON.stringify(ingestionDoc, null, 2);
  $: sourceSpec = buildPresetSourceSpec(presetKey);
  $: apiSnippets = buildPresetApiSnippets(presetKey);
  $: highlightedJsonHtml = highlightJson(formattedJson);

  function escapeHtml(raw: string): string {
    return raw
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;');
  }

  function highlightJson(jsonStr: string): string {
    const escaped = escapeHtml(jsonStr);
    return escaped.replace(
      /("(\\u[a-zA-Z0-9]{4}|\\[^u]|[^\\"])*"(\s*:)?|\b(true|false|null)\b|-?\d+(?:\.\d*)?(?:[eE][+-]?\d+)?)/g,
      (match) => {
        if (match.startsWith('"')) {
          if (match.endsWith(':')) {
            return `<span class="tok-key">${match}</span>`;
          }
          return `<span class="tok-str">${match}</span>`;
        }
        if (match === 'true' || match === 'false') {
          return `<span class="tok-bool">${match}</span>`;
        }
        if (match === 'null') {
          return `<span class="tok-null">${match}</span>`;
        }
        return `<span class="tok-num">${match}</span>`;
      }
    );
  }

  async function copyText(text: string, tag: 'json' | 'curl' | 'ws') {
    try {
      if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      }
    } catch {
      // Clipboard API may be unavailable in headless environments; still show feedback cleanly
    }
    copiedState = tag;
    if (copyTimer) clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      copiedState = 'none';
    }, 1800);
  }

  function downloadJson() {
    if (typeof window === 'undefined' || typeof document === 'undefined') return;
    const blob = new Blob([formattedJson], { type: 'application/json;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = meta.filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  }

  function handleFork() {
    onForkInCustomUpload(formattedJson);
  }

  function handleWindowKeydown(e: KeyboardEvent) {
    if (isOpen && e.key === 'Escape') {
      onClose();
    }
  }
</script>

<svelte:window on:keydown={handleWindowKeydown} />

{#if isOpen}
  <div
    class="modal-backdrop"
    role="presentation"
    data-testid="preset-code-backdrop"
    on:click|self={onClose}
  >
    <div
      class="modal-window"
      class:modal-gold={meta.isGoldenPriority}
      role="dialog"
      aria-modal="true"
      aria-label="Preset Ingestion Code Inspector"
      data-testid="preset-code-modal"
    >
      <!-- Header -->
      <div class="modal-header">
        <div class="header-left">
          <span class="modal-tag" class:tag-gold={meta.isGoldenPriority}>
            &#123; &#125; INGESTION CODE INSPECTOR
          </span>
          {#if meta.isGoldenPriority}
            <span class="golden-badge" data-testid="golden-priority-badge">
              GOLDEN PRIORITY TEST CASE
            </span>
          {/if}
          <select
            class="preset-picker"
            bind:value={presetKey}
            aria-label="Inspect Preset Case"
            data-testid="code-modal-preset-select"
          >
            {#each SIM_PRESET_CATALOG as item}
              <option value={item.key}>{item.label}</option>
            {/each}
          </select>
        </div>
        <button
          type="button"
          class="close-btn"
          aria-label="Close Ingestion Code Inspector"
          data-testid="close-code-modal"
          on:click={onClose}
        >
          ✕
        </button>
      </div>

      <!-- Tabs -->
      <div class="tab-strip" role="tablist">
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'json'}
          class="tab-btn"
          class:active={activeTab === 'json'}
          class:tab-gold={meta.isGoldenPriority && activeTab === 'json'}
          data-testid="tab-ingestion-json"
          on:click={() => (activeTab = 'json')}
        >
          INGESTION JSON
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'spec'}
          class="tab-btn"
          class:active={activeTab === 'spec'}
          class:tab-gold={meta.isGoldenPriority && activeTab === 'spec'}
          data-testid="tab-source-spec"
          on:click={() => (activeTab = 'spec')}
        >
          SOURCE SPEC
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'api'}
          class="tab-btn"
          class:active={activeTab === 'api'}
          class:tab-gold={meta.isGoldenPriority && activeTab === 'api'}
          data-testid="tab-api-snippet"
          on:click={() => (activeTab = 'api')}
        >
          API / WS SNIPPET
        </button>
        <div class="tab-meta">
          <span>SCHEMA: TRAUMATEAM INGESTION v1.1</span>
          <span class="file-chip">{meta.filename}</span>
        </div>
      </div>

      <!-- Body -->
      <div class="modal-body">
        {#if activeTab === 'json'}
          <div class="code-pane">
            <div class="code-pane-head">
              <span>CANONICAL PAYLOAD — ACCEPTED BY `POST /api/v1/kinematics` &amp; `+ CUSTOM / UPLOAD DATA`</span>
              <span>{formattedJson.split('\n').length} LINES</span>
            </div>
            <pre class="code-block" data-testid="preset-code-json"><code>{@html highlightedJsonHtml}</code></pre>
          </div>
        {:else if activeTab === 'spec'}
          <div class="spec-pane" data-testid="preset-source-spec">
            <div class="spec-banner" class:spec-banner-gold={sourceSpec.isGoldenPriority}>
              <div class="spec-banner-top">
                <span class="spec-badge" class:spec-badge-gold={sourceSpec.isGoldenPriority}>
                  {sourceSpec.badgeText}
                </span>
                <span class="spec-decision">{sourceSpec.decisionQuestion}</span>
              </div>
              <h3 class="spec-title">{sourceSpec.title}</h3>
              <p class="spec-sub">{sourceSpec.subtitle}</p>
            </div>

            <div class="spec-section">
              <div class="spec-sec-hdr">RAW OPERATIONAL DISPATCH SPECIFICATION</div>
              <ul class="brief-list">
                {#each sourceSpec.rawDispatchBrief as line}
                  <li>{line}</li>
                {/each}
              </ul>
            </div>

            <div class="spec-section">
              <div class="spec-sec-hdr">DISPATCH INPUT → TRAUMATEAM SCHEMA MAPPING</div>
              <table class="mapping-table">
                <thead>
                  <tr>
                    <th>RAW DISPATCH INPUT</th>
                    <th>INGESTION FIELD</th>
                    <th>CANONICAL VALUE</th>
                    <th>ENGINE SEMANTICS</th>
                  </tr>
                </thead>
                <tbody>
                  {#each sourceSpec.fieldMappings as row}
                    <tr>
                      <td class="col-raw">{row.rawInput}</td>
                      <td class="col-field"><code>{row.targetField}</code></td>
                      <td class="col-val">{row.value}</td>
                      <td class="col-note">{row.note}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          </div>
        {:else}
          <div class="api-pane" data-testid="preset-api-snippets">
            <div class="code-pane">
              <div class="code-pane-head">
                <span>REST // POST /api/v1/kinematics (RUST C-FFI MULTI-LEG EVALUATOR)</span>
                <button
                  type="button"
                  class="mini-copy-btn"
                  on:click={() => copyText(apiSnippets.curlPostKinematics, 'curl')}
                >
                  {copiedState === 'curl' ? 'COPIED ✓' : 'COPY CURL'}
                </button>
              </div>
              <pre class="code-block code-block-sm" data-testid="snippet-curl"><code>{apiSnippets.curlPostKinematics}</code></pre>
            </div>

            <div class="code-pane">
              <div class="code-pane-head">
                <span>WEBSOCKET // EVALUATE_KINEMATICS CLIENT ENVELOPE</span>
                <button
                  type="button"
                  class="mini-copy-btn"
                  on:click={() => copyText(apiSnippets.wsEvaluateKinematics, 'ws')}
                >
                  {copiedState === 'ws' ? 'COPIED ✓' : 'COPY WS JSON'}
                </button>
              </div>
              <pre class="code-block code-block-sm" data-testid="snippet-ws"><code>{apiSnippets.wsEvaluateKinematics}</code></pre>
            </div>
          </div>
        {/if}
      </div>

      <!-- Footer -->
      <div class="modal-footer">
        <div class="footer-hint">
          <span>DIRECTLY GENERATED FROM CANONICAL `fixtures.ts` PRESET DEFINITION</span>
        </div>
        <div class="footer-actions">
          <button
            type="button"
            class="btn-sec"
            data-testid="btn-copy-json"
            on:click={() => copyText(formattedJson, 'json')}
          >
            {copiedState === 'json' ? 'COPIED ✓' : 'COPY JSON'}
          </button>
          <button
            type="button"
            class="btn-sec"
            data-testid="btn-download-json"
            on:click={downloadJson}
          >
            DOWNLOAD .JSON
          </button>
          <button
            type="button"
            class="btn-pri"
            class:btn-pri-gold={meta.isGoldenPriority}
            data-testid="btn-fork-custom-upload"
            on:click={handleFork}
          >
            FORK IN CUSTOM UPLOAD
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(2, 4, 8, 0.82);
    backdrop-filter: blur(2px);
    z-index: 9999;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
  }

  .modal-window {
    background: var(--bg-panel, #0c0e12);
    border: 1px solid var(--border-strong, #2d3545);
    border-top: 2px solid var(--color-info, #00e5ff);
    width: 100%;
    max-width: 880px;
    max-height: 88vh;
    box-shadow: 0 24px 48px rgba(0, 0, 0, 0.85);
    display: flex;
    flex-direction: column;
    font-family: var(--font-mono);
  }

  .modal-window.modal-gold {
    border-color: rgba(255, 196, 0, 0.55);
    border-top: 2px solid var(--color-caution, #ffc400);
  }

  .modal-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    padding: 8px 12px;
    background: var(--bg-elevated, #12151c);
    border-bottom: 1px solid var(--border-hairline, #1e232e);
  }

  .header-left {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  .modal-tag {
    font-size: 11px;
    font-weight: 800;
    letter-spacing: 0.08em;
    color: var(--color-info, #00e5ff);
  }

  .modal-tag.tag-gold {
    color: var(--color-caution, #ffc400);
  }

  .golden-badge {
    font-size: 9px;
    font-weight: 800;
    letter-spacing: 0.08em;
    padding: 2px 7px;
    color: #ffc400;
    border: 1px solid rgba(255, 196, 0, 0.75);
    background: rgba(255, 196, 0, 0.14);
  }

  .preset-picker {
    font-size: 10px;
    font-weight: 700;
    padding: 3px 6px;
    background: var(--bg-void, #07080a);
    color: var(--text-primary);
    border: 1px solid var(--border-strong);
  }

  .close-btn {
    background: transparent;
    border: 1px solid transparent;
    color: var(--text-muted);
    font-size: 14px;
    cursor: pointer;
    padding: 2px 7px;
  }

  .close-btn:hover {
    color: #fff;
    border-color: var(--border-strong);
    background: var(--bg-void);
  }

  .tab-strip {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    border-bottom: 1px solid var(--border-hairline, #1e232e);
    background: var(--bg-void, #07080a);
    padding-right: 12px;
  }

  .tab-btn {
    padding: 7px 14px;
    font-size: 10px;
    font-weight: 800;
    letter-spacing: 0.08em;
    color: var(--text-muted);
    border: none;
    border-bottom: 2px solid transparent;
    background: transparent;
    cursor: pointer;
  }

  .tab-btn:hover {
    color: var(--text-primary);
  }

  .tab-btn.active {
    color: var(--color-info);
    background: var(--bg-panel);
    border-bottom-color: var(--color-info);
  }

  .tab-btn.tab-gold {
    color: #ffc400;
    border-bottom-color: #ffc400;
  }

  .tab-meta {
    margin-left: auto;
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 9px;
    color: var(--text-muted);
  }

  .file-chip {
    padding: 1px 6px;
    border: 1px solid var(--border-hairline);
    color: var(--text-secondary);
    background: var(--bg-panel);
  }

  .modal-body {
    padding: 12px;
    overflow-y: auto;
    flex: 1;
    min-height: 300px;
  }

  .code-pane {
    border: 1px solid var(--border-hairline);
    background: var(--bg-void, #07080a);
    display: flex;
    flex-direction: column;
  }

  .code-pane-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 5px 10px;
    font-size: 9px;
    font-weight: 700;
    letter-spacing: 0.06em;
    color: var(--text-muted);
    background: #0d1119;
    border-bottom: 1px solid var(--border-hairline);
  }

  .code-block {
    margin: 0;
    padding: 10px 12px;
    font-size: 11px;
    line-height: 1.45;
    color: #d7e3f4;
    overflow: auto;
    max-height: 52vh;
    white-space: pre;
  }

  .code-block-sm {
    max-height: 24vh;
  }

  .code-block :global(.tok-key) {
    color: #7dd3fc;
  }
  .code-block :global(.tok-str) {
    color: #86efac;
  }
  .code-block :global(.tok-num) {
    color: #fcd34d;
  }
  .code-block :global(.tok-bool) {
    color: #f472b6;
  }
  .code-block :global(.tok-null) {
    color: #94a3b8;
  }

  .api-pane {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .mini-copy-btn {
    font-size: 9px;
    font-weight: 700;
    padding: 2px 7px;
    background: var(--bg-panel);
    border: 1px solid var(--border-strong);
    color: var(--color-info);
    cursor: pointer;
  }

  .spec-pane {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .spec-banner {
    padding: 10px 12px;
    background: var(--bg-void);
    border: 1px solid var(--border-strong);
    border-left: 3px solid var(--color-info);
  }

  .spec-banner.spec-banner-gold {
    border-color: rgba(255, 196, 0, 0.45);
    border-left: 3px solid #ffc400;
    background: rgba(255, 196, 0, 0.05);
  }

  .spec-banner-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 5px;
  }

  .spec-badge {
    font-size: 9px;
    font-weight: 800;
    letter-spacing: 0.08em;
    padding: 2px 6px;
    color: var(--color-info);
    border: 1px solid rgba(0, 229, 255, 0.45);
    background: rgba(0, 229, 255, 0.08);
  }

  .spec-badge.spec-badge-gold {
    color: #ffc400;
    border-color: rgba(255, 196, 0, 0.75);
    background: rgba(255, 196, 0, 0.14);
  }

  .spec-decision {
    font-size: 10px;
    font-weight: 700;
    color: var(--text-primary);
  }

  .spec-title {
    margin: 0 0 2px 0;
    font-size: 13px;
    font-weight: 800;
    color: var(--text-primary);
  }

  .spec-sub {
    margin: 0;
    font-size: 10px;
    color: var(--text-secondary);
  }

  .spec-section {
    border: 1px solid var(--border-hairline);
    background: var(--bg-void);
  }

  .spec-sec-hdr {
    padding: 5px 10px;
    font-size: 9px;
    font-weight: 800;
    letter-spacing: 0.08em;
    color: var(--text-muted);
    background: #0d1119;
    border-bottom: 1px solid var(--border-hairline);
  }

  .brief-list {
    margin: 0;
    padding: 8px 12px 8px 24px;
    font-size: 11px;
    line-height: 1.55;
    color: var(--text-primary);
  }

  .mapping-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 10px;
  }

  .mapping-table th {
    text-align: left;
    padding: 5px 8px;
    font-size: 9px;
    color: var(--text-muted);
    border-bottom: 1px solid var(--border-hairline);
    background: #0a0d14;
  }

  .mapping-table td {
    padding: 6px 8px;
    border-bottom: 1px solid var(--border-hairline);
    vertical-align: top;
  }

  .col-raw {
    color: var(--text-primary);
    font-weight: 700;
  }
  .col-field code {
    color: #7dd3fc;
    font-size: 10px;
  }
  .col-val {
    color: #fcd34d;
    font-weight: 700;
  }
  .col-note {
    color: var(--text-secondary);
  }

  .modal-footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    padding: 8px 12px;
    background: var(--bg-elevated, #12151c);
    border-top: 1px solid var(--border-hairline);
  }

  .footer-hint {
    font-size: 9px;
    color: var(--text-muted);
    letter-spacing: 0.05em;
  }

  .footer-actions {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .btn-sec {
    background: var(--bg-void);
    color: var(--text-primary);
    border: 1px solid var(--border-strong);
    padding: 5px 10px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.05em;
    cursor: pointer;
  }

  .btn-sec:hover {
    border-color: var(--color-info);
    color: var(--color-info);
  }

  .btn-pri {
    background: var(--color-info);
    color: #05080c;
    border: 1px solid var(--color-info);
    padding: 5px 12px;
    font-size: 10px;
    font-weight: 800;
    letter-spacing: 0.05em;
    cursor: pointer;
  }

  .btn-pri.btn-pri-gold {
    background: #ffc400;
    border-color: #ffc400;
    color: #05080c;
  }
</style>
