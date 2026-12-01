import { writable } from 'svelte/store';
import {
  ServerEvent,
  type ServerEnvelope,
  type METAR,
  type WeatherHazard,
  type ComplianceReport
} from '../types/envelope';
import type { TraumaTeamWebSocketRouter } from '../websocket';
import { activeCorridor, regulatoryContext, defaultRegulatoryContext } from '../stores/verdict';
import { activeHazards } from '../stores/weather';
import {
  kinematicsPresetStore,
  latestKinematics,
  type KinematicsPreset
} from '../stores/kinematics';
import { evaluateLocalMissionKinematics, getAirframeFfiId } from '../rfmPhysics';
import { computeCorridorDistanceNm } from '../stations';
import {
  celsiusToFahrenheit,
  fahrenheitToCelsius,
  gallonsToJetAKg,
  jetAKgToGallons,
  KG_TO_LBS,
  LBS_TO_KG
} from '../stores/units';

export type PresetScenarioKey = keyof typeof FIXTURE_SCENARIOS;

export const activeScenarioKey = writable<string | null>('REAL_TEST_CASE_EC135');

/**
 * Deterministic NOAA AWC & FAA 14 CFR Part 135 Subpart L Simulation Fixtures
 * Mirrors `services/weather_ingest/pkg/noaa/fixtures.go` so the dispatcher dashboard
 * can be inspected and audited immediately even when offline.
 */

export const FIXTURE_METARS: Record<string, METAR> = {
  KAPA: {
    station_id: 'KAPA',
    observation_time_utc: '2026-11-05T05:50:00Z',
    wind_dir_deg: 180,
    wind_speed_kts: 10,
    wind_gust_kts: 0,
    is_variable_wind: false,
    visibility_sm: 10,
    visibility_less_than: false,
    visibility_greater_than: false,
    ceiling_agl_ft: 25000,
    has_ceiling: false,
    cloud_layers: [{ coverage: 'SCT', base_ft_agl: 5000, is_ceiling: false }],
    temperature_c: 18,
    dewpoint_c: 4,
    altimeter_inhg: 29.95,
    present_weather: [],
    flight_category: 'VFR',
    density_altitude_ft: 6840,
    pressure_altitude_ft: 5855,
    raw_text: 'KAPA 050550Z 18010KT 10SM SCT050 18/04 A2995 RMK AO2 SLP134'
  },
  KDEN: {
    station_id: 'KDEN',
    observation_time_utc: '2026-11-05T05:50:00Z',
    wind_dir_deg: 280,
    wind_speed_kts: 14,
    wind_gust_kts: 0,
    is_variable_wind: false,
    visibility_sm: 10,
    visibility_less_than: false,
    visibility_greater_than: false,
    ceiling_agl_ft: 10000,
    has_ceiling: true,
    cloud_layers: [{ coverage: 'BKN', base_ft_agl: 10000, is_ceiling: true }],
    temperature_c: 15,
    dewpoint_c: -5,
    altimeter_inhg: 30.1,
    present_weather: [],
    flight_category: 'VFR',
    density_altitude_ft: 5910,
    pressure_altitude_ft: 5255,
    raw_text: 'KDEN 050550Z 28014KT 10SM BKN100 15/M05 A3010 RMK AO2'
  },
  KLXV: {
    station_id: 'KLXV',
    observation_time_utc: '2026-11-05T05:50:00Z',
    wind_dir_deg: 260,
    wind_speed_kts: 12,
    wind_gust_kts: 0,
    is_variable_wind: false,
    visibility_sm: 10,
    visibility_less_than: false,
    visibility_greater_than: false,
    ceiling_agl_ft: 25000,
    has_ceiling: false,
    cloud_layers: [{ coverage: 'SCT', base_ft_agl: 8000, is_ceiling: false }],
    temperature_c: 28,
    dewpoint_c: 2,
    altimeter_inhg: 29.7,
    present_weather: [],
    flight_category: 'VFR',
    density_altitude_ft: 13628,
    pressure_altitude_ft: 10140,
    raw_text: 'KLXV 050550Z 26012KT 10SM SCT080 28/02 A2970 RMK AO2'
  },
  KASE: {
    station_id: 'KASE',
    observation_time_utc: '2026-11-05T05:50:00Z',
    wind_dir_deg: 340,
    wind_speed_kts: 5,
    wind_gust_kts: 0,
    is_variable_wind: false,
    visibility_sm: 2,
    visibility_less_than: false,
    visibility_greater_than: false,
    ceiling_agl_ft: 900,
    has_ceiling: true,
    cloud_layers: [{ coverage: 'OVC', base_ft_agl: 900, is_ceiling: true }],
    temperature_c: 0,
    dewpoint_c: -1,
    altimeter_inhg: 29.85,
    present_weather: ['BR'],
    flight_category: 'IFR',
    density_altitude_ft: 7910,
    pressure_altitude_ft: 7890,
    raw_text: 'KASE 050550Z 34005KT 2SM OVC009 00/M01 A2985 RMK AO2'
  },
  KBJC: {
    station_id: 'KBJC',
    observation_time_utc: '2026-11-05T05:50:00Z',
    wind_dir_deg: 0,
    wind_speed_kts: 3,
    wind_gust_kts: 0,
    is_variable_wind: true,
    visibility_sm: 0.5,
    visibility_less_than: false,
    visibility_greater_than: false,
    ceiling_agl_ft: 200,
    has_ceiling: true,
    cloud_layers: [{ coverage: 'VV', base_ft_agl: 200, is_ceiling: true }],
    temperature_c: 1,
    dewpoint_c: 1,
    altimeter_inhg: 30.05,
    present_weather: ['FG'],
    flight_category: 'LIFR',
    density_altitude_ft: 4920,
    pressure_altitude_ft: 5535,
    raw_text: 'KBJC 050550Z VRB03KT 1/2SM FG VV002 01/01 A3005 RMK AO2'
  }
};

export const FIXTURE_HAZARDS: WeatherHazard[] = [
  {
    hazard_id: 'SIGE-15E',
    advisory_id: 'CONVECTIVE SIGMET 15E',
    hazard_type: 'CONVECTIVE_SIGMET',
    severity: 'SEVERE',
    valid_from: '2026-11-05T05:55:00Z',
    valid_until: '2026-11-05T07:55:00Z',
    summary: 'LINE SEV TS 30 NM WIDE MOV FROM 26025KT. TOPS ABV FL450. HAIL TO 2 IN...WIND GUSTS TO 60KT POSS.',
    min_alt_ft: 0,
    max_alt_ft: 45000,
    polygon: [
      { latitude: 41.15, longitude: -104.8 },
      { latitude: 41.1, longitude: -103.0 },
      { latitude: 40.15, longitude: -103.2 }
    ],
    active: true,
    raw_text: 'WSUS31 KKCI 050555 SIGE CONVECTIVE SIGMET 15E VALID UNTIL 0755Z CO WY NE'
  },
  {
    hazard_id: 'NOV-2',
    advisory_id: 'SIGMET NOVEMBER 2',
    hazard_type: 'SEVERE_TURBULENCE',
    severity: 'SEVERE',
    valid_from: '2026-11-05T06:00:00Z',
    valid_until: '2026-11-05T10:00:00Z',
    summary: 'SEV TURB BTWN FL180 AND FL360. REPORTED BY B737.',
    min_alt_ft: 18000,
    max_alt_ft: 36000,
    polygon: [],
    active: true,
    raw_text: 'WSUS01 KKCI 050600 DEN WS 050600 SIGMET NOVEMBER 2 VALID UNTIL 051000 CO WY'
  },
  {
    hazard_id: 'SIGE-22E',
    advisory_id: 'CONVECTIVE SIGMET 22E',
    hazard_type: 'CONVECTIVE_SIGMET',
    severity: 'SEVERE',
    valid_from: '2026-11-05T05:55:00Z',
    valid_until: '2026-11-05T07:55:00Z',
    summary: 'LINE SEV TS 25 NM WIDE MOV FROM 24030KT. TOPS ABV FL450. HAIL TO 2 IN...WIND GUSTS TO 60KT POSS.',
    min_alt_ft: 0,
    max_alt_ft: 45000,
    polygon: [
      { latitude: 43.20, longitude: -71.80 },
      { latitude: 43.15, longitude: -71.10 },
      { latitude: 42.70, longitude: -71.15 },
      { latitude: 42.75, longitude: -71.85 }
    ],
    active: true,
    raw_text: 'WSUS31 KKCI 050555 SIGE CONVECTIVE SIGMET 22E VALID UNTIL 0755Z NH MA ME TOPS ABV FL450'
  }
];

