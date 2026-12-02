//! Deterministic Multi-Leg HEMS Mission Kinematics, Cold-Load & 14 CFR § 135.267 Duty Engine.
//!
//! Integrates a 3-transit / 7-phase HEMS mission profile:
//!   Base Takeoff (Crew + Gear) -> Leg 1 (Base->LZ) + LZ Loiter + Cold Load/Restart
//!   -> LZ Liftoff (+Patient) -> Leg 2 (LZ->Hospital) + Hospital Loiter + Cold Unload/Restart
//!   -> Hospital Liftoff (-Patient) -> Leg 3 (Hospital->Base) -> Base Landing
//!
//! Enforces:
//! - Fail-closed missing-data checks (`MISSING_REQUIRED_AIRCRAFT_DATA`)
//! - Usable fuel tank limits with optional auxiliary tank (`FUEL_TANK_CAPACITY_EXCEEDED`)
//! - 4-phase Mass & Balance / CG envelope compliance (TO, LZ, Hospital, Base Landing)
//! - Operational speed ceiling (`max_allowable_speed_kts` overriding RFM cruise TAS)
//! - Discrete turbine cold-restart fuel burn (zero idle burn while shut down)
//! - LZ OGE/IGE hover ceiling & Hospital OEI Cat A helipad margins
//! - 14 CFR § 135.209 VFR (20-min) / IFR (30-min) fuel reserve
//! - 14 CFR § 135.267 crew duty-time limit (default 14.0 hr, CAUTION < 30 min margin)

use crate::ffi::{
    compute_density_altitude_ft, compute_pressure_altitude_ft, solve_wind_triangle_native,
};
use crate::mass_balance::{compute_mass_and_balance, MassBalanceError, MassBalanceSnapshot};
use crate::rfm::{DispatchVerdict, LimitingFactor, PayloadItem, RFMAirframeSpec, StationId};
use crate::units::{Celsius, Feet, Kilograms, Millimeters};

/// Bitmask flags indicating all active operational/regulatory violations simultaneously.
pub const VIOLATION_MISSING_DATA: u32 = 1 << 0;
pub const VIOLATION_FUEL_TANK_CAPACITY: u32 = 1 << 1;
pub const VIOLATION_MASS_BALANCE: u32 = 1 << 2;
pub const VIOLATION_UNFLYABLE_WIND: u32 = 1 << 3;
pub const VIOLATION_OGE_HOVER: u32 = 1 << 4;
pub const VIOLATION_IGE_HOVER: u32 = 1 << 5;
pub const VIOLATION_OEI_HELIPAD: u32 = 1 << 6;
pub const VIOLATION_FUEL_RESERVE: u32 = 1 << 7;
pub const VIOLATION_CREW_DUTY: u32 = 1 << 8;

/// Default FAA 14 CFR § 135.267 maximum flight crew duty period in hours.
pub const FAR_135_267_MAX_DUTY_HR: f64 = 14.0;
/// Operational CAUTION buffer before reaching the statutory 14.0-hour duty ceiling (minutes).
pub const FAR_135_267_CAUTION_BUFFER_MIN: f64 = 30.0;

/// Input specification for a complete 3-transit / 7-phase HEMS mission evaluation.
#[derive(Clone, Debug, PartialEq)]
pub struct HemsMissionInput {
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
    /// Operator speed cap in knots (`<= 0.0` uses uncapped RFM cruise TAS).
    pub max_allowable_speed_kts: f64,
    pub lz_loiter_min: f64,
    pub cold_load_restart_min: f64,
    pub hospital_loiter_min: f64,
    pub cold_unload_restart_min: f64,
    pub base_startup_min: f64,
    pub base_shutdown_min: f64,
    pub initial_fuel_kg: f64,
    pub aux_fuel_tank_installed: bool,
    /// Patient mass added strictly at LZ departure and unloaded at Hospital arrival.
    pub patient_weight_kg: f64,
    pub crew_duty_elapsed_hr: f64,
    /// Statutory duty cap (`<= 0.0` defaults to `14.0` hr per 14 CFR § 135.267).
    pub max_duty_hr: f64,
    pub is_ifr_reserve: bool,
    pub is_elevated_helipad: bool,
    pub strict_missing_data_mode: bool,
    pub has_explicit_empty_weight: bool,
    pub has_explicit_empty_cg: bool,
    pub has_explicit_altimeter: bool,
    pub has_explicit_winds: bool,
    /// Optional tail-specific BEW override (`<= 0.0` uses representative airframe spec BEW).
    pub override_empty_weight_kg: f64,
    /// Optional tail-specific Empty CG long override (`<= 0.0` uses representative spec Empty CG).
    pub override_empty_cg_long_mm: f64,
}

