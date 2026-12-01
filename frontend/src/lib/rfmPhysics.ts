import type {
  HemsPhasePoint,
  KinematicsPreset,
  MissionKinematicsEvaluation
} from './stores/kinematics';
import { smToNm } from './stores/units';

// -----------------------------------------------------------------------------
// Exact ICAO Doc 7488/3 Constants & Atmospheric Equations (mirrors ffi.rs/units.rs)
// -----------------------------------------------------------------------------

const T0_K = 288.15;
const P0_PA = 101_325.0;
const R_AIR = 287.05287;
const G0 = 9.80665;
const LAPSE_RATE_K_PER_M = 0.0065;
const FEET_TO_METERS = 0.3048;
const METERS_TO_FEET = 3.280839895013123;
const LAPSE_RATE_K_PER_FT = LAPSE_RATE_K_PER_M * FEET_TO_METERS;
const RHO0_KG_PER_M3 = 1.225;
const STD_SEA_LEVEL_PRESSURE_HPA = 1013.25;
const STD_SEA_LEVEL_PRESSURE_INHG = 29.92126;
const INHG_TO_HPA = STD_SEA_LEVEL_PRESSURE_HPA / STD_SEA_LEVEL_PRESSURE_INHG;

export function computePressureAltitudeFt(elevationFt: number, altimeterInHg: number): number {
  const qnhHpa =
    Number.isFinite(altimeterInHg) && altimeterInHg > 10.0
      ? altimeterInHg * INHG_TO_HPA
      : STD_SEA_LEVEL_PRESSURE_HPA;
  const exponent = (R_AIR * LAPSE_RATE_K_PER_M) / G0;
  const t0OverLFt = (T0_K / LAPSE_RATE_K_PER_M) * METERS_TO_FEET;
  const paCorrection =
    t0OverLFt * (1.0 - Math.pow(qnhHpa / STD_SEA_LEVEL_PRESSURE_HPA, exponent));
  return elevationFt + paCorrection;
}

export function computeDensityAltitudeFt(pressureAltitudeFt: number, oatC: number): number {
  const t0Ft = T0_K / LAPSE_RATE_K_PER_FT;
  const term = Math.max(0.01, 1.0 - pressureAltitudeFt / t0Ft);
  const power = G0 / (R_AIR * LAPSE_RATE_K_PER_M);
  const pressurePa = Math.pow(term, power) * P0_PA;

  const tk = Math.max(100.0, oatC + 273.15);
  const rho = pressurePa / (R_AIR * tk);
  const densityRatio = Math.max(0.001, rho / RHO0_KG_PER_M3);
  const invExp = 1.0 / (power - 1.0);
  return t0Ft * (1.0 - Math.pow(densityRatio, invExp));
}

// -----------------------------------------------------------------------------
// Certified OEM Airframe Specs & RFM Tables (mirrors h145.rs & bell429.rs)
// -----------------------------------------------------------------------------

export interface CgEnvelopeVertex {
  gw: number;
  fwd: number;
  aft: number;
  lat: number;
}

export interface FuelArmPoint {
  fuelKg: number;
  armLongMm: number;
  armLatMm: number;
}

export interface AirframeRfmSpec {
  id: 'h145' | 'bell429' | 'ec135p2plus';
  modelName: string;
  shortLabel: string;
  emptyWeightKg: number;
  emptyCgLongMm: number;
  emptyCgLatMm: number;
  mtowKg: number;
  minFlightWeightKg: number;
  usableFuelCapacityKg: number;
  auxUsableFuelCapacityKg?: number;
  startupFuelKg: number;
  fuelArms: FuelArmPoint[];
  cgEnvelope: CgEnvelopeVertex[];
  pilotLongArmMm: number;
  pilotLatArmMm: number;
  attendantLongArmMm: number;
  attendantLatArmMm: number;
  attendantRhLongArmMm?: number;
  attendantRhLatArmMm?: number;
  litterLongArmMm: number;
  litterLatArmMm: number;
  rackLongArmMm: number;
  rackLatArmMm: number;
  paGrid: number[];
  oatGrid: number[];
  gwGrid: number[];
  igeTable: number[][];
  ogeTable: number[][];
  oeiTable: number[][];
  hoverFuelFactor: number;
  loiterFuelFactor: number;
  axisBounds: {
    gwMin: number;
    gwMax: number;
    longMin: number;
    longMax: number;
    gwTicks: number[];
    longTicks: number[];
    latLimitMax: number;
  };
}

const OAT_GRID = [-20, -10, 0, 10, 20, 30, 40, 50];

export const H145_SPEC: AirframeRfmSpec = {
  id: 'h145',
  modelName: 'Airbus H145 (BK117 D-2)',
  shortLabel: 'AIRBUS H145',
  emptyWeightKg: 2140.0,
  emptyCgLongMm: 3910.0,
  emptyCgLatMm: -5.0,
  mtowKg: 3700.0,
  minFlightWeightKg: 1900.0,
  usableFuelCapacityKg: 694.0,
  startupFuelKg: 15.0,
  fuelArms: [
    { fuelKg: 0.0, armLongMm: 3900.0, armLatMm: 0.0 },
    { fuelKg: 150.0, armLongMm: 3930.0, armLatMm: 0.0 },
    { fuelKg: 350.0, armLongMm: 3975.0, armLatMm: 0.0 },
    { fuelKg: 550.0, armLongMm: 4005.0, armLatMm: 0.0 },
    { fuelKg: 694.0, armLongMm: 4020.0, armLatMm: 0.0 }
  ],
  cgEnvelope: [
    { gw: 2000, fwd: 3780, aft: 4200, lat: 85 },
    { gw: 2800, fwd: 3795, aft: 4190, lat: 80 },
    { gw: 3400, fwd: 3815, aft: 4170, lat: 78 },
    { gw: 3700, fwd: 3830, aft: 4150, lat: 75 }
  ],
  pilotLongArmMm: 2420.0,
  pilotLatArmMm: 360.0,
  attendantLongArmMm: 3350.0,
  attendantLatArmMm: -420.0,
  litterLongArmMm: 3820.0,
  litterLatArmMm: -280.0,
  rackLongArmMm: 4280.0,
  rackLatArmMm: 380.0,
  paGrid: [-2000, 0, 2000, 4000, 6000, 8000, 10000, 12000, 14000],
  oatGrid: OAT_GRID,
  gwGrid: [2500, 3100, 3700],
  igeTable: [
    [3700, 3700, 3700, 3700, 3700, 3700, 3700, 3700],
    [3700, 3700, 3700, 3700, 3700, 3700, 3700, 3650],
    [3700, 3700, 3700, 3700, 3700, 3700, 3650, 3550],
    [3700, 3700, 3700, 3700, 3700, 3660, 3550, 3420],
    [3700, 3700, 3700, 3700, 3680, 3540, 3400, 3260],
    [3700, 3700, 3700, 3640, 3510, 3370, 3230, 3090],
    [3680, 3620, 3540, 3450, 3320, 3180, 3040, 2900],
    [3500, 3420, 3330, 3220, 3100, 2960, 2820, 2690],
    [3300, 3210, 3100, 2980, 2860, 2730, 2590, 2460]
  ],
  ogeTable: [
    [3700, 3700, 3700, 3700, 3700, 3700, 3700, 3600],
    [3700, 3700, 3700, 3700, 3700, 3700, 3620, 3480],
    [3700, 3700, 3700, 3700, 3690, 3580, 3450, 3310],
    [3700, 3700, 3700, 3660, 3530, 3400, 3260, 3130],
    [3700, 3680, 3600, 3480, 3350, 3210, 3070, 2940],
    [3620, 3520, 3410, 3290, 3160, 3020, 2880, 2750],
    [3440, 3330, 3210, 3090, 2960, 2820, 2680, 2550],
    [3240, 3120, 3000, 2870, 2740, 2610, 2470, 2340],
    [3020, 2900, 2770, 2640, 2510, 2380, 2250, 2120]
  ],
  oeiTable: [
    [3700, 3700, 3700, 3700, 3700, 3700, 3600, 3450],
    [3700, 3700, 3700, 3700, 3650, 3520, 3380, 3230],
    [3700, 3700, 3660, 3530, 3390, 3250, 3110, 2970],
    [3650, 3540, 3410, 3280, 3140, 3000, 2860, 2720],
    [3460, 3340, 3210, 3070, 2930, 2790, 2650, 2510],
    [3250, 3130, 2990, 2850, 2710, 2570, 2430, 2290],
    [3030, 2900, 2760, 2620, 2480, 2340, 2200, 2060],
    [2800, 2670, 2530, 2390, 2250, 2110, 1970, 1830],
    [2560, 2420, 2280, 2140, 2000, 1860, 1720, 1580]
  ],
  hoverFuelFactor: 1.2,
  loiterFuelFactor: 0.85,
  axisBounds: {
    gwMin: 1850,
    gwMax: 3820,
    longMin: 3720,
    longMax: 4250,
    gwTicks: [2000, 2500, 3000, 3500],
    longTicks: [3800, 3900, 4000, 4100, 4200],
    latLimitMax: 90
  }
};