export const FIXTURE_SCENARIOS: Record<string, ComplianceReport> = {
  NOMINAL_GO: {
    is_compliant: true,
    verdict: 'APPROVED',
    limiting_factor: 'LIMITING_FACTOR_NONE',
    worst_ceiling_ft: 10000,
    worst_visibility_sm: 10.0,
    min_required_ceiling_ft: 1000,
    min_required_vis_sm: 3.0,
    ceiling_margin_ft: 9000,
    vis_margin_sm: 7.0,
    legal_rule_applied: '14 CFR § 135.609 Table 1 (Mountainous Day Cross-Country VFR)',
    explanation: 'All corridor stations (KAPA, KDEN, KLXV) exceed § 135.609 Table 1 VFR minimums (1000 ft / 3.0 SM) with positive obstacle clearance under § 135.615.',
    station_reports: [
      {
        station_id: 'KAPA',
        is_compliant: true,
        actual_ceiling_ft: 25000,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 24000,
        actual_vis_sm: 10,
        required_vis_sm: 3,
        vis_margin_sm: 7,
        category: 'VFR',
        explanation: 'COMPLIANT: Ceiling 25000 ft (+24000 ft), Vis 10.0 SM (+7.0 SM)'
      },
      {
        station_id: 'KDEN',
        is_compliant: true,
        actual_ceiling_ft: 10000,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 9000,
        actual_vis_sm: 10,
        required_vis_sm: 3,
        vis_margin_sm: 7,
        category: 'VFR',
        explanation: 'COMPLIANT: Ceiling 10000 ft (+9000 ft), Vis 10.0 SM (+7.0 SM)'
      },
      {
        station_id: 'KLXV',
        is_compliant: true,
        actual_ceiling_ft: 25000,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 24000,
        actual_vis_sm: 10,
        required_vis_sm: 3,
        vis_margin_sm: 7,
        category: 'VFR',
        explanation: 'COMPLIANT: Ceiling 25000 ft (+24000 ft), Vis 10.0 SM (+7.0 SM)'
      }
    ],
    active_hazards: [],
    evaluation_time_utc: '2026-11-05T20:15:00Z',
    audit_trace: [
      '[RULE] 14 CFR § 135.609 Table 1: Mountainous=true, Day=true, Local=false -> Req 1000ft / 3.0SM',
      '[STN:KAPA] Ceiling=25000ft (>=1000ft), Vis=10.0SM (>=3.0SM) -> PASS',
      '[STN:KDEN] Ceiling=10000ft (>=1000ft), Vis=10.0SM (>=3.0SM) -> PASS',
      '[STN:KLXV] Ceiling=25000ft (>=1000ft), Vis=10.0SM (>=3.0SM) -> PASS',
      '[RULE] 14 CFR § 135.615 Obstacle Clearance: Cruise 11500ft MSL vs Highest Obstacle 10200ft MSL (+1300ft >= 300ft Day Req) -> PASS',
      '[VERDICT] APPROVED (All regulatory gates satisfied)'
    ]
  },

  HIGH_DA_KLXV: {
    is_compliant: false,
    verdict: 'NO-GO',
    limiting_factor: 'OGE_HOVER_SCENE_DEFICIT',
    worst_ceiling_ft: 25000,
    worst_visibility_sm: 10.0,
    min_required_ceiling_ft: 1000,
    min_required_vis_sm: 3.0,
    ceiling_margin_ft: 24000,
    vis_margin_sm: 7.0,
    legal_rule_applied: 'RFM OGE Hover Ceiling @ 13,781 ft DA (KLXV 9,927 ft MSL, 28°C, 29.70 inHg)',
    explanation:
      'NO-GO (OGE_HOVER_SCENE_DEFICIT): Leadville KLXV (9,927 ft MSL @ 28°C -> 13,781 ft DA) caps Airbus H145 OGE hover at 2,834 kg vs 3,122 kg GW (-288 kg deficit). DEFUEL 289 KG JET-A TO CLEAR OGE HOVER CEILING.',
    station_reports: [
      {
        station_id: 'KAPA',
        is_compliant: true,
        actual_ceiling_ft: 25000,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 24000,
        actual_vis_sm: 10,
        required_vis_sm: 3,
        vis_margin_sm: 7,
        category: 'VFR',
        explanation: 'COMPLIANT: Ceiling 25000 ft (+24000 ft), Vis 10.0 SM (+7.0 SM)'
      },
      {
        station_id: 'KLXV',
        is_compliant: true,
        actual_ceiling_ft: 25000,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 24000,
        actual_vis_sm: 10,
        required_vis_sm: 3,
        vis_margin_sm: 7,
        category: 'VFR',
        explanation: 'WX VFR COMPLIANT — RFM OGE DEFICIT: 13,781 ft DA (-288 kg OGE margin)'
      }
    ],
    active_hazards: [],
    evaluation_time_utc: '2026-11-05T20:15:15Z',
    audit_trace: [
      '[RULE] 14 CFR § 135.609 Table 1: Mountainous=true, Day=true, Local=false -> Req 1000ft / 3.0SM',
      '[STN:KAPA] Ceiling=25000ft (>=1000ft), Vis=10.0SM (>=3.0SM) -> PASS',
      '[STN:KLXV] Ceiling=25000ft (>=1000ft), Vis=10.0SM (>=3.0SM) -> WX PASS',
      '[ATMOS:KLXV] Elev 9927ft MSL, QNH 29.70 inHg, OAT 28°C -> PA=10132ft, DA=13781ft',
      '[RFM:H145] Max OGE Hover Weight=2834kg vs Gross Weight=3122kg -> DEFICIT -288kg (OGE_HOVER_SCENE_DEFICIT)',
      '[MITIGATION] DEFUEL 289 KG JET-A TO CLEAR OGE HOVER CEILING',
      '[VERDICT] NO-GO (OGE_HOVER_SCENE_DEFICIT)'
    ]
  },

  MARGINAL_CAUTION: {
    is_compliant: true,
    verdict: 'MARGINAL',
    limiting_factor: 'LIMITING_FACTOR_NONE',
    worst_ceiling_ft: 1100,
    worst_visibility_sm: 3.2,
    min_required_ceiling_ft: 1000,
    min_required_vis_sm: 3.0,
    ceiling_margin_ft: 100,
    vis_margin_sm: 0.2,
    legal_rule_applied: '14 CFR § 135.609 Table 1 (Mountainous Night Cross-Country w/ NVG/HTAWS)',
    explanation: 'Corridor is legally compliant under § 135.609 NVG relief (1000 ft / 3.0 SM), but KDEN ceiling margin (+100 ft) is within the 200 ft operational caution buffer.',
    station_reports: [
      {
        station_id: 'KAPA',
        is_compliant: true,
        actual_ceiling_ft: 4500,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 3500,
        actual_vis_sm: 8,
        required_vis_sm: 3,
        vis_margin_sm: 5,
        category: 'VFR',
        explanation: 'COMPLIANT: Ceiling 4500 ft (+3500 ft), Vis 8.0 SM (+5.0 SM)'
      },
      {
        station_id: 'KDEN',
        is_compliant: true,
        actual_ceiling_ft: 1100,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 100,
        actual_vis_sm: 3.2,
        required_vis_sm: 3,
        vis_margin_sm: 0.2,
        category: 'MVFR',
        explanation: 'MARGINAL: Ceiling 1100 ft (+100 ft buffer), Vis 3.2 SM (+0.2 SM)'
      }
    ],
    active_hazards: [],
    evaluation_time_utc: '2026-11-05T20:15:30Z',
    audit_trace: [
      '[RULE] 14 CFR § 135.609 Table 1: Mountainous=true, Day=false, Local=false, NVG=true -> Req 1000ft / 3.0SM',
      '[STN:KAPA] Ceiling=4500ft (>=1000ft), Vis=8.0SM (>=3.0SM) -> PASS',
      '[STN:KDEN] Ceiling=1100ft (>=1000ft), Vis=3.2SM (>=3.0SM) -> PASS (CAUTION MARGIN +100ft)',
      '[VERDICT] MARGINAL (Legal minimums met; narrow operational buffer)'
    ]
  },

  ASPEN_BELOW_MINIMUMS: {
    is_compliant: false,
    verdict: 'BELOW_MINIMUMS',
    limiting_factor: 'FAR_135_609_CEILING_BELOW_MINIMUMS',
    worst_ceiling_ft: 900,
    worst_visibility_sm: 2.0,
    min_required_ceiling_ft: 1000,
    min_required_vis_sm: 3.0,
    ceiling_margin_ft: -100,
    vis_margin_sm: -1.0,
    legal_rule_applied: '14 CFR § 135.609 Table 1 (Mountainous Night Cross-Country w/ NVG)',
    explanation: 'DISPATCH PROHIBITED VFR: Destination KASE reports 900 ft OVC (-100 ft deficit vs 1000 ft req) and 2.0 SM visibility (-1.0 SM deficit vs 3.0 SM req).',
    station_reports: [
      {
        station_id: 'KAPA',
        is_compliant: true,
        actual_ceiling_ft: 25000,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 24000,
        actual_vis_sm: 10,
        required_vis_sm: 3,
        vis_margin_sm: 7,
        category: 'VFR',
        explanation: 'COMPLIANT: Ceiling 25000 ft (+24000 ft), Vis 10.0 SM (+7.0 SM)'
      },
      {
        station_id: 'KASE',
        is_compliant: false,
        actual_ceiling_ft: 900,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: -100,
        actual_vis_sm: 2,
        required_vis_sm: 3,
        vis_margin_sm: -1,
        category: 'IFR',
        explanation: 'VIOLATION: Ceiling 900 ft < 1000 ft req (-100 ft); Vis 2.0 SM < 3.0 SM req (-1.0 SM)'
      }
    ],
    active_hazards: FIXTURE_HAZARDS,
    evaluation_time_utc: '2026-11-05T20:16:00Z',
    audit_trace: [
      '[RULE] 14 CFR § 135.609 Table 1: Mountainous=true, Day=false, Local=false, NVG=true -> Req 1000ft / 3.0SM',
      '[STN:KAPA] Ceiling=25000ft (>=1000ft), Vis=10.0SM (>=3.0SM) -> PASS',
      '[STN:KASE] Ceiling=900ft (<1000ft) -> FAIL (FAR_135_609_CEILING_BELOW_MINIMUMS)',
      '[STN:KASE] Vis=2.0SM (<3.0SM) -> FAIL (FAR_135_609_VISIBILITY_BELOW_MINIMUMS)',
      '[VERDICT] BELOW_MINIMUMS (VFR dispatch legally prohibited)'
    ]
  },

  IFR_TRANSITION_REQUIRED: {
    is_compliant: true,
    verdict: 'IFR_REQUIRED',
    limiting_factor: 'FAR_135_609_CEILING_BELOW_MINIMUMS',
    worst_ceiling_ft: 900,
    worst_visibility_sm: 2.0,
    min_required_ceiling_ft: 1000,
    min_required_vis_sm: 3.0,
    ceiling_margin_ft: -100,
    vis_margin_sm: -1.0,
    legal_rule_applied: '14 CFR § 135.611 (HAA IFR Operations w/ Valid Alternate)',
    explanation: 'VFR corridor below § 135.609 minimums at KASE (900 ft / 2.0 SM), but aircraft/crew are IFR-certified with verified § 135.611 alternate. IFR clearance required.',
    station_reports: [
      {
        station_id: 'KAPA',
        is_compliant: true,
        actual_ceiling_ft: 25000,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: 24000,
        actual_vis_sm: 10,
        required_vis_sm: 3,
        vis_margin_sm: 7,
        category: 'VFR',
        explanation: 'COMPLIANT: VFR departure legal'
      },
      {
        station_id: 'KASE',
        is_compliant: false,
        actual_ceiling_ft: 900,
        required_ceiling_ft: 1000,
        ceiling_margin_ft: -100,
        actual_vis_sm: 2,
        required_vis_sm: 3,
        vis_margin_sm: -1,
        category: 'IFR',
        explanation: 'VFR BELOW MINS: Qualifying for § 135.611 IFR Approach & Alternate'
      }
    ],
    active_hazards: [],
    evaluation_time_utc: '2026-11-05T20:16:30Z',
    audit_trace: [
      '[RULE] 14 CFR § 135.609 VFR Check -> FAIL at KASE (900ft / 2.0SM)',
      '[RULE] 14 CFR § 135.611 IFR Fallback: IFR_Certified=true, IFR_Alternate=true -> PASS',
      '[VERDICT] IFR_REQUIRED (Authorized under Part 135 Subpart L IFR)'
    ]
  },

  NEW_ENGLAND_SIGMET: {
    is_compliant: false,
    verdict: 'DISQUALIFIED',
    limiting_factor: 'ACTIVE_CONVECTIVE_SIGMET',
    worst_ceiling_ft: 4500,
    worst_visibility_sm: 4.0,
    min_required_ceiling_ft: 800,
    min_required_vis_sm: 2.0,
    ceiling_margin_ft: 3700,
    vis_margin_sm: 2.0,
    legal_rule_applied: 'FAA Safety Directive: Active Convective Storm Hazard',
    explanation: 'DISQUALIFIED: Flight corridor intersects active Convective SIGMET 22E (NH/MA/ME): LINE SEV TS 25 NM WIDE MOV FROM 24030KT. Severe storms blocking KMHT corridor.',
    station_reports: [
      {
        station_id: 'KBOS',
        is_compliant: true,
        actual_ceiling_ft: 8000,
        required_ceiling_ft: 800,
        ceiling_margin_ft: 7200,
        actual_vis_sm: 10,
        required_vis_sm: 2,
        vis_margin_sm: 8,
        category: 'VFR',
        explanation: 'COMPLIANT: Ceiling 8000 ft, Vis 10.0 SM'
      },
      {
        station_id: 'KMHT',
        is_compliant: false,
        actual_ceiling_ft: 4500,
        required_ceiling_ft: 800,
        ceiling_margin_ft: 3700,
        actual_vis_sm: 7,
        required_vis_sm: 2,
        vis_margin_sm: 5,
        category: 'VFR',
        explanation: 'INTERSECTS CONVECTIVE SIGMET 22E: Severe thunderstorms blocking corridor'
      },
      {
        station_id: 'KPWM',
        is_compliant: false,
        actual_ceiling_ft: 900,
        required_ceiling_ft: 800,
        ceiling_margin_ft: 100,
        actual_vis_sm: 4,
        required_vis_sm: 2,
        vis_margin_sm: 2,
        category: 'IFR',
        explanation: 'MARGINAL/IFR: Ceiling 900 ft, Vis 4.0 SM'
      }
    ],
    active_hazards: FIXTURE_HAZARDS,
    evaluation_time_utc: '2026-11-05T20:17:00Z',
    audit_trace: [
      '[ROUTE] KBOS -> KMHT -> KPWM (New England Flight Corridor)',
      '[CORRIDOR INTERSECTION] Segment KBOS-KMHT intersects Convective SIGMET 22E polygon',
      '[HAZARD] Active Convective SIGMET 22E: Cloud tops FL450, Hail 2 in, Gusts 60 kt',
      '[RULE] FAA Part 135 HAA Safety Directive: Flight into active convective SIGMET prohibited',
      '[VERDICT] DISQUALIFIED (Corridor blocked by severe convective weather)'
    ]
  },

  REAL_TEST_CASE_EC135: {
    is_compliant: false,
    verdict: 'NO-GO',
    limiting_factor: 'FUEL_TANK_CAPACITY_EXCEEDED',
    worst_ceiling_ft: 25000,
    worst_visibility_sm: 10.0,
    min_required_ceiling_ft: 800,
    min_required_vis_sm: 2.0,
    ceiling_margin_ft: 24200,
    vis_margin_sm: 8.0,
    legal_rule_applied: 'EC135 P2+ Usable Fuel (179.9 gal STD) + 14 CFR § 135.267 Duty (14.05 / 14.0 HR)',
    explanation:
      'NO-GO (DUAL LIMIT): 187 US gal (567.3 kg @ 65°F) exceeds EC135 P2+ standard 179.9 gal usable tank (+7.1 gal; enable Aux Tank or defuel) AND in NM mode (204 NM @ 110 KT + 10m loiter + 68m cold load/unload) projected duty is 14.05 hr > 14.00 hr (14 CFR § 135.267). Toggle NM/SM or Aux Tank in the ForeFlight Intake Strip below.',
    station_reports: [
      {
        station_id: 'KAPA',
        is_compliant: true,
        actual_ceiling_ft: 25000,
        required_ceiling_ft: 800,
        ceiling_margin_ft: 24200,
        actual_vis_sm: 10,
        required_vis_sm: 2,
        vis_margin_sm: 8,
        category: 'VFR',
        explanation: 'ASSUMED VFR / QNH 29.92" / 0 KT WIND / LZ 2,500 FT @ 65°F (18.3°C)'
      }
    ],
    active_hazards: [],
    evaluation_time_utc: '2026-12-01T18:00:00Z',
    audit_trace: [
      '[GOLDEN PRIORITY CASE] Real Test Case ("Heli Math") — Airbus EC135 P2+ (PW206B2), MTOW 2,910 kg',
      '[FUEL] 187.0 US gal @ 65°F (18.3°C) = 567.3 kg (1,251 lbs) > 547.5 kg (179.9 gal) STD tank -> FUEL_TANK_CAPACITY_EXCEEDED',
      '[DUTY §135.267 NM] 10.90h + 111.3m flight (204 NM @ 110 KT) + 10m loiters + 68m cold load/unload = 14.05h > 14.00h -> FAR_135_267_CREW_DUTY_EXCEEDED',
      '[DUTY §135.267 SM] If 204 SM (177.3 NM): 10.90h + 96.7m + 10m + 68m = 13.81h (11.3m margin -> CAUTION)',
      '[ASSUMED] Tail BEW (1,925 kg), Empty CG (4,335 mm), QNH (29.92"), Winds (0 kt), VFR 20-min reserve'
    ]
  }
};

