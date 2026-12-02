//! C-Compatible Foreign Function Interface (FFI) for the TraumaTeam Rust Physics & RFM Core.
//!
//! Exposes `#[repr(C)]` data structures and `#[no_mangle] pub extern "C"` functions so that
//! the Go `weather_ingest` backend (via `cgo` or native dynamic library loading) can invoke
//! the certified Rotorcraft Flight Manual (RFM) interpolators, mass-and-balance solver, and
//! atmospheric/wind-triangle physics natively with zero heap allocations on the hot path.

use crate::airframes::{get_bell429_rfm_spec, get_ec135p2plus_rfm_spec, get_h145_rfm_spec};
use crate::mass_balance::compute_mass_and_balance;
use crate::mission::{evaluate_hems_mission, HemsMissionInput, HemsPhaseState};
use crate::rfm::{DispatchVerdict, LimitingFactor, PayloadItem, RFMAirframeSpec, StationId};
use crate::units::{
    Celsius, Feet, Kilograms, FEET_TO_METERS, METERS_TO_FEET, STD_SEA_LEVEL_PRESSURE_HPA,
    STD_SEA_LEVEL_PRESSURE_INHG,
};
use std::sync::OnceLock;

// Cached singleton airframe specifications to guarantee zero heap allocation per FFI call.
static H145_SPEC: OnceLock<RFMAirframeSpec> = OnceLock::new();
static BELL429_SPEC: OnceLock<RFMAirframeSpec> = OnceLock::new();
static EC135P2PLUS_SPEC: OnceLock<RFMAirframeSpec> = OnceLock::new();

#[inline]
fn airframe_spec(airframe_id: u32) -> Option<&'static RFMAirframeSpec> {
    match airframe_id {
        0 => Some(H145_SPEC.get_or_init(get_h145_rfm_spec)),
        1 => Some(BELL429_SPEC.get_or_init(get_bell429_rfm_spec)),
        2 => Some(EC135P2PLUS_SPEC.get_or_init(get_ec135p2plus_rfm_spec)),
        _ => None,
    }
}

/// FFI Airframe selector discriminant.
#[repr(u32)]
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum FfiAirframeId {
    AirbusH145 = 0,
    Bell429 = 1,
    AirbusEc135P2Plus = 2,
}

/// FFI Station identifier discriminant matching `StationId`.
#[repr(u32)]
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum FfiStationId {
    PilotRh = 0,
    CopilotLh = 1,
    CrewAttendantAftLh = 2,
    CrewAttendantAftRh = 3,
    CrewAttendantLh = 4,
    CrewAttendantRh = 5,
    PrimaryPatientLitter = 6,
    SecondaryPatientLitter = 7,
    MedicalCabinetRack = 8,
    MedicalEquipmentRack = 9,
    OxygenSystem = 10,
    AftAvionicsCargo = 11,
    AftBaggage = 12,
    RescueHoistRh = 13,
}

impl FfiStationId {
    pub const fn from_u32(code: u32) -> Option<StationId> {
        match code {
            0 => Some(StationId::PilotRh),
            1 => Some(StationId::CopilotLh),
            2 => Some(StationId::CrewAttendantAftLh),
            3 => Some(StationId::CrewAttendantAftRh),
            4 => Some(StationId::CrewAttendantLh),
            5 => Some(StationId::CrewAttendantRh),
            6 => Some(StationId::PrimaryPatientLitter),
            7 => Some(StationId::SecondaryPatientLitter),
            8 => Some(StationId::MedicalCabinetRack),
            9 => Some(StationId::MedicalEquipmentRack),
            10 => Some(StationId::OxygenSystem),
            11 => Some(StationId::AftAvionicsCargo),
            12 => Some(StationId::AftBaggage),
            13 => Some(StationId::RescueHoistRh),
            _ => None,
        }
    }
}

/// FFI LimitingFactor numeric code matching `LimitingFactor`.
#[repr(u32)]
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum FfiLimitingFactorCode {
    None = 0,
    MtowExceeded = 1,
    MinWeightViolation = 2,
    LongitudinalCgForwardExceeded = 3,
    LongitudinalCgAftExceeded = 4,
    LateralCgLeftExceeded = 5,
    LateralCgRightExceeded = 6,
    OgeHoverSceneDeficit = 7,
    IgeHoverDeficit = 8,
    OeiCatAHelipadDeficit = 9,
    Far135_609CeilingBelowMinimums = 10,
    Far135_609VisibilityBelowMinimums = 11,
    Far135_209VfrReserveViolation = 12,
    IfrReserveViolation = 13,
    SevereWeatherHazard = 14,
    TerrainObstacleClearanceViolation = 15,
    UnflyableWind = 16,
    Far135_267CrewDutyExceeded = 17,
    FuelTankCapacityExceeded = 18,
    MissingRequiredAircraftData = 19,
    InvalidInputOrStation = 99,
}

impl From<LimitingFactor> for FfiLimitingFactorCode {
    fn from(lf: LimitingFactor) -> Self {
        match lf {
            LimitingFactor::None => Self::None,
            LimitingFactor::MtowExceeded => Self::MtowExceeded,
            LimitingFactor::MinWeightViolation => Self::MinWeightViolation,
            LimitingFactor::LongitudinalCgForwardExceeded => Self::LongitudinalCgForwardExceeded,
            LimitingFactor::LongitudinalCgAftExceeded => Self::LongitudinalCgAftExceeded,
            LimitingFactor::LateralCgLeftExceeded => Self::LateralCgLeftExceeded,
            LimitingFactor::LateralCgRightExceeded => Self::LateralCgRightExceeded,
            LimitingFactor::OgeHoverSceneDeficit => Self::OgeHoverSceneDeficit,
            LimitingFactor::IgeHoverDeficit => Self::IgeHoverDeficit,
            LimitingFactor::OeiCatAHelipadDeficit => Self::OeiCatAHelipadDeficit,
            LimitingFactor::Far135_609CeilingBelowMinimums => Self::Far135_609CeilingBelowMinimums,
            LimitingFactor::Far135_609VisibilityBelowMinimums => {
                Self::Far135_609VisibilityBelowMinimums
            }
            LimitingFactor::Far135_209VfrReserveViolation => Self::Far135_209VfrReserveViolation,
            LimitingFactor::IfrReserveViolation => Self::IfrReserveViolation,
            LimitingFactor::SevereWeatherHazard => Self::SevereWeatherHazard,
            LimitingFactor::TerrainObstacleClearanceViolation => {
                Self::TerrainObstacleClearanceViolation
            }
            LimitingFactor::UnflyableWind => Self::UnflyableWind,
            LimitingFactor::Far135_267CrewDutyExceeded => Self::Far135_267CrewDutyExceeded,
            LimitingFactor::FuelTankCapacityExceeded => Self::FuelTankCapacityExceeded,
            LimitingFactor::MissingRequiredAircraftData => Self::MissingRequiredAircraftData,
        }
    }
}

/// FFI DispatchVerdict numeric code matching `DispatchVerdict`.
#[repr(u32)]
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum FfiVerdictCode {
    Go = 0,
    Caution = 1,
    NoGo = 2,
}

impl From<DispatchVerdict> for FfiVerdictCode {
    fn from(v: DispatchVerdict) -> Self {
        match v {
            DispatchVerdict::Go => Self::Go,
            DispatchVerdict::Caution => Self::Caution,
            DispatchVerdict::NoGo => Self::NoGo,
        }
    }
}

/// C-compatible payload item passed across FFI boundary.
#[repr(C)]
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct FfiPayloadItem {
    pub station_id: u32,
    pub _padding: u32,
    pub weight_kg: f64,
}

