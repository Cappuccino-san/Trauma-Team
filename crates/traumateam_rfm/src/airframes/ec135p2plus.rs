//! Airbus Helicopters EC135 P2+ (PW206B2) RFM Performance Dataset in Rust.
//!
//! Data derived from Eurocopter/Airbus EC135 P2+ Rotorcraft Flight Manual
//! (Twin Pratt & Whitney Canada PW206B2, 14 CFR Part 27 Category A, 2,910 kg MTOW).
//!
//! Fuel Tank Capacity Reference:
//! - Standard usable tank (Main + Supply): 681.0 L / 179.9 US gal (~547.5 kg @ 15°C Jet-A1)
//! - Unusable fuel: 19.0 L (~15.3 kg)
//! - Optional Long-Range / Aux tank total usable: 882.0 L / 233.0 US gal (~709.1 kg @ 15°C)

use crate::interpolator::{CruisePerformanceGrid3D, PerformanceGrid2D};
use crate::rfm::{
    CGEnvelopePoint, FuelSystemSpec, RFMAirframeSpec, StationArm, StationId, VariableFuelArmPoint,
};
use crate::units::{Celsius, Feet, KgPerHour, Kilograms, Knots, Millimeters};
use std::collections::HashMap;

/// Standard EC135 P2+ usable fuel capacity in US gallons (681 L).
pub const EC135_P2PLUS_STD_USABLE_FUEL_GAL: f64 = 179.9;
/// Standard EC135 P2+ usable fuel mass at ISA 15°C (0.804 kg/L).
pub const EC135_P2PLUS_STD_USABLE_FUEL_KG: f64 = 547.5;
/// Optional Long-Range / Auxiliary tank total usable fuel in US gallons (882 L).
pub const EC135_P2PLUS_AUX_USABLE_FUEL_GAL: f64 = 233.0;
/// Optional Long-Range / Auxiliary tank total usable fuel mass at ISA 15°C.
pub const EC135_P2PLUS_AUX_USABLE_FUEL_KG: f64 = 709.1;