export const SCENARIO_KINEMATICS_PRESETS: Record<string, KinematicsPreset> = {
  NOMINAL_GO: {
    airframe: 'Airbus H145 (BK117 D-2)',
    fieldElevFt: 5885,
    oatC: 18,
    qnhInHg: 29.95,
    fuelKg: 420,
    payloadKg: 140,
    crewKg: 192,
    crewBaseKg: 192,
    crewAndLitterKg: 283,
    specialtyGearKg: 49,
    sceneHoverMinutes: 5,
    headwindKts: 8,
    legDistanceNm: 103.9,
    isIfr: false
  },
  HIGH_DA_KLXV: {
    airframe: 'Airbus H145 (BK117 D-2)',
    fieldElevFt: 9927,
    oatC: 28,
    qnhInHg: 29.7,
    fuelKg: 580,
    payloadKg: 210,
    crewKg: 192,
    crewBaseKg: 192,
    crewAndLitterKg: 332,
    specialtyGearKg: 70,
    sceneHoverMinutes: 5,
    headwindKts: 12,
    legDistanceNm: 71.2,
    isIfr: false
  },
  MARGINAL_CAUTION: {
    airframe: 'Airbus H145 (BK117 D-2)',
    fieldElevFt: 5434,
    oatC: 6,
    qnhInHg: 29.98,
    fuelKg: 380,
    payloadKg: 120,
    crewKg: 192,
    crewBaseKg: 192,
    crewAndLitterKg: 270,
    specialtyGearKg: 42,
    sceneHoverMinutes: 5,
    headwindKts: 15,
    legDistanceNm: 103.9,
    isIfr: false
  },
  ASPEN_BELOW_MINIMUMS: {
    airframe: 'Airbus H145 (BK117 D-2)',
    fieldElevFt: 7820,
    oatC: 0,
    qnhInHg: 29.85,
    fuelKg: 380,
    payloadKg: 140,
    crewKg: 192,
    crewBaseKg: 192,
    crewAndLitterKg: 283,
    specialtyGearKg: 49,
    sceneHoverMinutes: 5,
    headwindKts: 10,
    legDistanceNm: 97.2,
    isIfr: false
  },
  IFR_TRANSITION_REQUIRED: {
    airframe: 'Bell 429 GlobalRanger',
    fieldElevFt: 7820,
    oatC: 0,
    qnhInHg: 29.85,
    fuelKg: 360,
    payloadKg: 130,
    crewKg: 180,
    crewBaseKg: 180,
    crewAndLitterKg: 264,
    specialtyGearKg: 46,
    sceneHoverMinutes: 5,
    headwindKts: 10,
    legDistanceNm: 97.2,
    isIfr: true
  },
  NEW_ENGLAND_SIGMET: {
    airframe: 'Airbus H145 (BK117 D-2)',
    fieldElevFt: 266,
    oatC: 12,
    qnhInHg: 29.94,
    fuelKg: 390,
    payloadKg: 140,
    crewKg: 192,
    crewBaseKg: 192,
    crewAndLitterKg: 283,
    specialtyGearKg: 49,
    sceneHoverMinutes: 5,
    headwindKts: 20,
    legDistanceNm: 105.5,
    isIfr: false
  },
  REAL_TEST_CASE_EC135: {
    airframe: 'Airbus EC135 P2+ (PW206B2)',
    fieldElevFt: 2500,
    oatC: fahrenheitToCelsius(65),
    qnhInHg: 29.92,
    fuelKg: gallonsToJetAKg(187, fahrenheitToCelsius(65)),
    payloadKg: 290 * LBS_TO_KG,
    crewKg: 436 * LBS_TO_KG,
    crewBaseKg: 436 * LBS_TO_KG,
    crewAndLitterKg: (436 + 290) * LBS_TO_KG,
    specialtyGearKg: 0,
    sceneHoverMinutes: 5,
    headwindKts: 0,
    legDistanceNm: 204,
    isIfr: false,
    multiLegMode: true,
    distanceUnit: 'NM',
    fuelInputUnit: 'GAL',
    tempInputUnit: 'F',
    leg1Distance: 95,
    leg2Distance: 67,
    leg3Distance: 42,
    maxAllowableSpeedKts: 110,
    lzLoiterMin: 5,
    coldLoadRestartMin: 38,
    hospitalLoiterMin: 5,
    coldUnloadRestartMin: 30,
    baseStartupMin: 0,
    baseShutdownMin: 0,
    patientWeightKg: 290 * LBS_TO_KG,
    crewDutyElapsedHr: 10.9,
    maxDutyHr: 14.0,
    auxFuelTankInstalled: false,
    strictMissingDataMode: false,
    hasExplicitEmptyWeight: false,
    hasExplicitEmptyCg: false,
    hasExplicitAltimeter: false,
    hasExplicitWinds: false
  }
};