/// C-compatible Weather & Mission Environment input structure marshaled from Go.
#[repr(C)]
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct FfiWeatherMissionInput {
    pub airframe_id: u32,
    pub _padding: u32,
    pub station_elevation_ft: f64,
    pub altimeter_inhg: f64,
    pub oat_celsius: f64,
    pub wind_dir_deg: f64,
    pub wind_speed_kts: f64,
    pub true_course_deg: f64,
    pub leg_distance_nm: f64,
    pub fuel_weight_kg: f64,
}

/// C-compatible Mass & Balance output structure returned to Go.
#[repr(C)]
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct FfiMassBalanceResult {
    pub status_code: i32,
    pub limiting_factor_code: u32,
    pub is_gw_compliant: u8,
    pub is_long_cg_compliant: u8,
    pub is_lat_cg_compliant: u8,
    pub is_overall_compliant: u8,
    pub _padding: u32,
    pub gross_weight_kg: f64,
    pub cg_long_mm: f64,
    pub cg_lat_mm: f64,
    pub fwd_limit_mm: f64,
    pub aft_limit_mm: f64,
    pub left_limit_mm: f64,
    pub right_limit_mm: f64,
    pub fwd_margin_mm: f64,
    pub aft_margin_mm: f64,
    pub left_margin_mm: f64,
    pub right_margin_mm: f64,
}

impl Default for FfiMassBalanceResult {
    fn default() -> Self {
        Self {
            status_code: -1,
            limiting_factor_code: FfiLimitingFactorCode::InvalidInputOrStation as u32,
            is_gw_compliant: 0,
            is_long_cg_compliant: 0,
            is_lat_cg_compliant: 0,
            is_overall_compliant: 0,
            _padding: 0,
            gross_weight_kg: 0.0,
            cg_long_mm: 0.0,
            cg_lat_mm: 0.0,
            fwd_limit_mm: 0.0,
            aft_limit_mm: 0.0,
            left_limit_mm: 0.0,
            right_limit_mm: 0.0,
            fwd_margin_mm: 0.0,
            aft_margin_mm: 0.0,
            left_margin_mm: 0.0,
            right_margin_mm: 0.0,
        }
    }
}

/// C-compatible RFM Performance & Kinematic Evaluation output structure returned to Go.
#[repr(C)]
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct FfiPerformanceKinematicResult {
    pub status_code: i32,
    pub verdict_code: u32,
    pub limiting_factor_code: u32,
    pub is_feasible: u8,
    pub is_wind_flyable: u8,
    pub _padding: [u8; 2],
    pub pressure_altitude_ft: f64,
    pub density_altitude_ft: f64,
    pub max_ige_hover_weight_kg: f64,
    pub max_oge_hover_weight_kg: f64,
    pub max_oei_cat_a_weight_kg: f64,
    pub ige_margin_kg: f64,
    pub oge_margin_kg: f64,
    pub oei_cat_a_margin_kg: f64,
    pub cruise_tas_kts: f64,
    pub cruise_fuel_flow_kg_hr: f64,
    pub hover_oge_fuel_flow_kg_hr: f64,
    pub loiter_fuel_flow_kg_hr: f64,
    pub groundspeed_kts: f64,
    pub true_heading_deg: f64,
    pub wind_correction_angle_deg: f64,
    pub headwind_component_kts: f64,
    pub crosswind_component_kts: f64,
    pub leg_ete_minutes: f64,
    pub leg_fuel_burn_kg: f64,
    pub remaining_fuel_kg: f64,
    pub reserve_fuel_20min_kg: f64,
    pub reserve_margin_kg: f64,
    pub mass_balance: FfiMassBalanceResult,
}

impl Default for FfiPerformanceKinematicResult {
    fn default() -> Self {
        Self {
            status_code: -1,
            verdict_code: FfiVerdictCode::NoGo as u32,
            limiting_factor_code: FfiLimitingFactorCode::InvalidInputOrStation as u32,
            is_feasible: 0,
            is_wind_flyable: 0,
            _padding: [0; 2],
            pressure_altitude_ft: 0.0,
            density_altitude_ft: 0.0,
            max_ige_hover_weight_kg: 0.0,
            max_oge_hover_weight_kg: 0.0,
            max_oei_cat_a_weight_kg: 0.0,
            ige_margin_kg: 0.0,
            oge_margin_kg: 0.0,
            oei_cat_a_margin_kg: 0.0,
            cruise_tas_kts: 0.0,
            cruise_fuel_flow_kg_hr: 0.0,
            hover_oge_fuel_flow_kg_hr: 0.0,
            loiter_fuel_flow_kg_hr: 0.0,
            groundspeed_kts: 0.0,
            true_heading_deg: 0.0,
            wind_correction_angle_deg: 0.0,
            headwind_component_kts: 0.0,
            crosswind_component_kts: 0.0,
            leg_ete_minutes: 0.0,
            leg_fuel_burn_kg: 0.0,
            remaining_fuel_kg: 0.0,
            reserve_fuel_20min_kg: 0.0,
            reserve_margin_kg: 0.0,
            mass_balance: FfiMassBalanceResult::default(),
        }
    }
}

// -----------------------------------------------------------------------------
// Atmospheric & Wind-Triangle Physics Helpers (ICAO Doc 7488/3)
// -----------------------------------------------------------------------------

const T0_K: f64 = 288.15;
const P0_PA: f64 = 101_325.0;
const R_AIR: f64 = 287.05287;
const G0: f64 = 9.80665;
const LAPSE_RATE_K_PER_M: f64 = 0.0065;
const LAPSE_RATE_K_PER_FT: f64 = LAPSE_RATE_K_PER_M * FEET_TO_METERS;
const RHO0_KG_PER_M3: f64 = 1.2250;
const INHG_TO_HPA: f64 = STD_SEA_LEVEL_PRESSURE_HPA / STD_SEA_LEVEL_PRESSURE_INHG;

/// Computes exact ICAO barometric pressure altitude in feet.
#[inline]
pub fn compute_pressure_altitude_ft(elevation_ft: f64, altimeter_inhg: f64) -> f64 {
    let qnh_hpa = if altimeter_inhg.is_finite() && altimeter_inhg > 10.0 {
        altimeter_inhg * INHG_TO_HPA
    } else {
        STD_SEA_LEVEL_PRESSURE_HPA
    };
    let exponent = (R_AIR * LAPSE_RATE_K_PER_M) / G0;
    let t0_over_l_ft = (T0_K / LAPSE_RATE_K_PER_M) * METERS_TO_FEET;
    let pa_correction =
        t0_over_l_ft * (1.0 - (qnh_hpa / STD_SEA_LEVEL_PRESSURE_HPA).powf(exponent));
    elevation_ft + pa_correction
}

/// Computes exact thermodynamic density altitude in feet.
#[inline]
pub fn compute_density_altitude_ft(pressure_altitude_ft: f64, oat_c: f64) -> f64 {
    let t0_ft = T0_K / LAPSE_RATE_K_PER_FT;
    let term = (1.0 - (pressure_altitude_ft / t0_ft)).max(0.01);
    let power = G0 / (R_AIR * LAPSE_RATE_K_PER_M);
    let pressure_pa = term.powf(power) * P0_PA;

    let tk = (oat_c + 273.15).max(100.0);
    let rho = pressure_pa / (R_AIR * tk);
    let density_ratio = (rho / RHO0_KG_PER_M3).max(0.001);
    let inv_exp = 1.0 / (power - 1.0);
    t0_ft * (1.0 - density_ratio.powf(inv_exp))
}

