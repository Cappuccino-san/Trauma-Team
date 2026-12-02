import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { evaluateLocalMissionKinematics } from '../src/lib/rfmPhysics';
import type { KinematicsPreset } from '../src/lib/stores/kinematics';

interface SingleLegGoldenVector {
  id: string;
  input: {
    airframe: string;
    field_elev_ft: number;
    qnh_inhg: number;
    oat_c: number;
    fuel_kg: number;
    crew_kg: number;
    litter_kg: number;
    rack_kg: number;
    leg_distance_nm: number;
    headwind_kts: number;
  };
  expected: {
    verdict: string;
    limiting_factor: string;
    pressure_altitude_ft: number;
    density_altitude_ft: number;
    gross_weight_kg: number;
    cg_long_mm: number;
    cg_lat_mm: number;
    max_ige_hover_weight_kg: number;
    max_oge_hover_weight_kg: number;
    max_oei_cat_a_weight_kg: number;
    cruise_tas_kts: number;
    cruise_fuel_flow_kg_hr: number;
    groundspeed_kts: number;
    cruise_leg_fuel_burn_kg: number;
  };
}

interface MultiLegGoldenVector {
  id: string;
  input: {
    airframe: string;
    field_elev_ft: number;
    qnh_inhg: number;
    oat_c: number;
    fuel_kg: number;
    crew_kg: number;
    patient_kg: number;
    leg1_nm: number;
    leg2_nm: number;
    leg3_nm: number;
    max_speed_kts: number;
    lz_loiter_min: number;
    cold_load_min: number;
    hosp_loiter_min: number;
    cold_unload_min: number;
    elapsed_duty_hr: number;
    max_duty_hr: number;
    aux_tank: boolean;
  };
  expected: {
    verdict: string;
    limiting_factor: string;
    pressure_altitude_ft: number;
    density_altitude_ft: number;
    takeoff_gross_weight_kg: number;
    takeoff_cg_long_mm: number;
    takeoff_cg_lat_mm: number;
    max_oge_hover_weight_kg: number;
    total_fuel_burn_kg: number;
    landing_fuel_kg: number;
    projected_duty_hr: number;
    hot_load_savings_required_min: number;
  };
}

interface GoldenFixture {
  schema_version: number;
  single_leg_vectors: SingleLegGoldenVector[];
  multi_leg_vectors: MultiLegGoldenVector[];
}

const fixturePath = resolve(__dirname, '../../tests/fixtures/rfm_golden_vectors.json');
const fixture: GoldenFixture = JSON.parse(readFileSync(fixturePath, 'utf-8'));

function expectWithinPct(actual: number, expected: number, label: string, relTol = 0.001, absFloor = 0.05) {
  const allowed = Math.max(Math.abs(expected) * relTol, absFloor);
  expect(
    Math.abs(actual - expected),
    `${label}: actual=${actual} vs Rust expected=${expected} (allowed ±${allowed.toFixed(4)})`
  ).toBeLessThanOrEqual(allowed);
}