export interface SimPresetMeta {
  key: PresetScenarioKey;
  label: string;
  shortTitle: string;
  filename: string;
  tooltip: string;
  isGoldenPriority?: boolean;
  variant?: 'gold' | 'danger' | 'default';
  testId: string;
}

export const SIM_PRESET_CATALOG: SimPresetMeta[] = [
  {
    key: 'REAL_TEST_CASE_EC135',
    label: 'REAL TEST CASE (EC135 P2+)',
    shortTitle: 'Real Test Case — Airbus EC135 P2+ ("Heli Math")',
    filename: 'real-test-case-ec135.json',
    tooltip: 'Real Test Case (Golden Priority Reference): Airbus EC135 P2+, 187 gal, 95/67/42 mi, 110 KT cap, 10.9 hr duty',
    isGoldenPriority: true,
    variant: 'gold',
    testId: 'preset-real-test-case'
  },
  {
    key: 'NOMINAL_GO',
    label: 'GO (KAPA-KLXV)',
    shortTitle: 'Nominal Daylight Mountainous VFR (KAPA → KDEN → KLXV)',
    filename: 'nominal-go-kapa-klxv.json',
    tooltip: 'Nominal H145 daylight mountainous VFR corridor (KAPA-KDEN-KLXV)',
    variant: 'default',
    testId: 'preset-nominal-go'
  },
  {
    key: 'HIGH_DA_KLXV',
    label: 'HIGH-DA (KLXV)',
    shortTitle: 'High Density Altitude OGE Hover Deficit (KLXV 13,781 ft DA)',
    filename: 'high-da-klxv.json',
    tooltip: 'Leadville KLXV 9,927 ft MSL @ 28°C OAT triggering OGE hover deficit & defuel trade-off',
    variant: 'danger',
    testId: 'preset-high-da'
  },
  {
    key: 'MARGINAL_CAUTION',
    label: 'MARGINAL (NVG)',
    shortTitle: 'Marginal Night NVG Ceiling Buffer (KAPA → KDEN → KLXV)',
    filename: 'marginal-nvg.json',
    tooltip: 'Night mountainous NVG corridor with narrow +100 ft ceiling buffer',
    variant: 'default',
    testId: 'preset-marginal-nvg'
  },
  {
    key: 'ASPEN_BELOW_MINIMUMS',
    label: 'NO-GO (KASE IFR)',
    shortTitle: 'Aspen Below § 135.609 VFR Minimums (900 ft OVC / 2 SM)',
    filename: 'aspen-below-minimums.json',
    tooltip: 'Destination KASE below 14 CFR § 135.609 VFR minimums (NO-GO)',
    variant: 'default',
    testId: 'preset-aspen-nogo'
  },
  {
    key: 'IFR_TRANSITION_REQUIRED',
    label: '§135.611 IFR',
    shortTitle: 'Bell 429 Part 135.611 IFR Transition w/ Alternate (KASE)',
    filename: 'far135-611-ifr.json',
    tooltip: 'VFR below minimums at KASE with verified § 135.611 IFR certification & 30-min IFR reserve',
    variant: 'default',
    testId: 'preset-ifr-transition'
  },
  {
    key: 'NEW_ENGLAND_SIGMET',
    label: 'SIGMET (KBOS-KMHT-KPWM)',
    shortTitle: 'Active Convective SIGMET 22E Corridor Disqualification',
    filename: 'new-england-sigmet.json',
    tooltip: 'New England corridor intersecting active Convective SIGMET 22E polygon',
    variant: 'default',
    testId: 'preset-new-england-sigmet'
  }
];

