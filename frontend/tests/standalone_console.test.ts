import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const consoleHtmlPath = resolve(__dirname, '../../traumateam_console.html');

describe('Standalone Air-Gapped Console (traumateam_console.html)', () => {
  const html = readFileSync(consoleHtmlPath, 'utf-8');

  it('remains 100% self-contained with zero external script or stylesheet dependencies', () => {
    expect(html).not.toMatch(/<script[^>]+src=["']https?:\/\//i);
    expect(html).not.toMatch(/<link[^>]+href=["']https?:\/\//i);
  });

  it('parses and executes all presets including EC135 P2+ realcase and kinematics command without runtime errors', () => {
    const scriptMatch = html.match(/<script>([\s\S]*?)<\/script>/);
    expect(scriptMatch).not.toBeNull();
    const scriptBody = scriptMatch![1];

    // Mount HTML body into the current JSDOM document
    const bodyMatch = html.match(/<body>([\s\S]*?)<script>/);
    expect(bodyMatch).not.toBeNull();
    document.body.innerHTML = bodyMatch![1];

    // Evaluate script in a function exposing internal functions/data for inspection
    const runner = new Function(
      `${scriptBody}\nreturn { SPECS, PRESETS, runPreset, runCommand, evaluateOfflineKinematics, resolveAirframeKey };`
    );
    const api = runner();

    expect(api.SPECS.EC135P2PLUS).toBeDefined();
    expect(api.SPECS.EC135P2PLUS.mtow).toBe(2910);
    expect(api.SPECS.EC135P2PLUS.cap).toBe(547.5);
    expect(api.resolveAirframeKey('EC135P2+')).toBe('EC135P2PLUS');

    const expectedPresets = ['realcase', 'go', 'highda', 'headwind', 'sigmet', 'ifr', 'marginal', 'nogo'];
    for (const key of expectedPresets) {
      expect(api.PRESETS[key]).toBeDefined();
      expect(api.runPreset(key)).toBe(true);
    }

    // Verify REAL TEST CASE triggers EC135 P2+ duty + standard tank exceedance advisories
    expect(api.runPreset('realcase')).toBe(true);
    expect(document.getElementById('metricAirframe')?.textContent).toBe('EC135 P2+');
    expect(document.getElementById('metricVerdict')?.textContent).toBe('NO-GO');
    expect(document.getElementById('metricDuty')?.textContent).toContain('/ 14.0 hr');
    expect(document.getElementById('advisoryBox')?.textContent).toContain('14 CFR § 135.267');

    // Verify CLI command kinematics EC135P2+ 2500 568 18 0 runs cleanly
    api.runCommand('kinematics EC135P2+ 2500 568 18 0');
    expect(document.getElementById('metricAirframe')?.textContent).toBe('EC135 P2+');
    expect(document.getElementById('terminalOutput')?.textContent).toContain('Airbus EC135 P2+');
  });
});