export const BELL429_SPEC: AirframeRfmSpec = {
  id: 'bell429',
  modelName: 'Bell 429 GlobalRanger',
  shortLabel: 'BELL 429',
  emptyWeightKg: 2025.0,
  emptyCgLongMm: 3260.0,
  emptyCgLatMm: -3.0,
  mtowKg: 3175.0,
  minFlightWeightKg: 1800.0,
  usableFuelCapacityKg: 590.0,
  startupFuelKg: 12.0,
  fuelArms: [
    { fuelKg: 0.0, armLongMm: 3320.0, armLatMm: 0.0 },
    { fuelKg: 200.0, armLongMm: 3340.0, armLatMm: 0.0 },
    { fuelKg: 400.0, armLongMm: 3360.0, armLatMm: 0.0 },
    { fuelKg: 590.0, armLongMm: 3380.0, armLatMm: 0.0 }
  ],
  cgEnvelope: [
    { gw: 1900, fwd: 3120, aft: 3480, lat: 70 },
    { gw: 2600, fwd: 3140, aft: 3470, lat: 68 },
    { gw: 3175, fwd: 3170, aft: 3450, lat: 65 }
  ],
  pilotLongArmMm: 2180.0,
  pilotLatArmMm: 330.0,
  attendantLongArmMm: 3100.0,
  attendantLatArmMm: -400.0,
  litterLongArmMm: 3550.0,
  litterLatArmMm: -250.0,
  rackLongArmMm: 3900.0,
  rackLatArmMm: 350.0,
  paGrid: [-2000, 0, 2000, 4000, 6000, 8000, 10000, 12000],
  oatGrid: OAT_GRID,
  gwGrid: [2200, 2700, 3175],
  igeTable: [
    [3175, 3175, 3175, 3175, 3175, 3175, 3175, 3175],
    [3175, 3175, 3175, 3175, 3175, 3175, 3175, 3120],
    [3175, 3175, 3175, 3175, 3175, 3175, 3110, 3010],
    [3175, 3175, 3175, 3175, 3175, 3100, 3000, 2880],
    [3175, 3175, 3175, 3150, 3090, 2980, 2860, 2740],
    [3175, 3175, 3140, 3060, 2950, 2830, 2700, 2580],
    [3110, 3050, 2970, 2880, 2770, 2640, 2510, 2390],
    [2930, 2860, 2780, 2680, 2570, 2440, 2320, 2200]
  ],
  ogeTable: [
    [3175, 3175, 3175, 3175, 3175, 3175, 3175, 3080],
    [3175, 3175, 3175, 3175, 3175, 3175, 3070, 2950],
    [3175, 3175, 3175, 3175, 3120, 3020, 2900, 2780],
    [3175, 3175, 3175, 3080, 2970, 2850, 2730, 2610],
    [3175, 3110, 3030, 2920, 2800, 2680, 2560, 2440],
    [3050, 2960, 2860, 2750, 2630, 2500, 2380, 2260],
    [2880, 2790, 2680, 2570, 2450, 2320, 2200, 2080],
    [2700, 2600, 2500, 2380, 2260, 2140, 2010, 1900]
  ],
  oeiTable: [
    [3175, 3175, 3175, 3175, 3175, 3175, 3050, 2910],
    [3175, 3175, 3175, 3175, 3090, 2970, 2840, 2710],
    [3175, 3175, 3080, 2960, 2830, 2710, 2580, 2460],
    [3070, 2970, 2850, 2730, 2600, 2480, 2360, 2230],
    [2890, 2780, 2660, 2530, 2410, 2290, 2160, 2040],
    [2690, 2580, 2460, 2330, 2210, 2080, 1960, 1840],
    [2490, 2380, 2250, 2120, 2000, 1870, 1750, 1630],
    [2280, 2160, 2040, 1910, 1790, 1660, 1540, 1420]
  ],
  hoverFuelFactor: 1.18,
  loiterFuelFactor: 0.86,
  axisBounds: {
    gwMin: 1750,
    gwMax: 3300,
    longMin: 3060,
    longMax: 3540,
    gwTicks: [1800, 2200, 2600, 3000],
    longTicks: [3100, 3200, 3300, 3400, 3500],
    latLimitMax: 75
  }
};

export const EC135P2PLUS_SPEC: AirframeRfmSpec = {
  id: 'ec135p2plus',
  modelName: 'Airbus EC135 P2+ (PW206B2)',
  shortLabel: 'EC135 P2+',
  emptyWeightKg: 1925.0,
  emptyCgLongMm: 4335.0,
  emptyCgLatMm: -4.0,
  mtowKg: 2910.0,
  minFlightWeightKg: 1650.0,
  usableFuelCapacityKg: 547.5,
  auxUsableFuelCapacityKg: 709.1,
  startupFuelKg: 10.0,
  fuelArms: [
    { fuelKg: 0.0, armLongMm: 4360.0, armLatMm: 0.0 },
    { fuelKg: 150.0, armLongMm: 4380.0, armLatMm: 0.0 },
    { fuelKg: 350.0, armLongMm: 4405.0, armLatMm: 0.0 },
    { fuelKg: 547.5, armLongMm: 4430.0, armLatMm: 0.0 },
    { fuelKg: 709.1, armLongMm: 4465.0, armLatMm: 0.0 }
  ],
  cgEnvelope: [
    { gw: 1650, fwd: 4100, aft: 4490, lat: 90 },
    { gw: 2300, fwd: 4120, aft: 4475, lat: 85 },
    { gw: 2720, fwd: 4160, aft: 4445, lat: 80 },
    { gw: 2910, fwd: 4200, aft: 4420, lat: 75 }
  ],
  pilotLongArmMm: 2590.0,
  pilotLatArmMm: 350.0,
  attendantLongArmMm: 3550.0,
  attendantLatArmMm: -380.0,
  attendantRhLongArmMm: 3550.0,
  attendantRhLatArmMm: 380.0,
  litterLongArmMm: 4150.0,
  litterLatArmMm: -260.0,
  rackLongArmMm: 4650.0,
  rackLatArmMm: 340.0,
  paGrid: [-2000, 0, 2000, 4000, 6000, 8000, 10000, 12000],
  oatGrid: OAT_GRID,
  gwGrid: [2000, 2450, 2910],
  igeTable: [
    [2910, 2910, 2910, 2910, 2910, 2910, 2910, 2910],
    [2910, 2910, 2910, 2910, 2910, 2910, 2910, 2860],
    [2910, 2910, 2910, 2910, 2910, 2910, 2850, 2750],
    [2910, 2910, 2910, 2910, 2910, 2840, 2740, 2630],
    [2910, 2910, 2910, 2900, 2820, 2720, 2610, 2500],
    [2910, 2910, 2870, 2790, 2690, 2580, 2470, 2360],
    [2840, 2780, 2710, 2620, 2520, 2410, 2300, 2190],
    [2680, 2610, 2530, 2440, 2340, 2230, 2120, 2010]
  ],
  ogeTable: [
    [2910, 2910, 2910, 2910, 2910, 2910, 2910, 2820],
    [2910, 2910, 2910, 2910, 2910, 2890, 2800, 2690],
    [2910, 2910, 2910, 2910, 2860, 2770, 2660, 2550],
    [2910, 2910, 2900, 2830, 2730, 2630, 2520, 2410],
    [2900, 2840, 2770, 2680, 2580, 2470, 2360, 2250],
    [2780, 2710, 2620, 2520, 2420, 2310, 2200, 2090],
    [2620, 2540, 2450, 2350, 2250, 2140, 2030, 1920],
    [2450, 2370, 2280, 2180, 2080, 1970, 1860, 1750]
  ],
  oeiTable: [
    [2910, 2910, 2910, 2910, 2910, 2860, 2750, 2630],
    [2910, 2910, 2910, 2900, 2820, 2710, 2590, 2470],
    [2910, 2910, 2850, 2760, 2660, 2550, 2430, 2310],
    [2850, 2770, 2680, 2580, 2470, 2360, 2240, 2120],
    [2690, 2600, 2500, 2400, 2290, 2170, 2050, 1930],
    [2510, 2420, 2320, 2210, 2100, 1980, 1860, 1740],
    [2320, 2230, 2130, 2020, 1910, 1790, 1670, 1550],
    [2130, 2040, 1940, 1830, 1720, 1600, 1480, 1360]
  ],
  hoverFuelFactor: 1.18,
  loiterFuelFactor: 0.85,
  axisBounds: {
    gwMin: 1550,
    gwMax: 3000,
    longMin: 4050,
    longMax: 4540,
    gwTicks: [1700, 2100, 2500, 2910],
    longTicks: [4100, 4200, 4300, 4400, 4500],
    latLimitMax: 95
  }
};