describe('Cross-Stack Golden-Vector Parity: Frontend rfmPhysics.ts vs Rust traumateam_rfm', () => {
  it('contains at least 10 golden vectors spanning H145, Bell 429, and EC135 P2+', () => {
    const total = fixture.single_leg_vectors.length + fixture.multi_leg_vectors.length;
    expect(total).toBeGreaterThanOrEqual(10);
    const airframes = new Set([
      ...fixture.single_leg_vectors.map((v) => v.input.airframe),
      ...fixture.multi_leg_vectors.map((v) => v.input.airframe)
    ]);
    expect(airframes).toEqual(new Set(['H145', 'BELL429', 'EC135P2+']));
  });

  for (const vec of fixture.single_leg_vectors) {
    it(`single-leg parity [${vec.id}] matches Rust within ±0.1%`, () => {
      const preset: KinematicsPreset = {
        airframe: vec.input.airframe,
        fieldElevFt: vec.input.field_elev_ft,
        oatC: vec.input.oat_c,
        qnhInHg: vec.input.qnh_inhg,
        fuelKg: vec.input.fuel_kg,
        crewKg: vec.input.crew_kg,
        crewBaseKg: vec.input.crew_kg,
        crewAndLitterKg: vec.input.crew_kg + vec.input.litter_kg,
        specialtyGearKg: vec.input.rack_kg,
        payloadKg: vec.input.litter_kg + vec.input.rack_kg,
        legDistanceNm: vec.input.leg_distance_nm,
        headwindKts: vec.input.headwind_kts,
        sceneHoverMinutes: 0,
        isIfr: false,
        multiLegMode: false
      };

      const res = evaluateLocalMissionKinematics(preset);
      const exp = vec.expected;

      expect(res.verdict).toBe(exp.verdict);
      expect(res.limiting_factor).toBe(exp.limiting_factor);
      expectWithinPct(res.pressure_altitude_ft, exp.pressure_altitude_ft, `${vec.id}.PA`);
      expectWithinPct(res.density_altitude_ft, exp.density_altitude_ft, `${vec.id}.DA`);
      expectWithinPct(res.mass_balance.gross_weight_kg, exp.gross_weight_kg, `${vec.id}.GW`);
      expectWithinPct(res.mass_balance.cg_long_mm, exp.cg_long_mm, `${vec.id}.CG_LONG`);
      expectWithinPct(res.mass_balance.cg_lat_mm, exp.cg_lat_mm, `${vec.id}.CG_LAT`);
      expectWithinPct(res.max_ige_hover_weight_kg, exp.max_ige_hover_weight_kg, `${vec.id}.IGE`);
      expectWithinPct(res.max_oge_hover_weight_kg, exp.max_oge_hover_weight_kg, `${vec.id}.OGE`);
      expectWithinPct(res.max_oei_cat_a_weight_kg, exp.max_oei_cat_a_weight_kg, `${vec.id}.OEI`);
      expectWithinPct(res.cruise_tas_kts, exp.cruise_tas_kts, `${vec.id}.TAS`);
      expectWithinPct(res.cruise_fuel_flow_kg_hr, exp.cruise_fuel_flow_kg_hr, `${vec.id}.FF`);
      expectWithinPct(res.groundspeed_kts, exp.groundspeed_kts, `${vec.id}.GS`);

      // Pure cruise-leg fuel burn (dist / gs * ff) matches Rust leg_fuel_burn_kg
      const tsCruiseLegBurn = (vec.input.leg_distance_nm / res.groundspeed_kts) * res.cruise_fuel_flow_kg_hr;
      expectWithinPct(tsCruiseLegBurn, exp.cruise_leg_fuel_burn_kg, `${vec.id}.CRUISE_BURN`);
    });
  }

  for (const vec of fixture.multi_leg_vectors) {
    it(`multi-leg HEMS parity [${vec.id}] matches Rust within ±0.1%`, () => {
      const preset: KinematicsPreset = {
        airframe: vec.input.airframe,
        fieldElevFt: vec.input.field_elev_ft,
        oatC: vec.input.oat_c,
        qnhInHg: vec.input.qnh_inhg,
        fuelKg: vec.input.fuel_kg,
        crewKg: vec.input.crew_kg,
        crewBaseKg: vec.input.crew_kg,
        payloadKg: vec.input.patient_kg,
        patientWeightKg: vec.input.patient_kg,
        specialtyGearKg: 0,
        headwindKts: 0,
        legDistanceNm: vec.input.leg1_nm + vec.input.leg2_nm + vec.input.leg3_nm,
        leg1Distance: vec.input.leg1_nm,
        leg2Distance: vec.input.leg2_nm,
        leg3Distance: vec.input.leg3_nm,
        distanceUnit: 'NM',
        maxAllowableSpeedKts: vec.input.max_speed_kts,
        lzLoiterMin: vec.input.lz_loiter_min,
        coldLoadRestartMin: vec.input.cold_load_min,
        hospitalLoiterMin: vec.input.hosp_loiter_min,
        coldUnloadRestartMin: vec.input.cold_unload_min,
        baseStartupMin: 0,
        baseShutdownMin: 0,
        crewDutyElapsedHr: vec.input.elapsed_duty_hr,
        maxDutyHr: vec.input.max_duty_hr,
        auxFuelTankInstalled: vec.input.aux_tank,
        isIfr: false,
        multiLegMode: true,
        strictMissingDataMode: false
      };

      const res = evaluateLocalMissionKinematics(preset);
      const exp = vec.expected;

      expect(res.verdict).toBe(exp.verdict);
      expect(res.limiting_factor).toBe(exp.limiting_factor);
      expectWithinPct(res.pressure_altitude_ft, exp.pressure_altitude_ft, `${vec.id}.PA`);
      expectWithinPct(res.density_altitude_ft, exp.density_altitude_ft, `${vec.id}.DA`);
      expectWithinPct(res.mass_balance.gross_weight_kg, exp.takeoff_gross_weight_kg, `${vec.id}.TO_GW`);
      expectWithinPct(res.mass_balance.cg_long_mm, exp.takeoff_cg_long_mm, `${vec.id}.TO_CG_LONG`);
      expectWithinPct(res.mass_balance.cg_lat_mm, exp.takeoff_cg_lat_mm, `${vec.id}.TO_CG_LAT`);
      expectWithinPct(res.max_oge_hover_weight_kg, exp.max_oge_hover_weight_kg, `${vec.id}.OGE`);
      expectWithinPct(res.total_fuel_burn_kg ?? res.leg_fuel_burn_kg, exp.total_fuel_burn_kg, `${vec.id}.BURN`);
      expectWithinPct(res.remaining_fuel_kg, exp.landing_fuel_kg, `${vec.id}.REM_FUEL`);
      expectWithinPct(res.projected_duty_hr ?? 0, exp.projected_duty_hr, `${vec.id}.DUTY_HR`);
      expectWithinPct(
        res.hot_load_savings_required_min ?? 0,
        exp.hot_load_savings_required_min,
        `${vec.id}.HOT_LOAD_SAVE`
      );
    });
  }
});