export function getPresetMeta(key: PresetScenarioKey): SimPresetMeta {
  return SIM_PRESET_CATALOG.find((p) => p.key === key) ?? SIM_PRESET_CATALOG[0];
}

export function getPresetCorridor(
  scenarioKey: PresetScenarioKey
): import('../types/envelope').CorridorParams {
  if (scenarioKey === 'NEW_ENGLAND_SIGMET') {
    return { departure: 'KBOS', intermediates: ['KMHT'], destination: 'KPWM' };
  }
  if (scenarioKey === 'HIGH_DA_KLXV') {
    return { departure: 'KAPA', intermediates: [], destination: 'KLXV' };
  }
  if (scenarioKey === 'ASPEN_BELOW_MINIMUMS' || scenarioKey === 'IFR_TRANSITION_REQUIRED') {
    return { departure: 'KAPA', intermediates: ['KLXV'], destination: 'KASE' };
  }
  if (scenarioKey === 'REAL_TEST_CASE_EC135') {
    return { departure: 'KAPA', intermediates: [], destination: 'KAPA' };
  }
  return { departure: 'KAPA', intermediates: ['KDEN'], destination: 'KLXV' };
}

export function getPresetRegulatoryContext(
  scenarioKey: PresetScenarioKey
): import('../types/envelope').RegulatoryContextParams {
  const base = structuredClone(defaultRegulatoryContext);
  if (scenarioKey === 'MARGINAL_CAUTION' || scenarioKey === 'ASPEN_BELOW_MINIMUMS') {
    return { ...base, is_day: false, is_ifr_certified: false };
  }
  if (scenarioKey === 'IFR_TRANSITION_REQUIRED') {
    return { ...base, is_day: false, is_ifr_certified: true, has_ifr_alternate: true };
  }
  if (scenarioKey === 'NEW_ENGLAND_SIGMET' || scenarioKey === 'REAL_TEST_CASE_EC135') {
    return { ...base, is_day: true, is_mountainous: false, is_local: true };
  }
  return base;
}

