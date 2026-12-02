use approx::assert_relative_eq;
use traumateam_rfm::{
    evaluate_hems_mission, gallons_to_jet_a_kg, get_ec135p2plus_rfm_spec, sm_to_nm,
    traumateam_eval_hems_mission_ffi, Celsius, DispatchVerdict, FfiAirframeId, FfiHemsMissionInput,
    FfiHemsMissionResult, FfiLimitingFactorCode, FfiPayloadItem, FfiStationId, FfiVerdictCode,
    HemsMissionInput, Kilograms, LimitingFactor, PayloadItem, StationId,
    EC135_P2PLUS_AUX_USABLE_FUEL_KG, EC135_P2PLUS_STD_USABLE_FUEL_KG, VIOLATION_CREW_DUTY,
    VIOLATION_FUEL_TANK_CAPACITY, VIOLATION_MISSING_DATA,
};

/// Builds the exact Employer Ground-Truth Scenario ("Heli Math") input vector:
/// - Airframe: Airbus EC135 P2+ (PW206B2)
/// - Fuel Loaded: 187 US gallons @ 65°F (18.333°C)
/// - Leg 1 (Base -> LZ): 95 mi | LZ Loiter: 5 min | Cold Load & Restart: 38 min
/// - Leg 2 (LZ -> Hospital): 67 mi | Hospital Loiter: 5 min | Cold Unload & Restart: 30 min
/// - Leg 3 (Hospital -> Base): 42 mi
/// - Max Allowable Speed (Ops Cap): 110 KTS
/// - LZ Environment: 2,500 ft elevation, OAT 65°F (18.333°C)
/// - Crew: 436 lbs total | Patient: 290 lbs (loaded at LZ, unloaded at Hospital)
/// - Crew Duty Elapsed: 10.9 hr (14.0 hr limit per 14 CFR § 135.267)
fn build_employer_input(
    use_statute_miles: bool,
    aux_tank: bool,
    strict_mode: bool,
) -> HemsMissionInput {
    let oat_c = Celsius::from_fahrenheit(65.0).get(); // 18.333333°C
    let fuel_kg = gallons_to_jet_a_kg(187.0, Celsius::new(oat_c)).get();
    let d1 = if use_statute_miles {
        sm_to_nm(95.0)
    } else {
        95.0
    };
    let d2 = if use_statute_miles {
        sm_to_nm(67.0)
    } else {
        67.0
    };
    let d3 = if use_statute_miles {
        sm_to_nm(42.0)
    } else {
        42.0
    };

    HemsMissionInput {
        base_elevation_ft: 2500.0,
        lz_elevation_ft: 2500.0,
        hospital_elevation_ft: 2500.0,
        altimeter_inhg: 29.92,
        oat_celsius: oat_c,
        wind_dir_deg: 0.0,
        wind_speed_kts: 0.0,
        true_course_deg: 270.0,
        leg1_distance_nm: d1,
        leg2_distance_nm: d2,
        leg3_distance_nm: d3,
        max_allowable_speed_kts: 110.0,
        lz_loiter_min: 5.0,
        cold_load_restart_min: 38.0,
        hospital_loiter_min: 5.0,
        cold_unload_restart_min: 30.0,
        base_startup_min: 0.0,
        base_shutdown_min: 0.0,
        initial_fuel_kg: fuel_kg,
        aux_fuel_tank_installed: aux_tank,
        patient_weight_kg: Kilograms::from_lbs(290.0).get(),
        crew_duty_elapsed_hr: 10.9,
        max_duty_hr: 14.0,
        is_ifr_reserve: false,
        is_elevated_helipad: false,
        strict_missing_data_mode: strict_mode,
        has_explicit_empty_weight: false,
        has_explicit_empty_cg: false,
        has_explicit_altimeter: false,
        has_explicit_winds: false,
        override_empty_weight_kg: 0.0,
        override_empty_cg_long_mm: 0.0,
    }
}

