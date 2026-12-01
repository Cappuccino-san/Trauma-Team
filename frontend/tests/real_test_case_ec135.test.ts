import { describe, it, expect, beforeEach } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';
import ConnectionHeader from '../src/lib/components/ConnectionHeader.svelte';
import VerdictBanner from '../src/lib/components/VerdictBanner.svelte';
import MissionLegStrip from '../src/lib/components/MissionLegStrip.svelte';
import ForeFlightIntakeStrip from '../src/lib/components/ForeFlightIntakeStrip.svelte';
import CgEnvelope from '../src/lib/components/CgEnvelope.svelte';
import PresetCodeModal from '../src/lib/components/PresetCodeModal.svelte';
import CustomPresetModal from '../src/lib/components/CustomPresetModal.svelte';
import { resetRouterStores } from '../src/lib/websocket';
import { resetWeatherStore } from '../src/lib/stores/weather';
import { resetVerdictStore, latestComplianceReport } from '../src/lib/stores/verdict';
import { resetUnitStore, fahrenheitToCelsius, gallonsToJetAKg, LBS_TO_KG } from '../src/lib/stores/units';
import { latestKinematics, defaultKinematics } from '../src/lib/stores/kinematics';
import { evaluateMultiLegHemsMission, EC135P2PLUS_SPEC } from '../src/lib/rfmPhysics';
import {
  activeScenarioKey,
  SIM_PRESET_CATALOG,
  buildPresetIngestionDocument,
  type PresetScenarioKey
} from '../src/lib/simulation/fixtures';