export interface CanonicalPresetIngestionDocument {
  name: string;
  preset_key: PresetScenarioKey;
  is_golden_priority_case: boolean;
  corridor: import('../types/envelope').CorridorParams;
  regulatory_context: import('../types/envelope').RegulatoryContextParams;
  kinematics: {
    airframe: number;
    airframe_name: string;
    multi_leg_mode: boolean;
    base_elevation_ft: number;
    lz_elevation_ft: number;
    hospital_elevation_ft: number;
    altimeter_inhg: number;
    oat_celsius: number;
    oat_fahrenheit: number;
    wind_dir_deg: number;
    wind_speed_kts: number;
    true_course_deg: number;
    distance_unit: 'NM' | 'SM';
    leg1_distance: number;
    leg2_distance: number;
    leg3_distance: number;
    max_allowable_speed_kts: number;
    lz_loiter_min: number;
    cold_load_restart_min: number;
    hospital_loiter_min: number;
    cold_unload_restart_min: number;
    base_startup_min: number;
    base_shutdown_min: number;
    initial_fuel_gal: number;
    initial_fuel_kg: number;
    aux_fuel_tank_installed: boolean;
    crew_weight_lbs: number;
    patient_weight_lbs: number;
    patient_weight_kg: number;
    specialty_gear_kg: number;
    crew_duty_elapsed_hr: number;
    max_duty_hr: number;
    is_ifr_reserve: boolean;
    strict_missing_data_mode: boolean;
    payloads: Array<{ station_id: number; weight_kg: number }>;
  };
  stations: METAR[];
  hazards: WeatherHazard[];
  verdict: {
    verdict: string;
    limiting_factor: string;
    legal_rule_applied: string;
    worst_ceiling_ft: number;
    worst_visibility_sm: number;
    min_required_ceiling_ft: number;
    min_required_vis_sm: number;
    ceiling_margin_ft: number;
    vis_margin_sm: number;
    explanation: string;
  };
}

/**
 * Generates the single-source-of-truth canonical ingestion JSON directly from the active
 * TraumaTeam preset definitions (zero duplicated strings; valid for POST /api/v1/kinematics
 * and + CUSTOM / UPLOAD DATA).
 */
export function buildPresetIngestionDocument(
  scenarioKey: PresetScenarioKey
): CanonicalPresetIngestionDocument {
  const meta = getPresetMeta(scenarioKey);
  const kin = SCENARIO_KINEMATICS_PRESETS[scenarioKey] ?? SCENARIO_KINEMATICS_PRESETS.NOMINAL_GO;
  const rep = FIXTURE_SCENARIOS[scenarioKey] ?? FIXTURE_SCENARIOS.NOMINAL_GO;
  const corridor = getPresetCorridor(scenarioKey);
  const regCtx = getPresetRegulatoryContext(scenarioKey);
  const airframeId = getAirframeFfiId(kin.airframe);
  const crewKg = kin.crewBaseKg ?? kin.crewKg;
  const patientKg =
    kin.patientWeightKg ?? Math.max(0, (kin.crewAndLitterKg ?? crewKg) - crewKg);
  const gearKg = kin.specialtyGearKg ?? 0;
  const totalDist = kin.legDistanceNm ?? computeCorridorDistanceNm(corridor);

  const payloads =
    airframeId === 2
      ? [
          { station_id: 0, weight_kg: Number((crewKg * 0.43).toFixed(2)) },
          { station_id: 4, weight_kg: Number((crewKg * 0.285).toFixed(2)) },
          { station_id: 5, weight_kg: Number((crewKg * 0.285).toFixed(2)) }
        ]
      : airframeId === 1
        ? [
            { station_id: 0, weight_kg: Number((crewKg * 0.48).toFixed(2)) },
            { station_id: 4, weight_kg: Number((crewKg * 0.52).toFixed(2)) },
            { station_id: 6, weight_kg: Number(patientKg.toFixed(2)) },
            { station_id: 9, weight_kg: Number(gearKg.toFixed(2)) }
          ]
        : [
            { station_id: 0, weight_kg: Number((crewKg * 0.48).toFixed(2)) },
            { station_id: 2, weight_kg: Number((crewKg * 0.52).toFixed(2)) },
            { station_id: 6, weight_kg: Number(patientKg.toFixed(2)) },
            { station_id: 8, weight_kg: Number(gearKg.toFixed(2)) }
          ];

  const stationIds = Array.from(
    new Set([corridor.departure, ...corridor.intermediates, corridor.destination].filter(Boolean))
  );
  const stations: METAR[] = stationIds
    .map((id) => FIXTURE_METARS[id])
    .filter((m): m is METAR => Boolean(m));

  const hazards: WeatherHazard[] =
    scenarioKey === 'NEW_ENGLAND_SIGMET'
      ? FIXTURE_HAZARDS.filter((h) => h.hazard_id === 'SIGE-22E')
      : scenarioKey === 'ASPEN_BELOW_MINIMUMS'
        ? FIXTURE_HAZARDS
        : [];

  return {
    name: meta.key,
    preset_key: meta.key,
    is_golden_priority_case: Boolean(meta.isGoldenPriority),
    corridor,
    regulatory_context: regCtx,
    kinematics: {
      airframe: airframeId,
      airframe_name: kin.airframe,
      multi_leg_mode: Boolean(kin.multiLegMode),
      base_elevation_ft: kin.fieldElevFt,
      lz_elevation_ft: kin.fieldElevFt,
      hospital_elevation_ft: kin.fieldElevFt,
      altimeter_inhg: kin.qnhInHg,
      oat_celsius: Number(kin.oatC.toFixed(2)),
      oat_fahrenheit: Number(celsiusToFahrenheit(kin.oatC).toFixed(1)),
      wind_dir_deg: 270,
      wind_speed_kts: kin.headwindKts,
      true_course_deg: 270,
      distance_unit: kin.distanceUnit ?? 'NM',
      leg1_distance: kin.multiLegMode ? (kin.leg1Distance ?? 95) : Number(totalDist.toFixed(1)),
      leg2_distance: kin.multiLegMode ? (kin.leg2Distance ?? 67) : 0,
      leg3_distance: kin.multiLegMode ? (kin.leg3Distance ?? 42) : 0,
      max_allowable_speed_kts: kin.maxAllowableSpeedKts ?? 0,
      lz_loiter_min: kin.lzLoiterMin ?? kin.sceneHoverMinutes ?? 5,
      cold_load_restart_min: kin.coldLoadRestartMin ?? 0,
      hospital_loiter_min: kin.hospitalLoiterMin ?? 0,
      cold_unload_restart_min: kin.coldUnloadRestartMin ?? 0,
      base_startup_min: kin.baseStartupMin ?? 0,
      base_shutdown_min: kin.baseShutdownMin ?? 0,
      initial_fuel_gal: Number(jetAKgToGallons(kin.fuelKg, kin.oatC).toFixed(1)),
      initial_fuel_kg: Number(kin.fuelKg.toFixed(2)),
      aux_fuel_tank_installed: Boolean(kin.auxFuelTankInstalled),
      crew_weight_lbs: Math.round(crewKg * KG_TO_LBS),
      patient_weight_lbs: Math.round(patientKg * KG_TO_LBS),
      patient_weight_kg: Number(patientKg.toFixed(2)),
      specialty_gear_kg: Number(gearKg.toFixed(2)),
      crew_duty_elapsed_hr: kin.crewDutyElapsedHr ?? 0,
      max_duty_hr: kin.maxDutyHr ?? 14.0,
      is_ifr_reserve: Boolean(kin.isIfr),
      strict_missing_data_mode: Boolean(kin.strictMissingDataMode),
      payloads
    },
    stations,
    hazards,
    verdict: {
      verdict: rep.verdict,
      limiting_factor: rep.limiting_factor,
      legal_rule_applied: rep.legal_rule_applied,
      worst_ceiling_ft: rep.worst_ceiling_ft,
      worst_visibility_sm: rep.worst_visibility_sm,
      min_required_ceiling_ft: rep.min_required_ceiling_ft,
      min_required_vis_sm: rep.min_required_vis_sm,
      ceiling_margin_ft: rep.ceiling_margin_ft,
      vis_margin_sm: rep.vis_margin_sm,
      explanation: rep.explanation
    }
  };
}

