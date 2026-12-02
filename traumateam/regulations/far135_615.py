"""Deprecated compatibility shim for 14 CFR § 135.609 VFR Flight Minimums.

14 CFR § 135.609 Table 1 governs VFR ceiling & visibility minimums, while
§ 135.615 governs VFR flight planning and obstacle clearance. New code MUST
import from `traumateam.regulations.far135_609` directly.
"""

from __future__ import annotations

from traumateam.regulations.far135_609 import (
    WeatherComplianceReport,
    WeatherMinimumRule,
    evaluate_far_135_609_compliance,
    get_far_135_609_minimums,
)

get_far_135_615_minimums = get_far_135_609_minimums
evaluate_far_135_615_compliance = evaluate_far_135_609_compliance

__all__ = [
    "WeatherMinimumRule",
    "WeatherComplianceReport",
    "get_far_135_609_minimums",
    "evaluate_far_135_609_compliance",
    "get_far_135_615_minimums",
    "evaluate_far_135_615_compliance",
]
