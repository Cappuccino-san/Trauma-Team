"""OEM Rotorcraft Flight Manual (RFM) Airframe Datasets."""

from traumateam.performance.airframes.h145 import get_h145_rfm_spec
from traumateam.performance.airframes.bell429 import get_bell429_rfm_spec
from traumateam.performance.airframes.ec135p2plus import (
    get_ec135p2plus_rfm_spec,
    EC135_P2PLUS_STD_USABLE_FUEL_GAL,
    EC135_P2PLUS_STD_USABLE_FUEL_KG,
    EC135_P2PLUS_AUX_USABLE_FUEL_GAL,
    EC135_P2PLUS_AUX_USABLE_FUEL_KG,
)

__all__ = [
    "get_h145_rfm_spec",
    "get_bell429_rfm_spec",
    "get_ec135p2plus_rfm_spec",
    "EC135_P2PLUS_STD_USABLE_FUEL_GAL",
    "EC135_P2PLUS_STD_USABLE_FUEL_KG",
    "EC135_P2PLUS_AUX_USABLE_FUEL_GAL",
    "EC135_P2PLUS_AUX_USABLE_FUEL_KG",
]
