"""Tests for FAA Regulations: 14 CFR § 135.609 Table 1 and § 135.209."""

from traumateam.models.verdict import DispatchVerdict, LimitingFactor
from traumateam.regulations.far135_609 import (
    evaluate_far_135_609_compliance,
    get_far_135_609_minimums,
)
from traumateam.regulations.far135_615 import (
    evaluate_far_135_615_compliance,
    get_far_135_615_minimums,
)
from traumateam.regulations.fuel_reserves import evaluate_fuel_reserves


def test_far_135_609_complete_matrix():
    """Validates every legal cell in 14 CFR § 135.609 Table 1 including OpSpec A021 day relief."""

    # 1. Non-mountainous local
    # Day without OpSpec A021 relief: 800-2 regardless of NVG/HTAWS
    r = get_far_135_609_minimums(is_day=True, is_mountainous=False, is_local=True, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (800.0, 2.0)
    r = get_far_135_609_minimums(is_day=True, is_mountainous=False, is_local=True, nvg_or_htaws_equipped=True)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (800.0, 2.0)
    # Day with OpSpec A021 + NVG/HTAWS: 500-2
    r = get_far_135_609_minimums(
        is_day=True,
        is_mountainous=False,
        is_local=True,
        nvg_or_htaws_equipped=True,
        allow_opspec_a021_relief=True,
    )
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (500.0, 2.0)

    # Night local: 1000-3
    r = get_far_135_609_minimums(is_day=False, is_mountainous=False, is_local=True, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1000.0, 3.0)
    r = get_far_135_609_minimums(is_day=False, is_mountainous=False, is_local=True, nvg_or_htaws_equipped=True)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1000.0, 3.0)

    # 2. Non-mountainous cross-country
    # Day without OpSpec A021 relief: 800-3; with OpSpec A021 + NVG/HTAWS: 600-2
    r = get_far_135_609_minimums(is_day=True, is_mountainous=False, is_local=False, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (800.0, 3.0)
    r = get_far_135_609_minimums(is_day=True, is_mountainous=False, is_local=False, nvg_or_htaws_equipped=True)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (800.0, 3.0)
    r = get_far_135_609_minimums(
        is_day=True,
        is_mountainous=False,
        is_local=False,
        nvg_or_htaws_equipped=True,
        allow_opspec_a021_relief=True,
    )
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (600.0, 2.0)

    # Night without NVG: 1000-3; with NVG: 800-3
    r = get_far_135_609_minimums(is_day=False, is_mountainous=False, is_local=False, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1000.0, 3.0)
    r = get_far_135_609_minimums(is_day=False, is_mountainous=False, is_local=False, nvg_or_htaws_equipped=True)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (800.0, 3.0)

    # 3. Mountainous local
    # Day: 800-3
    r = get_far_135_609_minimums(is_day=True, is_mountainous=True, is_local=True, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (800.0, 3.0)
    # Night: 1500-3 without NVG; 1000-3 with NVG
    r = get_far_135_609_minimums(is_day=False, is_mountainous=True, is_local=True, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1500.0, 3.0)
    r = get_far_135_609_minimums(is_day=False, is_mountainous=True, is_local=True, nvg_or_htaws_equipped=True)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1000.0, 3.0)

    # 4. Mountainous cross-country
    # Day: 1000-3
    r = get_far_135_609_minimums(is_day=True, is_mountainous=True, is_local=False, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1000.0, 3.0)
    # Night: 1500-5 without NVG; 1000-3 with NVG
    r = get_far_135_609_minimums(is_day=False, is_mountainous=True, is_local=False, nvg_or_htaws_equipped=False)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1500.0, 5.0)
    r = get_far_135_609_minimums(is_day=False, is_mountainous=True, is_local=False, nvg_or_htaws_equipped=True)
    assert (r.min_ceiling_ft, r.min_visibility_sm) == (1000.0, 3.0)


def test_far_135_209_fuel_reserve_evaluation():
    # Fuel flow = 240 kg/hr -> 4.0 kg/min
    # Mandatory 20-min reserve = 80.0 kg
    # Company 30-min policy = 120.0 kg

    # Case 1: 150 kg remaining -> GO
    rep_go = evaluate_fuel_reserves(remaining_fuel_kg=150.0, cruise_fuel_flow_kg_hr=240.0)
    assert rep_go.verdict == DispatchVerdict.GO
    assert rep_go.limiting_factor == LimitingFactor.NONE
    assert rep_go.is_faa_legal is True

    # Case 2: 100 kg remaining (25 min) -> Meets FAA legal, but below company 30-min -> CAUTION
    rep_caution = evaluate_fuel_reserves(remaining_fuel_kg=100.0, cruise_fuel_flow_kg_hr=240.0)
    assert rep_caution.verdict == DispatchVerdict.CAUTION
    assert rep_caution.limiting_factor == LimitingFactor.NONE
    assert rep_caution.is_faa_legal is True

    # Case 3: 60 kg remaining (15 min) -> Below mandatory 20 min -> NO-GO
    rep_nogo = evaluate_fuel_reserves(remaining_fuel_kg=60.0, cruise_fuel_flow_kg_hr=240.0)
    assert rep_nogo.verdict == DispatchVerdict.NO_GO
    assert rep_nogo.limiting_factor == LimitingFactor.FAR_135_209_VFR_RESERVE_VIOLATION
    assert rep_nogo.is_faa_legal is False
    assert rep_nogo.reserve_margin_kg < 0.0


def test_far_135_609_citation_alignment():
    rep = evaluate_far_135_609_compliance(
        observed_ceiling_ft=600.0,
        observed_vis_sm=4.0,
        is_day=True,
        is_mountainous=True,
        is_local=False,
        nvg_or_htaws_equipped=True,
    )
    assert rep.is_compliant is False
    assert rep.limiting_factor == LimitingFactor.FAR_135_609_CEILING_BELOW_MINIMUMS
    assert "14 CFR § 135.609 Table 1" in rep.legal_rule_applied
    assert "14 CFR § 135.609 Table 1" in rep.explanation

    # Verify legacy shim re-exports still resolve cleanly
    assert get_far_135_615_minimums is get_far_135_609_minimums
    assert evaluate_far_135_615_compliance is evaluate_far_135_609_compliance