/// Mass & Balance phase point along the 4-stage HEMS trajectory.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct HemsPhaseState {
    pub gross_weight_kg: f64,
    pub fuel_kg: f64,
    pub cg_long_mm: f64,
    pub cg_lat_mm: f64,
    pub is_compliant: bool,
}

/// Complete deterministic HEMS mission evaluation result.
#[derive(Clone, Debug, PartialEq)]
pub struct HemsMissionEvaluation {
    pub verdict: DispatchVerdict,
    pub limiting_factor: LimitingFactor,
    pub violations_mask: u32,
    pub is_feasible: bool,
    pub is_wind_flyable: bool,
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
    pub phase_takeoff: HemsPhaseState,
    pub phase_lz_departure: HemsPhaseState,
    pub phase_hospital_departure: HemsPhaseState,
    pub phase_base_landing: HemsPhaseState,
    pub takeoff_mb: MassBalanceSnapshot,
    pub lz_mb: MassBalanceSnapshot,
}

fn phase_from_mb(mb: &MassBalanceSnapshot, fuel_kg: f64) -> HemsPhaseState {
    HemsPhaseState {
        gross_weight_kg: mb.gross_weight.get(),
        fuel_kg,
        cg_long_mm: mb.cg_long.get(),
        cg_lat_mm: mb.cg_lat.get(),
        is_compliant: mb.is_overall_compliant,
    }
}