/// Solves the aeronautical wind triangle:
/// Returns `(groundspeed_kts, true_heading_deg, wca_deg, headwind_kts, crosswind_kts, is_flyable)`.
#[inline]
pub fn solve_wind_triangle_native(
    true_course_deg: f64,
    tas_kts: f64,
    wind_dir_deg: f64,
    wind_speed_kts: f64,
) -> (f64, f64, f64, f64, f64, bool) {
    if !tas_kts.is_finite()
        || tas_kts <= 0.0
        || !true_course_deg.is_finite()
        || !wind_dir_deg.is_finite()
        || !wind_speed_kts.is_finite()
        || wind_speed_kts < 0.0
    {
        let safe_tc = if true_course_deg.is_finite() {
            true_course_deg
        } else {
            0.0
        };
        return (0.0, safe_tc, 0.0, 0.0, 0.0, false);
    }
    let tc = true_course_deg.rem_euclid(360.0);
    let wd = wind_dir_deg.rem_euclid(360.0);
    let ws = wind_speed_kts;

    let alpha_rad = (wd - tc).to_radians();
    let headwind = ws * alpha_rad.cos();
    let crosswind = ws * alpha_rad.sin();

    let sin_wca = crosswind / tas_kts;
    if sin_wca.abs() >= 1.0 {
        return (0.0, tc, 0.0, headwind, crosswind, false);
    }

    let wca_rad = sin_wca.asin();
    let wca_deg = wca_rad.to_degrees();
    let true_heading = (tc + wca_deg).rem_euclid(360.0);
    let groundspeed = (tas_kts * wca_rad.cos()) - headwind;

    if groundspeed <= 0.0 {
        return (0.0, true_heading, wca_deg, headwind, crosswind, false);
    }

    (
        groundspeed,
        true_heading,
        wca_deg,
        headwind,
        crosswind,
        true,
    )
}

// -----------------------------------------------------------------------------
// Exported `extern "C"` FFI Functions
// -----------------------------------------------------------------------------

/// Returns the ABI version of the TraumaTeam Rust FFI library (`100` = v1.0.0).
#[no_mangle]
pub extern "C" fn traumateam_ffi_abi_version() -> u32 {
    std::panic::catch_unwind(|| 100).unwrap_or(0)
}

/// Computes exact ICAO Pressure Altitude (ft) and Density Altitude (ft) via C ABI.
///
/// # Safety
/// `out_pa_ft` and `out_da_ft` must be valid, non-null mutable pointers to `f64`.
#[no_mangle]
pub unsafe extern "C" fn traumateam_compute_atmosphere_ffi(
    elevation_ft: f64,
    altimeter_inhg: f64,
    oat_celsius: f64,
    out_pa_ft: *mut f64,
    out_da_ft: *mut f64,
) -> i32 {
    if out_pa_ft.is_null() || out_da_ft.is_null() {
        return -1;
    }
    std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        if !elevation_ft.is_finite()
            || !altimeter_inhg.is_finite()
            || !oat_celsius.is_finite()
            || altimeter_inhg <= 0.0
        {
            return -2;
        }
        let pa = compute_pressure_altitude_ft(elevation_ft, altimeter_inhg);
        let da = compute_density_altitude_ft(pa, oat_celsius);
        if !pa.is_finite() || !da.is_finite() {
            return -2;
        }
        *out_pa_ft = pa;
        *out_da_ft = da;
        0
    }))
    .unwrap_or(-99)
}

/// Evaluates aircraft Mass & Balance and CG envelope margins via C ABI.
///
/// # Safety
/// - `payloads_ptr` may be null only if `payloads_len == 0`; otherwise it must point to
///   `payloads_len` contiguous `FfiPayloadItem` elements.
/// - `out_result` must be a valid, non-null mutable pointer to `FfiMassBalanceResult`.
#[no_mangle]
pub unsafe extern "C" fn traumateam_eval_mass_balance_ffi(
    airframe_id: u32,
    fuel_weight_kg: f64,
    payloads_ptr: *const FfiPayloadItem,
    payloads_len: usize,
    out_result: *mut FfiMassBalanceResult,
) -> i32 {
    if out_result.is_null() {
        return -1;
    }
    *out_result = FfiMassBalanceResult::default();

    match std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        eval_mass_balance_inner(
            airframe_id,
            fuel_weight_kg,
            payloads_ptr,
            payloads_len,
            out_result,
        )
    })) {
        Ok(rc) => rc,
        Err(_) => {
            *out_result = FfiMassBalanceResult::default();
            (*out_result).status_code = -99;
            -99
        }
    }
}

unsafe fn eval_mass_balance_inner(
    airframe_id: u32,
    fuel_weight_kg: f64,
    payloads_ptr: *const FfiPayloadItem,
    payloads_len: usize,
    out_result: *mut FfiMassBalanceResult,
) -> i32 {
    let Some(spec) = airframe_spec(airframe_id) else {
        (*out_result).status_code = -2;
        return -2;
    };

    if !fuel_weight_kg.is_finite() || fuel_weight_kg < 0.0 {
        (*out_result).status_code = -3;
        return -3;
    }

    if payloads_len > 0 && payloads_ptr.is_null() {
        (*out_result).status_code = -4;
        return -4;
    }

    let raw_slice = if payloads_len == 0 {
        &[][..]
    } else {
        std::slice::from_raw_parts(payloads_ptr, payloads_len)
    };

    let mut items = Vec::with_capacity(raw_slice.len());
    for p in raw_slice {
        if !p.weight_kg.is_finite() || p.weight_kg < 0.0 {
            (*out_result).status_code = -5;
            return -5;
        }
        let Some(st_id) = FfiStationId::from_u32(p.station_id) else {
            (*out_result).status_code = -6;
            return -6;
        };
        items.push(PayloadItem::new(
            "FFI_ITEM",
            "FFI Payload",
            st_id,
            Kilograms::new(p.weight_kg),
        ));
    }

    match compute_mass_and_balance(spec, Kilograms::new(fuel_weight_kg), &items) {
        Ok(snap) => {
            *out_result = FfiMassBalanceResult {
                status_code: 0,
                limiting_factor_code: FfiLimitingFactorCode::from(snap.limiting_factor) as u32,
                is_gw_compliant: u8::from(snap.is_gw_compliant),
                is_long_cg_compliant: u8::from(snap.is_long_cg_compliant),
                is_lat_cg_compliant: u8::from(snap.is_lat_cg_compliant),
                is_overall_compliant: u8::from(snap.is_overall_compliant),
                _padding: 0,
                gross_weight_kg: snap.gross_weight.get(),
                cg_long_mm: snap.cg_long.get(),
                cg_lat_mm: snap.cg_lat.get(),
                fwd_limit_mm: snap.fwd_limit.get(),
                aft_limit_mm: snap.aft_limit.get(),
                left_limit_mm: snap.left_limit.get(),
                right_limit_mm: snap.right_limit.get(),
                fwd_margin_mm: snap.fwd_margin.get(),
                aft_margin_mm: snap.aft_margin.get(),
                left_margin_mm: snap.left_margin.get(),
                right_margin_mm: snap.right_margin.get(),
            };
            0
        }
        Err(_) => {
            (*out_result).status_code = -7;
            -7
        }
    }
}

/// Evaluates full Mission Kinematics, RFM Hover/Cruise/OEI Performance, Wind Triangle,
/// 14 CFR § 135.209 20-minute VFR fuel reserve, and Mass-Balance in a single native call.
///
/// # Safety
/// - `input_ptr` must be a valid, non-null pointer to `FfiWeatherMissionInput`.
/// - `payloads_ptr` may be null only if `payloads_len == 0`.
/// - `out_result` must be a valid, non-null mutable pointer to `FfiPerformanceKinematicResult`.
#[no_mangle]
pub unsafe extern "C" fn traumateam_eval_mission_kinematics_ffi(
    input_ptr: *const FfiWeatherMissionInput,
    payloads_ptr: *const FfiPayloadItem,
    payloads_len: usize,
    out_result: *mut FfiPerformanceKinematicResult,
) -> i32 {
    if out_result.is_null() {
        return -1;
    }
    *out_result = FfiPerformanceKinematicResult::default();
    if input_ptr.is_null() {
        (*out_result).status_code = -1;
        return -1;
    }

    match std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        eval_mission_kinematics_inner(input_ptr, payloads_ptr, payloads_len, out_result)
    })) {
        Ok(rc) => rc,
        Err(_) => {
            *out_result = FfiPerformanceKinematicResult::default();
            (*out_result).status_code = -99;
            -99
        }
    }
}

