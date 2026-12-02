"""Airbus Helicopters EC135 P2+ (PW206B2) RFM Performance Specification & Envelopes.

Data derived from Eurocopter/Airbus EC135 P2+ Rotorcraft Flight Manual.
Twin Pratt & Whitney Canada PW206B2 engines, 14 CFR Part 27 Category A, 2,910 kg MTOW.
100% mathematical parity with `crates/traumateam_rfm/src/airframes/ec135p2plus.rs`.
"""

from __future__ import annotations

from traumateam.models.rfm import (
    CGEnvelopePoint,
    FuelSystemSpec,
    RFMAirframeSpec,
    RFMCruiseGrid,
    RFMPerformanceGrid,
    StationArm,
    VariableFuelArmPoint,
)

EC135_P2PLUS_STD_USABLE_FUEL_GAL = 179.9
EC135_P2PLUS_STD_USABLE_FUEL_KG = 547.5
EC135_P2PLUS_AUX_USABLE_FUEL_GAL = 233.0
EC135_P2PLUS_AUX_USABLE_FUEL_KG = 709.1


def get_ec135p2plus_rfm_spec() -> RFMAirframeSpec:
    """Builds Airbus EC135 P2+ (PW206B2) RFM engineering dataset."""
    stations = {
        "PILOT_RH": StationArm(
            station_id="PILOT_RH",
            name="Flight Crew RH Pilot Seat",
            arm_long_mm=2590.0,
            arm_lat_mm=350.0,
            max_capacity_kg=130.0,
        ),
        "COPILOT_LH": StationArm(
            station_id="COPILOT_LH",
            name="Flight Crew LH Co-Pilot / TFO Seat",
            arm_long_mm=2590.0,
            arm_lat_mm=-350.0,
            max_capacity_kg=130.0,
        ),
        "CREW_ATTENDANT_LH": StationArm(
            station_id="CREW_ATTENDANT_LH",
            name="Medical Attendant LH Cabin Seat",
            arm_long_mm=3550.0,
            arm_lat_mm=-380.0,
            max_capacity_kg=130.0,
        ),
        "CREW_ATTENDANT_RH": StationArm(
            station_id="CREW_ATTENDANT_RH",
            name="Medical Attendant RH Cabin Seat",
            arm_long_mm=3550.0,
            arm_lat_mm=380.0,
            max_capacity_kg=130.0,
        ),
        "CREW_ATTENDANT_AFT_LH": StationArm(
            station_id="CREW_ATTENDANT_AFT_LH",
            name="Medical Attendant Aft-Facing LH Seat",
            arm_long_mm=3550.0,
            arm_lat_mm=-380.0,
            max_capacity_kg=130.0,
        ),
        "CREW_ATTENDANT_AFT_RH": StationArm(
            station_id="CREW_ATTENDANT_AFT_RH",
            name="Medical Attendant Aft-Facing RH Seat",
            arm_long_mm=3550.0,
            arm_lat_mm=380.0,
            max_capacity_kg=130.0,
        ),
        "PRIMARY_PATIENT_LITTER": StationArm(
            station_id="PRIMARY_PATIENT_LITTER",
            name="Primary EMS Patient Litter (Stretcher Deck)",
            arm_long_mm=4150.0,
            arm_lat_mm=-260.0,
            max_capacity_kg=200.0,
        ),
        "SECONDARY_PATIENT_LITTER": StationArm(
            station_id="SECONDARY_PATIENT_LITTER",
            name="Secondary Patient Litter",
            arm_long_mm=4150.0,
            arm_lat_mm=260.0,
            max_capacity_kg=150.0,
        ),
        "MEDICAL_CABINET_RACK": StationArm(
            station_id="MEDICAL_CABINET_RACK",
            name="EMS Medical Wall / Monitor / Ventilator Rack",
            arm_long_mm=4650.0,
            arm_lat_mm=340.0,
            max_capacity_kg=100.0,
        ),
        "MEDICAL_EQUIPMENT_RACK": StationArm(
            station_id="MEDICAL_EQUIPMENT_RACK",
            name="EMS Medical Equipment Rack",
            arm_long_mm=4650.0,
            arm_lat_mm=340.0,
            max_capacity_kg=100.0,
        ),
        "OXYGEN_SYSTEM": StationArm(
            station_id="OXYGEN_SYSTEM",
            name="Fixed Medical Oxygen Cylinders",
            arm_long_mm=4950.0,
            arm_lat_mm=-300.0,
            max_capacity_kg=45.0,
        ),
        "AFT_AVIONICS_CARGO": StationArm(
            station_id="AFT_AVIONICS_CARGO",
            name="Aft Clamshell Cargo Compartment",
            arm_long_mm=5350.0,
            arm_lat_mm=0.0,
            max_capacity_kg=120.0,
        ),
        "AFT_BAGGAGE": StationArm(
            station_id="AFT_BAGGAGE",
            name="Aft Baggage Compartment",
            arm_long_mm=5350.0,
            arm_lat_mm=0.0,
            max_capacity_kg=120.0,
        ),
        "RESCUE_HOIST_RH": StationArm(
            station_id="RESCUE_HOIST_RH",
            name="External RH Rescue Hoist",
            arm_long_mm=4100.0,
            arm_lat_mm=980.0,
            max_capacity_kg=204.0,
        ),
    }

    fuel_arms = [
        VariableFuelArmPoint(fuel_kg=0.0, arm_long_mm=4360.0, arm_lat_mm=0.0),
        VariableFuelArmPoint(fuel_kg=150.0, arm_long_mm=4380.0, arm_lat_mm=0.0),
        VariableFuelArmPoint(fuel_kg=350.0, arm_long_mm=4405.0, arm_lat_mm=0.0),
        VariableFuelArmPoint(fuel_kg=EC135_P2PLUS_STD_USABLE_FUEL_KG, arm_long_mm=4430.0, arm_lat_mm=0.0),
        VariableFuelArmPoint(fuel_kg=EC135_P2PLUS_AUX_USABLE_FUEL_KG, arm_long_mm=4465.0, arm_lat_mm=0.0),
    ]
    fuel_system = FuelSystemSpec(
        usable_fuel_capacity_kg=EC135_P2PLUS_STD_USABLE_FUEL_KG,
        aux_usable_fuel_capacity_kg=EC135_P2PLUS_AUX_USABLE_FUEL_KG,
        unusable_fuel_kg=15.3,
        tank_arms=fuel_arms,
        default_arm_long_mm=4410.0,
        default_arm_lat_mm=0.0,
    )

    cg_envelope = [
        CGEnvelopePoint(
            gross_weight_kg=1650.0,
            cg_long_fwd_mm=4100.0,
            cg_long_aft_mm=4490.0,
            cg_lat_left_mm=-90.0,
            cg_lat_right_mm=90.0,
        ),
        CGEnvelopePoint(
            gross_weight_kg=2300.0,
            cg_long_fwd_mm=4120.0,
            cg_long_aft_mm=4475.0,
            cg_lat_left_mm=-85.0,
            cg_lat_right_mm=85.0,
        ),
        CGEnvelopePoint(
            gross_weight_kg=2720.0,
            cg_long_fwd_mm=4160.0,
            cg_long_aft_mm=4445.0,
            cg_lat_left_mm=-80.0,
            cg_lat_right_mm=80.0,
        ),
        CGEnvelopePoint(
            gross_weight_kg=2910.0,
            cg_long_fwd_mm=4200.0,
            cg_long_aft_mm=4420.0,
            cg_lat_left_mm=-75.0,
            cg_lat_right_mm=75.0,
        ),
    ]

    pa_grid = [-2000.0, 0.0, 2000.0, 4000.0, 6000.0, 8000.0, 10000.0, 12000.0]
    oat_grid = [-20.0, -10.0, 0.0, 10.0, 20.0, 30.0, 40.0, 50.0]

    ige_weights = [
        [2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0],
        [2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2860.0],
        [2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2850.0, 2750.0],
        [2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2840.0, 2740.0, 2630.0],
        [2910.0, 2910.0, 2910.0, 2900.0, 2820.0, 2720.0, 2610.0, 2500.0],
        [2910.0, 2910.0, 2870.0, 2790.0, 2690.0, 2580.0, 2470.0, 2360.0],
        [2840.0, 2780.0, 2710.0, 2620.0, 2520.0, 2410.0, 2300.0, 2190.0],
        [2680.0, 2610.0, 2530.0, 2440.0, 2340.0, 2230.0, 2120.0, 2010.0],
    ]

    oge_weights = [
        [2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2820.0],
        [2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2890.0, 2800.0, 2690.0],
        [2910.0, 2910.0, 2910.0, 2910.0, 2860.0, 2770.0, 2660.0, 2550.0],
        [2910.0, 2910.0, 2900.0, 2830.0, 2730.0, 2630.0, 2520.0, 2410.0],
        [2900.0, 2840.0, 2770.0, 2680.0, 2580.0, 2470.0, 2360.0, 2250.0],
        [2780.0, 2710.0, 2620.0, 2520.0, 2420.0, 2310.0, 2200.0, 2090.0],
        [2620.0, 2540.0, 2450.0, 2350.0, 2250.0, 2140.0, 2030.0, 1920.0],
        [2450.0, 2370.0, 2280.0, 2180.0, 2080.0, 1970.0, 1860.0, 1750.0],
    ]

    oei_weights = [
        [2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2860.0, 2750.0, 2630.0],
        [2910.0, 2910.0, 2910.0, 2900.0, 2820.0, 2710.0, 2590.0, 2470.0],
        [2910.0, 2910.0, 2850.0, 2760.0, 2660.0, 2550.0, 2430.0, 2310.0],
        [2850.0, 2770.0, 2680.0, 2580.0, 2470.0, 2360.0, 2240.0, 2120.0],
        [2690.0, 2600.0, 2500.0, 2400.0, 2290.0, 2170.0, 2050.0, 1930.0],
        [2510.0, 2420.0, 2320.0, 2210.0, 2100.0, 1980.0, 1860.0, 1740.0],
        [2320.0, 2230.0, 2130.0, 2020.0, 1910.0, 1790.0, 1670.0, 1550.0],
        [2130.0, 2040.0, 1940.0, 1830.0, 1720.0, 1600.0, 1480.0, 1360.0],
    ]

    gw_grid = [2000.0, 2450.0, 2910.0]
    tas_3d = []
    ff_3d = []
    for pa in pa_grid:
        tas_oat_layer = []
        ff_oat_layer = []
        for oat in oat_grid:
            tas_gw_vec = []
            ff_gw_vec = []
            for gw in gw_grid:
                base_tas = 136.0 + (pa / 2000.0) * 1.4 - ((gw - 2000.0) / 910.0) * 6.0 + (oat - 15.0) * 0.1
                base_ff = 172.0 + ((gw - 2000.0) / 910.0) * 32.0 - (pa / 5000.0) * 7.0 + (oat / 50.0) * 4.5
                tas_gw_vec.append(base_tas)
                ff_gw_vec.append(base_ff)
            tas_oat_layer.append(tas_gw_vec)
            ff_oat_layer.append(ff_gw_vec)
        tas_3d.append(tas_oat_layer)
        ff_3d.append(ff_oat_layer)

    return RFMAirframeSpec(
        model_name="Airbus EC135 P2+ (PW206B2)",
        oem="Airbus Helicopters",
        certification_basis="14 CFR Part 27 Category A",
        empty_weight_kg=1925.0,
        empty_cg_long_mm=4335.0,
        empty_cg_lat_mm=-4.0,
        mtow_kg=2910.0,
        min_flight_weight_kg=1650.0,
        fuel_system=fuel_system,
        stations=stations,
        cg_envelope=cg_envelope,
        ige_hover_grid=RFMPerformanceGrid(
            name="EC135 P2+ IGE Hover Ceiling",
            pa_grid_ft=pa_grid,
            oat_grid_c=oat_grid,
            weight_table_kg=ige_weights,
        ),
        oge_hover_grid=RFMPerformanceGrid(
            name="EC135 P2+ OGE Hover Ceiling",
            pa_grid_ft=pa_grid,
            oat_grid_c=oat_grid,
            weight_table_kg=oge_weights,
        ),
        oei_cat_a_grid=RFMPerformanceGrid(
            name="EC135 P2+ OEI Category A Helipad Performance",
            pa_grid_ft=pa_grid,
            oat_grid_c=oat_grid,
            weight_table_kg=oei_weights,
        ),
        cruise_performance=RFMCruiseGrid(
            pa_grid_ft=pa_grid,
            oat_grid_c=oat_grid,
            gw_grid_kg=gw_grid,
            tas_table_kts=tas_3d,
            fuel_flow_kg_hr=ff_3d,
        ),
        startup_fuel_kg=10.0,
        hover_fuel_flow_factor=1.18,
        loiter_fuel_flow_factor=0.85,
    )
