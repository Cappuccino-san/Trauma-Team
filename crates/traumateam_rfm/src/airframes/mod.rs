//! Certified OEM Rotorcraft Flight Manual (RFM) Airframe Datasets.

pub mod bell429;
pub mod ec135p2plus;
pub mod h145;

pub use bell429::get_bell429_rfm_spec;
pub use ec135p2plus::{
    get_ec135p2plus_rfm_spec, EC135_P2PLUS_AUX_USABLE_FUEL_GAL, EC135_P2PLUS_AUX_USABLE_FUEL_KG,
    EC135_P2PLUS_STD_USABLE_FUEL_GAL, EC135_P2PLUS_STD_USABLE_FUEL_KG,
};
pub use h145::get_h145_rfm_spec;