unsafe fn eval_mission_kinematics_inner(
    input_ptr: *const FfiWeatherMissionInput,
    payloads_ptr: *const FfiPayloadItem,
    payloads_len: usize,
    out_result: *mut FfiPerformanceKinematicResult,
) -> i32 {
    let input = &*input_ptr;

    let Some(spec) = airframe_spec(input.airframe_id) else {
        (*out_result).status_code = -2;
        return -2;
    };

    // Fail closed on any NaN, Inf, or physically invalid mission parameters
    if !input.station_elevation_ft.is_finite()
        || !input.altimeter_inhg.is_finite()
        || input.altimeter_inhg <= 0.0
        || !input.oat_celsius.is_finite()
        || !input.wind_dir_deg.is_finite()
        || !input.wind_speed_kts.is_finite()
        || input.wind_speed_kts < 0.0
        || !input.true_course_deg.is_finite()
        || !input.leg_distance_nm.is_finite()
        || input.leg_distance_nm < 0.0
    {
        (*out_result).status_code = -8;
        return -8;
    }

    // 1. Evaluate Mass & Balance first
    let mut mb_res = FfiMassBalanceResult::default();
    let mb_rc = eval_mass_balance_inner(
        input.airframe_id,
        input.fuel_weight_kg,
        payloads_ptr,
        payloads_len,
        &mut mb_res,
    );
    if mb_rc != 0 {
        (*out_result).status_code = mb_rc;
        return mb_rc;
    }

    // 2. Compute Barometric Pressure Altitude & Thermodynamic Density Altitude
    let pa_ft = compute_pressure_altitude_ft(input.station_elevation_ft, input.altimeter_inhg);
    let da_ft = compute_density_altitude_ft(pa_ft, input.oat_celsius);

    let pa = Feet::new(pa_ft);
    let oat = Celsius::new(input.oat_celsius);
    let gw = Kilograms::new(mb_res.gross_weight_kg);

    // 3. Interpolate Certified RFM Hover, OEI Cat A, and Cruise Grids
    let max_ige = spec.get_max_ige_hover_weight(pa, oat).get();
    let max_oge = spec.get_max_oge_hover_weight(pa, oat).get();
    let max_oei = spec.get_max_oei_cat_a_weight(pa, oat).get();

    let ige_margin = max_ige - gw.get();
    let oge_margin = max_oge - gw.get();
    let oei_margin = max_oei - gw.get();

    let cruise_tas = spec.get_cruise_tas(pa, oat, gw).get();
    let cruise_ff = spec.get_cruise_fuel_flow(pa, oat, gw).get();
    let hover_ff = spec.get_hover_oge_fuel_flow(pa, oat, gw).get();
    let loiter_ff = spec.get_loiter_fuel_flow(pa, oat, gw).get();

    // 4. Solve Wind Triangle & Leg Fuel Integration
    let (gs_kts, th_deg, wca_deg, hw_kts, xw_kts, wind_flyable) = solve_wind_triangle_native(
        input.true_course_deg,
        cruise_tas,
        input.wind_dir_deg,
        input.wind_speed_kts,
    );

    let dist_nm = input.leg_distance_nm.max(0.0);
    let ete_hours = if wind_flyable && gs_kts > 0.0 {
        dist_nm / gs_kts
    } else {
        0.0
    };
    let ete_minutes = ete_hours * 60.0;
    let leg_fuel_burn = ete_hours * cruise_ff;
    let remaining_fuel = input.fuel_weight_kg - leg_fuel_burn;

    // 14 CFR § 135.209 VFR Day/Night minimum reserve: 20 minutes at cruise fuel flow
    let reserve_20min_kg = (20.0 / 60.0) * cruise_ff;
    let reserve_margin_kg = remaining_fuel - reserve_20min_kg;

    // 5. Determine overall LimitingFactor and DispatchVerdict
    let mut limiting_factor = mb_res.limiting_factor_code;
    let mut verdict = FfiVerdictCode::Go;

    if mb_res.is_overall_compliant == 0 {
        verdict = FfiVerdictCode::NoGo;
    } else if !wind_flyable {
        verdict = FfiVerdictCode::NoGo;
        limiting_factor = FfiLimitingFactorCode::UnflyableWind as u32;
    } else if oge_margin < 0.0 {
        verdict = FfiVerdictCode::NoGo;
        limiting_factor = FfiLimitingFactorCode::OgeHoverSceneDeficit as u32;
    } else if ige_margin < 0.0 {
        verdict = FfiVerdictCode::NoGo;
        limiting_factor = FfiLimitingFactorCode::IgeHoverDeficit as u32;
    } else if oei_margin < 0.0 {
        verdict = FfiVerdictCode::NoGo;
        limiting_factor = FfiLimitingFactorCode::OeiCatAHelipadDeficit as u32;
    } else if reserve_margin_kg < 0.0 {
        verdict = FfiVerdictCode::NoGo;
        limiting_factor = FfiLimitingFactorCode::Far135_209VfrReserveViolation as u32;
    } else if oge_margin < 50.0 || reserve_margin_kg < 25.0 {
        verdict = FfiVerdictCode::Caution;
    }

    let is_feasible = u8::from(verdict != FfiVerdictCode::NoGo);

    *out_result = FfiPerformanceKinematicResult {
        status_code: 0,
        verdict_code: verdict as u32,
        limiting_factor_code: limiting_factor,
        is_feasible,
        is_wind_flyable: u8::from(wind_flyable),
        _padding: [0; 2],
        pressure_altitude_ft: pa_ft,
        density_altitude_ft: da_ft,
        max_ige_hover_weight_kg: max_ige,
        max_oge_hover_weight_kg: max_oge,
        max_oei_cat_a_weight_kg: max_oei,
        ige_margin_kg: ige_margin,
        oge_margin_kg: oge_margin,
        oei_cat_a_margin_kg: oei_margin,
        cruise_tas_kts: cruise_tas,
        cruise_fuel_flow_kg_hr: cruise_ff,
        hover_oge_fuel_flow_kg_hr: hover_ff,
        loiter_fuel_flow_kg_hr: loiter_ff,
        groundspeed_kts: gs_kts,
        true_heading_deg: th_deg,
        wind_correction_angle_deg: wca_deg,
        headwind_component_kts: hw_kts,
        crosswind_component_kts: xw_kts,
        leg_ete_minutes: ete_minutes,
        leg_fuel_burn_kg: leg_fuel_burn,
        remaining_fuel_kg: remaining_fuel,
        reserve_fuel_20min_kg: reserve_20min_kg,
        reserve_margin_kg,
        mass_balance: mb_res,
    };

    0
}

// -----------------------------------------------------------------------------
// Additive Multi-Leg HEMS Mission C-ABI (Cold-Load, Speed Cap, 14 CFR § 135.267)
// -----------------------------------------------------------------------------

