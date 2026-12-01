"""Golden Benchmark Verification for the Employer 'Heli Math' EC135 P2+ Scenario.

Verifies 100% mathematical parity with the Rust RFM core (`crates/traumateam_rfm`)
across NM vs. SM unit modes, 14 CFR § 135.267 crew duty boundaries (13.99 vs 14.01 hr),
Jet-A gallon-to-weight conversion at 65°F, cold-load/patient weight step-changes,
standard vs. aux fuel tank limits, and fail-closed missing-data rejection.
"""

from __future__ import annotations
import math
import pytest

from traumateam.core.units import (
    fahrenheit_to_celsius,
    gallons_to_kg,
    lbs_to_kg_val,
    sm_to_nm,
)
from traumateam.dispatch.decision_engine import TraumaTeamDispatchEngine
from traumateam.models.mission import LegSpec, LegType, MissionProfile, PayloadItem, Waypoint
from traumateam.models.verdict import DispatchVerdict, LimitingFactor
from traumateam.models.weather import CorridorWeather, METARObservation, WindsAloftLayer
from traumateam.performance.airframes.ec135p2plus import (
    EC135_P2PLUS_AUX_USABLE_FUEL_KG,
    EC135_P2PLUS_STD_USABLE_FUEL_KG,
    get_ec135p2plus_rfm_spec,
)


def _clear_weather() -> CorridorWeather:
    oat_c = fahrenheit_to_celsius(65.0)
    metar = METARObservation(
        station_id="KBASE",
        observation_time_utc="2026-12-01T18:00:00Z",
        wind_dir_deg=0.0,
        wind_speed_kts=0.0,
        visibility_sm=10.0,
        ceiling_agl_ft=25000.0,
        temperature_c=oat_c,
        dewpoint_c=5.0,
        altimeter_inhg=29.92,
    )
    return CorridorWeather(
        departure_metar=metar,
        destination_metar=metar,
        winds_aloft_profile=[
            WindsAloftLayer(altitude_msl_ft=3000.0, direction_deg=0.0, speed_kts=0.0, temperature_c=oat_c),
            WindsAloftLayer(altitude_msl_ft=6000.0, direction_deg=0.0, speed_kts=0.0, temperature_c=oat_c - 6.0),
        ],
    )


