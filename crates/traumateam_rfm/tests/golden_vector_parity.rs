//! Golden-vector cross-stack parity generator & verifier for `tests/fixtures/rfm_golden_vectors.json`.
//!
//! Run with `UPDATE_GOLDEN_VECTORS=1 cargo test --test golden_vector_parity` to regenerate the
//! canonical JSON fixture from Rust's certified RFM physics core. Normal `cargo test` verifies
//! that the checked-in JSON fixture matches Rust's live outputs to within 0.01%.

use std::fs;
use std::path::PathBuf;
use traumateam_rfm::{
    evaluate_hems_mission, gallons_to_jet_a_kg, get_ec135p2plus_rfm_spec,
    traumateam_eval_mission_kinematics_ffi, Celsius, FfiAirframeId, FfiLimitingFactorCode,
    FfiPayloadItem, FfiPerformanceKinematicResult, FfiStationId, FfiVerdictCode,
    FfiWeatherMissionInput, HemsMissionInput, Kilograms, PayloadItem, StationId,
};

struct SingleLegCase {
    id: &'static str,
    airframe: &'static str,
    airframe_id: FfiAirframeId,
    field_elev_ft: f64,
    qnh_inhg: f64,
    oat_c: f64,
    fuel_kg: f64,
    crew_kg: f64,
    litter_kg: f64,
    rack_kg: f64,
    leg_distance_nm: f64,
    headwind_kts: f64,
}

struct MultiLegCase {
    id: &'static str,
    airframe: &'static str,
    field_elev_ft: f64,
    qnh_inhg: f64,
    oat_c: f64,
    fuel_kg: f64,
    crew_kg: f64,
    patient_kg: f64,
    leg1_nm: f64,
    leg2_nm: f64,
    leg3_nm: f64,
    max_speed_kts: f64,
    lz_loiter_min: f64,
    cold_load_min: f64,
    hosp_loiter_min: f64,
    cold_unload_min: f64,
    elapsed_duty_hr: f64,
    max_duty_hr: f64,
    aux_tank: bool,
}

fn verdict_code_str(code: u32) -> &'static str {
    if code == FfiVerdictCode::Go as u32 {
        "GO"
    } else if code == FfiVerdictCode::Caution as u32 {
        "CAUTION"
    } else {
        "NO-GO"
    }
}

fn limiting_factor_code_str(code: u32) -> &'static str {
    match code {
        x if x == FfiLimitingFactorCode::None as u32 => "NONE",
        x if x == FfiLimitingFactorCode::MtowExceeded as u32 => "MTOW_EXCEEDED",
        x if x == FfiLimitingFactorCode::MinWeightViolation as u32 => "MIN_WEIGHT_VIOLATION",
        x if x == FfiLimitingFactorCode::LongitudinalCgForwardExceeded as u32 => {
            "LONGITUDINAL_CG_FORWARD_EXCEEDED"
        }
        x if x == FfiLimitingFactorCode::LongitudinalCgAftExceeded as u32 => {
            "LONGITUDINAL_CG_AFT_EXCEEDED"
        }
        x if x == FfiLimitingFactorCode::LateralCgLeftExceeded as u32 => "LATERAL_CG_LEFT_EXCEEDED",
        x if x == FfiLimitingFactorCode::LateralCgRightExceeded as u32 => {
            "LATERAL_CG_RIGHT_EXCEEDED"
        }
        x if x == FfiLimitingFactorCode::OgeHoverSceneDeficit as u32 => "OGE_HOVER_SCENE_DEFICIT",
        x if x == FfiLimitingFactorCode::IgeHoverDeficit as u32 => "IGE_HOVER_DEFICIT",
        x if x == FfiLimitingFactorCode::OeiCatAHelipadDeficit as u32 => {
            "OEI_CAT_A_HELIPAD_DEFICIT"
        }
        x if x == FfiLimitingFactorCode::Far135_609CeilingBelowMinimums as u32 => {
            "FAR_135_609_CEILING_BELOW_MINIMUMS"
        }
        x if x == FfiLimitingFactorCode::Far135_609VisibilityBelowMinimums as u32 => {
            "FAR_135_609_VISIBILITY_BELOW_MINIMUMS"
        }
        x if x == FfiLimitingFactorCode::Far135_209VfrReserveViolation as u32 => {
            "FAR_135_209_VFR_RESERVE_VIOLATION"
        }
        x if x == FfiLimitingFactorCode::IfrReserveViolation as u32 => "IFR_RESERVE_VIOLATION",
        x if x == FfiLimitingFactorCode::SevereWeatherHazard as u32 => "SEVERE_WEATHER_HAZARD",
        x if x == FfiLimitingFactorCode::TerrainObstacleClearanceViolation as u32 => {
            "TERRAIN_OBSTACLE_CLEARANCE_VIOLATION"
        }
        x if x == FfiLimitingFactorCode::UnflyableWind as u32 => "UNFLYABLE_WIND",
        x if x == FfiLimitingFactorCode::Far135_267CrewDutyExceeded as u32 => {
            "FAR_135_267_CREW_DUTY_EXCEEDED"
        }
        x if x == FfiLimitingFactorCode::FuelTankCapacityExceeded as u32 => {
            "FUEL_TANK_CAPACITY_EXCEEDED"
        }
        x if x == FfiLimitingFactorCode::MissingRequiredAircraftData as u32 => {
            "MISSING_REQUIRED_AIRCRAFT_DATA"
        }
        _ => "UNKNOWN",
    }
}