export interface PresetSourceSpec {
  title: string;
  subtitle: string;
  isGoldenPriority: boolean;
  badgeText: string;
  rawDispatchBrief: string[];
  decisionQuestion: string;
  fieldMappings: Array<{
    rawInput: string;
    targetField: string;
    value: string;
    note: string;
  }>;
}

export function buildPresetSourceSpec(scenarioKey: PresetScenarioKey): PresetSourceSpec {
  const doc = buildPresetIngestionDocument(scenarioKey);
  const meta = getPresetMeta(scenarioKey);
  const k = doc.kinematics;

  if (scenarioKey === 'REAL_TEST_CASE_EC135') {
    return {
      title: meta.shortTitle,
      subtitle: 'Golden Priority Reference Case — Ground-Truth HEMS Feasibility Benchmark ("Heli Math")',
      isGoldenPriority: true,
      badgeText: 'GOLDEN PRIORITY REFERENCE CASE',
      rawDispatchBrief: [
        'Airframe: Airbus EC135 P2+ (PW206B2, 2,910 kg MTOW)',
        'Fuel Loaded: 187 US gallons (validate vs. 179.9 gal standard usable capacity / Aux Tank)',
        'Leg 1 (Base → LZ): 95 miles | LZ Loiter: 5 min | Cold Load & Restart: 38 min',
        'Leg 2 (LZ → Hospital): 67 miles | Hospital Loiter: 5 min | Cold Unload & Restart: 30 min',
        'Leg 3 (Hospital → Base): 42 miles | Max Allowable Flight Speed (Ops Cap): 110 KTS',
        'LZ Environment: 2,500 ft elevation | OAT 65°F (18.3°C)',
        'Weights: Total Crew 436 lbs | Patient 290 lbs (loaded at LZ, unloaded at Hospital)',
        'Crew Duty State: Already on duty for 10.9 hours (14 CFR § 135.267 14.0-hr limit)'
      ],
      decisionQuestion: 'Can the crew accept this flight? (GO / CAUTION / NO-GO + exact limiting factors)',
      fieldMappings: [
        {
          rawInput: 'EC135 P2+ (PW206B2)',
          targetField: 'kinematics.airframe',
          value: '2 (Airbus EC135 P2+)',
          note: 'Maps to Rust FfiAirframeId::AirbusEc135P2Plus & OEM RFM hover/CG tables'
        },
        {
          rawInput: '187 US gal @ 65°F',
          targetField: 'kinematics.initial_fuel_gal / initial_fuel_kg',
          value: `${k.initial_fuel_gal} gal (${k.initial_fuel_kg} kg)`,
          note: 'Temp-adjusted Jet-A density (6.688 lb/gal @ 18.3°C); flags > 179.9 gal STD tank'
        },
        {
          rawInput: '95 / 67 / 42 miles @ 110 KTS cap',
          targetField: 'kinematics.leg{1..3}_distance + distance_unit + max_allowable_speed_kts',
          value: `${k.leg1_distance} / ${k.leg2_distance} / ${k.leg3_distance} ${k.distance_unit} @ ${k.max_allowable_speed_kts} KT`,
          note: 'Toggle NM (204 NM -> 14.05 hr NO-GO) vs SM (177.3 NM -> 13.81 hr CAUTION)'
        },
        {
          rawInput: '5m loiter + 38m cold load / 5m + 30m cold unload',
          targetField: 'kinematics.lz_loiter_min / cold_load_restart_min / cold_unload_restart_min',
          value: '5m + 38m / 5m + 30m',
          note: 'Engines shut down during cold load (zero idle burn + 10 kg discrete turbine restart burn)'
        },
        {
          rawInput: 'Crew 436 lbs | Patient 290 lbs (LZ→Hosp)',
          targetField: 'kinematics.payloads + patient_weight_kg',
          value: `${k.crew_weight_lbs} lbs crew + ${k.patient_weight_lbs} lbs patient`,
          note: 'Patient added strictly on LZ → Hospital leg and removed at Hospital'
        },
        {
          rawInput: 'Crew already on duty 10.9 hr',
          targetField: 'kinematics.crew_duty_elapsed_hr / max_duty_hr',
          value: `${k.crew_duty_elapsed_hr} / ${k.max_duty_hr} hr`,
          note: 'Evaluated under 14 CFR § 135.267 with exact hot-load savings solver'
        }
      ]
    };
  }

  return {
    title: meta.shortTitle,
    subtitle: meta.tooltip,
    isGoldenPriority: false,
    badgeText: `CANONICAL PRESET // ${meta.key}`,
    rawDispatchBrief: [
      `Airframe: ${k.airframe_name} (FFI ID ${k.airframe})`,
      `Corridor: ${[doc.corridor.departure, ...doc.corridor.intermediates, doc.corridor.destination].filter(Boolean).join(' → ')}`,
      `Environment: Field ${k.base_elevation_ft.toLocaleString()} ft | OAT ${k.oat_celsius}°C (${k.oat_fahrenheit}°F) | QNH ${k.altimeter_inhg}"`,
      `Fuel & Loadout: ${k.initial_fuel_kg} kg (${k.initial_fuel_gal} gal) | Crew ${k.crew_weight_lbs} lbs | Patient ${k.patient_weight_lbs} lbs | Gear ${k.specialty_gear_kg} kg`,
      `Rule Basis: ${doc.verdict.legal_rule_applied}`
    ],
    decisionQuestion: `Expected Outcome: ${doc.verdict.verdict} (${doc.verdict.limiting_factor})`,
    fieldMappings: [
      {
        rawInput: 'Corridor Stations',
        targetField: 'corridor',
        value: `${doc.corridor.departure} → ${doc.corridor.destination}`,
        note: `Intermediates: ${doc.corridor.intermediates.join(', ') || 'NONE'}`
      },
      {
        rawInput: 'Airframe & Fuel',
        targetField: 'kinematics.airframe / initial_fuel_kg',
        value: `${k.airframe_name} / ${k.initial_fuel_kg} kg`,
        note: `${k.is_ifr_reserve ? '30-min IFR' : '20-min VFR'} § 135.209 reserve applied`
      },
      {
        rawInput: 'Regulatory Context',
        targetField: 'regulatory_context',
        value: `${doc.regulatory_context.is_day ? 'DAY' : 'NIGHT'} | ${doc.regulatory_context.is_mountainous ? 'MTN' : 'NON-MTN'} | ${doc.regulatory_context.is_ifr_certified ? 'IFR' : 'VFR'}`,
        note: `NVG=${doc.regulatory_context.equipment.nvg_equipped}, HTAWS=${doc.regulatory_context.equipment.htaws_equipped}`
      },
      {
        rawInput: 'Weather & Hazards',
        targetField: 'stations / hazards',
        value: `${doc.stations.length} METARs, ${doc.hazards.length} SIGMETs`,
        note: `Worst ceiling ${doc.verdict.worst_ceiling_ft} ft / vis ${doc.verdict.worst_visibility_sm} SM`
      }
    ]
  };
}