describe('Real Test Case (EC135 P2+) Golden Priority Benchmark & Ingestion Code Inspector', () => {
  beforeEach(() => {
    resetRouterStores();
    resetWeatherStore();
    resetVerdictStore();
    resetUnitStore();
    activeScenarioKey.set('REAL_TEST_CASE_EC135');
    latestKinematics.set(structuredClone(defaultKinematics));
  });

  it('promotes REAL TEST CASE (EC135 P2+) first in SIM PRESETS with gold styling and zero "Employer" labels', () => {
    const header = render(ConnectionHeader);
    const intake = render(ForeFlightIntakeStrip);

    // Zero "Employer" strings anywhere in rendered UI
    expect(header.container.textContent?.toLowerCase()).not.toContain('employer');
    expect(intake.container.textContent?.toLowerCase()).not.toContain('employer');

    // Verify exact preset order starting with REAL TEST CASE (EC135 P2+)
    const chips = Array.from(header.container.querySelectorAll('.preset-chip'));
    expect(chips.length).toBe(SIM_PRESET_CATALOG.length);
    const labels = chips.map((c) => c.querySelector('.chip-main')?.textContent?.trim());
    expect(labels).toEqual([
      'REAL TEST CASE (EC135 P2+)',
      'GO (KAPA-KLXV)',
      'HIGH-DA (KLXV)',
      'MARGINAL (NVG)',
      'NO-GO (KASE IFR)',
      '§135.611 IFR',
      'SIGMET (KBOS-KMHT-KPWM)'
    ]);

    // First chip preserves gold accent classes
    expect(chips[0].classList.contains('preset-chip-gold')).toBe(true);
    expect(chips[0].querySelector('.chip-main')?.classList.contains('gold-preset-btn')).toBe(true);
    expect(chips[0].querySelector('.chip-code-btn')?.classList.contains('chip-code-gold')).toBe(true);
  });

  it('1-click REAL TEST CASE (EC135 P2+) loads exact scenario, toggles NM/SM, Aux Tank, and Strict Fail-Closed', async () => {
    const header = render(ConnectionHeader);
    const banner = render(VerdictBanner);
    const legStrip = render(MissionLegStrip);
    const intake = render(ForeFlightIntakeStrip);
    const cg = render(CgEnvelope);

    const realCaseBtn = header.getByTestId('preset-real-test-case');
    await fireEvent.click(realCaseBtn);
    await Promise.resolve();

    // 1. Default NM + Standard Tank (179.9 gal): flags BOTH FUEL_TANK_CAPACITY_EXCEEDED and FAR_135_267_CREW_DUTY_EXCEEDED
    const kStdNm = get(latestKinematics);
    expect(kStdNm.airframe).toBe('Airbus EC135 P2+ (PW206B2)');
    expect(kStdNm.verdict).toBe('NO-GO');
    expect(kStdNm.limiting_factor).toBe('FUEL_TANK_CAPACITY_EXCEEDED');
    expect(kStdNm.active_violations).toContain('FUEL_TANK_CAPACITY_EXCEEDED');
    expect(kStdNm.active_violations).toContain('FAR_135_267_CREW_DUTY_EXCEEDED');
    expect(kStdNm.projected_duty_hr).toBeCloseTo(14.0545, 3);
    expect(kStdNm.cruise_tas_kts).toBe(110);
    expect(cg.container.textContent).toContain('MTOW 2910 KG');
    expect(cg.getByTestId('cg-multileg-trajectory')).not.toBeNull();
    expect(legStrip.getByTestId('mission-duty-summary').textContent).toContain('14.05 / 14.0 HR');
    expect(intake.getByTestId('assumed-parameters-bar').textContent).toContain('ASSUMED');

    // 2. Enable Aux Tank (233 gal): primary limiting factor becomes FAR_135_267_CREW_DUTY_EXCEEDED
    await fireEvent.click(intake.getByTestId('toggle-aux-tank'));
    await Promise.resolve();
    const kAuxNm = get(latestKinematics);
    expect(kAuxNm.verdict).toBe('NO-GO');
    expect(kAuxNm.limiting_factor).toBe('FAR_135_267_CREW_DUTY_EXCEEDED');
    expect(kAuxNm.fuel_tank_excess_kg).toBe(0);
    expect(banner.getByTestId('limiting-factor').textContent?.trim()).toBe('FAR_135_267_CREW_DUTY_EXCEEDED');

    // 3. Toggle NM -> SM (204 SM = 177.27 NM): duty drops to 13.81 hr -> CAUTION (11.3 min margin)
    await fireEvent.click(intake.getByTestId('dist-unit-sm'));
    await Promise.resolve();
    const kAuxSm = get(latestKinematics);
    expect(kAuxSm.verdict).toBe('CAUTION');
    expect(kAuxSm.is_feasible).toBe(true);
    expect(kAuxSm.projected_duty_hr).toBeGreaterThan(13.8);
    expect(kAuxSm.projected_duty_hr).toBeLessThan(13.82);
    expect(intake.getByTestId('duty-projected-readout').textContent).toContain('13.81 / 14.0 HR');
    expect(get(latestComplianceReport)?.verdict).toBe('MARGINAL');

    // 4. Enable Strict Fail-Closed Mode: rejects with MISSING_REQUIRED_AIRCRAFT_DATA
    await fireEvent.click(intake.getByTestId('toggle-strict-missing'));
    await Promise.resolve();
    expect(get(latestKinematics).verdict).toBe('NO-GO');
    expect(get(latestKinematics).limiting_factor).toBe('MISSING_REQUIRED_AIRCRAFT_DATA');
  });

  it('opens PresetCodeModal via inline {} buttons and VIEW CASE CODE, switches tabs, copies JSON, and forks cleanly into CustomPresetModal', async () => {
    const inspectedKeys: PresetScenarioKey[] = [];
    const header = render(ConnectionHeader, {
      props: {
        onInspectPresetCode: (key: PresetScenarioKey) => inspectedKeys.push(key)
      }
    });

    // Click inline {} on REAL TEST CASE, HIGH-DA (KLXV), and SIGMET
    await fireEvent.click(header.getByTestId('inspect-code-REAL_TEST_CASE_EC135'));
    await fireEvent.click(header.getByTestId('inspect-code-HIGH_DA_KLXV'));
    await fireEvent.click(header.getByTestId('inspect-code-NEW_ENGLAND_SIGMET'));
    await fireEvent.click(header.getByTestId('view-active-case-code'));
    expect(inspectedKeys).toEqual([
      'REAL_TEST_CASE_EC135',
      'HIGH_DA_KLXV',
      'NEW_ENGLAND_SIGMET',
      'REAL_TEST_CASE_EC135'
    ]);

    // Render PresetCodeModal for REAL_TEST_CASE_EC135 and verify all 3 tabs + actions
    let forkedJson = '';
    const codeModal = render(PresetCodeModal, {
      props: {
        isOpen: true,
        presetKey: 'REAL_TEST_CASE_EC135',
        onForkInCustomUpload: (json: string) => {
          forkedJson = json;
        }
      }
    });

    expect(codeModal.container.textContent?.toLowerCase()).not.toContain('employer');
    expect(codeModal.getByTestId('golden-priority-badge').textContent).toContain('GOLDEN PRIORITY TEST CASE');

    // Tab 1: INGESTION JSON is valid parseable JSON matching canonical fixtures.ts generator
    const rawJson = codeModal.getByTestId('preset-code-json').textContent || '';
    const parsed = JSON.parse(rawJson);
    expect(parsed.preset_key).toBe('REAL_TEST_CASE_EC135');
    expect(parsed.is_golden_priority_case).toBe(true);
    expect(parsed.kinematics.airframe).toBe(2);
    expect(parsed.kinematics.initial_fuel_gal).toBeCloseTo(187, 0);
    expect(parsed.kinematics.leg1_distance).toBe(95);
    expect(parsed.kinematics.leg2_distance).toBe(67);
    expect(parsed.kinematics.leg3_distance).toBe(42);
    expect(parsed.kinematics.max_allowable_speed_kts).toBe(110);
    expect(parsed.kinematics.crew_duty_elapsed_hr).toBe(10.9);

    // Tab 2: SOURCE SPEC shows Golden Priority Reference Case & Heli Math brief
    await fireEvent.click(codeModal.getByTestId('tab-source-spec'));
    expect(codeModal.getByTestId('preset-source-spec').textContent).toContain('GOLDEN PRIORITY REFERENCE CASE');
    expect(codeModal.getByTestId('preset-source-spec').textContent).toContain('187 US gallons');

    // Tab 3: API / WS SNIPPET shows valid curl & WebSocket EVALUATE_KINEMATICS envelope
    await fireEvent.click(codeModal.getByTestId('tab-api-snippet'));
    expect(codeModal.getByTestId('snippet-curl').textContent).toContain('POST http://localhost:8080/api/v1/kinematics');
    const wsParsed = JSON.parse(codeModal.getByTestId('snippet-ws').textContent || '');
    expect(wsParsed.action).toBe('EVALUATE_KINEMATICS');
    expect(wsParsed.params.kinematics.airframe_id).toBe(2);

    // Copy JSON button triggers COPIED feedback
    const copyBtn = codeModal.getByTestId('btn-copy-json');
    await fireEvent.click(copyBtn);
    expect(copyBtn.textContent).toContain('COPIED');

    // Fork in Custom Upload passes exact canonical JSON and CustomPresetModal ingests + evaluates it
    await fireEvent.click(codeModal.getByTestId('btn-fork-custom-upload'));
    expect(forkedJson.length).toBeGreaterThan(100);

    const customModal = render(CustomPresetModal, {
      props: {
        isOpen: true,
        initialJson: forkedJson
      }
    });
    const textarea = customModal.container.querySelector('textarea') as HTMLTextAreaElement;
    expect(JSON.parse(textarea.value).preset_key).toBe('REAL_TEST_CASE_EC135');

    // Mutate forked JSON to SM + Aux Tank and apply -> live-evaluates to CAUTION (13.81 hr)!
    const modified = buildPresetIngestionDocument('REAL_TEST_CASE_EC135');
    modified.kinematics.distance_unit = 'SM';
    modified.kinematics.aux_fuel_tank_installed = true;
    await fireEvent.input(textarea, { target: { value: JSON.stringify(modified, null, 2) } });
    await fireEvent.click(customModal.getByText('APPLY PRESET TO ENGINE'));

    expect(get(latestKinematics).verdict).toBe('CAUTION');
    expect(get(latestKinematics).projected_duty_hr).toBeCloseTo(13.8116, 2);
  });

  it('verifies 14 CFR § 135.267 13.99 hr vs 14.01 hr boundary, temp-adjusted Jet-A density, and patient weight step-change', () => {
    const oatC = fahrenheitToCelsius(65);
    const fuelKg = gallonsToJetAKg(187, oatC);
    expect(fuelKg).toBeGreaterThan(566.5);
    expect(fuelKg).toBeLessThan(568.5);
    expect(fuelKg).toBeGreaterThan(EC135P2PLUS_SPEC.usableFuelCapacityKg);

    const missionDurHr = 204 / 110 + 78 / 60;
    const baseInput = {
      airframe: 'Airbus EC135 P2+ (PW206B2)',
      fieldElevFt: 2500,
      oatC,
      qnhInHg: 29.92,
      fuelKg,
      payloadKg: 290 * LBS_TO_KG,
      crewKg: 436 * LBS_TO_KG,
      crewBaseKg: 436 * LBS_TO_KG,
      headwindKts: 0,
      multiLegMode: true,
      distanceUnit: 'NM' as const,
      leg1Distance: 95,
      leg2Distance: 67,
      leg3Distance: 42,
      maxAllowableSpeedKts: 110,
      lzLoiterMin: 5,
      coldLoadRestartMin: 38,
      hospitalLoiterMin: 5,
      coldUnloadRestartMin: 30,
      patientWeightKg: 290 * LBS_TO_KG,
      auxFuelTankInstalled: true,
      maxDutyHr: 14.0
    };

    const under = evaluateMultiLegHemsMission({
      ...baseInput,
      crewDutyElapsedHr: 13.99 - missionDurHr
    });
    expect(under.verdict).toBe('CAUTION');
    expect(under.is_feasible).toBe(true);
    expect(under.projected_duty_hr).toBeCloseTo(13.99, 4);

    const over = evaluateMultiLegHemsMission({
      ...baseInput,
      crewDutyElapsedHr: 14.01 - missionDurHr
    });
    expect(over.verdict).toBe('NO-GO');
    expect(over.limiting_factor).toBe('FAR_135_267_CREW_DUTY_EXCEEDED');
    expect(over.projected_duty_hr).toBeCloseTo(14.01, 4);

    const patientKg = 290 * LBS_TO_KG;
    const leg1Burn = over.phase_takeoff!.fuel_kg - over.phase_lz_departure!.fuel_kg;
    expect(over.phase_lz_departure!.gross_weight_kg - over.phase_takeoff!.gross_weight_kg).toBeCloseTo(
      patientKg - leg1Burn,
      3
    );
    const leg2Burn = over.phase_lz_departure!.fuel_kg - over.phase_hospital_departure!.fuel_kg;
    expect(over.phase_lz_departure!.gross_weight_kg - over.phase_hospital_departure!.gross_weight_kg).toBeCloseTo(
      patientKg + leg2Burn,
      3
    );
  });
});
