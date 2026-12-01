import { describe, it, expect, beforeEach } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';
import ConnectionHeader from '../src/lib/components/ConnectionHeader.svelte';
import VerdictBanner from '../src/lib/components/VerdictBanner.svelte';
import MissionLegStrip from '../src/lib/components/MissionLegStrip.svelte';
import ForeFlightIntakeStrip from '../src/lib/components/ForeFlightIntakeStrip.svelte';
import CgEnvelope from '../src/lib/components/CgEnvelope.svelte';
import { resetRouterStores } from '../src/lib/websocket';
import { resetWeatherStore } from '../src/lib/stores/weather';
import { resetVerdictStore, latestComplianceReport } from '../src/lib/stores/verdict';
import { resetUnitStore, fahrenheitToCelsius, gallonsToJetAKg, LBS_TO_KG } from '../src/lib/stores/units';
import { latestKinematics, defaultKinematics } from '../src/lib/stores/kinematics';
import { evaluateMultiLegHemsMission, EC135P2PLUS_SPEC } from '../src/lib/rfmPhysics';

describe('Employer Ground-Truth Benchmark: Airbus EC135 P2+ ("Heli Math") & ForeFlight Intake', () => {
  beforeEach(() => {
    resetRouterStores();
    resetWeatherStore();
    resetVerdictStore();
    resetUnitStore();
    latestKinematics.set(structuredClone(defaultKinematics));
  });

  it('1-click EMPLOYER CASE (EC135 P2+) loads exact scenario, toggles NM/SM, Aux Tank, and Strict Fail-Closed', async () => {
    const header = render(ConnectionHeader);
    const banner = render(VerdictBanner);
    const legStrip = render(MissionLegStrip);
    const intake = render(ForeFlightIntakeStrip);
    const cg = render(CgEnvelope);

    const employerBtn = header.getByTestId('preset-employer-ec135');
    await fireEvent.click(employerBtn);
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

    // 2. Enable Aux Tank (233 gal): clears fuel-tank excess, primary limiting factor becomes FAR_135_267_CREW_DUTY_EXCEEDED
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

    // 4. Enable Strict Fail-Closed Mode: immediately rejects with MISSING_REQUIRED_AIRCRAFT_DATA
    await fireEvent.click(intake.getByTestId('toggle-strict-missing'));
    await Promise.resolve();
    expect(get(latestKinematics).verdict).toBe('NO-GO');
    expect(get(latestKinematics).limiting_factor).toBe('MISSING_REQUIRED_AIRCRAFT_DATA');
  });

  it('verifies 14 CFR § 135.267 13.99 hr vs 14.01 hr boundary, temp-adjusted Jet-A density, and patient weight step-change', () => {
    const oatC = fahrenheitToCelsius(65);
    const fuelKg = gallonsToJetAKg(187, oatC);
    expect(fuelKg).toBeGreaterThan(566.5);
    expect(fuelKg).toBeLessThan(568.5);
    expect(fuelKg).toBeGreaterThan(EC135P2PLUS_SPEC.usableFuelCapacityKg);

    const missionDurHr = 204 / 110 + 78 / 60; // 3.154545 hr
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

    // Patient weight step-change: added strictly at LZ departure, removed at Hospital departure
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