/// C-compatible multi-leg HEMS mission input structure marshaled from Go.
#[repr(C)]
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct FfiHemsMissionInput {
    pub airframe_id: u32,
    pub aux_fuel_tank_installed: u8,
    pub is_ifr_reserve: u8,
    pub is_elevated_helipad: u8,
    pub strict_missing_data_mode: u8,
    pub has_explicit_empty_weight: u8,
    pub has_explicit_empty_cg: u8,
    pub has_explicit_altimeter: u8,
    pub has_explicit_winds: u8,
    pub _padding: u32,
    pub base_elevation_ft: f64,
    pub lz_elevation_ft: f64,
    pub hospital_elevation_ft: f64,
    pub altimeter_inhg: f64,
    pub oat_celsius: f64,
    pub wind_dir_deg: f64,
    pub wind_speed_kts: f64,
    pub true_course_deg: f64,
    pub leg1_distance_nm: f64,
    pub leg2_distance_nm: f64,
    pub leg3_distance_nm: f64,
    pub max_allowable_speed_kts: f64,
    pub lz_loiter_min: f64,
    pub cold_load_restart_min: f64,
    pub hospital_loiter_min: f64,
    pub cold_unload_restart_min: f64,
    pub base_startup_min: f64,
    pub base_shutdown_min: f64,
    pub initial_fuel_kg: f64,
    pub patient_weight_kg: f64,
    pub crew_duty_elapsed_hr: f64,
    pub max_duty_hr: f64,
    pub override_empty_weight_kg: f64,
    pub override_empty_cg_long_mm: f64,
}

/// C-compatible Mass & Balance point for a single mission phase (TO, LZ, Hospital, Base Landing).
#[repr(C)]
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct FfiHemsPhaseCg {
    pub gross_weight_kg: f64,
    pub fuel_kg: f64,
    pub cg_long_mm: f64,
    pub cg_lat_mm: f64,
    pub is_compliant: u8,
    pub _padding: [u8; 7],
}

impl From<HemsPhaseState> for FfiHemsPhaseCg {
    fn from(s: HemsPhaseState) -> Self {
        Self {
            gross_weight_kg: s.gross_weight_kg,
            fuel_kg: s.fuel_kg,
            cg_long_mm: s.cg_long_mm,
            cg_lat_mm: s.cg_lat_mm,
            is_compliant: u8::from(s.is_compliant),
            _padding: [0; 7],
        }
    }
}

/// C-compatible output structure for full 3-transit / 7-phase HEMS mission evaluation.
#[repr(C)]
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct FfiHemsMissionResult {
    pub status_code: i32,
    pub verdict_code: u32,
    pub limiting_factor_code: u32,
    pub violations_mask: u32,
    pub is_feasible: u8,
    pub is_wind_flyable: u8,
    pub _padding: [u8; 6],
    pub lz_pressure_altitude_ft: f64,
    pub lz_density_altitude_ft: f64,
    pub rfm_cruise_tas_kts: f64,
    pub effective_tas_kts: f64,
    pub groundspeed_kts: f64,
    pub cruise_fuel_flow_kg_hr: f64,
    pub total_distance_nm: f64,
    pub leg1_ete_min: f64,
    pub leg2_ete_min: f64,
    pub leg3_ete_min: f64,
    pub total_flight_time_min: f64,
    pub total_ground_time_min: f64,
    pub total_mission_time_min: f64,
    pub projected_duty_hr: f64,
    pub max_duty_hr: f64,
    pub duty_margin_min: f64,
    pub hot_load_savings_required_min: f64,
    pub usable_fuel_capacity_kg: f64,
    pub fuel_tank_excess_kg: f64,
    pub total_fuel_burn_kg: f64,
    pub restart_fuel_burn_kg: f64,
    pub remaining_fuel_kg: f64,
    pub required_reserve_fuel_kg: f64,
    pub reserve_margin_kg: f64,
    pub reserve_margin_min: f64,
    pub max_ige_hover_weight_kg: f64,
    pub max_oge_hover_weight_kg: f64,
    pub max_oei_cat_a_weight_kg: f64,
    pub lz_ige_margin_kg: f64,
    pub lz_oge_margin_kg: f64,
    pub hospital_oei_margin_kg: f64,
    pub required_defuel_kg: f64,
    pub phase_takeoff: FfiHemsPhaseCg,
    pub phase_lz_departure: FfiHemsPhaseCg,
    pub phase_hospital_departure: FfiHemsPhaseCg,
    pub phase_base_landing: FfiHemsPhaseCg,
    pub takeoff_mb: FfiMassBalanceResult,
    pub lz_mb: FfiMassBalanceResult,
}

// Compile-time C-ABI layout guards locking every #[repr(C)] FFI struct's byte size,
// alignment, and key field offsets against Go's `cFfi*` mirrors and `traumateam_rfm.h`.
const _: () = {
    use std::mem::{align_of, offset_of, size_of};

    assert!(size_of::<FfiPayloadItem>() == 16);
    assert!(align_of::<FfiPayloadItem>() == 8);
    assert!(offset_of!(FfiPayloadItem, station_id) == 0);
    assert!(offset_of!(FfiPayloadItem, weight_kg) == 8);

    assert!(size_of::<FfiWeatherMissionInput>() == 72);
    assert!(align_of::<FfiWeatherMissionInput>() == 8);
    assert!(offset_of!(FfiWeatherMissionInput, airframe_id) == 0);
    assert!(offset_of!(FfiWeatherMissionInput, station_elevation_ft) == 8);
    assert!(offset_of!(FfiWeatherMissionInput, fuel_weight_kg) == 64);

    assert!(size_of::<FfiMassBalanceResult>() == 104);
    assert!(align_of::<FfiMassBalanceResult>() == 8);
    assert!(offset_of!(FfiMassBalanceResult, status_code) == 0);
    assert!(offset_of!(FfiMassBalanceResult, is_overall_compliant) == 11);
    assert!(offset_of!(FfiMassBalanceResult, gross_weight_kg) == 16);
    assert!(offset_of!(FfiMassBalanceResult, right_margin_mm) == 96);

    assert!(size_of::<FfiPerformanceKinematicResult>() == 296);
    assert!(align_of::<FfiPerformanceKinematicResult>() == 8);
    assert!(offset_of!(FfiPerformanceKinematicResult, status_code) == 0);
    assert!(offset_of!(FfiPerformanceKinematicResult, pressure_altitude_ft) == 16);
    assert!(offset_of!(FfiPerformanceKinematicResult, mass_balance) == 192);

    assert!(size_of::<FfiHemsMissionInput>() == 208);
    assert!(align_of::<FfiHemsMissionInput>() == 8);
    assert!(offset_of!(FfiHemsMissionInput, airframe_id) == 0);
    assert!(offset_of!(FfiHemsMissionInput, has_explicit_winds) == 11);
    assert!(offset_of!(FfiHemsMissionInput, base_elevation_ft) == 16);
    assert!(offset_of!(FfiHemsMissionInput, override_empty_cg_long_mm) == 200);

    assert!(size_of::<FfiHemsPhaseCg>() == 40);
    assert!(align_of::<FfiHemsPhaseCg>() == 8);
    assert!(offset_of!(FfiHemsPhaseCg, gross_weight_kg) == 0);
    assert!(offset_of!(FfiHemsPhaseCg, is_compliant) == 32);

    assert!(size_of::<FfiHemsMissionResult>() == 648);
    assert!(align_of::<FfiHemsMissionResult>() == 8);
    assert!(offset_of!(FfiHemsMissionResult, status_code) == 0);
    assert!(offset_of!(FfiHemsMissionResult, lz_pressure_altitude_ft) == 24);
    assert!(offset_of!(FfiHemsMissionResult, phase_takeoff) == 280);
    assert!(offset_of!(FfiHemsMissionResult, takeoff_mb) == 440);
    assert!(offset_of!(FfiHemsMissionResult, lz_mb) == 544);
};