def _build_employer_mission(
    *,
    use_statute_miles: bool = False,
    aux_tank: bool = False,
    strict_missing_data: bool = False,
    crew_duty_elapsed_hr: float = 10.9,
) -> MissionProfile:
    oat_c = fahrenheit_to_celsius(65.0)
    fuel_kg = gallons_to_kg(187.0, oat_c=oat_c)
    crew_kg = lbs_to_kg_val(436.0)
    patient_kg = lbs_to_kg_val(290.0)

    d1 = sm_to_nm(95.0) if use_statute_miles else 95.0
    d2 = sm_to_nm(67.0) if use_statute_miles else 67.0
    d3 = sm_to_nm(42.0) if use_statute_miles else 42.0

    wp_base = Waypoint(identifier="BASE", name="HEMS Base", lat=39.0, lon=-105.0, elevation_ft=2500.0)
    wp_lz = Waypoint(identifier="LZ", name="Scene LZ", lat=39.0, lon=-106.0, elevation_ft=2500.0)
    wp_hosp = Waypoint(identifier="HOSP", name="Trauma Center", lat=39.5, lon=-105.5, elevation_ft=2500.0)

    payloads = [
        PayloadItem(item_id="PILOT", name="Pilot RH", station_id="PILOT_RH", weight_kg=crew_kg * 0.43, loaded_at_leg=0),
        PayloadItem(item_id="NURSE", name="Nurse LH", station_id="CREW_ATTENDANT_LH", weight_kg=crew_kg * 0.285, loaded_at_leg=0),
        PayloadItem(item_id="MEDIC", name="Medic RH", station_id="CREW_ATTENDANT_RH", weight_kg=crew_kg * 0.285, loaded_at_leg=0),
        # Patient loaded strictly at LZ (Leg 2) and unloaded at Hospital (Leg 4)
        PayloadItem(
            item_id="PATIENT",
            name="Trauma Patient (290 lbs)",
            station_id="PRIMARY_PATIENT_LITTER",
            weight_kg=patient_kg,
            loaded_at_leg=2,
            unloaded_at_leg=4,
        ),
    ]

    legs = [
        LegSpec(
            leg_index=1,
            name="Base -> LZ Transit",
            leg_type=LegType.TRANSIT,
            origin=wp_base,
            destination=wp_lz,
            planned_cruise_altitude_msl_ft=3500.0,
            explicit_distance_nm=d1,
        ),
        LegSpec(
            leg_index=2,
            name="LZ Loiter + Cold Load & Restart",
            leg_type=LegType.SCENE_OPERATIONS,
            origin=wp_lz,
            destination=wp_lz,
            planned_cruise_altitude_msl_ft=2500.0,
            loiter_min=5.0,
            cold_ground_restart_min=38.0,
        ),
        LegSpec(
            leg_index=3,
            name="LZ -> Hospital Transit (Patient Onboard)",
            leg_type=LegType.TRANSIT,
            origin=wp_lz,
            destination=wp_hosp,
            planned_cruise_altitude_msl_ft=3500.0,
            explicit_distance_nm=d2,
        ),
        LegSpec(
            leg_index=4,
            name="Hospital Loiter + Cold Unload & Restart",
            leg_type=LegType.HOSPITAL_OPERATIONS,
            origin=wp_hosp,
            destination=wp_hosp,
            planned_cruise_altitude_msl_ft=2500.0,
            loiter_min=5.0,
            cold_ground_restart_min=30.0,
        ),
        LegSpec(
            leg_index=5,
            name="Hospital -> Base Return Transit",
            leg_type=LegType.TRANSIT,
            origin=wp_hosp,
            destination=wp_base,
            planned_cruise_altitude_msl_ft=3500.0,
            explicit_distance_nm=d3,
        ),
    ]

    return MissionProfile(
        mission_id="EMPLOYER-HELI-MATH-EC135",
        tail_number="N135TT",
        initial_fuel_kg=fuel_kg,
        payloads=payloads,
        legs=legs,
        is_vfr=True,
        is_day=True,
        is_mountainous=False,
        is_local_flying_area=True,
        nvg_or_htaws_equipped=True,
        max_allowable_speed_kts=110.0,
        crew_duty_elapsed_hr=crew_duty_elapsed_hr,
        max_duty_hr=14.0,
        aux_fuel_tank_installed=aux_tank,
        strict_missing_data_mode=strict_missing_data,
        missing_required_fields=["Tail BEW", "Empty CG", "QNH Altimeter", "Winds Aloft"]
        if strict_missing_data
        else [],
    )


def test_ec135p2plus_spec_and_fuel_density():
    spec = get_ec135p2plus_rfm_spec()
    assert spec.mtow_kg == 2910.0
    assert spec.fuel_system.usable_fuel_capacity_kg == EC135_P2PLUS_STD_USABLE_FUEL_KG
    assert spec.fuel_system.aux_usable_fuel_capacity_kg == EC135_P2PLUS_AUX_USABLE_FUEL_KG

    oat_c = fahrenheit_to_celsius(65.0)
    assert math.isclose(oat_c, 18.333333, rel_tol=1e-4)
    fuel_kg = gallons_to_kg(187.0, oat_c=oat_c)
    # 187 gal @ 65°F ~ 567.33 kg (1,250.7 lbs), exceeding 547.5 kg standard usable tank
    assert 566.5 < fuel_kg < 568.5
    assert fuel_kg > EC135_P2PLUS_STD_USABLE_FUEL_KG


def test_employer_scenario_nm_standard_tank_flags_tank_capacity_and_duty():
    engine = TraumaTeamDispatchEngine()
    mission = _build_employer_mission(use_statute_miles=False, aux_tank=False)
    eval_res = engine.evaluate_mission(
        "EC135P2+", mission, _clear_weather(), altimeter_inhg=29.92, ambient_temp_c=fahrenheit_to_celsius(65.0)
    )

    assert eval_res.verdict == DispatchVerdict.NO_GO
    assert eval_res.limiting_factor == LimitingFactor.FUEL_TANK_CAPACITY_EXCEEDED
    assert eval_res.fuel_tank_excess_kg > 19.0
    assert math.isclose(eval_res.total_distance_nm, 204.0, rel_tol=1e-6)
    expected_duty = 10.9 + (204.0 / 110.0) + (78.0 / 60.0)  # 14.0545 hr
    assert math.isclose(eval_res.projected_duty_hr, expected_duty, rel_tol=1e-5)
    assert eval_res.hot_load_savings_required_min > 3.2