fn build_single_leg_payloads(c: &SingleLegCase) -> Vec<FfiPayloadItem> {
    let mut items = Vec::new();
    match c.airframe_id {
        FfiAirframeId::AirbusEc135P2Plus => {
            if c.crew_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::PilotRh as u32,
                    _padding: 0,
                    weight_kg: c.crew_kg * 0.43,
                });
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::CrewAttendantLh as u32,
                    _padding: 0,
                    weight_kg: c.crew_kg * 0.285,
                });
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::CrewAttendantRh as u32,
                    _padding: 0,
                    weight_kg: c.crew_kg * 0.285,
                });
            }
            if c.litter_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::PrimaryPatientLitter as u32,
                    _padding: 0,
                    weight_kg: c.litter_kg,
                });
            }
            if c.rack_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::MedicalEquipmentRack as u32,
                    _padding: 0,
                    weight_kg: c.rack_kg,
                });
            }
        }
        FfiAirframeId::Bell429 => {
            if c.crew_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::PilotRh as u32,
                    _padding: 0,
                    weight_kg: c.crew_kg * 0.48,
                });
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::CrewAttendantLh as u32,
                    _padding: 0,
                    weight_kg: c.crew_kg * 0.52,
                });
            }
            if c.litter_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::PrimaryPatientLitter as u32,
                    _padding: 0,
                    weight_kg: c.litter_kg,
                });
            }
            if c.rack_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::MedicalEquipmentRack as u32,
                    _padding: 0,
                    weight_kg: c.rack_kg,
                });
            }
        }
        FfiAirframeId::AirbusH145 => {
            if c.crew_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::PilotRh as u32,
                    _padding: 0,
                    weight_kg: c.crew_kg * 0.48,
                });
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::CrewAttendantAftLh as u32,
                    _padding: 0,
                    weight_kg: c.crew_kg * 0.52,
                });
            }
            if c.litter_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::PrimaryPatientLitter as u32,
                    _padding: 0,
                    weight_kg: c.litter_kg,
                });
            }
            if c.rack_kg > 0.0 {
                items.push(FfiPayloadItem {
                    station_id: FfiStationId::MedicalCabinetRack as u32,
                    _padding: 0,
                    weight_kg: c.rack_kg,
                });
            }
        }
    }
    items
}