impl Default for FfiHemsMissionResult {
    fn default() -> Self {
        Self {
            status_code: -1,
            verdict_code: FfiVerdictCode::NoGo as u32,
            limiting_factor_code: FfiLimitingFactorCode::InvalidInputOrStation as u32,
            violations_mask: 0,
            is_feasible: 0,
            is_wind_flyable: 0,
            _padding: [0; 6],
            lz_pressure_altitude_ft: 0.0,
            lz_density_altitude_ft: 0.0,
            rfm_cruise_tas_kts: 0.0,
            effective_tas_kts: 0.0,
            groundspeed_kts: 0.0,
            cruise_fuel_flow_kg_hr: 0.0,
            total_distance_nm: 0.0,
            leg1_ete_min: 0.0,
            leg2_ete_min: 0.0,
            leg3_ete_min: 0.0,
            total_flight_time_min: 0.0,
            total_ground_time_min: 0.0,
            total_mission_time_min: 0.0,
            projected_duty_hr: 0.0,
            max_duty_hr: 14.0,
            duty_margin_min: 0.0,
            hot_load_savings_required_min: 0.0,
            usable_fuel_capacity_kg: 0.0,
            fuel_tank_excess_kg: 0.0,
            total_fuel_burn_kg: 0.0,
            restart_fuel_burn_kg: 0.0,
            remaining_fuel_kg: 0.0,
            required_reserve_fuel_kg: 0.0,
            reserve_margin_kg: 0.0,
            reserve_margin_min: 0.0,
            max_ige_hover_weight_kg: 0.0,
            max_oge_hover_weight_kg: 0.0,
            max_oei_cat_a_weight_kg: 0.0,
            lz_ige_margin_kg: 0.0,
            lz_oge_margin_kg: 0.0,
            hospital_oei_margin_kg: 0.0,
            required_defuel_kg: 0.0,
            phase_takeoff: FfiHemsPhaseCg::default(),
            phase_lz_departure: FfiHemsPhaseCg::default(),
            phase_hospital_departure: FfiHemsPhaseCg::default(),
            phase_base_landing: FfiHemsPhaseCg::default(),
            takeoff_mb: FfiMassBalanceResult::default(),
            lz_mb: FfiMassBalanceResult::default(),
        }
    }
}

fn mb_snap_to_ffi(snap: &crate::mass_balance::MassBalanceSnapshot) -> FfiMassBalanceResult {
    FfiMassBalanceResult {
        status_code: 0,
        limiting_factor_code: FfiLimitingFactorCode::from(snap.limiting_factor) as u32,
        is_gw_compliant: u8::from(snap.is_gw_compliant),
        is_long_cg_compliant: u8::from(snap.is_long_cg_compliant),
        is_lat_cg_compliant: u8::from(snap.is_lat_cg_compliant),
        is_overall_compliant: u8::from(snap.is_overall_compliant),
        _padding: 0,
        gross_weight_kg: snap.gross_weight.get(),
        cg_long_mm: snap.cg_long.get(),
        cg_lat_mm: snap.cg_lat.get(),
        fwd_limit_mm: snap.fwd_limit.get(),
        aft_limit_mm: snap.aft_limit.get(),
        left_limit_mm: snap.left_limit.get(),
        right_limit_mm: snap.right_limit.get(),
        fwd_margin_mm: snap.fwd_margin.get(),
        aft_margin_mm: snap.aft_margin.get(),
        left_margin_mm: snap.left_margin.get(),
        right_margin_mm: snap.right_margin.get(),
    }
}

/// Evaluates a complete multi-leg HEMS mission (cold-load, speed cap, patient weight step-change,
/// usable fuel tank limits, and 14 CFR § 135.267 crew duty compliance) via C ABI.
///
/// # Safety
/// - `input_ptr` and `out_result` must be valid non-null pointers.
/// - `payloads_ptr` may be null only if `payloads_len == 0`.
#[no_mangle]
pub unsafe extern "C" fn traumateam_eval_hems_mission_ffi(
    input_ptr: *const FfiHemsMissionInput,
    payloads_ptr: *const FfiPayloadItem,
    payloads_len: usize,
    out_result: *mut FfiHemsMissionResult,
) -> i32 {
    if out_result.is_null() {
        return -1;
    }
    *out_result = FfiHemsMissionResult::default();
    if input_ptr.is_null() {
        (*out_result).status_code = -1;
        return -1;
    }

    match std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        eval_hems_mission_inner(input_ptr, payloads_ptr, payloads_len, out_result)
    })) {
        Ok(rc) => rc,
        Err(_) => {
            *out_result = FfiHemsMissionResult::default();
            (*out_result).status_code = -99;
            -99
        }
    }
}