fn employer_crew_payloads() -> Vec<PayloadItem> {
    let total_crew_kg = Kilograms::from_lbs(436.0).get(); // 197.76627 kg
    vec![
        PayloadItem::new(
            "PILOT_RH",
            "PIC Pilot",
            StationId::PilotRh,
            Kilograms::new(total_crew_kg * 0.43),
        ),
        PayloadItem::new(
            "FLIGHT_NURSE",
            "Flight Nurse LH",
            StationId::CrewAttendantLh,
            Kilograms::new(total_crew_kg * 0.285),
        ),
        PayloadItem::new(
            "FLIGHT_MEDIC",
            "Flight Paramedic RH",
            StationId::CrewAttendantRh,
            Kilograms::new(total_crew_kg * 0.285),
        ),
    ]
}

#[test]
fn test_employer_scenario_nm_standard_tank_flags_tank_and_duty() {
    let spec = get_ec135p2plus_rfm_spec();
    let input = build_employer_input(false, false, false);
    let crew = employer_crew_payloads();

    let eval = evaluate_hems_mission(&spec, &input, &crew).expect("evaluation must succeed");

    // 187 gal @ 65°F -> ~567.33 kg > 547.5 kg standard usable capacity
    assert_eq!(eval.verdict, DispatchVerdict::NoGo);
    assert_eq!(
        eval.limiting_factor,
        LimitingFactor::FuelTankCapacityExceeded
    );
    assert_ne!(eval.violations_mask & VIOLATION_FUEL_TANK_CAPACITY, 0);
    assert_ne!(eval.violations_mask & VIOLATION_CREW_DUTY, 0);
    assert_relative_eq!(
        eval.usable_fuel_capacity_kg,
        EC135_P2PLUS_STD_USABLE_FUEL_KG,
        epsilon = 1e-6
    );
    assert!(eval.fuel_tank_excess_kg > 19.0 && eval.fuel_tank_excess_kg < 21.0);

    // Duty time in NM mode: 10.9 + (204/110) + (78/60) = 14.054545 hr
    assert_relative_eq!(eval.total_distance_nm, 204.0, epsilon = 1e-6);
    assert_relative_eq!(eval.effective_tas_kts, 110.0, epsilon = 1e-6);
    assert!(eval.rfm_cruise_tas_kts > 125.0);
    assert_relative_eq!(
        eval.projected_duty_hr,
        10.9 + (204.0 / 110.0) + (78.0 / 60.0),
        epsilon = 1e-6
    );
    assert!(eval.projected_duty_hr > 14.05 && eval.projected_duty_hr < 14.06);
    assert_relative_eq!(eval.hot_load_savings_required_min, 3.2727, epsilon = 1e-2);
}

#[test]
fn test_employer_scenario_nm_with_aux_tank_fails_far_135_267_duty() {
    let spec = get_ec135p2plus_rfm_spec();
    let input = build_employer_input(false, true, false);
    let crew = employer_crew_payloads();

    let eval = evaluate_hems_mission(&spec, &input, &crew).expect("evaluation must succeed");

    assert_eq!(eval.verdict, DispatchVerdict::NoGo);
    assert_eq!(
        eval.limiting_factor,
        LimitingFactor::Far135_267CrewDutyExceeded
    );
    assert_eq!(eval.fuel_tank_excess_kg, 0.0);
    assert_relative_eq!(
        eval.usable_fuel_capacity_kg,
        EC135_P2PLUS_AUX_USABLE_FUEL_KG,
        epsilon = 1e-6
    );
    assert!(
        eval.lz_oge_margin_kg > 100.0,
        "EC135 P2+ must have positive OGE margin at 2500 ft / 65F"
    );
    assert!(
        eval.reserve_margin_kg > 100.0,
        "Must clear 20-min VFR reserve with ample fuel"
    );

    // Patient weight step-change verification:
    // Takeoff has NO patient; LZ departure ADDS 290 lbs (131.54 kg); Hospital departure REMOVES patient.
    let expected_patient_kg = Kilograms::from_lbs(290.0).get();
    let fuel_burned_leg1 = eval.phase_takeoff.fuel_kg - eval.phase_lz_departure.fuel_kg;
    let gw_delta_to_to_lz =
        eval.phase_lz_departure.gross_weight_kg - eval.phase_takeoff.gross_weight_kg;
    assert_relative_eq!(
        gw_delta_to_to_lz,
        expected_patient_kg - fuel_burned_leg1,
        epsilon = 1e-4
    );

    let fuel_burned_leg2 = eval.phase_lz_departure.fuel_kg - eval.phase_hospital_departure.fuel_kg;
    let gw_delta_lz_to_hosp =
        eval.phase_lz_departure.gross_weight_kg - eval.phase_hospital_departure.gross_weight_kg;
    assert_relative_eq!(
        gw_delta_lz_to_hosp,
        expected_patient_kg + fuel_burned_leg2,
        epsilon = 1e-4
    );
    assert_relative_eq!(eval.restart_fuel_burn_kg, 20.0, epsilon = 1e-6); // 2 cold restarts x 10 kg
}

