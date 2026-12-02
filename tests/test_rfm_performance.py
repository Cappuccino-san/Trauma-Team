"""Tests for RFM Performance Tables Interpolation Accuracy."""

import pytest

from traumateam.performance.airframes.bell429 import get_bell429_rfm_spec
from traumateam.performance.airframes.h145 import get_h145_rfm_spec
from traumateam.performance.rfm_engine import RFMPerformanceEngine


def test_h145_rfm_exact_grid_points():
    """Validates that interpolation at exact RFM grid points reproduces manual chart values with 0% error."""
    h145 = get_h145_rfm_spec()
    engine = RFMPerformanceEngine(h145)

    # From H145 raw table: PA=8000 ft, OAT=20 C:
    # 8000 ft is index 5, 20 C is index 4.
    # OGE table [5][4] = 3160 kg
    # IGE table [5][4] = 3510 kg
    # OEI table [5][4] = 2710 kg
    val_oge = engine.get_max_oge_hover_weight(pa_ft=8000.0, oat_c=20.0)
    assert pytest.approx(val_oge, rel=1e-4) == 3160.0

    val_ige = engine.get_max_ige_hover_weight(pa_ft=8000.0, oat_c=20.0)
    assert pytest.approx(val_ige, rel=1e-4) == 3510.0

    val_oei = engine.get_max_oei_cat_a_weight(pa_ft=8000.0, oat_c=20.0)
    assert pytest.approx(val_oei, rel=1e-4) == 2710.0

def test_h145_rfm_intermediate_interpolation_accuracy():
    """Validates intermediate bilinear interpolation within 0.5% tolerance of manual linear calculation."""
    h145 = get_h145_rfm_spec()
    engine = RFMPerformanceEngine(h145)

    # Test point: PA = 7000 ft (halfway between 6000 and 8000), OAT = 25 C (halfway between 20 and 30 C)
    # At 6000 ft: 20C=3350, 30C=3210 -> mid at 25C is (3350+3210)/2 = 3280 kg
    # At 8000 ft: 20C=3160, 30C=3020 -> mid at 25C is (3160+3020)/2 = 3090 kg
    # At 7000 ft, 25C: mid between 3280 and 3090 is (3280+3090)/2 = 3185 kg
    expected_oge = 3185.0
    computed_oge = engine.get_max_oge_hover_weight(pa_ft=7000.0, oat_c=25.0)

    # Must be within 0.5% of manual calculation
    assert abs(computed_oge - expected_oge) / expected_oge < 0.005
    assert pytest.approx(computed_oge, rel=1e-4) == 3185.0

def test_bell429_rfm_interpolation():
    """Validates Bell 429 RFM performance interpolation."""
    b429 = get_bell429_rfm_spec()
    engine = RFMPerformanceEngine(b429)

    # Check sea level 15 C hover capability: MTOW is 3175 kg
    oge_sl = engine.get_max_oge_hover_weight(pa_ft=0.0, oat_c=15.0)
    assert oge_sl == 3175.0

    # At 10000 ft, 30 C: OGE table index 6 (10000 ft), index 5 (30 C) = 2320 kg
    oge_high = engine.get_max_oge_hover_weight(pa_ft=10000.0, oat_c=30.0)
    assert pytest.approx(oge_high, rel=1e-4) == 2320.0