unsafe fn eval_hems_mission_inner(
    input_ptr: *const FfiHemsMissionInput,
    payloads_ptr: *const FfiPayloadItem,
    payloads_len: usize,
    out_result: *mut FfiHemsMissionResult,
) -> i32 {
    let inp = &*input_ptr;

    let Some(spec) = airframe_spec(inp.airframe_id) else {
        (*out_result).status_code = -2;
        return -2;
    };

    // Strict finiteness & physical domain firewall
    let floats_ok = inp.base_elevation_ft.is_finite()
        && inp.lz_elevation_ft.is_finite()
        && inp.hospital_elevation_ft.is_finite()
        && inp.altimeter_inhg.is_finite()
        && inp.altimeter_inhg > 0.0
        && inp.oat_celsius.is_finite()
        && inp.oat_celsius > -273.15
        && inp.wind_dir_deg.is_finite()
        && inp.wind_speed_kts.is_finite()
        && inp.wind_speed_kts >= 0.0
        && inp.true_course_deg.is_finite()
        && inp.leg1_distance_nm.is_finite()
        && inp.leg1_distance_nm >= 0.0
        && inp.leg2_distance_nm.is_finite()
        && inp.leg2_distance_nm >= 0.0
        && inp.leg3_distance_nm.is_finite()
        && inp.leg3_distance_nm >= 0.0
        && inp.max_allowable_speed_kts.is_finite()
        && inp.max_allowable_speed_kts >= 0.0
        && inp.lz_loiter_min.is_finite()
        && inp.lz_loiter_min >= 0.0
        && inp.cold_load_restart_min.is_finite()
        && inp.cold_load_restart_min >= 0.0
        && inp.hospital_loiter_min.is_finite()
        && inp.hospital_loiter_min >= 0.0
        && inp.cold_unload_restart_min.is_finite()
        && inp.cold_unload_restart_min >= 0.0
        && inp.base_startup_min.is_finite()
        && inp.base_startup_min >= 0.0
        && inp.base_shutdown_min.is_finite()
        && inp.base_shutdown_min >= 0.0
        && inp.initial_fuel_kg.is_finite()
        && inp.initial_fuel_kg >= 0.0
        && inp.patient_weight_kg.is_finite()
        && inp.patient_weight_kg >= 0.0
        && inp.crew_duty_elapsed_hr.is_finite()
        && inp.crew_duty_elapsed_hr >= 0.0
        && inp.max_duty_hr.is_finite()
        && inp.max_duty_hr >= 0.0
        && inp.override_empty_weight_kg.is_finite()
        && inp.override_empty_weight_kg >= 0.0
        && inp.override_empty_cg_long_mm.is_finite()
        && inp.override_empty_cg_long_mm >= 0.0;

    if !floats_ok {
        (*out_result).status_code = -8;
        return -8;
    }

    if payloads_len > 0 && payloads_ptr.is_null() {
        (*out_result).status_code = -4;
        return -4;
    }

    let raw_slice = if payloads_len == 0 {
        &[][..]
    } else {
        std::slice::from_raw_parts(payloads_ptr, payloads_len)
    };

    let mut items = Vec::with_capacity(raw_slice.len());
    for p in raw_slice {
        if !p.weight_kg.is_finite() || p.weight_kg < 0.0 {
            (*out_result).status_code = -5;
            return -5;
        }
        let Some(st_id) = FfiStationId::from_u32(p.station_id) else {
            (*out_result).status_code = -6;
            return -6;
        };
        items.push(PayloadItem::new(
            "FFI_CREW_GEAR",
            "FFI Payload",
            st_id,
            Kilograms::new(p.weight_kg),
        ));
    }

    let mission_input = HemsMissionInput {
        base_elevation_ft: inp.base_elevation_ft,
        lz_elevation_ft: inp.lz_elevation_ft,
        hospital_elevation_ft: inp.hospital_elevation_ft,
        altimeter_inhg: inp.altimeter_inhg,
        oat_celsius: inp.oat_celsius,
        wind_dir_deg: inp.wind_dir_deg,
        wind_speed_kts: inp.wind_speed_kts,
        true_course_deg: inp.true_course_deg,
        leg1_distance_nm: inp.leg1_distance_nm,
        leg2_distance_nm: inp.leg2_distance_nm,
        leg3_distance_nm: inp.leg3_distance_nm,
        max_allowable_speed_kts: inp.max_allowable_speed_kts,
        lz_loiter_min: inp.lz_loiter_min,
        cold_load_restart_min: inp.cold_load_restart_min,
        hospital_loiter_min: inp.hospital_loiter_min,
        cold_unload_restart_min: inp.cold_unload_restart_min,
        base_startup_min: inp.base_startup_min,
        base_shutdown_min: inp.base_shutdown_min,
        initial_fuel_kg: inp.initial_fuel_kg,
        aux_fuel_tank_installed: inp.aux_fuel_tank_installed != 0,
        patient_weight_kg: inp.patient_weight_kg,
        crew_duty_elapsed_hr: inp.crew_duty_elapsed_hr,
        max_duty_hr: inp.max_duty_hr,
        is_ifr_reserve: inp.is_ifr_reserve != 0,
        is_elevated_helipad: inp.is_elevated_helipad != 0,
        strict_missing_data_mode: inp.strict_missing_data_mode != 0,
        has_explicit_empty_weight: inp.has_explicit_empty_weight != 0,
        has_explicit_empty_cg: inp.has_explicit_empty_cg != 0,
        has_explicit_altimeter: inp.has_explicit_altimeter != 0,
        has_explicit_winds: inp.has_explicit_winds != 0,
        override_empty_weight_kg: inp.override_empty_weight_kg,
        override_empty_cg_long_mm: inp.override_empty_cg_long_mm,
    };

    match evaluate_hems_mission(spec, &mission_input, &items) {
        Ok(eval) => {
            *out_result = FfiHemsMissionResult {
                status_code: 0,
                verdict_code: FfiVerdictCode::from(eval.verdict) as u32,
                limiting_factor_code: FfiLimitingFactorCode::from(eval.limiting_factor) as u32,
                violations_mask: eval.violations_mask,
                is_feasible: u8::from(eval.is_feasible),
                is_wind_flyable: u8::from(eval.is_wind_flyable),
                _padding: [0; 6],
                lz_pressure_altitude_ft: eval.lz_pressure_altitude_ft,
                lz_density_altitude_ft: eval.lz_density_altitude_ft,
                rfm_cruise_tas_kts: eval.rfm_cruise_tas_kts,
                effective_tas_kts: eval.effective_tas_kts,
                groundspeed_kts: eval.groundspeed_kts,
                cruise_fuel_flow_kg_hr: eval.cruise_fuel_flow_kg_hr,
                total_distance_nm: eval.total_distance_nm,
                leg1_ete_min: eval.leg1_ete_min,
                leg2_ete_min: eval.leg2_ete_min,
                leg3_ete_min: eval.leg3_ete_min,
                total_flight_time_min: eval.total_flight_time_min,
                total_ground_time_min: eval.total_ground_time_min,
                total_mission_time_min: eval.total_mission_time_min,
                projected_duty_hr: eval.projected_duty_hr,
                max_duty_hr: eval.max_duty_hr,
                duty_margin_min: eval.duty_margin_min,
                hot_load_savings_required_min: eval.hot_load_savings_required_min,
                usable_fuel_capacity_kg: eval.usable_fuel_capacity_kg,
                fuel_tank_excess_kg: eval.fuel_tank_excess_kg,
                total_fuel_burn_kg: eval.total_fuel_burn_kg,
                restart_fuel_burn_kg: eval.restart_fuel_burn_kg,
                remaining_fuel_kg: eval.remaining_fuel_kg,
                required_reserve_fuel_kg: eval.required_reserve_fuel_kg,
                reserve_margin_kg: eval.reserve_margin_kg,
                reserve_margin_min: eval.reserve_margin_min,
                max_ige_hover_weight_kg: eval.max_ige_hover_weight_kg,
                max_oge_hover_weight_kg: eval.max_oge_hover_weight_kg,
                max_oei_cat_a_weight_kg: eval.max_oei_cat_a_weight_kg,
                lz_ige_margin_kg: eval.lz_ige_margin_kg,
                lz_oge_margin_kg: eval.lz_oge_margin_kg,
                hospital_oei_margin_kg: eval.hospital_oei_margin_kg,
                required_defuel_kg: eval.required_defuel_kg,
                phase_takeoff: FfiHemsPhaseCg::from(eval.phase_takeoff),
                phase_lz_departure: FfiHemsPhaseCg::from(eval.phase_lz_departure),
                phase_hospital_departure: FfiHemsPhaseCg::from(eval.phase_hospital_departure),
                phase_base_landing: FfiHemsPhaseCg::from(eval.phase_base_landing),
                takeoff_mb: mb_snap_to_ffi(&eval.takeoff_mb),
                lz_mb: mb_snap_to_ffi(&eval.lz_mb),
            };
            0
        }
        Err(_) => {
            (*out_result).status_code = -7;
            -7
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_ffi_abi_version() {
        assert_eq!(traumateam_ffi_abi_version(), 100);
    }

    #[test]
    fn test_ffi_atmosphere_leadville() {
        let mut pa = 0.0;
        let mut da = 0.0;
        let rc =
            unsafe { traumateam_compute_atmosphere_ffi(9800.0, 29.70, 28.0, &mut pa, &mut da) };
        assert_eq!(rc, 0);
        assert!(pa > 9950.0 && pa < 10100.0);
        assert!(da > 13400.0 && da < 13800.0);
    }

    #[test]
    fn test_ffi_mass_balance_h145_nominal_and_mtow_exceeded() {
        let payloads = [
            FfiPayloadItem {
                station_id: FfiStationId::PilotRh as u32,
                _padding: 0,
                weight_kg: 90.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::CrewAttendantAftLh as u32,
                _padding: 0,
                weight_kg: 85.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::PrimaryPatientLitter as u32,
                _padding: 0,
                weight_kg: 95.0,
            },
        ];

        let mut res = FfiMassBalanceResult::default();
        let rc = unsafe {
            traumateam_eval_mass_balance_ffi(
                FfiAirframeId::AirbusH145 as u32,
                450.0,
                payloads.as_ptr(),
                payloads.len(),
                &mut res,
            )
        };
        assert_eq!(rc, 0);
        assert_eq!(res.is_overall_compliant, 1);
        assert_eq!(res.limiting_factor_code, FfiLimitingFactorCode::None as u32);
        assert!((res.gross_weight_kg - (2140.0 + 90.0 + 85.0 + 95.0 + 450.0)).abs() < 1e-6);

        // Exceed MTOW (3700 kg) with balanced cabin & cockpit loading
        let heavy_payloads = [
            FfiPayloadItem {
                station_id: FfiStationId::PilotRh as u32,
                _padding: 0,
                weight_kg: 100.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::CopilotLh as u32,
                _padding: 0,
                weight_kg: 100.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::CrewAttendantAftLh as u32,
                _padding: 0,
                weight_kg: 100.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::CrewAttendantAftRh as u32,
                _padding: 0,
                weight_kg: 100.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::PrimaryPatientLitter as u32,
                _padding: 0,
                weight_kg: 180.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::SecondaryPatientLitter as u32,
                _padding: 0,
                weight_kg: 150.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::AftAvionicsCargo as u32,
                _padding: 0,
                weight_kg: 150.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::MedicalCabinetRack as u32,
                _padding: 0,
                weight_kg: 120.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::OxygenSystem as u32,
                _padding: 0,
                weight_kg: 50.0,
            },
        ];
        let mut heavy_res = FfiMassBalanceResult::default();
        let rc2 = unsafe {
            traumateam_eval_mass_balance_ffi(
                FfiAirframeId::AirbusH145 as u32,
                694.0,
                heavy_payloads.as_ptr(),
                heavy_payloads.len(),
                &mut heavy_res,
            )
        };
        assert_eq!(rc2, 0);
        assert_eq!(heavy_res.is_overall_compliant, 0);
        assert_eq!(
            heavy_res.limiting_factor_code,
            FfiLimitingFactorCode::MtowExceeded as u32
        );
    }

    #[test]
    fn test_ffi_mission_kinematics_end_to_end() {
        let payloads = [
            FfiPayloadItem {
                station_id: FfiStationId::PilotRh as u32,
                _padding: 0,
                weight_kg: 88.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::CrewAttendantAftLh as u32,
                _padding: 0,
                weight_kg: 82.0,
            },
            FfiPayloadItem {
                station_id: FfiStationId::PrimaryPatientLitter as u32,
                _padding: 0,
                weight_kg: 90.0,
            },
        ];

        // 1. Nominal KAPA low-altitude mission -> GO
        let nominal_input = FfiWeatherMissionInput {
            airframe_id: FfiAirframeId::AirbusH145 as u32,
            _padding: 0,
            station_elevation_ft: 5885.0,
            altimeter_inhg: 29.95,
            oat_celsius: 15.0,
            wind_dir_deg: 180.0,
            wind_speed_kts: 10.0,
            true_course_deg: 270.0,
            leg_distance_nm: 45.0,
            fuel_weight_kg: 450.0,
        };

        let mut out_go = FfiPerformanceKinematicResult::default();
        let rc = unsafe {
            traumateam_eval_mission_kinematics_ffi(
                &nominal_input,
                payloads.as_ptr(),
                payloads.len(),
                &mut out_go,
            )
        };
        assert_eq!(rc, 0);
        assert_eq!(out_go.is_feasible, 1);
        assert_eq!(out_go.verdict_code, FfiVerdictCode::Go as u32);
        assert!(out_go.oge_margin_kg > 50.0);
        assert!(out_go.reserve_margin_kg > 50.0);

        // 2. High-DA Leadville (9,800 ft, 28C) heavy load -> OGE_HOVER_SCENE_DEFICIT NO-GO
        let high_da_input = FfiWeatherMissionInput {
            airframe_id: FfiAirframeId::AirbusH145 as u32,
            _padding: 0,
            station_elevation_ft: 9800.0,
            altimeter_inhg: 29.70,
            oat_celsius: 28.0,
            wind_dir_deg: 260.0,
            wind_speed_kts: 15.0,
            true_course_deg: 260.0,
            leg_distance_nm: 60.0,
            fuel_weight_kg: 600.0,
        };

        let mut out_nogo = FfiPerformanceKinematicResult::default();
        let rc2 = unsafe {
            traumateam_eval_mission_kinematics_ffi(
                &high_da_input,
                payloads.as_ptr(),
                payloads.len(),
                &mut out_nogo,
            )
        };
        assert_eq!(rc2, 0);
        assert_eq!(out_nogo.is_feasible, 0);
        assert_eq!(out_nogo.verdict_code, FfiVerdictCode::NoGo as u32);
        assert_eq!(
            out_nogo.limiting_factor_code,
            FfiLimitingFactorCode::OgeHoverSceneDeficit as u32
        );
        assert!(out_nogo.oge_margin_kg < 0.0);
    }

    #[test]
    fn test_ffi_c_abi_struct_layout_and_alignment() {
        assert_eq!(std::mem::size_of::<FfiPayloadItem>(), 16);
        assert_eq!(std::mem::align_of::<FfiPayloadItem>(), 8);
        assert_eq!(std::mem::size_of::<FfiWeatherMissionInput>(), 72);
        assert_eq!(std::mem::align_of::<FfiWeatherMissionInput>(), 8);
        assert_eq!(std::mem::size_of::<FfiMassBalanceResult>(), 104);
        assert_eq!(std::mem::align_of::<FfiMassBalanceResult>(), 8);
        assert_eq!(std::mem::size_of::<FfiPerformanceKinematicResult>(), 296);
        assert_eq!(std::mem::align_of::<FfiPerformanceKinematicResult>(), 8);
    }

    #[test]
    fn test_ffi_nan_inf_and_null_pointer_fail_closed() {
        // 1. Null pointer guards
        let mut pa = 0.0;
        assert_eq!(
            unsafe {
                traumateam_compute_atmosphere_ffi(0.0, 29.92, 15.0, &mut pa, std::ptr::null_mut())
            },
            -1
        );
        assert_eq!(
            unsafe {
                traumateam_eval_mass_balance_ffi(
                    0,
                    300.0,
                    std::ptr::null(),
                    0,
                    std::ptr::null_mut(),
                )
            },
            -1
        );
        let mut out_kin = FfiPerformanceKinematicResult::default();
        assert_eq!(
            unsafe {
                traumateam_eval_mission_kinematics_ffi(
                    std::ptr::null(),
                    std::ptr::null(),
                    0,
                    &mut out_kin,
                )
            },
            -1
        );

        // 2. Wind triangle NaN/Inf/negative wind guards
        for &(tc, tas, wd, ws) in &[
            (f64::NAN, 130.0, 180.0, 10.0),
            (180.0, f64::NAN, 180.0, 10.0),
            (180.0, 130.0, f64::INFINITY, 10.0),
            (180.0, 130.0, 180.0, f64::NEG_INFINITY),
            (180.0, 130.0, 180.0, -5.0),
        ] {
            let (gs, _th, _wca, _hw, _xw, flyable) = solve_wind_triangle_native(tc, tas, wd, ws);
            assert!(!flyable);
            assert_eq!(gs, 0.0);
        }

        // 3. Every float field of FfiWeatherMissionInput rejects NaN/Inf
        let base = FfiWeatherMissionInput {
            airframe_id: 0,
            _padding: 0,
            station_elevation_ft: 5000.0,
            altimeter_inhg: 29.92,
            oat_celsius: 15.0,
            wind_dir_deg: 180.0,
            wind_speed_kts: 10.0,
            true_course_deg: 270.0,
            leg_distance_nm: 30.0,
            fuel_weight_kg: 400.0,
        };

        let mut cases = Vec::new();
        for bad in [f64::NAN, f64::INFINITY, f64::NEG_INFINITY] {
            let mut c1 = base;
            c1.station_elevation_ft = bad;
            cases.push(c1);
            let mut c2 = base;
            c2.altimeter_inhg = bad;
            cases.push(c2);
            let mut c3 = base;
            c3.oat_celsius = bad;
            cases.push(c3);
            let mut c4 = base;
            c4.wind_dir_deg = bad;
            cases.push(c4);
            let mut c5 = base;
            c5.wind_speed_kts = bad;
            cases.push(c5);
            let mut c6 = base;
            c6.true_course_deg = bad;
            cases.push(c6);
            let mut c7 = base;
            c7.leg_distance_nm = bad;
            cases.push(c7);
            let mut c8 = base;
            c8.fuel_weight_kg = bad;
            cases.push(c8);
        }

        for bad_input in cases {
            let mut res = FfiPerformanceKinematicResult::default();
            let rc = unsafe {
                traumateam_eval_mission_kinematics_ffi(&bad_input, std::ptr::null(), 0, &mut res)
            };
            assert!(
                rc < 0,
                "expected error status for bad input {bad_input:?}, got {rc}"
            );
            assert_eq!(res.is_feasible, 0);
            assert_eq!(res.verdict_code, FfiVerdictCode::NoGo as u32);
        }
    }
}