#[test]
fn test_employer_scenario_sm_with_aux_tank_is_caution_razor_thin_duty() {
    let spec = get_ec135p2plus_rfm_spec();
    let input = build_employer_input(true, true, false);
    let crew = employer_crew_payloads();

    let eval = evaluate_hems_mission(&spec, &input, &crew).expect("evaluation must succeed");

    // 204 SM = 177.271 NM -> 10.9 + (177.271/110) + (78/60) = 13.8116 hr (11.3 min under 14.0 hr -> CAUTION)
    assert_eq!(eval.verdict, DispatchVerdict::Caution);
    assert_eq!(eval.limiting_factor, LimitingFactor::None);
    assert_eq!(eval.violations_mask, 0);
    assert_relative_eq!(eval.total_distance_nm, sm_to_nm(204.0), epsilon = 1e-4);
    assert!(eval.projected_duty_hr > 13.80 && eval.projected_duty_hr < 13.82);
    assert!(eval.duty_margin_min > 11.0 && eval.duty_margin_min < 11.5);
}

#[test]
fn test_far_135_267_duty_boundary_1399_vs_1401() {
    let spec = get_ec135p2plus_rfm_spec();
    let crew = employer_crew_payloads();

    // Exact mission time = 1.00 hr (60 min cold load only, 0 distance)
    let mut base = build_employer_input(false, true, false);
    base.leg1_distance_nm = 0.0;
    base.leg2_distance_nm = 0.0;
    base.leg3_distance_nm = 0.0;
    base.lz_loiter_min = 0.0;
    base.hospital_loiter_min = 0.0;
    base.cold_load_restart_min = 60.0;
    base.cold_unload_restart_min = 0.0;

    // 12.99 + 1.00 = 13.99 hr -> CAUTION (feasible, within 30 min buffer)
    base.crew_duty_elapsed_hr = 12.99;
    let under = evaluate_hems_mission(&spec, &base, &crew).unwrap();
    assert_eq!(under.verdict, DispatchVerdict::Caution);
    assert!(under.is_feasible);
    assert_relative_eq!(under.projected_duty_hr, 13.99, epsilon = 1e-6);

    // 13.01 + 1.00 = 14.01 hr -> NO-GO (FAR_135_267_CREW_DUTY_EXCEEDED)
    base.crew_duty_elapsed_hr = 13.01;
    let over = evaluate_hems_mission(&spec, &base, &crew).unwrap();
    assert_eq!(over.verdict, DispatchVerdict::NoGo);
    assert!(!over.is_feasible);
    assert_eq!(
        over.limiting_factor,
        LimitingFactor::Far135_267CrewDutyExceeded
    );
    assert_relative_eq!(over.projected_duty_hr, 14.01, epsilon = 1e-6);
}