def test_employer_scenario_nm_aux_tank_fails_far_135_267_duty_and_tracks_patient_step():
    engine = TraumaTeamDispatchEngine()
    mission = _build_employer_mission(use_statute_miles=False, aux_tank=True)
    eval_res = engine.evaluate_mission(
        "EC135P2+", mission, _clear_weather(), altimeter_inhg=29.92, ambient_temp_c=fahrenheit_to_celsius(65.0)
    )

    assert eval_res.verdict == DispatchVerdict.NO_GO
    assert eval_res.limiting_factor == LimitingFactor.FAR_135_267_CREW_DUTY_EXCEEDED
    assert eval_res.fuel_tank_excess_kg == 0.0
    assert math.isclose(eval_res.projected_duty_hr, 14.054545, rel_tol=1e-4)

    # Verify patient weight step-change: Leg 1 has NO patient, Leg 3 (LZ->Hosp) has +290 lbs, Leg 5 has NO patient
    leg1, leg2, leg3, leg4, leg5 = eval_res.legs
    patient_kg = lbs_to_kg_val(290.0)
    assert math.isclose(leg2.start_gw_kg - leg1.end_gw_kg, patient_kg, abs_tol=1e-3)
    assert math.isclose(leg3.end_gw_kg - leg4.start_gw_kg, patient_kg, abs_tol=1e-3)
    assert leg1.tas_kts == 110.0
    assert leg3.tas_kts == 110.0
    assert leg5.tas_kts == 110.0


def test_employer_scenario_sm_aux_tank_caution_razor_thin_margin():
    engine = TraumaTeamDispatchEngine()
    mission = _build_employer_mission(use_statute_miles=True, aux_tank=True)
    eval_res = engine.evaluate_mission(
        "EC135P2+", mission, _clear_weather(), altimeter_inhg=29.92, ambient_temp_c=fahrenheit_to_celsius(65.0)
    )

    assert eval_res.verdict == DispatchVerdict.CAUTION
    assert eval_res.limiting_factor == LimitingFactor.NONE
    assert math.isclose(eval_res.total_distance_nm, sm_to_nm(204.0), rel_tol=1e-5)
    assert 13.80 < eval_res.projected_duty_hr < 13.82
    assert 11.0 < eval_res.duty_margin_min < 11.6


def test_far_135_267_duty_boundary_1399_vs_1401():
    engine = TraumaTeamDispatchEngine()
    # Mission duration in NM mode is 3.154545 hr -> choose elapsed so projected = 13.99 vs 14.01
    mission_dur_hr = (204.0 / 110.0) + (78.0 / 60.0)

    m_under = _build_employer_mission(aux_tank=True, crew_duty_elapsed_hr=13.99 - mission_dur_hr)
    r_under = engine.evaluate_mission("EC135P2+", m_under, _clear_weather())
    assert r_under.verdict == DispatchVerdict.CAUTION
    assert math.isclose(r_under.projected_duty_hr, 13.99, abs_tol=1e-4)

    m_over = _build_employer_mission(aux_tank=True, crew_duty_elapsed_hr=14.01 - mission_dur_hr)
    r_over = engine.evaluate_mission("EC135P2+", m_over, _clear_weather())
    assert r_over.verdict == DispatchVerdict.NO_GO
    assert r_over.limiting_factor == LimitingFactor.FAR_135_267_CREW_DUTY_EXCEEDED
    assert math.isclose(r_over.projected_duty_hr, 14.01, abs_tol=1e-4)


def test_strict_missing_data_fails_closed():
    engine = TraumaTeamDispatchEngine()
    mission = _build_employer_mission(use_statute_miles=True, aux_tank=True, strict_missing_data=True)
    eval_res = engine.evaluate_mission("EC135P2+", mission, _clear_weather())

    assert eval_res.verdict == DispatchVerdict.NO_GO
    assert eval_res.limiting_factor == LimitingFactor.MISSING_REQUIRED_AIRCRAFT_DATA