def test_python_parity_against_rust_golden_vectors():
    """Locks Python atmosphere, mass/CG, and RFM tables to Rust tests/fixtures/rfm_golden_vectors.json within ±0.1%."""
    import json
    from pathlib import Path

    from traumateam.core.atmosphere import density_altitude_ft, pressure_altitude_ft
    from traumateam.models.mission import PayloadItem
    from traumateam.performance.airframes.ec135p2plus import get_ec135p2plus_rfm_spec
    from traumateam.performance.mass_balance import compute_mass_and_balance

    fixture_path = Path(__file__).parent / "fixtures" / "rfm_golden_vectors.json"
    fixture = json.loads(fixture_path.read_text(encoding="utf-8"))

    specs = {
        "H145": get_h145_rfm_spec(),
        "BELL429": get_bell429_rfm_spec(),
        "EC135P2+": get_ec135p2plus_rfm_spec(),
    }

    def assert_within_0_1_pct(actual: float, expected: float, label: str) -> None:
        tol = max(abs(expected) * 0.001, 0.05)
        assert abs(actual - expected) <= tol, f"{label}: actual={actual} vs expected={expected} (tol={tol})"

    for vec in fixture["single_leg_vectors"]:
        inp = vec["input"]
        exp = vec["expected"]
        af = inp["airframe"]
        spec = specs[af]
        engine = RFMPerformanceEngine(spec)

        pa = pressure_altitude_ft(inp["field_elev_ft"], altimeter_inhg=inp["qnh_inhg"])
        da = density_altitude_ft(pa, inp["oat_c"])
        assert_within_0_1_pct(pa, exp["pressure_altitude_ft"], f"{vec['id']}.PA")
        assert_within_0_1_pct(da, exp["density_altitude_ft"], f"{vec['id']}.DA")

        payloads = []
        if af == "EC135P2+":
            if inp["crew_kg"] > 0:
                payloads.extend([
                    PayloadItem(item_id="P", name="Pilot", station_id="PILOT_RH", weight_kg=inp["crew_kg"] * 0.43),
                    PayloadItem(item_id="N", name="Nurse", station_id="CREW_ATTENDANT_LH", weight_kg=inp["crew_kg"] * 0.285),
                    PayloadItem(item_id="M", name="Medic", station_id="CREW_ATTENDANT_RH", weight_kg=inp["crew_kg"] * 0.285),
                ])
            if inp["litter_kg"] > 0:
                payloads.append(PayloadItem(item_id="L", name="Litter", station_id="PRIMARY_PATIENT_LITTER", weight_kg=inp["litter_kg"]))
            if inp["rack_kg"] > 0:
                payloads.append(PayloadItem(item_id="R", name="Rack", station_id="MEDICAL_EQUIPMENT_RACK", weight_kg=inp["rack_kg"]))
        elif af == "BELL429":
            if inp["crew_kg"] > 0:
                payloads.extend([
                    PayloadItem(item_id="P", name="Pilot", station_id="PILOT_RH", weight_kg=inp["crew_kg"] * 0.48),
                    PayloadItem(item_id="A", name="Att", station_id="CREW_ATTENDANT_LH", weight_kg=inp["crew_kg"] * 0.52),
                ])
            if inp["litter_kg"] > 0:
                payloads.append(PayloadItem(item_id="L", name="Litter", station_id="PRIMARY_PATIENT_LITTER", weight_kg=inp["litter_kg"]))
            if inp["rack_kg"] > 0:
                payloads.append(PayloadItem(item_id="R", name="Rack", station_id="MEDICAL_EQUIPMENT_RACK", weight_kg=inp["rack_kg"]))
        else:
            if inp["crew_kg"] > 0:
                payloads.extend([
                    PayloadItem(item_id="P", name="Pilot", station_id="PILOT_RH", weight_kg=inp["crew_kg"] * 0.48),
                    PayloadItem(item_id="A", name="Att", station_id="CREW_ATTENDANT_AFT_LH", weight_kg=inp["crew_kg"] * 0.52),
                ])
            if inp["litter_kg"] > 0:
                payloads.append(PayloadItem(item_id="L", name="Litter", station_id="PRIMARY_PATIENT_LITTER", weight_kg=inp["litter_kg"]))
            if inp["rack_kg"] > 0:
                payloads.append(PayloadItem(item_id="R", name="Rack", station_id="MEDICAL_CABINET_RACK", weight_kg=inp["rack_kg"]))

        mb = compute_mass_and_balance(spec, fuel_kg=inp["fuel_kg"], active_payloads=payloads)
        assert_within_0_1_pct(mb.gross_weight_kg, exp["gross_weight_kg"], f"{vec['id']}.GW")
        assert_within_0_1_pct(mb.cg_long_mm, exp["cg_long_mm"], f"{vec['id']}.CG_LONG")
        assert_within_0_1_pct(mb.cg_lat_mm, exp["cg_lat_mm"], f"{vec['id']}.CG_LAT")

        assert_within_0_1_pct(engine.get_max_ige_hover_weight(pa, inp["oat_c"]), exp["max_ige_hover_weight_kg"], f"{vec['id']}.IGE")
        assert_within_0_1_pct(engine.get_max_oge_hover_weight(pa, inp["oat_c"]), exp["max_oge_hover_weight_kg"], f"{vec['id']}.OGE")
        assert_within_0_1_pct(engine.get_max_oei_cat_a_weight(pa, inp["oat_c"]), exp["max_oei_cat_a_weight_kg"], f"{vec['id']}.OEI")
        assert_within_0_1_pct(engine.get_cruise_tas_knots(pa, inp["oat_c"], mb.gross_weight_kg), exp["cruise_tas_kts"], f"{vec['id']}.TAS")
        assert_within_0_1_pct(engine.get_cruise_fuel_flow_kg_per_hr(pa, inp["oat_c"], mb.gross_weight_kg), exp["cruise_fuel_flow_kg_hr"], f"{vec['id']}.FF")