export function buildPresetApiSnippets(scenarioKey: PresetScenarioKey): {
  curlPostKinematics: string;
  wsEvaluateKinematics: string;
} {
  const doc = buildPresetIngestionDocument(scenarioKey);
  const k = doc.kinematics;
  const restBody = {
    airframe: k.airframe,
    base_elevation_ft: k.base_elevation_ft,
    lz_elevation_ft: k.lz_elevation_ft,
    hospital_elevation_ft: k.hospital_elevation_ft,
    altimeter_inhg: k.altimeter_inhg,
    oat_celsius: k.oat_celsius,
    wind_dir_deg: k.wind_dir_deg,
    wind_speed_kts: k.wind_speed_kts,
    true_course_deg: k.true_course_deg,
    distance_unit: k.distance_unit,
    leg1_distance: k.leg1_distance,
    leg2_distance: k.leg2_distance,
    leg3_distance: k.leg3_distance,
    max_allowable_speed_kts: k.max_allowable_speed_kts,
    lz_loiter_min: k.lz_loiter_min,
    cold_load_restart_min: k.cold_load_restart_min,
    hospital_loiter_min: k.hospital_loiter_min,
    cold_unload_restart_min: k.cold_unload_restart_min,
    base_startup_min: k.base_startup_min,
    base_shutdown_min: k.base_shutdown_min,
    initial_fuel_gal: k.initial_fuel_gal,
    aux_fuel_tank_installed: k.aux_fuel_tank_installed,
    patient_weight_kg: k.patient_weight_kg,
    crew_duty_elapsed_hr: k.crew_duty_elapsed_hr,
    max_duty_hr: k.max_duty_hr,
    is_ifr_reserve: k.is_ifr_reserve,
    strict_missing_data_mode: k.strict_missing_data_mode,
    payloads: k.payloads
  };

  const curlPostKinematics = `curl -X POST http://localhost:8080/api/v1/kinematics \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify(restBody, null, 2)}'`;

  const wsEnvelope = {
    action: 'EVALUATE_KINEMATICS',
    request_id: `req-${scenarioKey.toLowerCase()}`,
    params: {
      station: doc.corridor.destination || doc.corridor.departure || 'KAPA',
      kinematics: {
        airframe_id: k.airframe,
        multi_leg_mode: k.multi_leg_mode,
        station_elevation_ft: k.base_elevation_ft,
        lz_elevation_ft: k.lz_elevation_ft,
        hospital_elevation_ft: k.hospital_elevation_ft,
        altimeter_inhg: k.altimeter_inhg,
        oat_celsius: k.oat_celsius,
        true_course_deg: k.true_course_deg,
        distance_unit: k.distance_unit,
        leg1_distance: k.leg1_distance,
        leg2_distance: k.leg2_distance,
        leg3_distance: k.leg3_distance,
        max_allowable_speed_kts: k.max_allowable_speed_kts,
        fuel_gallons: k.initial_fuel_gal,
        lz_loiter_min: k.lz_loiter_min,
        cold_load_restart_min: k.cold_load_restart_min,
        hospital_loiter_min: k.hospital_loiter_min,
        cold_unload_restart_min: k.cold_unload_restart_min,
        patient_weight_kg: k.patient_weight_kg,
        crew_duty_elapsed_hr: k.crew_duty_elapsed_hr,
        max_duty_hr: k.max_duty_hr,
        aux_fuel_tank_installed: k.aux_fuel_tank_installed,
        is_ifr_reserve: k.is_ifr_reserve,
        strict_missing_data_mode: k.strict_missing_data_mode,
        payloads: k.payloads
      }
    }
  };

  return {
    curlPostKinematics,
    wsEvaluateKinematics: JSON.stringify(wsEnvelope, null, 2)
  };
}

let simSeq = 100;

/**
 * Seeds the WebSocket router with initial NOAA station snapshots and an initial compliance verdict.
 */
export function loadSimulationScenario(
  router: TraumaTeamWebSocketRouter,
  scenarioKey: keyof typeof FIXTURE_SCENARIOS = 'NOMINAL_GO',
  corridorOverride?: import('../types/envelope').CorridorParams
): void {
  const now = new Date().toISOString();
  activeScenarioKey.set(String(scenarioKey));

  // Clear stale hazards from previous scenario before loading new scenario
  activeHazards.set([]);

  let resolvedCorridor: import('../types/envelope').CorridorParams;
  if (corridorOverride && corridorOverride.departure && corridorOverride.destination) {
    resolvedCorridor = {
      departure: corridorOverride.departure.trim().toUpperCase(),
      intermediates: (corridorOverride.intermediates || []).map((s) => s.trim().toUpperCase()).filter(Boolean),
      destination: corridorOverride.destination.trim().toUpperCase()
    };
  } else {
    resolvedCorridor = getPresetCorridor(scenarioKey);
  }
  activeCorridor.set(resolvedCorridor);

  // Synchronize regulatory toggles cleanly with scenario assumptions
  regulatoryContext.set(getPresetRegulatoryContext(scenarioKey));

  const kinPreset = SCENARIO_KINEMATICS_PRESETS[scenarioKey];
  if (kinPreset) {
    const syncedPreset: KinematicsPreset = {
      ...kinPreset,
      legDistanceNm: kinPreset.multiLegMode
        ? kinPreset.legDistanceNm
        : computeCorridorDistanceNm(resolvedCorridor)
    };
    kinematicsPresetStore.set(syncedPreset);
    latestKinematics.set(evaluateLocalMissionKinematics(syncedPreset));
  }

  Object.values(FIXTURE_METARS).forEach((metar) => {
    simSeq += 1;
    const env: ServerEnvelope<METAR> = {
      event: ServerEvent.WEATHER_SNAPSHOT,
      timestamp_utc: now,
      seq: simSeq,
      station_id: metar.station_id,
      payload: metar,
      metadata: {
        source: 'NOAA_AWC_FIXTURE',
        feed_type: 'METAR'
      }
    };
    router.routeEnvelope(env);
  });

  if (scenarioKey === 'ASPEN_BELOW_MINIMUMS' || scenarioKey === 'NEW_ENGLAND_SIGMET') {
    FIXTURE_HAZARDS.forEach((hazard) => {
      simSeq += 1;
      const hEnv: ServerEnvelope<WeatherHazard> = {
        event: ServerEvent.HAZARD_ALERT,
        timestamp_utc: now,
        seq: simSeq,
        payload: hazard,
        metadata: { source: 'NOAA_AWC_AIRSIGMET' }
      };
      router.routeEnvelope(hEnv);
    });
  }

  const report = FIXTURE_SCENARIOS[scenarioKey];
  if (report) {
    simSeq += 1;
    const vEnv: ServerEnvelope<ComplianceReport> = {
      event: ServerEvent.MINIMUMS_EVALUATION,
      request_id: `sim-${scenarioKey.toLowerCase()}`,
      timestamp_utc: now,
      seq: simSeq,
      payload: {
        ...report,
        evaluation_time_utc: now
      },
      metadata: {
        evaluator: 'FAA_PART_135_SUBPART_L'
      }
    };
    router.routeEnvelope(vEnv);
  }
}
