//! Golden-file tests shared with Go (`testdata/golden/`).

#[cfg(test)]
mod tests {
    use crate::normalize::{normalize_v1, NORMALIZATION_VERSION};
    use crate::rng::hmac;
    use crate::types::PiiType;
    use crate::variants;
    use serde::Deserialize;
    use std::fs;

    fn repo_testdata(name: &str) -> String {
        format!(
            "{}/../../testdata/golden/{name}",
            env!("CARGO_MANIFEST_DIR")
        )
    }

    #[derive(Deserialize)]
    struct DlpFile {
        key: String,
        cases: Vec<DlpCase>,
    }
    #[derive(Deserialize)]
    struct DlpCase {
        name: String,
        input: String,
        normalized: String,
        digest_hex: String,
    }

    #[test]
    fn dlp_golden() {
        let raw = fs::read_to_string(repo_testdata("dlp.json")).unwrap();
        let g: DlpFile = serde_json::from_str(&raw).unwrap();
        assert_eq!(NORMALIZATION_VERSION, 1);
        let key = g.key.as_bytes();
        for c in g.cases {
            let n = normalize_v1(&c.input);
            assert_eq!(n, c.normalized, "{}", c.name);
            let d = hex::encode(hmac(key, &[n.as_bytes()]));
            assert_eq!(d, c.digest_hex, "{}", c.name);
        }
    }

    #[derive(Deserialize)]
    struct CanaryFile {
        canaries: Vec<Canary>,
    }
    #[derive(Deserialize)]
    struct Canary {
        id: String,
        #[serde(rename = "type")]
        ty: String,
        value: String,
        #[serde(default)]
        parts: std::collections::HashMap<String, String>,
    }
    #[derive(Deserialize)]
    struct VariantFile {
        cases: Vec<VariantCase>,
    }
    #[derive(Deserialize)]
    struct VariantCase {
        id: String,
        variants: Vec<String>,
    }

    #[test]
    fn rust_expand_covers_go_canary_variants() {
        let canaries: CanaryFile = serde_json::from_str(
            &fs::read_to_string(format!(
                "{}/../../testdata/canaries.json",
                env!("CARGO_MANIFEST_DIR")
            ))
            .unwrap(),
        )
        .unwrap();
        let golden: VariantFile =
            serde_json::from_str(&fs::read_to_string(repo_testdata("variants.json")).unwrap())
                .unwrap();
        for c in canaries.canaries {
            let ty = PiiType::from_label(&c.ty).expect(&c.ty);
            // For names, expand the full value (Go does the same).
            let got = variants::expand(ty, &c.value);
            let want = golden
                .cases
                .iter()
                .find(|x| x.id == c.id)
                .unwrap_or_else(|| panic!("missing golden {}", c.id));
            for v in &want.variants {
                assert!(
                    got.iter().any(|g| g.eq_ignore_ascii_case(v)),
                    "canary {} missing variant {v:?} in {got:?}",
                    c.id
                );
            }
            let _ = c.parts;
        }
    }
}
