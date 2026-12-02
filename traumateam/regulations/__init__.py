"""TraumaTeam Regulations Package."""

from traumateam.regulations.far135_609 import (
    get_far_135_609_minimums,
    evaluate_far_135_609_compliance,
    WeatherComplianceReport,
    WeatherMinimumRule,
)
from traumateam.regulations.far135_615 import (
    get_far_135_615_minimums,
    evaluate_far_135_615_compliance,
)
from traumateam.regulations.fuel_reserves import (
    evaluate_fuel_reserves,
    FuelReserveReport,
)

__all__ = [
    "get_far_135_609_minimums",
    "evaluate_far_135_609_compliance",
    "get_far_135_615_minimums",
    "evaluate_far_135_615_compliance",
    "WeatherComplianceReport",
    "WeatherMinimumRule",
    "evaluate_fuel_reserves",
    "FuelReserveReport",
]