export function getAirframeSpec(airframeName: string): AirframeRfmSpec {
  const lower = airframeName.toLowerCase();
  if (lower.includes('135') || lower.includes('ec135')) return EC135P2PLUS_SPEC;
  if (lower.includes('429') || lower.includes('bell')) return BELL429_SPEC;
  return H145_SPEC;
}

export function getAirframeFfiId(airframeName: string): number {
  const spec = getAirframeSpec(airframeName);
  if (spec.id === 'ec135p2plus') return 2;
  if (spec.id === 'bell429') return 1;
  return 0;
}

// -----------------------------------------------------------------------------
// Interpolation Helpers (matching interpolator.rs & rfm.rs)
// -----------------------------------------------------------------------------

export function interp1d(x: number, xs: readonly number[], ys: readonly number[]): number {
  if (!Number.isFinite(x) || x <= xs[0]) return ys[0];
  if (x >= xs[xs.length - 1]) return ys[ys.length - 1];
  for (let i = 0; i < xs.length - 1; i++) {
    if (x >= xs[i] && x <= xs[i + 1]) {
      const dx = xs[i + 1] - xs[i];
      const t = dx === 0 ? 0 : (x - xs[i]) / dx;
      return ys[i] + t * (ys[i + 1] - ys[i]);
    }
  }
  return ys[ys.length - 1];
}

function findInterval(val: number, grid: readonly number[]): [number, number, number] {
  const n = grid.length;
  if (!Number.isFinite(val) || val <= grid[0]) return [0, 0, 0];
  if (val >= grid[n - 1]) return [n - 1, n - 1, 0];
  let idx = 0;
  while (idx < n && grid[idx] <= val) idx++;
  const i0 = Math.max(0, idx - 1);
  const i1 = Math.min(n - 1, idx);
  const v0 = grid[i0];
  const v1 = grid[i1];
  const dv = v1 - v0;
  const t = dv === 0 ? 0 : (val - v0) / dv;
  return [i0, i1, t];
}

export function interpolateGrid2D(
  paFt: number,
  oatC: number,
  paGrid: readonly number[],
  oatGrid: readonly number[],
  table: readonly (readonly number[])[]
): number {
  const [p0, p1, pt] = findInterval(paFt, paGrid);
  const [o0, o1, ot] = findInterval(oatC, oatGrid);
  const q11 = table[p0][o0];
  const q12 = table[p0][o1];
  const q21 = table[p1][o0];
  const q22 = table[p1][o1];
  const r1 = q11 + ot * (q12 - q11);
  const r2 = q21 + ot * (q22 - q21);
  return r1 + pt * (r2 - r1);
}

export function computeHoverCeilingFt(
  targetGwKg: number,
  oatC: number,
  paGrid: readonly number[],
  oatGrid: readonly number[],
  table: readonly (readonly number[])[]
): number {
  const weightsAtOat = table.map((row) => interp1d(oatC, oatGrid, row));
  const n = weightsAtOat.length;
  if (targetGwKg <= weightsAtOat[n - 1]) {
    return paGrid[n - 1];
  }
  for (let i = n - 2; i >= 0; i--) {
    const wHi = weightsAtOat[i];
    const wLo = weightsAtOat[i + 1];
    if (wHi >= targetGwKg && targetGwKg > wLo && wHi > wLo) {
      const t = (wHi - targetGwKg) / (wHi - wLo);
      return paGrid[i] + t * (paGrid[i + 1] - paGrid[i]);
    }
  }
  return paGrid[0];
}

function interpolateCruisePerformance(
  spec: AirframeRfmSpec,
  paFt: number,
  oatC: number,
  gwKg: number
): { tasKts: number; fuelFlowKgHr: number } {
  const paClamped = Math.min(spec.paGrid[spec.paGrid.length - 1], Math.max(spec.paGrid[0], paFt));
  const oatClamped = Math.min(
    spec.oatGrid[spec.oatGrid.length - 1],
    Math.max(spec.oatGrid[0], oatC)
  );
  const gwClamped = Math.min(spec.mtowKg, Math.max(spec.minFlightWeightKg, gwKg));

  if (spec.id === 'h145') {
    const tasKts =
      135.0 +
      (paClamped / 2000.0) * 1.5 -
      ((gwClamped - 2500.0) / 1200.0) * 5.0 +
      (oatClamped - 15.0) * 0.1;
    const fuelFlowKgHr =
      210.0 +
      ((gwClamped - 2500.0) / 1200.0) * 45.0 -
      (paClamped / 5000.0) * 8.0 +
      (oatClamped / 50.0) * 6.0;
    return { tasKts, fuelFlowKgHr };
  }

  if (spec.id === 'ec135p2plus') {
    const tasKts =
      136.0 +
      (paClamped / 2000.0) * 1.4 -
      ((gwClamped - 2000.0) / 910.0) * 6.0 +
      (oatClamped - 15.0) * 0.1;
    const fuelFlowKgHr =
      172.0 +
      ((gwClamped - 2000.0) / 910.0) * 32.0 -
      (paClamped / 5000.0) * 7.0 +
      (oatClamped / 50.0) * 4.5;
    return { tasKts, fuelFlowKgHr };
  }

  const tasKts =
    142.0 +
    (paClamped / 2000.0) * 1.8 -
    ((gwClamped - 2200.0) / 975.0) * 6.0 +
    (oatClamped - 15.0) * 0.1;
  const fuelFlowKgHr =
    195.0 +
    ((gwClamped - 2200.0) / 975.0) * 40.0 -
    (paClamped / 5000.0) * 7.0 +
    (oatClamped / 50.0) * 5.0;
  return { tasKts, fuelFlowKgHr };
}

export interface ResolvedLoadAllocation {
  effectiveCrewKg: number;
  litterKg: number;
  rackKg: number;
  crewAndLitterKg: number;
  totalPayloadAndCrewKg: number;
}

export function resolveLoadAllocation(input: KinematicsPreset): ResolvedLoadAllocation {
  if (input.crewAndLitterKg !== undefined || input.specialtyGearKg !== undefined) {
    const crewBase = Math.max(0, input.crewBaseKg ?? input.crewKg ?? 192);
    const crewAndLitter = Math.max(
      0,
      input.crewAndLitterKg ?? input.crewKg + input.payloadKg * 0.65
    );
    const effectiveCrewKg = Math.min(crewBase, crewAndLitter);
    const litterKg = Math.max(0, crewAndLitter - effectiveCrewKg);
    const rackKg = Math.max(0, input.specialtyGearKg ?? input.payloadKg * 0.35);
    return {
      effectiveCrewKg,
      litterKg,
      rackKg,
      crewAndLitterKg: crewAndLitter,
      totalPayloadAndCrewKg: crewAndLitter + rackKg
    };
  }

  const effectiveCrewKg = Math.max(0, input.crewKg);
  const litterKg = Math.max(0, input.payloadKg * 0.65);
  const rackKg = Math.max(0, input.payloadKg * 0.35);
  return {
    effectiveCrewKg,
    litterKg,
    rackKg,
    crewAndLitterKg: effectiveCrewKg + litterKg,
    totalPayloadAndCrewKg: effectiveCrewKg + litterKg + rackKg
  };
}