fn generate_golden_json() -> String {
    let single_cases = [
        SingleLegCase {
            id: "h145_nominal_sea_level_go",
            airframe: "H145",
            airframe_id: FfiAirframeId::AirbusH145,
            field_elev_ft: 0.0,
            qnh_inhg: 29.92,
            oat_c: 15.0,
            fuel_kg: 420.0,
            crew_kg: 192.0,
            litter_kg: 91.0,
            rack_kg: 49.0,
            leg_distance_nm: 45.0,
            headwind_kts: 0.0,
        },
        SingleLegCase {
            id: "h145_klxv_high_da_oge_deficit",
            airframe: "H145",
            airframe_id: FfiAirframeId::AirbusH145,
            field_elev_ft: 9927.0,
            qnh_inhg: 29.70,
            oat_c: 28.0,
            fuel_kg: 580.0,
            crew_kg: 192.0,
            litter_kg: 136.5,
            rack_kg: 73.5,
            leg_distance_nm: 38.0,
            headwind_kts: 12.0,
        },
        SingleLegCase {
            id: "h145_headwind_fuel_reserve_breach",
            airframe: "H145",
            airframe_id: FfiAirframeId::AirbusH145,
            field_elev_ft: 5434.0,
            qnh_inhg: 29.92,
            oat_c: 20.0,
            fuel_kg: 200.0,
            crew_kg: 192.0,
            litter_kg: 91.0,
            rack_kg: 49.0,
            leg_distance_nm: 85.0,
            headwind_kts: 65.0,
        },
        SingleLegCase {
            id: "h145_mtow_exceeded",
            airframe: "H145",
            airframe_id: FfiAirframeId::AirbusH145,
            field_elev_ft: 1000.0,
            qnh_inhg: 29.92,
            oat_c: 15.0,
            fuel_kg: 694.0,
            crew_kg: 220.0,
            litter_kg: 450.0,
            rack_kg: 250.0,
            leg_distance_nm: 30.0,
            headwind_kts: 0.0,
        },
        SingleLegCase {
            id: "bell429_nominal_lowland_go",
            airframe: "BELL429",
            airframe_id: FfiAirframeId::Bell429,
            field_elev_ft: 1000.0,
            qnh_inhg: 30.10,
            oat_c: 15.0,
            fuel_kg: 350.0,
            crew_kg: 180.0,
            litter_kg: 84.5,
            rack_kg: 45.5,
            leg_distance_nm: 40.0,
            headwind_kts: 10.0,
        },
        SingleLegCase {
            id: "bell429_cg_forward_exceeded",
            airframe: "BELL429",
            airframe_id: FfiAirframeId::Bell429,
            field_elev_ft: 1000.0,
            qnh_inhg: 29.92,
            oat_c: 15.0,
            fuel_kg: 150.0,
            crew_kg: 680.0,
            litter_kg: 0.0,
            rack_kg: 0.0,
            leg_distance_nm: 25.0,
            headwind_kts: 0.0,
        },
        SingleLegCase {
            id: "bell429_lateral_cg_right_exceeded",
            airframe: "BELL429",
            airframe_id: FfiAirframeId::Bell429,
            field_elev_ft: 1000.0,
            qnh_inhg: 29.92,
            oat_c: 15.0,
            fuel_kg: 300.0,
            crew_kg: 80.0,
            litter_kg: 0.0,
            rack_kg: 650.0,
            leg_distance_nm: 25.0,
            headwind_kts: 0.0,
        },
        SingleLegCase {
            id: "ec135_nominal_lowland_go",
            airframe: "EC135P2+",
            airframe_id: FfiAirframeId::AirbusEc135P2Plus,
            field_elev_ft: 1000.0,
            qnh_inhg: 29.92,
            oat_c: 15.0,
            fuel_kg: 350.0,
            crew_kg: 198.0,
            litter_kg: 78.0,
            rack_kg: 42.0,
            leg_distance_nm: 40.0,
            headwind_kts: 5.0,
        },
    ];

    let oat_65f_c = Celsius::from_fahrenheit(65.0).get();
    let fuel_187gal_kg = gallons_to_jet_a_kg(187.0, Celsius::new(oat_65f_c)).get();
    let crew_436lb_kg = Kilograms::from_lbs(436.0).get();
    let patient_290lb_kg = Kilograms::from_lbs(290.0).get();

    let multi_cases = [
        MultiLegCase {
            id: "ec135_multileg_far135_267_duty_exceeded",
            airframe: "EC135P2+",
            field_elev_ft: 2500.0,
            qnh_inhg: 29.92,
            oat_c: oat_65f_c,
            fuel_kg: fuel_187gal_kg,
            crew_kg: crew_436lb_kg,
            patient_kg: patient_290lb_kg,
            leg1_nm: 95.0,
            leg2_nm: 67.0,
            leg3_nm: 42.0,
            max_speed_kts: 110.0,
            lz_loiter_min: 5.0,
            cold_load_min: 38.0,
            hosp_loiter_min: 5.0,
            cold_unload_min: 30.0,
            elapsed_duty_hr: 10.9,
            max_duty_hr: 14.0,
            aux_tank: true,
        },
        MultiLegCase {
            id: "ec135_multileg_std_tank_and_duty_exceeded",
            airframe: "EC135P2+",
            field_elev_ft: 2500.0,
            qnh_inhg: 29.92,
            oat_c: oat_65f_c,
            fuel_kg: fuel_187gal_kg,
            crew_kg: crew_436lb_kg,
            patient_kg: patient_290lb_kg,
            leg1_nm: 95.0,
            leg2_nm: 67.0,
            leg3_nm: 42.0,
            max_speed_kts: 110.0,
            lz_loiter_min: 5.0,
            cold_load_min: 38.0,
            hosp_loiter_min: 5.0,
            cold_unload_min: 30.0,
            elapsed_duty_hr: 10.9,
            max_duty_hr: 14.0,
            aux_tank: false,
        },
    ];

    let mut out = String::new();
    out.push_str("{\n");
    out.push_str("  \"schema_version\": 1,\n");
    out.push_str("  \"generator\": \"crates/traumateam_rfm/tests/golden_vector_parity.rs\",\n");
    out.push_str("  \"single_leg_vectors\": [\n");

    for (idx, c) in single_cases.iter().enumerate() {
        let payloads = build_single_leg_payloads(c);
        let input = FfiWeatherMissionInput {
            airframe_id: c.airframe_id as u32,
            _padding: 0,
            station_elevation_ft: c.field_elev_ft,
            altimeter_inhg: c.qnh_inhg,
            oat_celsius: c.oat_c,
            wind_dir_deg: 270.0,
            wind_speed_kts: c.headwind_kts,
            true_course_deg: 270.0,
            leg_distance_nm: c.leg_distance_nm,
            fuel_weight_kg: c.fuel_kg,
        };
        let mut res = FfiPerformanceKinematicResult::default();
        let rc = unsafe {
            traumateam_eval_mission_kinematics_ffi(
                &input,
                payloads.as_ptr(),
                payloads.len(),
                &mut res,
            )
        };
        assert_eq!(rc, 0, "Rust FFI failed for single-leg case {}", c.id);

        let comma = if idx + 1 < single_cases.len() {
            ","
        } else {
            ""
        };
        out.push_str(&format!(
            concat!(
                "    {{\n",
                "      \"id\": \"{id}\",\n",
                "      \"input\": {{\n",
                "        \"airframe\": \"{af}\",\n",
                "        \"field_elev_ft\": {elev:.6},\n",
                "        \"qnh_inhg\": {qnh:.6},\n",
                "        \"oat_c\": {oat:.6},\n",
                "        \"fuel_kg\": {fuel:.6},\n",
                "        \"crew_kg\": {crew:.6},\n",
                "        \"litter_kg\": {litter:.6},\n",
                "        \"rack_kg\": {rack:.6},\n",
                "        \"leg_distance_nm\": {dist:.6},\n",
                "        \"headwind_kts\": {hw:.6}\n",
                "      }},\n",
                "      \"expected\": {{\n",
                "        \"verdict\": \"{verdict}\",\n",
                "        \"limiting_factor\": \"{lf}\",\n",
                "        \"pressure_altitude_ft\": {pa:.6},\n",
                "        \"density_altitude_ft\": {da:.6},\n",
                "        \"gross_weight_kg\": {gw:.6},\n",
                "        \"cg_long_mm\": {cg_long:.6},\n",
                "        \"cg_lat_mm\": {cg_lat:.6},\n",
                "        \"max_ige_hover_weight_kg\": {ige:.6},\n",
                "        \"max_oge_hover_weight_kg\": {oge:.6},\n",
                "        \"max_oei_cat_a_weight_kg\": {oei:.6},\n",
                "        \"cruise_tas_kts\": {tas:.6},\n",
                "        \"cruise_fuel_flow_kg_hr\": {ff:.6},\n",
                "        \"groundspeed_kts\": {gs:.6},\n",
                "        \"cruise_leg_fuel_burn_kg\": {burn:.6}\n",
                "      }}\n",
                "    }}{comma}\n"
            ),
            id = c.id,
            af = c.airframe,
            elev = c.field_elev_ft,
            qnh = c.qnh_inhg,
            oat = c.oat_c,
            fuel = c.fuel_kg,
            crew = c.crew_kg,
            litter = c.litter_kg,
            rack = c.rack_kg,
            dist = c.leg_distance_nm,
            hw = c.headwind_kts,
            verdict = verdict_code_str(res.verdict_code),
            lf = limiting_factor_code_str(res.limiting_factor_code),
            pa = res.pressure_altitude_ft,
            da = res.density_altitude_ft,
            gw = res.mass_balance.gross_weight_kg,
            cg_long = res.mass_balance.cg_long_mm,
            cg_lat = res.mass_balance.cg_lat_mm,
            ige = res.max_ige_hover_weight_kg,
            oge = res.max_oge_hover_weight_kg,
            oei = res.max_oei_cat_a_weight_kg,
            tas = res.cruise_tas_kts,
            ff = res.cruise_fuel_flow_kg_hr,
            gs = res.groundspeed_kts,
            burn = res.leg_fuel_burn_kg,
            comma = comma,
        ));
    }

    out.push_str("  ],\n");
    out.push_str("  \"multi_leg_vectors\": [\n");

    let ec135_spec = get_ec135p2plus_rfm_spec();
    for (idx, c) in multi_cases.iter().enumerate() {
        let crew = vec![
            PayloadItem::new(
                "PILOT_RH",
                "PIC Pilot",
                StationId::PilotRh,
                Kilograms::new(c.crew_kg * 0.43),
            ),
            PayloadItem::new(
                "FLIGHT_NURSE",
                "Flight Nurse LH",
                StationId::CrewAttendantLh,
                Kilograms::new(c.crew_kg * 0.285),
            ),
            PayloadItem::new(
                "FLIGHT_MEDIC",
                "Flight Paramedic RH",
                StationId::CrewAttendantRh,
                Kilograms::new(c.crew_kg * 0.285),
            ),
        ];
        let input = HemsMissionInput {
            base_elevation_ft: c.field_elev_ft,
            lz_elevation_ft: c.field_elev_ft,
            hospital_elevation_ft: c.field_elev_ft,
            altimeter_inhg: c.qnh_inhg,
            oat_celsius: c.oat_c,
            wind_dir_deg: 0.0,
            wind_speed_kts: 0.0,
            true_course_deg: 270.0,
            leg1_distance_nm: c.leg1_nm,
            leg2_distance_nm: c.leg2_nm,
            leg3_distance_nm: c.leg3_nm,
            max_allowable_speed_kts: c.max_speed_kts,
            lz_loiter_min: c.lz_loiter_min,
            cold_load_restart_min: c.cold_load_min,
            hospital_loiter_min: c.hosp_loiter_min,
            cold_unload_restart_min: c.cold_unload_min,
            base_startup_min: 0.0,
            base_shutdown_min: 0.0,
            initial_fuel_kg: c.fuel_kg,
            aux_fuel_tank_installed: c.aux_tank,
            patient_weight_kg: c.patient_kg,
            crew_duty_elapsed_hr: c.elapsed_duty_hr,
            max_duty_hr: c.max_duty_hr,
            is_ifr_reserve: false,
            is_elevated_helipad: false,
            strict_missing_data_mode: false,
            has_explicit_empty_weight: false,
            has_explicit_empty_cg: false,
            has_explicit_altimeter: false,
            has_explicit_winds: false,
            override_empty_weight_kg: 0.0,
            override_empty_cg_long_mm: 0.0,
        };
        let eval = evaluate_hems_mission(&ec135_spec, &input, &crew)
            .expect("multi-leg Rust HEMS evaluation must succeed");

        let comma = if idx + 1 < multi_cases.len() { "," } else { "" };
        out.push_str(&format!(
            concat!(
                "    {{\n",
                "      \"id\": \"{id}\",\n",
                "      \"input\": {{\n",
                "        \"airframe\": \"{af}\",\n",
                "        \"field_elev_ft\": {elev:.6},\n",
                "        \"qnh_inhg\": {qnh:.6},\n",
                "        \"oat_c\": {oat:.6},\n",
                "        \"fuel_kg\": {fuel:.6},\n",
                "        \"crew_kg\": {crew:.6},\n",
                "        \"patient_kg\": {pat:.6},\n",
                "        \"leg1_nm\": {l1:.6},\n",
                "        \"leg2_nm\": {l2:.6},\n",
                "        \"leg3_nm\": {l3:.6},\n",
                "        \"max_speed_kts\": {vcap:.6},\n",
                "        \"lz_loiter_min\": {lzl:.6},\n",
                "        \"cold_load_min\": {cl:.6},\n",
                "        \"hosp_loiter_min\": {hl:.6},\n",
                "        \"cold_unload_min\": {cu:.6},\n",
                "        \"elapsed_duty_hr\": {ed:.6},\n",
                "        \"max_duty_hr\": {md:.6},\n",
                "        \"aux_tank\": {aux}\n",
                "      }},\n",
                "      \"expected\": {{\n",
                "        \"verdict\": \"{verdict}\",\n",
                "        \"limiting_factor\": \"{lf}\",\n",
                "        \"pressure_altitude_ft\": {pa:.6},\n",
                "        \"density_altitude_ft\": {da:.6},\n",
                "        \"takeoff_gross_weight_kg\": {to_gw:.6},\n",
                "        \"takeoff_cg_long_mm\": {to_cg_long:.6},\n",
                "        \"takeoff_cg_lat_mm\": {to_cg_lat:.6},\n",
                "        \"max_oge_hover_weight_kg\": {oge:.6},\n",
                "        \"total_fuel_burn_kg\": {burn:.6},\n",
                "        \"landing_fuel_kg\": {rem:.6},\n",
                "        \"projected_duty_hr\": {duty:.6},\n",
                "        \"hot_load_savings_required_min\": {hl_save:.6}\n",
                "      }}\n",
                "    }}{comma}\n"
            ),
            id = c.id,
            af = c.airframe,
            elev = c.field_elev_ft,
            qnh = c.qnh_inhg,
            oat = c.oat_c,
            fuel = c.fuel_kg,
            crew = c.crew_kg,
            pat = c.patient_kg,
            l1 = c.leg1_nm,
            l2 = c.leg2_nm,
            l3 = c.leg3_nm,
            vcap = c.max_speed_kts,
            lzl = c.lz_loiter_min,
            cl = c.cold_load_min,
            hl = c.hosp_loiter_min,
            cu = c.cold_unload_min,
            ed = c.elapsed_duty_hr,
            md = c.max_duty_hr,
            aux = c.aux_tank,
            verdict = eval.verdict.as_str(),
            lf = eval.limiting_factor.as_str(),
            pa = eval.lz_pressure_altitude_ft,
            da = eval.lz_density_altitude_ft,
            to_gw = eval.phase_takeoff.gross_weight_kg,
            to_cg_long = eval.phase_takeoff.cg_long_mm,
            to_cg_lat = eval.phase_takeoff.cg_lat_mm,
            oge = eval.max_oge_hover_weight_kg,
            burn = eval.total_fuel_burn_kg,
            rem = eval.remaining_fuel_kg,
            duty = eval.projected_duty_hr,
            hl_save = eval.hot_load_savings_required_min,
            comma = comma,
        ));
    }

    out.push_str("  ]\n");
    out.push_str("}\n");
    out
}

#[test]
fn test_rust_golden_vectors_match_checked_in_fixture() {
    let manifest_dir = PathBuf::from(env!("CARGO_MANIFEST_DIR"));
    let fixture_path = manifest_dir
        .join("..")
        .join("..")
        .join("tests")
        .join("fixtures")
        .join("rfm_golden_vectors.json");

    let generated = generate_golden_json();

    if std::env::var("UPDATE_GOLDEN_VECTORS").as_deref() == Ok("1") {
        if let Some(parent) = fixture_path.parent() {
            fs::create_dir_all(parent).expect("create tests/fixtures dir");
        }
        fs::write(&fixture_path, &generated).expect("write rfm_golden_vectors.json");
    }

    let checked_in = fs::read_to_string(&fixture_path).unwrap_or_else(|e| {
        panic!(
            "Failed to read {} ({}). Run with UPDATE_GOLDEN_VECTORS=1 to regenerate.",
            fixture_path.display(),
            e
        )
    });

    assert_eq!(
        checked_in.replace("\r\n", "\n"),
        generated.replace("\r\n", "\n"),
        "tests/fixtures/rfm_golden_vectors.json drifted from Rust RFM physics outputs! Regenerate with UPDATE_GOLDEN_VECTORS=1."
    );
}