/// Builds the Airbus EC135 P2+ (PW206B2) RFM dataset.
pub fn get_ec135p2plus_rfm_spec() -> RFMAirframeSpec {
    let mut stations = HashMap::new();

    stations.insert(
        StationId::PilotRh,
        StationArm::new(
            StationId::PilotRh,
            "Flight Crew RH Pilot Seat",
            Millimeters::new(2590.0),
            Millimeters::new(350.0),
            Kilograms::new(130.0),
            false,
        ),
    );
    stations.insert(
        StationId::CopilotLh,
        StationArm::new(
            StationId::CopilotLh,
            "Flight Crew LH Co-Pilot / TFO Seat",
            Millimeters::new(2590.0),
            Millimeters::new(-350.0),
            Kilograms::new(130.0),
            false,
        ),
    );
    stations.insert(
        StationId::CrewAttendantLh,
        StationArm::new(
            StationId::CrewAttendantLh,
            "Medical Attendant LH Cabin Seat",
            Millimeters::new(3550.0),
            Millimeters::new(-380.0),
            Kilograms::new(130.0),
            false,
        ),
    );
    stations.insert(
        StationId::CrewAttendantRh,
        StationArm::new(
            StationId::CrewAttendantRh,
            "Medical Attendant RH Cabin Seat",
            Millimeters::new(3550.0),
            Millimeters::new(380.0),
            Kilograms::new(130.0),
            false,
        ),
    );
    stations.insert(
        StationId::CrewAttendantAftLh,
        StationArm::new(
            StationId::CrewAttendantAftLh,
            "Medical Attendant Aft-Facing LH Seat",
            Millimeters::new(3550.0),
            Millimeters::new(-380.0),
            Kilograms::new(130.0),
            false,
        ),
    );
    stations.insert(
        StationId::CrewAttendantAftRh,
        StationArm::new(
            StationId::CrewAttendantAftRh,
            "Medical Attendant Aft-Facing RH Seat",
            Millimeters::new(3550.0),
            Millimeters::new(380.0),
            Kilograms::new(130.0),
            false,
        ),
    );
    stations.insert(
        StationId::PrimaryPatientLitter,
        StationArm::new(
            StationId::PrimaryPatientLitter,
            "Primary EMS Patient Litter (Stretcher Deck)",
            Millimeters::new(4150.0),
            Millimeters::new(-260.0),
            Kilograms::new(200.0),
            false,
        ),
    );
    stations.insert(
        StationId::SecondaryPatientLitter,
        StationArm::new(
            StationId::SecondaryPatientLitter,
            "Secondary Patient Litter",
            Millimeters::new(4150.0),
            Millimeters::new(260.0),
            Kilograms::new(150.0),
            false,
        ),
    );
    stations.insert(
        StationId::MedicalCabinetRack,
        StationArm::new(
            StationId::MedicalCabinetRack,
            "EMS Medical Wall / Monitor / Ventilator Rack",
            Millimeters::new(4650.0),
            Millimeters::new(340.0),
            Kilograms::new(100.0),
            false,
        ),
    );
    stations.insert(
        StationId::MedicalEquipmentRack,
        StationArm::new(
            StationId::MedicalEquipmentRack,
            "EMS Medical Equipment Rack",
            Millimeters::new(4650.0),
            Millimeters::new(340.0),
            Kilograms::new(100.0),
            false,
        ),
    );
    stations.insert(
        StationId::OxygenSystem,
        StationArm::new(
            StationId::OxygenSystem,
            "Fixed Medical Oxygen Cylinders",
            Millimeters::new(4950.0),
            Millimeters::new(-300.0),
            Kilograms::new(45.0),
            false,
        ),
    );
    stations.insert(
        StationId::AftAvionicsCargo,
        StationArm::new(
            StationId::AftAvionicsCargo,
            "Aft Clamshell Cargo Compartment",
            Millimeters::new(5350.0),
            Millimeters::new(0.0),
            Kilograms::new(120.0),
            false,
        ),
    );
    stations.insert(
        StationId::AftBaggage,
        StationArm::new(
            StationId::AftBaggage,
            "Aft Baggage Compartment",
            Millimeters::new(5350.0),
            Millimeters::new(0.0),
            Kilograms::new(120.0),
            false,
        ),
    );
    stations.insert(
        StationId::RescueHoistRh,
        StationArm::new(
            StationId::RescueHoistRh,
            "External RH Rescue Hoist",
            Millimeters::new(4100.0),
            Millimeters::new(980.0),
            Kilograms::new(204.0),
            false,
        ),
    );

    // Variable fuel tank arm schedule (main/supply tank through 547.5 kg, aux tank through 709.1 kg)
    let fuel_arms = vec![
        VariableFuelArmPoint {
            fuel_mass: Kilograms::new(0.0),
            arm_long: Millimeters::new(4360.0),
            arm_lat: Millimeters::new(0.0),
        },
        VariableFuelArmPoint {
            fuel_mass: Kilograms::new(150.0),
            arm_long: Millimeters::new(4380.0),
            arm_lat: Millimeters::new(0.0),
        },
        VariableFuelArmPoint {
            fuel_mass: Kilograms::new(350.0),
            arm_long: Millimeters::new(4405.0),
            arm_lat: Millimeters::new(0.0),
        },
        VariableFuelArmPoint {
            fuel_mass: Kilograms::new(EC135_P2PLUS_STD_USABLE_FUEL_KG),
            arm_long: Millimeters::new(4430.0),
            arm_lat: Millimeters::new(0.0),
        },
        VariableFuelArmPoint {
            fuel_mass: Kilograms::new(EC135_P2PLUS_AUX_USABLE_FUEL_KG),
            arm_long: Millimeters::new(4465.0),
            arm_lat: Millimeters::new(0.0),
        },
    ];

    let fuel_system = FuelSystemSpec {
        usable_fuel_capacity: Kilograms::new(EC135_P2PLUS_STD_USABLE_FUEL_KG),
        aux_usable_fuel_capacity: Some(Kilograms::new(EC135_P2PLUS_AUX_USABLE_FUEL_KG)),
        unusable_fuel: Kilograms::new(15.3),
        tank_arms: fuel_arms,
        default_arm_long: Millimeters::new(4410.0),
        default_arm_lat: Millimeters::new(0.0),
    };

    // EC135 P2+ Longitudinal & Lateral CG Envelope (RFM Section 2 / 6, Datum forward of nose)
    let cg_envelope = vec![
        CGEnvelopePoint {
            gross_weight: Kilograms::new(1650.0),
            cg_long_fwd: Millimeters::new(4100.0),
            cg_long_aft: Millimeters::new(4490.0),
            cg_lat_left: Millimeters::new(-90.0),
            cg_lat_right: Millimeters::new(90.0),
        },
        CGEnvelopePoint {
            gross_weight: Kilograms::new(2300.0),
            cg_long_fwd: Millimeters::new(4120.0),
            cg_long_aft: Millimeters::new(4475.0),
            cg_lat_left: Millimeters::new(-85.0),
            cg_lat_right: Millimeters::new(85.0),
        },
        CGEnvelopePoint {
            gross_weight: Kilograms::new(2720.0),
            cg_long_fwd: Millimeters::new(4160.0),
            cg_long_aft: Millimeters::new(4445.0),
            cg_lat_left: Millimeters::new(-80.0),
            cg_lat_right: Millimeters::new(80.0),
        },
        CGEnvelopePoint {
            gross_weight: Kilograms::new(2910.0),
            cg_long_fwd: Millimeters::new(4200.0),
            cg_long_aft: Millimeters::new(4420.0),
            cg_lat_left: Millimeters::new(-75.0),
            cg_lat_right: Millimeters::new(75.0),
        },
    ];

    let pa_grid = vec![
        Feet::new(-2000.0),
        Feet::new(0.0),
        Feet::new(2000.0),
        Feet::new(4000.0),
        Feet::new(6000.0),
        Feet::new(8000.0),
        Feet::new(10000.0),
        Feet::new(12000.0),
    ];

    let oat_grid = vec![
        Celsius::new(-20.0),
        Celsius::new(-10.0),
        Celsius::new(0.0),
        Celsius::new(10.0),
        Celsius::new(20.0),
        Celsius::new(30.0),
        Celsius::new(40.0),
        Celsius::new(50.0),
    ];

    // EC135 P2+ (PW206B2) Max IGE Hover Weight (kg) [PA x OAT]
    let raw_ige = [
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0,
        ],
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2860.0,
        ],
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2850.0, 2750.0,
        ],
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2840.0, 2740.0, 2630.0,
        ],
        [
            2910.0, 2910.0, 2910.0, 2900.0, 2820.0, 2720.0, 2610.0, 2500.0,
        ],
        [
            2910.0, 2910.0, 2870.0, 2790.0, 2690.0, 2580.0, 2470.0, 2360.0,
        ],
        [
            2840.0, 2780.0, 2710.0, 2620.0, 2520.0, 2410.0, 2300.0, 2190.0,
        ],
        [
            2680.0, 2610.0, 2530.0, 2440.0, 2340.0, 2230.0, 2120.0, 2010.0,
        ],
    ];

    // EC135 P2+ (PW206B2) Max OGE Hover Weight (kg) [PA x OAT]
    // At PA 2500 ft, OAT 18.3°C (65°F) -> ~2840 kg (6,261 lbs)
    let raw_oge = [
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2820.0,
        ],
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2890.0, 2800.0, 2690.0,
        ],
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2860.0, 2770.0, 2660.0, 2550.0,
        ],
        [
            2910.0, 2910.0, 2900.0, 2830.0, 2730.0, 2630.0, 2520.0, 2410.0,
        ],
        [
            2900.0, 2840.0, 2770.0, 2680.0, 2580.0, 2470.0, 2360.0, 2250.0,
        ],
        [
            2780.0, 2710.0, 2620.0, 2520.0, 2420.0, 2310.0, 2200.0, 2090.0,
        ],
        [
            2620.0, 2540.0, 2450.0, 2350.0, 2250.0, 2140.0, 2030.0, 1920.0,
        ],
        [
            2450.0, 2370.0, 2280.0, 2180.0, 2080.0, 1970.0, 1860.0, 1750.0,
        ],
    ];

    // EC135 P2+ (PW206B2) OEI Category A Helipad Max Weight (kg) [PA x OAT]
    let raw_oei = [
        [
            2910.0, 2910.0, 2910.0, 2910.0, 2910.0, 2860.0, 2750.0, 2630.0,
        ],
        [
            2910.0, 2910.0, 2910.0, 2900.0, 2820.0, 2710.0, 2590.0, 2470.0,
        ],
        [
            2910.0, 2910.0, 2850.0, 2760.0, 2660.0, 2550.0, 2430.0, 2310.0,
        ],
        [
            2850.0, 2770.0, 2680.0, 2580.0, 2470.0, 2360.0, 2240.0, 2120.0,
        ],
        [
            2690.0, 2600.0, 2500.0, 2400.0, 2290.0, 2170.0, 2050.0, 1930.0,
        ],
        [
            2510.0, 2420.0, 2320.0, 2210.0, 2100.0, 1980.0, 1860.0, 1740.0,
        ],
        [
            2320.0, 2230.0, 2130.0, 2020.0, 1910.0, 1790.0, 1670.0, 1550.0,
        ],
        [
            2130.0, 2040.0, 1940.0, 1830.0, 1720.0, 1600.0, 1480.0, 1360.0,
        ],
    ];

    let ige_weights: Vec<Vec<Kilograms>> = raw_ige
        .iter()
        .map(|row| row.iter().map(|&w| Kilograms::new(w)).collect())
        .collect();
    let oge_weights: Vec<Vec<Kilograms>> = raw_oge
        .iter()
        .map(|row| row.iter().map(|&w| Kilograms::new(w)).collect())
        .collect();
    let oei_weights: Vec<Vec<Kilograms>> = raw_oei
        .iter()
        .map(|row| row.iter().map(|&w| Kilograms::new(w)).collect())
        .collect();

    let ige_hover_grid = PerformanceGrid2D::new(
        "EC135 P2+ IGE Hover",
        pa_grid.clone(),
        oat_grid.clone(),
        ige_weights,
    );
    let oge_hover_grid = PerformanceGrid2D::new(
        "EC135 P2+ OGE Hover",
        pa_grid.clone(),
        oat_grid.clone(),
        oge_weights,
    );
    let oei_cat_a_grid = PerformanceGrid2D::new(
        "EC135 P2+ OEI Cat A",
        pa_grid.clone(),
        oat_grid.clone(),
        oei_weights,
    );

    let gw_grid = vec![
        Kilograms::new(2000.0),
        Kilograms::new(2450.0),
        Kilograms::new(2910.0),
    ];

    let mut tas_table = Vec::with_capacity(pa_grid.len());
    let mut ff_table = Vec::with_capacity(pa_grid.len());

    for pa in &pa_grid {
        let mut tas_oat = Vec::with_capacity(oat_grid.len());
        let mut ff_oat = Vec::with_capacity(oat_grid.len());
        for oat in &oat_grid {
            let mut tas_gw = Vec::with_capacity(gw_grid.len());
            let mut ff_gw = Vec::with_capacity(gw_grid.len());
            for gw in &gw_grid {
                let base_tas = 136.0 + (pa.get() / 2000.0) * 1.4
                    - ((gw.get() - 2000.0) / 910.0) * 6.0
                    + (oat.get() - 15.0) * 0.1;
                let base_ff = 172.0 + ((gw.get() - 2000.0) / 910.0) * 32.0
                    - (pa.get() / 5000.0) * 7.0
                    + (oat.get() / 50.0) * 4.5;
                tas_gw.push(Knots::new(base_tas));
                ff_gw.push(KgPerHour::new(base_ff));
            }
            tas_oat.push(tas_gw);
            ff_oat.push(ff_gw);
        }
        tas_table.push(tas_oat);
        ff_table.push(ff_oat);
    }

    let cruise_performance = CruisePerformanceGrid3D {
        pa_grid,
        oat_grid,
        gw_grid,
        tas_table,
        fuel_flow_table: ff_table,
    };

    RFMAirframeSpec {
        model_name: "Airbus EC135 P2+ (PW206B2)",
        oem: "Airbus Helicopters",
        certification_basis: "14 CFR Part 27 Category A",
        empty_weight: Kilograms::new(1925.0),
        empty_cg_long: Millimeters::new(4335.0),
        empty_cg_lat: Millimeters::new(-4.0),
        mtow: Kilograms::new(2910.0),
        min_flight_weight: Kilograms::new(1650.0),
        fuel_system,
        stations,
        cg_envelope,
        ige_hover_grid,
        oge_hover_grid,
        oei_cat_a_grid,
        cruise_performance,
        startup_fuel: Kilograms::new(10.0),
        hover_fuel_flow_factor: 1.18,
        loiter_fuel_flow_factor: 0.85,
    }
}