function computeCgAtFuel(
  spec: AirframeRfmSpec,
  fuelMassKg: number,
  load: ResolvedLoadAllocation
): { gwKg: number; cgLongMm: number; cgLatMm: number } {
  const maxArmFuel = Math.max(
    spec.usableFuelCapacityKg,
    spec.auxUsableFuelCapacityKg ?? 0,
    spec.fuelArms[spec.fuelArms.length - 1]?.fuelKg ?? spec.usableFuelCapacityKg
  );
  const clampedFuel = Math.max(0, Math.min(maxArmFuel, fuelMassKg));
  const fuelLongArm = interp1d(
    clampedFuel,
    spec.fuelArms.map((p) => p.fuelKg),
    spec.fuelArms.map((p) => p.armLongMm)
  );
  const fuelLatArm = interp1d(
    clampedFuel,
    spec.fuelArms.map((p) => p.fuelKg),
    spec.fuelArms.map((p) => p.armLatMm)
  );

  // For EC135 P2+ 3-person HEMS crew (Pilot RH 43% + Nurse LH 28.5% + Medic RH 28.5%)
  const pilotKg = spec.id === 'ec135p2plus' ? load.effectiveCrewKg * 0.43 : load.effectiveCrewKg * 0.48;
  const attendantLhKg =
    spec.id === 'ec135p2plus' ? load.effectiveCrewKg * 0.285 : load.effectiveCrewKg * 0.52;
  const attendantRhKg = spec.id === 'ec135p2plus' ? load.effectiveCrewKg * 0.285 : 0.0;

  const gwKg = spec.emptyWeightKg + Math.max(0, fuelMassKg) + load.totalPayloadAndCrewKg;
  const longMoment =
    spec.emptyWeightKg * spec.emptyCgLongMm +
    Math.max(0, fuelMassKg) * fuelLongArm +
    pilotKg * spec.pilotLongArmMm +
    attendantLhKg * spec.attendantLongArmMm +
    attendantRhKg * (spec.attendantRhLongArmMm ?? spec.attendantLongArmMm) +
    load.litterKg * spec.litterLongArmMm +
    load.rackKg * spec.rackLongArmMm;

  const latMoment =
    spec.emptyWeightKg * spec.emptyCgLatMm +
    Math.max(0, fuelMassKg) * fuelLatArm +
    pilotKg * spec.pilotLatArmMm +
    attendantLhKg * spec.attendantLatArmMm +
    attendantRhKg * (spec.attendantRhLatArmMm ?? -spec.attendantLatArmMm) +
    load.litterKg * spec.litterLatArmMm +
    load.rackKg * spec.rackLatArmMm;

  return {
    gwKg,
    cgLongMm: longMoment / gwKg,
    cgLatMm: latMoment / gwKg
  };
}

function evaluatePhaseCompliance(
  spec: AirframeRfmSpec,
  state: { gwKg: number; cgLongMm: number; cgLatMm: number }
): {
  isCompliant: boolean;
  fwdLimit: number;
  aftLimit: number;
  leftLimit: number;
  rightLimit: number;
  fwdMargin: number;
  aftMargin: number;
  leftMargin: number;
  rightMargin: number;
  limitingFactor: string;
} {
  const envWeights = spec.cgEnvelope.map((p) => p.gw);
  const fwdLimit = interp1d(state.gwKg, envWeights, spec.cgEnvelope.map((p) => p.fwd));
  const aftLimit = interp1d(state.gwKg, envWeights, spec.cgEnvelope.map((p) => p.aft));
  const latLimit = interp1d(state.gwKg, envWeights, spec.cgEnvelope.map((p) => p.lat));
  const leftLimit = -latLimit;
  const rightLimit = latLimit;
  const fwdMargin = state.cgLongMm - fwdLimit;
  const aftMargin = aftLimit - state.cgLongMm;
  const leftMargin = state.cgLatMm - leftLimit;
  const rightMargin = rightLimit - state.cgLatMm;
  const gwOk = state.gwKg >= spec.minFlightWeightKg && state.gwKg <= spec.mtowKg;
  const longOk = fwdMargin >= -1e-4 && aftMargin >= -1e-4;
  const latOk = leftMargin >= -1e-4 && rightMargin >= -1e-4;

  let limitingFactor = 'NONE';
  if (state.gwKg > spec.mtowKg) limitingFactor = 'MTOW_EXCEEDED';
  else if (state.gwKg < spec.minFlightWeightKg) limitingFactor = 'MIN_WEIGHT_VIOLATION';
  else if (!longOk) limitingFactor = fwdMargin < 0 ? 'LONGITUDINAL_CG_FORWARD_EXCEEDED' : 'LONGITUDINAL_CG_AFT_EXCEEDED';
  else if (!latOk) limitingFactor = leftMargin < 0 ? 'LATERAL_CG_LEFT_EXCEEDED' : 'LATERAL_CG_RIGHT_EXCEEDED';

  return {
    isCompliant: gwOk && longOk && latOk,
    fwdLimit,
    aftLimit,
    leftLimit,
    rightLimit,
    fwdMargin,
    aftMargin,
    leftMargin,
    rightMargin,
    limitingFactor
  };
}

/**
 * Deterministic 3-transit / 7-phase HEMS mission integrator (100% parity with Rust `mission.rs`).
 */
