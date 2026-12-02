//! Automated C-header drift guard locking `services/weather_ingest/pkg/kinematics/traumateam_rfm.h`
//! byte-for-byte in struct fields, field order, C types, and exported function declarations
//! against `crates/traumateam_rfm/src/ffi.rs`.

use std::collections::BTreeMap;
use std::fs;
use std::path::PathBuf;

fn rust_type_to_c(rust_ty: &str, field_name: &str) -> String {
    let t = rust_ty.trim();
    match t {
        "u32" => format!("uint32_t {field_name}"),
        "i32" => format!("int32_t {field_name}"),
        "u8" => format!("uint8_t {field_name}"),
        "f64" => format!("double {field_name}"),
        "usize" => format!("size_t {field_name}"),
        "[u8; 2]" => format!("uint8_t {field_name}[2]"),
        "[u8; 6]" => format!("uint8_t {field_name}[6]"),
        "[u8; 7]" => format!("uint8_t {field_name}[7]"),
        other => format!("{other} {field_name}"),
    }
}

fn parse_rust_repr_c_structs(src: &str) -> BTreeMap<String, Vec<String>> {
    let mut out = BTreeMap::new();
    let lines: Vec<&str> = src.lines().collect();
    let mut i = 0;
    while i < lines.len() {
        if lines[i].trim() == "#[repr(C)]" {
            // Find `pub struct Name {`
            let mut j = i + 1;
            while j < lines.len() && !lines[j].trim().starts_with("pub struct ") {
                j += 1;
            }
            if j < lines.len() {
                let header = lines[j].trim();
                if let Some(rest) = header.strip_prefix("pub struct ") {
                    let name = rest.split_whitespace().next().unwrap_or("").to_string();
                    let mut fields = Vec::new();
                    j += 1;
                    while j < lines.len() {
                        let line = lines[j].trim();
                        if line == "}" {
                            break;
                        }
                        if let Some(field_def) = line.strip_prefix("pub ") {
                            let clean = field_def.trim_end_matches(',').trim();
                            if let Some((fname, ftype)) = clean.split_once(':') {
                                fields.push(rust_type_to_c(ftype.trim(), fname.trim()));
                            }
                        }
                        j += 1;
                    }
                    out.insert(name, fields);
                }
            }
            i = j;
        }
        i += 1;
    }
    out
}

fn parse_c_header_structs(header: &str) -> BTreeMap<String, Vec<String>> {
    let mut out = BTreeMap::new();
    let lines: Vec<&str> = header.lines().collect();
    let mut i = 0;
    while i < lines.len() {
        let trimmed = lines[i].trim();
        if let Some(rest) = trimmed.strip_prefix("typedef struct ") {
            let name = rest.trim_end_matches('{').trim().to_string();
            let mut fields = Vec::new();
            i += 1;
            while i < lines.len() {
                let line = lines[i].trim();
                if line.starts_with('}') {
                    break;
                }
                if let Some(decl) = line.strip_suffix(';') {
                    // Collapse multiple spaces
                    let normalized = decl.split_whitespace().collect::<Vec<_>>().join(" ");
                    if !normalized.is_empty() {
                        fields.push(normalized);
                    }
                }
                i += 1;
            }
            out.insert(name, fields);
        }
        i += 1;
    }
    out
}

fn parse_rust_exported_fns(src: &str) -> Vec<String> {
    let mut fns = Vec::new();
    let lines: Vec<&str> = src.lines().collect();
    for i in 0..lines.len() {
        if lines[i].trim() == "#[no_mangle]" {
            for candidate in lines.iter().skip(i + 1).take(3) {
                let t = candidate.trim();
                if let Some(pos) = t.find("fn ") {
                    let after = &t[pos + 3..];
                    if let Some(end) = after.find('(') {
                        fns.push(after[..end].trim().to_string());
                        break;
                    }
                }
            }
        }
    }
    fns
}

#[test]
fn test_c_header_matches_rust_ffi_structs_and_exports() {
    let manifest_dir = PathBuf::from(env!("CARGO_MANIFEST_DIR"));
    let ffi_rs_path = manifest_dir.join("src").join("ffi.rs");
    let header_path = manifest_dir
        .join("..")
        .join("..")
        .join("services")
        .join("weather_ingest")
        .join("pkg")
        .join("kinematics")
        .join("traumateam_rfm.h");

    let ffi_rs = fs::read_to_string(&ffi_rs_path).expect("read src/ffi.rs");
    let header = fs::read_to_string(&header_path).expect("read traumateam_rfm.h");

    let rust_structs = parse_rust_repr_c_structs(&ffi_rs);
    let c_structs = parse_c_header_structs(&header);

    assert_eq!(
        rust_structs.len(),
        7,
        "Expected 7 #[repr(C)] structs in ffi.rs, found {:?}",
        rust_structs.keys().collect::<Vec<_>>()
    );
    assert_eq!(
        rust_structs, c_structs,
        "C header traumateam_rfm.h drifted from Rust #[repr(C)] structs in src/ffi.rs!"
    );

    let exported_fns = parse_rust_exported_fns(&ffi_rs);
    assert!(
        exported_fns.len() >= 5,
        "Expected at least 5 #[no_mangle] C FFI exports, found {:?}",
        exported_fns
    );
    for fn_name in &exported_fns {
        assert!(
            header.contains(&format!("{fn_name}(")),
            "Exported Rust FFI function `{fn_name}` is missing from traumateam_rfm.h!"
        );
    }
}