#[test]
fn test_strict_missing_data_mode_fails_closed() {
    let spec = get_ec135p2plus_rfm_spec();
    let input = build_employer_input(true, true, true);
    let crew = employer_crew_payloads();

    let eval = evaluate_hems_mission(&spec, &input, &crew).unwrap();
    assert_eq!(eval.verdict, DispatchVerdict::NoGo);
    assert_eq!(
        eval.limiting_factor,
        LimitingFactor::MissingRequiredAircraftData
    );
    assert_ne!(eval.violations_mask & VIOLATION_MISSING_DATA, 0);
}

#[test]
fn test_ffi_hems_mission_ec135p2plus_and_nan_rejection() {
    let oat_c = Celsius::from_fahrenheit(65.0).get();
    let fuel_kg = gallons_to_jet_a_kg(187.0, Celsius::new(oat_c)).get();
    let crew_kg = Kilograms::from_lbs(436.0).get();

    let payloads = [
        FfiPayloadItem {
            station_id: FfiStationId::PilotRh as u32,
            _padding: 0,
            weight_kg: crew_kg * 0.43,
        },
        FfiPayloadItem {
            station_id: FfiStationId::CrewAttendantLh as u32,
            _padding: 0,
            weight_kg: crew_kg * 0.285,
        },
        FfiPayloadItem {
            station_id: FfiStationId::CrewAttendantRh as u32,
            _padding: 0,
            weight_kg: crew_kg * 0.285,
        },
    ];

    let mut ffi_in = FfiHemsMissionInput {
        airframe_id: FfiAirframeId::AirbusEc135P2Plus as u32,
        aux_fuel_tank_installed: 1,
        is_ifr_reserve: 0,
        is_elevated_helipad: 0,
        strict_missing_data_mode: 0,
        has_explicit_empty_weight: 0,
        has_explicit_empty_cg: 0,
        has_explicit_altimeter: 0,
        has_explicit_winds: 0,
        _padding: 0,
        base_elevation_ft: 2500.0,
        lz_elevation_ft: 2500.0,
        hospital_elevation_ft: 2500.0,
        altimeter_inhg: 29.92,
        oat_celsius: oat_c,
        wind_dir_deg: 0.0,
        wind_speed_kts: 0.0,
        true_course_deg: 270.0,
        leg1_distance_nm: 95.0,
        leg2_distance_nm: 67.0,
        leg3_distance_nm: 42.0,
        max_allowable_speed_kts: 110.0,
        lz_loiter_min: 5.0,
        cold_load_restart_min: 38.0,
        hospital_loiter_min: 5.0,
        cold_unload_restart_min: 30.0,
        base_startup_min: 0.0,
        base_shutdown_min: 0.0,
        initial_fuel_kg: fuel_kg,
        patient_weight_kg: Kilograms::from_lbs(290.0).get(),
        crew_duty_elapsed_hr: 10.9,
        max_duty_hr: 14.0,
        override_empty_weight_kg: 0.0,
        override_empty_cg_long_mm: 0.0,
    };

    let mut out = FfiHemsMissionResult::default();
    let rc = unsafe {
        traumateam_eval_hems_mission_ffi(&ffi_in, payloads.as_ptr(), payloads.len(), &mut out)
    };
    assert_eq!(rc, 0);
    assert_eq!(out.verdict_code, FfiVerdictCode::NoGo as u32);
    assert_eq!(
        out.limiting_factor_code,
        FfiLimitingFactorCode::Far135_267CrewDutyExceeded as u32
    );
    assert_relative_eq!(out.projected_duty_hr, 14.054545, epsilon = 1e-4);

    // Fail-closed NaN rejection across FFI boundary
    ffi_in.crew_duty_elapsed_hr = f64::NAN;
    let rc_nan = unsafe {
        traumateam_eval_hems_mission_ffi(&ffi_in, payloads.as_ptr(), payloads.len(), &mut out)
    };
    assert_eq!(rc_nan, -8);
    assert_eq!(out.is_feasible, 0);
}