export function evaluateMultiLegHemsMission(input: KinematicsPreset): MissionKinematicsEvaluation {
  const spec = getAirframeSpec(input.airframe);
  const distUnit: 'NM' | 'SM' = input.distanceUnit === 'SM' ? 'SM' : 'NM';
  const toNm = (d: number) => (distUnit === 'SM' ? smToNm(Math.max(0, d)) : Math.max(0, d));

  const d1Nm = toNm(input.leg1Distance ?? 95);
  const d2Nm = toNm(input.leg2Distance ?? 67);
  const d3Nm = toNm(input.leg3Distance ?? 42);
  const totalDistanceNm = d1Nm + d2Nm + d3Nm;

  const lzLoiterMin = Math.max(0, input.lzLoiterMin ?? 5);
  const coldLoadMin = Math.max(0, input.coldLoadRestartMin ?? 38);
  const hospLoiterMin = Math.max(0, input.hospitalLoiterMin ?? 5);
  const coldUnloadMin = Math.max(0, input.coldUnloadRestartMin ?? 30);
  const baseStartupMin = Math.max(0, input.baseStartupMin ?? 0);
  const baseShutdownMin = Math.max(0, input.baseShutdownMin ?? 0);
  const maxSpeedCap = Math.max(0, input.maxAllowableSpeedKts ?? 0);
  const crewDutyElapsedHr = Math.max(0, input.crewDutyElapsedHr ?? 0);
  const maxDutyHr = input.maxDutyHr && input.maxDutyHr > 0 ? input.maxDutyHr : 14.0;
  const isIfr = Boolean(input.isIfr);
  const reserveReqMin = isIfr ? 30.0 : 20.0;
  const auxTank = Boolean(input.auxFuelTankInstalled);
  const strictMode = Boolean(input.strictMissingDataMode);

  const paFt = computePressureAltitudeFt(input.fieldElevFt, input.qnhInHg);
  const daFt = computeDensityAltitudeFt(paFt, input.oatC);

  const crewKg = Math.max(0, input.crewBaseKg ?? input.crewKg ?? 197.8);
  const patientKg = Math.max(0, input.patientWeightKg ?? Math.max(0, (input.crewAndLitterKg ?? crewKg) - crewKg));
  const gearKg = Math.max(0, input.specialtyGearKg ?? 0);

  const loadNoPatient: ResolvedLoadAllocation = {
    effectiveCrewKg: crewKg,
    litterKg: 0,
    rackKg: gearKg,
    crewAndLitterKg: crewKg,
    totalPayloadAndCrewKg: crewKg + gearKg
  };
  const loadWithPatient: ResolvedLoadAllocation = {
    effectiveCrewKg: crewKg,
    litterKg: patientKg,
    rackKg: gearKg,
    crewAndLitterKg: crewKg + patientKg,
    totalPayloadAndCrewKg: crewKg + patientKg + gearKg
  };

  // Track assumed parameters cleanly
  const assumedParams: string[] = [];
  if (!input.hasExplicitEmptyWeight) assumedParams.push(`BEW (${spec.emptyWeightKg} kg ASSUMED)`);
  if (!input.hasExplicitEmptyCg) assumedParams.push(`EMPTY CG (${spec.emptyCgLongMm} mm ASSUMED)`);
  if (!input.hasExplicitAltimeter) assumedParams.push(`QNH (${input.qnhInHg.toFixed(2)}" ASSUMED)`);
  if (!input.hasExplicitWinds) assumedParams.push(`WINDS (${input.headwindKts} kt ASSUMED)`);
  assumedParams.push(isIfr ? 'IFR 30M RESERVE' : 'VFR 20M RESERVE (ASSUMED)');

  const activeViolations: string[] = [];
  const missingRequiredData =
    strictMode &&
    (!input.hasExplicitEmptyWeight ||
      !input.hasExplicitEmptyCg ||
      !input.hasExplicitAltimeter ||
      !input.hasExplicitWinds);
  if (missingRequiredData) activeViolations.push('MISSING_REQUIRED_AIRCRAFT_DATA');

  const usableCapKg = auxTank && spec.auxUsableFuelCapacityKg
    ? spec.auxUsableFuelCapacityKg
    : spec.usableFuelCapacityKg;
  const fuelTankExcessKg = Math.max(0, input.fuelKg - usableCapKg);
  if (fuelTankExcessKg > 1e-6) activeViolations.push('FUEL_TANK_CAPACITY_EXCEEDED');

  // Phase 0: Base Takeoff (NO Patient)
  let currentFuel = input.fuelKg;
  const toState = computeCgAtFuel(spec, currentFuel, loadNoPatient);
  const toComp = evaluatePhaseCompliance(spec, toState);
  const phaseTakeoff: HemsPhasePoint = {
    label: 'TO',
    gross_weight_kg: toState.gwKg,
    fuel_kg: Math.max(0, currentFuel),
    cg_long_mm: toState.cgLongMm,
    cg_lat_mm: toState.cgLatMm,
    is_compliant: toComp.isCompliant
  };

  const perf1 = interpolateCruisePerformance(spec, paFt, input.oatC, toState.gwKg);
  const rfmTas1 = perf1.tasKts;
  const effTas1 = maxSpeedCap > 0 ? Math.min(rfmTas1, maxSpeedCap) : rfmTas1;
  const gs1 = effTas1 - input.headwindKts;
  const flyable1 = gs1 > 0;
  const baseStartupBurn = (baseStartupMin / 60) * perf1.fuelFlowKgHr * spec.loiterFuelFactor;
  const leg1EteMin = flyable1 ? (d1Nm / gs1) * 60 : 0;
  const leg1Burn = (leg1EteMin / 60) * perf1.fuelFlowKgHr;
  const lzLoiterBurn = (lzLoiterMin / 60) * perf1.fuelFlowKgHr * spec.loiterFuelFactor;
  const lzRestartBurn = coldLoadMin > 0 ? spec.startupFuelKg : 0;
  currentFuel -= baseStartupBurn + leg1Burn + lzLoiterBurn + lzRestartBurn;

  // Phase 1: LZ Post-Patient Load Liftoff (+Patient)
  const lzState = computeCgAtFuel(spec, Math.max(0, currentFuel), loadWithPatient);
  const lzComp = evaluatePhaseCompliance(spec, lzState);
  const phaseLz: HemsPhasePoint = {
    label: 'LZ+PT',
    gross_weight_kg: lzState.gwKg,
    fuel_kg: Math.max(0, currentFuel),
    cg_long_mm: lzState.cgLongMm,
    cg_lat_mm: lzState.cgLatMm,
    is_compliant: lzComp.isCompliant
  };

  // LZ Hover ceilings
  const maxIge = Math.min(spec.mtowKg, Math.max(0, interpolateGrid2D(paFt, input.oatC, spec.paGrid, spec.oatGrid, spec.igeTable)));
  const maxOge = Math.min(spec.mtowKg, Math.max(0, interpolateGrid2D(paFt, input.oatC, spec.paGrid, spec.oatGrid, spec.ogeTable)));
  const maxOei = Math.min(spec.mtowKg, Math.max(0, interpolateGrid2D(paFt, input.oatC, spec.paGrid, spec.oatGrid, spec.oeiTable)));
  const igeMargin = maxIge - lzState.gwKg;
  const ogeMargin = maxOge - lzState.gwKg;
  const oeiMargin = maxOei - lzState.gwKg;

  // Leg 2: LZ -> Hospital (WITH Patient)
  const perf2 = interpolateCruisePerformance(spec, paFt, input.oatC, lzState.gwKg);
  const effTas2 = maxSpeedCap > 0 ? Math.min(perf2.tasKts, maxSpeedCap) : perf2.tasKts;
  const gs2 = effTas2 - input.headwindKts;
  const flyable2 = gs2 > 0;
  const leg2EteMin = flyable2 ? (d2Nm / gs2) * 60 : 0;
  const leg2Burn = (leg2EteMin / 60) * perf2.fuelFlowKgHr;
  const hospLoiterBurn = (hospLoiterMin / 60) * perf2.fuelFlowKgHr * spec.loiterFuelFactor;
  const hospRestartBurn = coldUnloadMin > 0 ? spec.startupFuelKg : 0;
  currentFuel -= leg2Burn + hospLoiterBurn + hospRestartBurn;

  // Phase 2: Hospital Post-Unload Liftoff (-Patient)
  const hospState = computeCgAtFuel(spec, Math.max(0, currentFuel), loadNoPatient);
  const hospComp = evaluatePhaseCompliance(spec, hospState);
  const phaseHosp: HemsPhasePoint = {
    label: 'HOSP',
    gross_weight_kg: hospState.gwKg,
    fuel_kg: Math.max(0, currentFuel),
    cg_long_mm: hospState.cgLongMm,
    cg_lat_mm: hospState.cgLatMm,
    is_compliant: hospComp.isCompliant
  };

  // Leg 3: Hospital -> Base (NO Patient)
  const perf3 = interpolateCruisePerformance(spec, paFt, input.oatC, hospState.gwKg);
  const effTas3 = maxSpeedCap > 0 ? Math.min(perf3.tasKts, maxSpeedCap) : perf3.tasKts;
  const gs3 = effTas3 - input.headwindKts;
  const flyable3 = gs3 > 0;
  const leg3EteMin = flyable3 ? (d3Nm / gs3) * 60 : 0;
  const leg3Burn = (leg3EteMin / 60) * perf3.fuelFlowKgHr;
  const baseShutdownBurn = (baseShutdownMin / 60) * perf3.fuelFlowKgHr * spec.loiterFuelFactor;
  currentFuel -= leg3Burn + baseShutdownBurn;

  // Phase 3: Base Landing
  const ldgState = computeCgAtFuel(spec, Math.max(0, currentFuel), loadNoPatient);
  const ldgComp = evaluatePhaseCompliance(spec, ldgState);
  const phaseBase: HemsPhasePoint = {
    label: 'BASE',
    gross_weight_kg: ldgState.gwKg,
    fuel_kg: Math.max(0, currentFuel),
    cg_long_mm: ldgState.cgLongMm,
    cg_lat_mm: ldgState.cgLatMm,
    is_compliant: ldgComp.isCompliant
  };
  const zeroFuelState = computeCgAtFuel(spec, 0, loadNoPatient);

  // Fuel Reserves (§ 135.209)
  const restartBurnKg = lzRestartBurn + hospRestartBurn;
  const totalFuelBurnKg = input.fuelKg - currentFuel;
  const reserve20MinKg = (20 / 60) * perf3.fuelFlowKgHr;
  const reserveReqKg = (reserveReqMin / 60) * perf3.fuelFlowKgHr;
  const reserveMarginKg = currentFuel - reserveReqKg;
  const reserveMarginMin = perf3.fuelFlowKgHr > 0 ? (reserveMarginKg / perf3.fuelFlowKgHr) * 60 : 0;

  // Crew Duty Time (14 CFR § 135.267)
  const totalFlightTimeMin = leg1EteMin + leg2EteMin + leg3EteMin + lzLoiterMin + hospLoiterMin;
  const totalGroundTimeMin = baseStartupMin + coldLoadMin + coldUnloadMin + baseShutdownMin;
  const totalMissionTimeMin = totalFlightTimeMin + totalGroundTimeMin;
  const projectedDutyHr = crewDutyElapsedHr + totalMissionTimeMin / 60.0;
  const dutyMarginMin = (maxDutyHr - projectedDutyHr) * 60.0;
  const hotLoadSavingsReqMin = dutyMarginMin < 0 ? -dutyMarginMin : 0;

  const isWindFlyable = flyable1 && flyable2 && flyable3;
  const mbComps = [toComp, lzComp, hospComp, ldgComp];
  const firstMbFail = mbComps.find((c) => !c.isCompliant);

  if (firstMbFail) activeViolations.push(firstMbFail.limitingFactor);
  if (!isWindFlyable) activeViolations.push('UNFLYABLE_WIND');
  if (ogeMargin < 0) activeViolations.push('OGE_HOVER_SCENE_DEFICIT');
  if (igeMargin < 0) activeViolations.push('IGE_HOVER_DEFICIT');
  if (reserveMarginKg < 0) activeViolations.push(isIfr ? 'IFR_RESERVE_VIOLATION' : 'FAR_135_209_VFR_RESERVE_VIOLATION');
  if (projectedDutyHr > maxDutyHr + 1e-9) activeViolations.push('FAR_135_267_CREW_DUTY_EXCEEDED');

  let verdict: 'GO' | 'CAUTION' | 'NO-GO' = 'GO';
  let limitingFactor = 'NONE';
  let advisory = '';

  const mtowExcess = Math.max(0, toState.gwKg - spec.mtowKg, lzState.gwKg - spec.mtowKg);
  const requiredFuelOffloadKg = Math.ceil(Math.max(fuelTankExcessKg, mtowExcess, Math.max(0, -ogeMargin)));

  if (missingRequiredData) {
    verdict = 'NO-GO';
    limitingFactor = 'MISSING_REQUIRED_AIRCRAFT_DATA';
    advisory = 'FAIL-CLOSED: ENTER VERIFIED TAIL BEW, EMPTY CG, QNH & WINDS ALOFT OR SWITCH TO REP TAIL MODE';
  } else if (fuelTankExcessKg > 1e-6) {
    verdict = 'NO-GO';
    limitingFactor = 'FUEL_TANK_CAPACITY_EXCEEDED';
    advisory =
      projectedDutyHr > maxDutyHr + 1e-9
        ? `VERIFY AUX TANK (OR DEFUEL ${Math.ceil(fuelTankExcessKg)} KG) + HOT-LOAD SAVING >= ${Math.ceil(hotLoadSavingsReqMin)} MIN FOR § 135.267`
        : `FUEL EXCEEDS ${usableCapKg.toFixed(1)} KG STD TANK — ENABLE AUX TANK OR DEFUEL ${Math.ceil(fuelTankExcessKg)} KG`;
  } else if (firstMbFail) {
    verdict = 'NO-GO';
    limitingFactor = firstMbFail.limitingFactor;
    advisory = `DEFUEL ${requiredFuelOffloadKg} KG OR REBALANCE CABIN LOADOUT`;
  } else if (!isWindFlyable) {
    verdict = 'NO-GO';
    limitingFactor = 'UNFLYABLE_WIND';
    advisory = 'HEADWIND EXCEEDS OPERATIONAL SPEED CAP';
  } else if (ogeMargin < 0) {
    verdict = 'NO-GO';
    limitingFactor = 'OGE_HOVER_SCENE_DEFICIT';
    advisory = `DEFUEL ${requiredFuelOffloadKg} KG JET-A TO CLEAR LZ OGE HOVER CEILING`;
  } else if (igeMargin < 0) {
    verdict = 'NO-GO';
    limitingFactor = 'IGE_HOVER_DEFICIT';
    advisory = `DEFUEL ${Math.ceil(-igeMargin)} KG TO CLEAR IGE HOVER`;
  } else if (reserveMarginKg < 0) {
    verdict = 'NO-GO';
    limitingFactor = isIfr ? 'IFR_RESERVE_VIOLATION' : 'FAR_135_209_VFR_RESERVE_VIOLATION';
    advisory = `REFUEL +${Math.ceil(-reserveMarginKg)} KG OR PLAN EN-ROUTE FUEL STOP`;
  } else if (projectedDutyHr > maxDutyHr + 1e-9) {
    verdict = 'NO-GO';
    limitingFactor = 'FAR_135_267_CREW_DUTY_EXCEEDED';
    advisory = `HOT-LOAD SAVING >= ${Math.ceil(hotLoadSavingsReqMin)} MIN (EXACT ${hotLoadSavingsReqMin.toFixed(1)} MIN OVER 14.0 HR) OR ASSIGN RELIEF CREW`;
  } else if (dutyMarginMin < 30.0) {
    verdict = 'CAUTION';
    limitingFactor = 'NONE';
    advisory = `RAZOR-THIN § 135.267 DUTY MARGIN (${dutyMarginMin.toFixed(1)} MIN UNDER 14.0 HR) — CONSIDER HOT-LOAD`;
  }

  return {
    airframe: spec.modelName,
    verdict,
    limiting_factor: limitingFactor,
    is_feasible: verdict !== 'NO-GO',
    is_wind_flyable: isWindFlyable,
    pressure_altitude_ft: paFt,
    density_altitude_ft: daFt,
    max_ige_hover_weight_kg: maxIge,
    max_oge_hover_weight_kg: maxOge,
    max_oei_cat_a_weight_kg: maxOei,
    ige_margin_kg: igeMargin,
    oge_margin_kg: ogeMargin,
    oei_cat_a_margin_kg: oeiMargin,
    cruise_tas_kts: effTas1,
    rfm_cruise_tas_kts: rfmTas1,
    max_allowable_speed_kts: maxSpeedCap,
    cruise_fuel_flow_kg_hr: perf1.fuelFlowKgHr,
    hover_oge_fuel_flow_kg_hr: perf1.fuelFlowKgHr * spec.hoverFuelFactor,
    loiter_fuel_flow_kg_hr: perf1.fuelFlowKgHr * spec.loiterFuelFactor,
    groundspeed_kts: Math.max(0, gs1),
    true_heading_deg: 270.0,
    wind_correction_angle_deg: 0.0,
    headwind_component_kts: input.headwindKts,
    crosswind_component_kts: 0.0,
    leg_ete_minutes: totalMissionTimeMin,
    leg_fuel_burn_kg: totalFuelBurnKg,
    remaining_fuel_kg: currentFuel,
    reserve_fuel_20min_kg: reserve20MinKg,
    reserve_margin_kg: reserveMarginKg,
    total_distance_nm: totalDistanceNm,
    scene_hover_minutes: lzLoiterMin,
    total_ete_minutes: totalMissionTimeMin,
    total_fuel_burn_kg: totalFuelBurnKg,
    is_ifr_reserve: isIfr,
    reserve_required_minutes: reserveReqMin,
    reserve_margin_minutes: reserveMarginMin,
    crew_and_litter_kg: crewKg + patientKg,
    specialty_gear_kg: gearKg,
    landing_gross_weight_kg: ldgState.gwKg,
    landing_cg_long_mm: ldgState.cgLongMm,
    landing_cg_lat_mm: ldgState.cgLatMm,
    zero_fuel_weight_kg: zeroFuelState.gwKg,
    zero_fuel_cg_long_mm: zeroFuelState.cgLongMm,
    zero_fuel_cg_lat_mm: zeroFuelState.cgLatMm,
    ige_hover_ceiling_ft: computeHoverCeilingFt(lzState.gwKg, input.oatC, spec.paGrid, spec.oatGrid, spec.igeTable),
    oge_hover_ceiling_ft: computeHoverCeilingFt(lzState.gwKg, input.oatC, spec.paGrid, spec.oatGrid, spec.ogeTable),
    oei_cat_a_ceiling_ft: computeHoverCeilingFt(lzState.gwKg, input.oatC, spec.paGrid, spec.oatGrid, spec.oeiTable),
    required_fuel_offload_kg: requiredFuelOffloadKg,
    required_payload_reduction_kg: 0,
    additional_fuel_required_kg: reserveMarginKg < 0 ? Math.ceil(-reserveMarginKg) : 0,
    actionable_advisory: advisory,
    multi_leg_mode: true,
    distance_unit: distUnit,
    leg1_ete_min: leg1EteMin,
    leg2_ete_min: leg2EteMin,
    leg3_ete_min: leg3EteMin,
    total_flight_time_min: totalFlightTimeMin,
    total_ground_time_min: totalGroundTimeMin,
    crew_duty_elapsed_hr: crewDutyElapsedHr,
    projected_duty_hr: projectedDutyHr,
    max_duty_hr: maxDutyHr,
    duty_margin_min: dutyMarginMin,
    hot_load_savings_required_min: hotLoadSavingsReqMin,
    usable_fuel_capacity_kg: usableCapKg,
    fuel_tank_excess_kg: fuelTankExcessKg,
    restart_fuel_burn_kg: restartBurnKg,
    active_violations: activeViolations,
    assumed_parameters: assumedParams,
    phase_takeoff: phaseTakeoff,
    phase_lz_departure: phaseLz,
    phase_hospital_departure: phaseHosp,
    phase_base_landing: phaseBase,
    mass_balance: {
      is_gw_compliant: toState.gwKg >= spec.minFlightWeightKg && toState.gwKg <= spec.mtowKg && lzState.gwKg <= spec.mtowKg,
      is_long_cg_compliant: toComp.fwdMargin >= -1e-4 && toComp.aftMargin >= -1e-4 && lzComp.fwdMargin >= -1e-4 && lzComp.aftMargin >= -1e-4,
      is_lat_cg_compliant: toComp.leftMargin >= -1e-4 && toComp.rightMargin >= -1e-4 && lzComp.leftMargin >= -1e-4 && lzComp.rightMargin >= -1e-4,
      is_overall_compliant: !firstMbFail,
      limiting_factor: firstMbFail ? firstMbFail.limitingFactor : 'NONE',
      gross_weight_kg: toState.gwKg,
      cg_long_mm: toState.cgLongMm,
      cg_lat_mm: toState.cgLatMm,
      fwd_limit_mm: toComp.fwdLimit,
      aft_limit_mm: toComp.aftLimit,
      left_limit_mm: toComp.leftLimit,
      right_limit_mm: toComp.rightLimit,
      fwd_margin_mm: toComp.fwdMargin,
      aft_margin_mm: toComp.aftMargin,
      left_margin_mm: toComp.leftMargin,
      right_margin_mm: toComp.rightMargin
    }
  };
}