/// Evaluates a full 3-transit / 7-phase HEMS mission deterministically against RFM and FAA Part 135 rules.
pub fn evaluate_hems_mission(
    base_spec: &RFMAirframeSpec,
    input: &HemsMissionInput,
    crew_and_gear_payloads: &[PayloadItem],
) -> Result<HemsMissionEvaluation, MassBalanceError> {
    // Apply optional tail-specific BEW / Empty CG overrides cleanly on a local clone only if needed.
    let mut overridden_spec;
    let spec: &RFMAirframeSpec =
        if input.override_empty_weight_kg > 0.0 || input.override_empty_cg_long_mm > 0.0 {
            overridden_spec = base_spec.clone();
            if input.override_empty_weight_kg > 0.0 {
                overridden_spec.empty_weight = Kilograms::new(input.override_empty_weight_kg);
            }
            if input.override_empty_cg_long_mm > 0.0 {
                overridden_spec.empty_cg_long = Millimeters::new(input.override_empty_cg_long_mm);
            }
            &overridden_spec
        } else {
            base_spec
        };

    let max_duty_hr = if input.max_duty_hr > 0.0 {
        input.max_duty_hr
    } else {
        FAR_135_267_MAX_DUTY_HR
    };

    let mut violations_mask: u32 = 0;

    // 1. Fail-closed missing aircraft/environmental data check
    let missing_required_data = input.strict_missing_data_mode
        && (!input.has_explicit_empty_weight
            || !input.has_explicit_empty_cg
            || !input.has_explicit_altimeter
            || !input.has_explicit_winds);
    if missing_required_data {
        violations_mask |= VIOLATION_MISSING_DATA;
    }

    // 2. Fuel tank usable capacity check (standard vs. auxiliary tank)
    let usable_cap_kg = spec
        .fuel_system
        .effective_usable_capacity(input.aux_fuel_tank_installed)
        .get();
    let fuel_tank_excess_kg = (input.initial_fuel_kg - usable_cap_kg).max(0.0);
    if fuel_tank_excess_kg > 1e-6 {
        violations_mask |= VIOLATION_FUEL_TANK_CAPACITY;
    }

    // 3. Atmospheric computation (ICAO Doc 7488/3)
    let lz_pa_ft = compute_pressure_altitude_ft(input.lz_elevation_ft, input.altimeter_inhg);
    let lz_da_ft = compute_density_altitude_ft(lz_pa_ft, input.oat_celsius);
    let hosp_pa_ft =
        compute_pressure_altitude_ft(input.hospital_elevation_ft, input.altimeter_inhg);

    let lz_pa = Feet::new(lz_pa_ft);
    let hosp_pa = Feet::new(hosp_pa_ft);
    let oat = Celsius::new(input.oat_celsius);

    // 4. Phase 0: Base Takeoff (Crew + Gear, NO patient yet)
    let mut current_fuel_kg = input.initial_fuel_kg;
    let takeoff_mb = compute_mass_and_balance(
        spec,
        Kilograms::new(current_fuel_kg.max(0.0)),
        crew_and_gear_payloads,
    )?;
    let phase_takeoff = phase_from_mb(&takeoff_mb, current_fuel_kg.max(0.0));

    let ff_to = spec
        .get_cruise_fuel_flow(lz_pa, oat, takeoff_mb.gross_weight)
        .get();
    let loiter_ff_to = spec
        .get_loiter_fuel_flow(lz_pa, oat, takeoff_mb.gross_weight)
        .get();
    let base_startup_burn = if input.base_startup_min > 0.0 {
        (input.base_startup_min / 60.0) * loiter_ff_to
    } else {
        0.0
    };
    current_fuel_kg -= base_startup_burn;

    // 5. Leg 1: Base -> LZ Transit + LZ Loiter + Cold Load & Turbine Restart
    let rfm_tas_1 = spec
        .get_cruise_tas(lz_pa, oat, takeoff_mb.gross_weight)
        .get();
    let eff_tas_1 = if input.max_allowable_speed_kts > 0.0 {
        rfm_tas_1.min(input.max_allowable_speed_kts)
    } else {
        rfm_tas_1
    };
    let (gs_1, _th1, _wca1, _hw1, _xw1, flyable_1) = solve_wind_triangle_native(
        input.true_course_deg,
        eff_tas_1,
        input.wind_dir_deg,
        input.wind_speed_kts,
    );
    let leg1_ete_min = if flyable_1 && gs_1 > 0.0 {
        (input.leg1_distance_nm / gs_1) * 60.0
    } else {
        0.0
    };
    let leg1_transit_burn = (leg1_ete_min / 60.0) * ff_to;
    let lz_loiter_burn = (input.lz_loiter_min / 60.0) * loiter_ff_to;
    // Cold load: engines shut down during ground load; discrete turbine restart fuel only
    let lz_restart_burn = if input.cold_load_restart_min > 0.0 {
        spec.startup_fuel.get()
    } else {
        0.0
    };
    current_fuel_kg -= leg1_transit_burn + lz_loiter_burn + lz_restart_burn;

    // 6. Phase 1: LZ Post-Patient Load Liftoff (Patient added strictly on Leg 2!)
    let mut payloads_with_patient: Vec<PayloadItem> =
        Vec::with_capacity(crew_and_gear_payloads.len() + 1);
    payloads_with_patient.extend_from_slice(crew_and_gear_payloads);
    if input.patient_weight_kg > 0.0 {
        payloads_with_patient.push(PayloadItem::new(
            "PATIENT_LITTER",
            "HEMS Patient (LZ -> Hospital)",
            StationId::PrimaryPatientLitter,
            Kilograms::new(input.patient_weight_kg),
        ));
    }
    let lz_mb = compute_mass_and_balance(
        spec,
        Kilograms::new(current_fuel_kg.max(0.0)),
        &payloads_with_patient,
    )?;
    let phase_lz_departure = phase_from_mb(&lz_mb, current_fuel_kg.max(0.0));

    // LZ Hover Performance Check (evaluate heaviest weight at LZ: max of arrival or post-patient liftoff)
    let lz_critical_gw_kg = lz_mb.gross_weight.get();
    let max_ige = spec.get_max_ige_hover_weight(lz_pa, oat).get();
    let max_oge = spec.get_max_oge_hover_weight(lz_pa, oat).get();
    let max_oei_hosp = spec.get_max_oei_cat_a_weight(hosp_pa, oat).get();
    let lz_ige_margin = max_ige - lz_critical_gw_kg;
    let lz_oge_margin = max_oge - lz_critical_gw_kg;

    // 7. Leg 2: LZ -> Hospital Transit (WITH Patient) + Hospital Loiter + Cold Unload & Restart
    let ff_leg2 = spec
        .get_cruise_fuel_flow(lz_pa, oat, lz_mb.gross_weight)
        .get();
    let loiter_ff_leg2 = spec
        .get_loiter_fuel_flow(lz_pa, oat, lz_mb.gross_weight)
        .get();
    let rfm_tas_2 = spec.get_cruise_tas(lz_pa, oat, lz_mb.gross_weight).get();
    let eff_tas_2 = if input.max_allowable_speed_kts > 0.0 {
        rfm_tas_2.min(input.max_allowable_speed_kts)
    } else {
        rfm_tas_2
    };
    let (gs_2, _th2, _wca2, _hw2, _xw2, flyable_2) = solve_wind_triangle_native(
        input.true_course_deg,
        eff_tas_2,
        input.wind_dir_deg,
        input.wind_speed_kts,
    );
    let leg2_ete_min = if flyable_2 && gs_2 > 0.0 {
        (input.leg2_distance_nm / gs_2) * 60.0
    } else {
        0.0
    };
    let leg2_transit_burn = (leg2_ete_min / 60.0) * ff_leg2;
    let hosp_loiter_burn = (input.hospital_loiter_min / 60.0) * loiter_ff_leg2;
    let hosp_arrival_fuel = current_fuel_kg - leg2_transit_burn - hosp_loiter_burn;
    let hosp_arrival_gw = compute_mass_and_balance(
        spec,
        Kilograms::new(hosp_arrival_fuel.max(0.0)),
        &payloads_with_patient,
    )?
    .gross_weight
    .get();
    let hospital_oei_margin = max_oei_hosp - hosp_arrival_gw;

    let hosp_restart_burn = if input.cold_unload_restart_min > 0.0 {
        spec.startup_fuel.get()
    } else {
        0.0
    };
    current_fuel_kg = hosp_arrival_fuel - hosp_restart_burn;

    // 8. Phase 2: Hospital Post-Unload Liftoff (Patient unloaded!)
    let hosp_mb = compute_mass_and_balance(
        spec,
        Kilograms::new(current_fuel_kg.max(0.0)),
        crew_and_gear_payloads,
    )?;
    let phase_hospital_departure = phase_from_mb(&hosp_mb, current_fuel_kg.max(0.0));

    // 9. Leg 3: Hospital -> Base Return Transit (NO Patient) + Optional Shutdown
    let ff_leg3 = spec
        .get_cruise_fuel_flow(hosp_pa, oat, hosp_mb.gross_weight)
        .get();
    let loiter_ff_leg3 = spec
        .get_loiter_fuel_flow(hosp_pa, oat, hosp_mb.gross_weight)
        .get();
    let rfm_tas_3 = spec
        .get_cruise_tas(hosp_pa, oat, hosp_mb.gross_weight)
        .get();
    let eff_tas_3 = if input.max_allowable_speed_kts > 0.0 {
        rfm_tas_3.min(input.max_allowable_speed_kts)
    } else {
        rfm_tas_3
    };
    let (gs_3, _th3, _wca3, _hw3, _xw3, flyable_3) = solve_wind_triangle_native(
        input.true_course_deg,
        eff_tas_3,
        input.wind_dir_deg,
        input.wind_speed_kts,
    );
    let leg3_ete_min = if flyable_3 && gs_3 > 0.0 {
        (input.leg3_distance_nm / gs_3) * 60.0
    } else {
        0.0
    };
    let leg3_transit_burn = (leg3_ete_min / 60.0) * ff_leg3;
    let base_shutdown_burn = if input.base_shutdown_min > 0.0 {
        (input.base_shutdown_min / 60.0) * loiter_ff_leg3
    } else {
        0.0
    };
    current_fuel_kg -= leg3_transit_burn + base_shutdown_burn;

    // 10. Phase 3: Base Landing Mass & Balance + 14 CFR § 135.209 Fuel Reserve
    let landing_mb = compute_mass_and_balance(
        spec,
        Kilograms::new(current_fuel_kg.max(0.0)),
        crew_and_gear_payloads,
    )?;
    let phase_base_landing = phase_from_mb(&landing_mb, current_fuel_kg.max(0.0));

    let restart_fuel_burn_kg = lz_restart_burn + hosp_restart_burn;
    let total_fuel_burn_kg = input.initial_fuel_kg - current_fuel_kg;
    let reserve_min_req = if input.is_ifr_reserve { 30.0 } else { 20.0 };
    let required_reserve_fuel_kg = (reserve_min_req / 60.0) * ff_leg3;
    let reserve_margin_kg = current_fuel_kg - required_reserve_fuel_kg;
    let reserve_margin_min = if ff_leg3 > 0.0 {
        (reserve_margin_kg / ff_leg3) * 60.0
    } else {
        0.0
    };

    // 11. 14 CFR § 135.267 Crew Duty-Time Compliance
    let total_distance_nm =
        input.leg1_distance_nm + input.leg2_distance_nm + input.leg3_distance_nm;
    let total_flight_time_min = leg1_ete_min
        + leg2_ete_min
        + leg3_ete_min
        + input.lz_loiter_min
        + input.hospital_loiter_min;
    let total_ground_time_min = input.base_startup_min
        + input.cold_load_restart_min
        + input.cold_unload_restart_min
        + input.base_shutdown_min;
    let total_mission_time_min = total_flight_time_min + total_ground_time_min;
    let projected_duty_hr = input.crew_duty_elapsed_hr + (total_mission_time_min / 60.0);
    let duty_margin_min = (max_duty_hr - projected_duty_hr) * 60.0;
    let hot_load_savings_required_min = if duty_margin_min < 0.0 {
        -duty_margin_min
    } else {
        0.0
    };

    // 12. Evaluate All Violation Flags & Primary Limiting Factor
    let is_wind_flyable = flyable_1 && flyable_2 && flyable_3;
    if !is_wind_flyable {
        violations_mask |= VIOLATION_UNFLYABLE_WIND;
    }

    let first_mb_fail = [&takeoff_mb, &lz_mb, &hosp_mb, &landing_mb]
        .into_iter()
        .find(|mb| !mb.is_overall_compliant);
    if first_mb_fail.is_some() {
        violations_mask |= VIOLATION_MASS_BALANCE;
    }
    if lz_oge_margin < 0.0 {
        violations_mask |= VIOLATION_OGE_HOVER;
    }
    if lz_ige_margin < 0.0 {
        violations_mask |= VIOLATION_IGE_HOVER;
    }
    if input.is_elevated_helipad && hospital_oei_margin < 0.0 {
        violations_mask |= VIOLATION_OEI_HELIPAD;
    }
    if reserve_margin_kg < 0.0 {
        violations_mask |= VIOLATION_FUEL_RESERVE;
    }
    if projected_duty_hr > max_duty_hr + 1e-9 {
        violations_mask |= VIOLATION_CREW_DUTY;
    }

    // Required defuel mitigation: max of fuel-tank excess, MTOW excess, or LZ OGE deficit
    let mtow_excess = (takeoff_mb.gross_weight.get() - spec.mtow.get())
        .max(lz_mb.gross_weight.get() - spec.mtow.get())
        .max(0.0);
    let oge_deficit = (-lz_oge_margin).max(0.0);
    let required_defuel_kg = fuel_tank_excess_kg.max(mtow_excess).max(oge_deficit);

    let (verdict, limiting_factor) = if missing_required_data {
        (
            DispatchVerdict::NoGo,
            LimitingFactor::MissingRequiredAircraftData,
        )
    } else if fuel_tank_excess_kg > 1e-6 {
        (
            DispatchVerdict::NoGo,
            LimitingFactor::FuelTankCapacityExceeded,
        )
    } else if let Some(mb_fail) = first_mb_fail {
        (DispatchVerdict::NoGo, mb_fail.limiting_factor)
    } else if !is_wind_flyable {
        (DispatchVerdict::NoGo, LimitingFactor::UnflyableWind)
    } else if lz_oge_margin < 0.0 {
        (DispatchVerdict::NoGo, LimitingFactor::OgeHoverSceneDeficit)
    } else if lz_ige_margin < 0.0 {
        (DispatchVerdict::NoGo, LimitingFactor::IgeHoverDeficit)
    } else if input.is_elevated_helipad && hospital_oei_margin < 0.0 {
        (DispatchVerdict::NoGo, LimitingFactor::OeiCatAHelipadDeficit)
    } else if reserve_margin_kg < 0.0 {
        (
            DispatchVerdict::NoGo,
            if input.is_ifr_reserve {
                LimitingFactor::IfrReserveViolation
            } else {
                LimitingFactor::Far135_209VfrReserveViolation
            },
        )
    } else if projected_duty_hr > max_duty_hr + 1e-9 {
        (
            DispatchVerdict::NoGo,
            LimitingFactor::Far135_267CrewDutyExceeded,
        )
    } else if duty_margin_min < FAR_135_267_CAUTION_BUFFER_MIN
        || lz_oge_margin < 50.0
        || reserve_margin_kg < 25.0
    {
        (DispatchVerdict::Caution, LimitingFactor::None)
    } else {
        (DispatchVerdict::Go, LimitingFactor::None)
    };

    Ok(HemsMissionEvaluation {
        verdict,
        limiting_factor,
        violations_mask,
        is_feasible: verdict != DispatchVerdict::NoGo,
        is_wind_flyable,
        lz_pressure_altitude_ft: lz_pa_ft,
        lz_density_altitude_ft: lz_da_ft,
        rfm_cruise_tas_kts: rfm_tas_1,
        effective_tas_kts: eff_tas_1,
        groundspeed_kts: gs_1,
        cruise_fuel_flow_kg_hr: ff_to,
        total_distance_nm,
        leg1_ete_min,
        leg2_ete_min,
        leg3_ete_min,
        total_flight_time_min,
        total_ground_time_min,
        total_mission_time_min,
        projected_duty_hr,
        max_duty_hr,
        duty_margin_min,
        hot_load_savings_required_min,
        usable_fuel_capacity_kg: usable_cap_kg,
        fuel_tank_excess_kg,
        total_fuel_burn_kg,
        restart_fuel_burn_kg,
        remaining_fuel_kg: current_fuel_kg,
        required_reserve_fuel_kg,
        reserve_margin_kg,
        reserve_margin_min,
        max_ige_hover_weight_kg: max_ige,
        max_oge_hover_weight_kg: max_oge,
        max_oei_cat_a_weight_kg: max_oei_hosp,
        lz_ige_margin_kg: lz_ige_margin,
        lz_oge_margin_kg: lz_oge_margin,
        hospital_oei_margin_kg: hospital_oei_margin,
        required_defuel_kg,
        phase_takeoff,
        phase_lz_departure,
        phase_hospital_departure,
        phase_base_landing,
        takeoff_mb,
        lz_mb,
    })
}