// -----------------------------------------------------------------------------
// Full Mission Kinematics & Trade-Off Mitigation Solver
// -----------------------------------------------------------------------------

export function evaluateLocalMissionKinematics(
  input: KinematicsPreset
): MissionKinematicsEvaluation {
  if (input.multiLegMode) {
    return evaluateMultiLegHemsMission(input);
  }
  const spec = getAirframeSpec(input.airframe);
  const legDistanceNm = Math.max(0, input.legDistanceNm ?? 45.0);
  const sceneHoverMinutes = Math.max(0, input.sceneHoverMinutes ?? 5.0);
  const isIfr = Boolean(input.isIfr);
  const reserveRequiredMinutes = isIfr ? 30.0 : 20.0;
  const warmupMinutes = 2.0;
  const helipadMinutes = 2.0;
  const load = resolveLoadAllocation(input);

  const paFt = computePressureAltitudeFt(input.fieldElevFt, input.qnhInHg);
  const daFt = computeDensityAltitudeFt(paFt, input.oatC);

  const takeoffState = computeCgAtFuel(spec, input.fuelKg, load);
  const totalGW = takeoffState.gwKg;
  const longCG = takeoffState.cgLongMm;
  const latCG = takeoffState.cgLatMm;

  const envWeights = spec.cgEnvelope.map((p) => p.gw);
  const fwdLimit = interp1d(
    totalGW,
    envWeights,
    spec.cgEnvelope.map((p) => p.fwd)
  );
  const aftLimit = interp1d(
    totalGW,
    envWeights,
    spec.cgEnvelope.map((p) => p.aft)
  );
  const latLimit = interp1d(
    totalGW,
    envWeights,
    spec.cgEnvelope.map((p) => p.lat)
  );
  const leftLimit = -latLimit;
  const rightLimit = latLimit;

  const fwdMargin = longCG - fwdLimit;
  const aftMargin = aftLimit - longCG;
  const leftMargin = latCG - leftLimit;
  const rightMargin = rightLimit - latCG;

  // Exact 2D Bilinear RFM Hover Weight Limits
  const maxIgeWeight = Math.min(
    spec.mtowKg,
    Math.max(0, interpolateGrid2D(paFt, input.oatC, spec.paGrid, spec.oatGrid, spec.igeTable))
  );
  const maxOgeWeight = Math.min(
    spec.mtowKg,
    Math.max(0, interpolateGrid2D(paFt, input.oatC, spec.paGrid, spec.oatGrid, spec.ogeTable))
  );
  const maxOeiWeight = Math.min(
    spec.mtowKg,
    Math.max(0, interpolateGrid2D(paFt, input.oatC, spec.paGrid, spec.oatGrid, spec.oeiTable))
  );

  const igeMargin = maxIgeWeight - totalGW;
  const ogeMargin = maxOgeWeight - totalGW;
  const oeiMargin = maxOeiWeight - totalGW;

  const igeCeilingFt = computeHoverCeilingFt(
    totalGW,
    input.oatC,
    spec.paGrid,
    spec.oatGrid,
    spec.igeTable
  );
  const ogeCeilingFt = computeHoverCeilingFt(
    totalGW,
    input.oatC,
    spec.paGrid,
    spec.oatGrid,
    spec.ogeTable
  );
  const oeiCeilingFt = computeHoverCeilingFt(
    totalGW,
    input.oatC,
    spec.paGrid,
    spec.oatGrid,
    spec.oeiTable
  );

  // 3D Cruise Performance + Wind Triangle + 7-Leg Burn + § 135.209 Fuel Reserve
  const { tasKts: cruiseTasKts, fuelFlowKgHr: cruiseFfKgHr } = interpolateCruisePerformance(
    spec,
    paFt,
    input.oatC,
    totalGW
  );
  const hoverOgeFf = cruiseFfKgHr * spec.hoverFuelFactor;
  const loiterFf = cruiseFfKgHr * spec.loiterFuelFactor;

  const groundspeedKts = Math.max(20.0, cruiseTasKts - input.headwindKts);
  const isWindFlyable = cruiseTasKts - input.headwindKts > 20.0;
  const cruiseEteMinutes = (legDistanceNm / groundspeedKts) * 60.0;
  const totalEteMinutes = warmupMinutes + cruiseEteMinutes + sceneHoverMinutes + helipadMinutes;
  const missionFuelBurnKg =
    (warmupMinutes / 60.0) * loiterFf +
    (cruiseEteMinutes / 60.0) * cruiseFfKgHr +
    ((sceneHoverMinutes + helipadMinutes) / 60.0) * hoverOgeFf;

  const remainingFuelKg = input.fuelKg - missionFuelBurnKg;
  const reserve20MinKg = (20.0 / 60.0) * cruiseFfKgHr;
  const reserveRequiredKg = (reserveRequiredMinutes / 60.0) * cruiseFfKgHr;
  const reserveMarginKg = remainingFuelKg - reserveRequiredKg;
  const reserveMarginMinutes = cruiseFfKgHr > 0 ? (reserveMarginKg / cruiseFfKgHr) * 60.0 : 0.0;

  // Landing & Zero-Fuel Burn Vector States
  const landingFuelKg = Math.max(0, remainingFuelKg);
  const landingState = computeCgAtFuel(spec, landingFuelKg, load);
  const zeroFuelState = computeCgAtFuel(spec, 0, load);

  const ldgFwdLimit = interp1d(
    landingState.gwKg,
    envWeights,
    spec.cgEnvelope.map((p) => p.fwd)
  );
  const ldgAftLimit = interp1d(
    landingState.gwKg,
    envWeights,
    spec.cgEnvelope.map((p) => p.aft)
  );
  const ldgLatLimit = interp1d(
    landingState.gwKg,
    envWeights,
    spec.cgEnvelope.map((p) => p.lat)
  );
  const ldgFwdMargin = landingState.cgLongMm - ldgFwdLimit;
  const ldgAftMargin = ldgAftLimit - landingState.cgLongMm;
  const ldgLatMargin = ldgLatLimit - Math.abs(landingState.cgLatMm);

  const isGwOk = totalGW >= spec.minFlightWeightKg && totalGW <= spec.mtowKg;
  const isLongOk = fwdMargin >= -1e-4 && aftMargin >= -1e-4 && ldgFwdMargin >= -1e-4 && ldgAftMargin >= -1e-4;
  const isLatOk = leftMargin >= -1e-4 && rightMargin >= -1e-4 && ldgLatMargin >= -1e-4;
  const isOverallCompliant = isGwOk && isLongOk && isLatOk;

  // Limiting factor & verdict (MTOW, CG, OGE/IGE Hover, § 135.209 Fuel Reserve)
  let mbLimitingFactor = 'NONE';
  if (totalGW > spec.mtowKg) {
    mbLimitingFactor = 'MTOW_EXCEEDED';
  } else if (totalGW < spec.minFlightWeightKg) {
    mbLimitingFactor = 'MIN_WEIGHT_VIOLATION';
  } else if (!isLongOk) {
    const worstFwd = Math.min(fwdMargin, ldgFwdMargin);
    mbLimitingFactor =
      worstFwd < 0 ? 'LONGITUDINAL_CG_FORWARD_EXCEEDED' : 'LONGITUDINAL_CG_AFT_EXCEEDED';
  } else if (!isLatOk) {
    mbLimitingFactor = leftMargin < 0 ? 'LATERAL_CG_LEFT_EXCEEDED' : 'LATERAL_CG_RIGHT_EXCEEDED';
  }

  let limitingFactor = mbLimitingFactor;
  let verdict: 'GO' | 'CAUTION' | 'NO-GO' = 'GO';

  if (!isOverallCompliant) {
    verdict = 'NO-GO';
  } else if (!isWindFlyable) {
    verdict = 'NO-GO';
    limitingFactor = 'UNFLYABLE_WIND';
  } else if (ogeMargin < 0) {
    verdict = 'NO-GO';
    limitingFactor = 'OGE_HOVER_SCENE_DEFICIT';
  } else if (igeMargin < 0) {
    verdict = 'NO-GO';
    limitingFactor = 'IGE_HOVER_DEFICIT';
  } else if (reserveMarginKg < 0) {
    verdict = 'NO-GO';
    limitingFactor = isIfr ? 'IFR_RESERVE_VIOLATION' : 'FAR_135_209_VFR_RESERVE_VIOLATION';
  }

  // Actionable Trade-Off Telemetry Solver
  const maxAllowableGw = Math.min(spec.mtowKg, maxOgeWeight, maxIgeWeight);
  const weightExcessKg = Math.max(0, totalGW - maxAllowableGw);

  let requiredFuelOffloadKg = 0;
  let requiredPayloadReductionKg = 0;
  let additionalFuelRequiredKg = 0;
  let actionableAdvisory = '';

  const roundUpKg = (val: number) => Math.max(0, Math.ceil(val - 1e-6));

  // Solve minimum fuel required to fly 7-leg mission + § 135.209 statutory reserve
  const solveMinFuelForBaseWeight = (baseMassNoFuelKg: number): number => {
    let estFuel = missionFuelBurnKg + reserveRequiredKg;
    for (let i = 0; i < 4; i++) {
      const testGw = baseMassNoFuelKg + estFuel;
      const perf = interpolateCruisePerformance(spec, paFt, input.oatC, testGw);
      const gs = Math.max(20.0, perf.tasKts - input.headwindKts);
      const cruiseBurn = (legDistanceNm / gs) * perf.fuelFlowKgHr;
      const hoverBurn = ((sceneHoverMinutes + helipadMinutes) / 60.0) * perf.fuelFlowKgHr * spec.hoverFuelFactor;
      const warmBurn = (warmupMinutes / 60.0) * perf.fuelFlowKgHr * spec.loiterFuelFactor;
      const res = (reserveRequiredMinutes / 60.0) * perf.fuelFlowKgHr;
      estFuel = cruiseBurn + hoverBurn + warmBurn + res;
    }
    return estFuel;
  };

  if (weightExcessKg > 1e-4) {
    // Overweight against MTOW / OGE / IGE hover ceiling
    const minMissionFuelAtLimit = solveMinFuelForBaseWeight(totalGW - input.fuelKg);
    const maxDefuelable = Math.max(0, input.fuelKg - Math.ceil(minMissionFuelAtLimit));

    if (weightExcessKg <= maxDefuelable) {
      requiredFuelOffloadKg = roundUpKg(weightExcessKg);
      actionableAdvisory = `DEFUEL ${requiredFuelOffloadKg} KG JET-A TO CLEAR ${
        totalGW > spec.mtowKg ? 'MTOW' : 'OGE HOVER CEILING'
      }`;
    } else {
      requiredFuelOffloadKg = Math.floor(maxDefuelable);
      const remainingDeficit = weightExcessKg - requiredFuelOffloadKg;
      requiredPayloadReductionKg = roundUpKg(remainingDeficit);
      if (requiredFuelOffloadKg > 0) {
        actionableAdvisory = `DEFUEL ${requiredFuelOffloadKg} KG & OFFLOAD ${requiredPayloadReductionKg} KG PAYLOAD`;
      } else {
        actionableAdvisory = `OFFLOAD ${requiredPayloadReductionKg} KG PAYLOAD TO CLEAR ${
          totalGW > spec.mtowKg ? 'MTOW' : 'OGE HOVER CEILING'
        }`;
      }
    }
  } else if (reserveMarginKg < -1e-4) {
    // § 135.209 Fuel Reserve Deficit
    const baseMassNoFuel = totalGW - input.fuelKg;
    const minFuelNeeded = solveMinFuelForBaseWeight(baseMassNoFuel);
    additionalFuelRequiredKg = roundUpKg(minFuelNeeded - input.fuelKg);

    const projectedGw = totalGW + additionalFuelRequiredKg;
    const projectedFuel = input.fuelKg + additionalFuelRequiredKg;

    if (projectedFuel > spec.usableFuelCapacityKg) {
      actionableAdvisory = `REFUEL +${additionalFuelRequiredKg} KG EXCEEDS ${spec.usableFuelCapacityKg} KG TANK CAP — DIVERT OR REDUCE HOVER`;
    } else if (projectedGw > maxAllowableGw) {
      requiredPayloadReductionKg = roundUpKg(projectedGw - maxAllowableGw);
      actionableAdvisory = `REFUEL +${additionalFuelRequiredKg} KG & OFFLOAD ${requiredPayloadReductionKg} KG PAYLOAD FOR §135.209`;
    } else {
      actionableAdvisory = `REFUEL +${additionalFuelRequiredKg} KG JET-A FOR § 135.209 ${reserveRequiredMinutes}-MIN RESERVE`;
    }
  } else if (!isLongOk) {
    const worstFwd = Math.min(fwdMargin, ldgFwdMargin);
    const worstAft = Math.min(aftMargin, ldgAftMargin);
    actionableAdvisory =
      worstFwd < 0
        ? `CG ${Math.abs(worstFwd).toFixed(0)} MM FWD OF LIMIT — SHIFT LOAD AFT`
        : `CG ${Math.abs(worstAft).toFixed(0)} MM AFT OF LIMIT — SHIFT LOAD FWD`;
  } else if (!isLatOk) {
    actionableAdvisory =
      leftMargin < 0
        ? `LATERAL CG ${Math.abs(leftMargin).toFixed(0)} MM LEFT — REBALANCE CABIN`
        : `LATERAL CG ${Math.abs(rightMargin).toFixed(0)} MM RIGHT — REBALANCE CABIN`;
  }

  return {
    airframe: spec.modelName,
    verdict,
    limiting_factor: limitingFactor,
    is_feasible: verdict !== 'NO-GO',
    is_wind_flyable: isWindFlyable,
    pressure_altitude_ft: paFt,
    density_altitude_ft: daFt,
    max_ige_hover_weight_kg: maxIgeWeight,
    max_oge_hover_weight_kg: maxOgeWeight,
    max_oei_cat_a_weight_kg: maxOeiWeight,
    ige_margin_kg: igeMargin,
    oge_margin_kg: ogeMargin,
    oei_cat_a_margin_kg: oeiMargin,
    cruise_tas_kts: cruiseTasKts,
    cruise_fuel_flow_kg_hr: cruiseFfKgHr,
    hover_oge_fuel_flow_kg_hr: hoverOgeFf,
    loiter_fuel_flow_kg_hr: loiterFf,
    groundspeed_kts: groundspeedKts,
    true_heading_deg: 268.0,
    wind_correction_angle_deg: -2.0,
    headwind_component_kts: input.headwindKts,
    crosswind_component_kts: -5.0,
    leg_ete_minutes: totalEteMinutes,
    leg_fuel_burn_kg: missionFuelBurnKg,
    remaining_fuel_kg: remainingFuelKg,
    reserve_fuel_20min_kg: reserve20MinKg,
    reserve_margin_kg: reserveMarginKg,
    total_distance_nm: legDistanceNm,
    scene_hover_minutes: sceneHoverMinutes,
    total_ete_minutes: totalEteMinutes,
    total_fuel_burn_kg: missionFuelBurnKg,
    is_ifr_reserve: isIfr,
    reserve_required_minutes: reserveRequiredMinutes,
    reserve_margin_minutes: reserveMarginMinutes,
    crew_and_litter_kg: load.crewAndLitterKg,
    specialty_gear_kg: load.rackKg,
    landing_gross_weight_kg: landingState.gwKg,
    landing_cg_long_mm: landingState.cgLongMm,
    landing_cg_lat_mm: landingState.cgLatMm,
    zero_fuel_weight_kg: zeroFuelState.gwKg,
    zero_fuel_cg_long_mm: zeroFuelState.cgLongMm,
    zero_fuel_cg_lat_mm: zeroFuelState.cgLatMm,
    ige_hover_ceiling_ft: igeCeilingFt,
    oge_hover_ceiling_ft: ogeCeilingFt,
    oei_cat_a_ceiling_ft: oeiCeilingFt,
    required_fuel_offload_kg: requiredFuelOffloadKg,
    required_payload_reduction_kg: requiredPayloadReductionKg,
    additional_fuel_required_kg: additionalFuelRequiredKg,
    actionable_advisory: actionableAdvisory,
    mass_balance: {
      is_gw_compliant: isGwOk,
      is_long_cg_compliant: isLongOk,
      is_lat_cg_compliant: isLatOk,
      is_overall_compliant: isOverallCompliant,
      limiting_factor: mbLimitingFactor,
      gross_weight_kg: totalGW,
      cg_long_mm: longCG,
      cg_lat_mm: latCG,
      fwd_limit_mm: fwdLimit,
      aft_limit_mm: aftLimit,
      left_limit_mm: leftLimit,
      right_limit_mm: rightLimit,
      fwd_margin_mm: fwdMargin,
      aft_margin_mm: aftMargin,
      left_margin_mm: leftMargin,
      right_margin_mm: rightMargin
    }
  };
}
