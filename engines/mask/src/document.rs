//! Synthetic identity documents and download redaction (§6.3).

use crate::commonv1::MappingEntry;
use crate::detect::Pipeline;
use crate::mapping::{self, Direction};
use crate::maskv1::{DetectorOptions, KeyMaterial};
use crate::maskv1::{DocumentKind, Persona};
use crate::tokenize::{self, TokenizeOut};

#[derive(Debug)]
pub struct SyntheticDoc {
    pub bytes: Vec<u8>,
    pub mime_type: String,
    pub filename: String,
}

/// Render a synthetic passport/ID with surrogate data and a valid TD3 MRZ.
/// `real_document` is used only for page dimensions when it is a PNG.
pub fn generate_synthetic(
    kind: DocumentKind,
    persona: &Persona,
    real_document: &[u8],
    real_mime: &str,
) -> SyntheticDoc {
    let f = persona.fields.clone().unwrap_or_default();
    let (w, h) = dimensions(real_document, real_mime).unwrap_or((512, 360));
    let names = mrz_names(&f.full_name);
    let country = pad_alpha(&f.passport_country, 3);
    let sex = 'X';
    let bdate = yyMMdd(&f.date_of_birth);
    let exp = "351231"; // far-future fiction
    let doc = pad_alnum(&f.passport_number, 9);
    let mrz = td3_mrz(
        &country, &names.0, &names.1, &doc, &country, &bdate, sex, exp,
    );
    let title = match kind {
        DocumentKind::NationalId => "SYNTHETIC NATIONAL ID — NOT A REAL DOCUMENT",
        DocumentKind::DrivingLicence => "SYNTHETIC DRIVING LICENCE — NOT A REAL DOCUMENT",
        _ => "SYNTHETIC PASSPORT — NOT A REAL DOCUMENT",
    };
    let lines = vec![
        title.to_string(),
        String::new(),
        format!("Name: {}", f.full_name),
        format!("Nationality: {}", f.nationality),
        format!("Date of birth: {}", f.date_of_birth),
        format!("Document: {}", f.passport_number),
        format!("Issuing state: {}", f.passport_country),
        String::new(),
        mrz.0.clone(),
        mrz.1.clone(),
        String::new(),
        format!("(layout {}x{} from source mime {real_mime})", w, h),
    ];
    let pdf = simple_pdf(&lines);
    let filename = match kind {
        DocumentKind::NationalId => format!("id_{}.pdf", slug(&f.family_name)),
        DocumentKind::DrivingLicence => format!("licence_{}.pdf", slug(&f.family_name)),
        _ => format!("passport_{}.pdf", slug(&f.family_name)),
    };
    SyntheticDoc {
        bytes: pdf,
        mime_type: "application/pdf".into(),
        filename,
    }
}

pub struct RedactOut {
    pub bytes: Vec<u8>,
    pub mime_type: String,
    pub new_entries: Vec<MappingEntry>,
    pub detector_mode: crate::types::DetectorMode,
    pub degraded: bool,
}

/// Agent-facing download: text-layer substitution. Images are replaced
/// with a placeholder (degraded).
pub fn redact(
    pipeline: &Pipeline,
    document: &[u8],
    mime: &str,
    mappings: &[MappingEntry],
    keys: &KeyMaterial,
    opts: &DetectorOptions,
) -> Result<RedactOut, crate::detect::DetectError> {
    if mime.starts_with("image/") || looks_png(document) || looks_jpeg(document) {
        return Ok(RedactOut {
            bytes: placeholder_png("redacted"),
            mime_type: "image/png".into(),
            new_entries: vec![],
            detector_mode: crate::types::DetectorMode::DeterministicOnlyRequested,
            degraded: true,
        });
    }
    let text = if looks_pdf(document) {
        extract_pdf_strings(document)
    } else {
        String::from_utf8_lossy(document).into_owned()
    };
    let TokenizeOut {
        masked_text,
        new_entries,
        detector_mode,
        ..
    } = tokenize::tokenize(pipeline, &text, None, opts, keys, mappings, &[])?;
    let mut all = mappings.to_vec();
    all.extend(new_entries.iter().cloned());
    if looks_pdf(document) {
        let (replaced, _) = mapping::replace(
            &String::from_utf8_lossy(document),
            &all,
            Direction::Tokenize,
        );
        // If substitution changed lengths, rebuild a clean PDF from the masked text.
        if replaced.len() == document.len() {
            return Ok(RedactOut {
                bytes: replaced.into_bytes(),
                mime_type: "application/pdf".into(),
                new_entries,
                detector_mode,
                degraded: false,
            });
        }
        return Ok(RedactOut {
            bytes: simple_pdf(
                &masked_text
                    .lines()
                    .map(|s| s.to_string())
                    .collect::<Vec<_>>(),
            ),
            mime_type: "application/pdf".into(),
            new_entries,
            detector_mode,
            degraded: false,
        });
    }
    Ok(RedactOut {
        bytes: masked_text.into_bytes(),
        mime_type: if mime.is_empty() {
            "text/plain".into()
        } else {
            mime.into()
        },
        new_entries,
        detector_mode,
        degraded: false,
    })
}

fn looks_pdf(b: &[u8]) -> bool {
    b.starts_with(b"%PDF")
}
fn looks_png(b: &[u8]) -> bool {
    b.starts_with(&[0x89, b'P', b'N', b'G'])
}
fn looks_jpeg(b: &[u8]) -> bool {
    b.starts_with(&[0xff, 0xd8])
}

fn dimensions(b: &[u8], mime: &str) -> Option<(u32, u32)> {
    if mime.contains("png") || looks_png(b) {
        let mut dec = png::Decoder::new(std::io::Cursor::new(b));
        dec.set_transformations(png::Transformations::IDENTITY);
        let reader = dec.read_info().ok()?;
        let info = reader.info();
        return Some((info.width, info.height));
    }
    None
}

fn extract_pdf_strings(b: &[u8]) -> String {
    // Pull `(...)` Tj text operators out of uncompressed streams.
    let s = String::from_utf8_lossy(b);
    let mut out = String::new();
    let mut i = 0;
    let bytes = s.as_bytes();
    while i < bytes.len() {
        if bytes[i] == b'(' {
            i += 1;
            let start = i;
            while i < bytes.len() && bytes[i] != b')' {
                if bytes[i] == b'\\' {
                    i += 1;
                }
                i += 1;
            }
            if !out.is_empty() {
                out.push('\n');
            }
            out.push_str(&s[start..i.min(s.len())]);
        }
        i += 1;
    }
    if out.is_empty() {
        s.into_owned()
    } else {
        out
    }
}

fn simple_pdf(lines: &[String]) -> Vec<u8> {
    let mut content = String::from("BT\n/F1 11 Tf\n13 TL\n40 740 Td\n");
    for (i, l) in lines.iter().enumerate() {
        if i > 0 {
            content.push_str("T*\n");
        }
        content.push_str(&format!("({}) Tj\n", escape_pdf(l)));
    }
    content.push_str("ET\n");
    let objects = [
        "<< /Type /Catalog /Pages 2 0 R >>".to_string(),
        "<< /Type /Pages /Kids [3 0 R] /Count 1 >>".to_string(),
        "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>"
            .to_string(),
        "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>".to_string(),
        format!("<< /Length {} >>\nstream\n{}endstream", content.len(), content),
    ];
    let mut out: Vec<u8> = b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n".to_vec();
    let mut offsets = vec![0usize; objects.len() + 1];
    for (i, obj) in objects.iter().enumerate() {
        offsets[i + 1] = out.len();
        out.extend(format!("{} 0 obj\n{}\nendobj\n", i + 1, obj).into_bytes());
    }
    let xref = out.len();
    out.extend(format!("xref\n0 {}\n", objects.len() + 1).into_bytes());
    out.extend(b"0000000000 65535 f \n");
    for i in 1..=objects.len() {
        out.extend(format!("{:010} 00000 n \n", offsets[i]).into_bytes());
    }
    out.extend(
        format!(
            "trailer\n<< /Size {} /Root 1 0 R >>\nstartxref\n{}\n%%EOF\n",
            objects.len() + 1,
            xref
        )
        .into_bytes(),
    );
    out
}

fn escape_pdf(s: &str) -> String {
    s.replace('\\', "\\\\")
        .replace('(', "\\(")
        .replace(')', "\\)")
        .replace('\n', "")
        .replace('\r', "")
}

fn placeholder_png(label: &str) -> Vec<u8> {
    let _ = label;
    let mut buf = Vec::new();
    {
        let mut enc = png::Encoder::new(&mut buf, 8, 8);
        enc.set_color(png::ColorType::Grayscale);
        enc.set_depth(png::BitDepth::Eight);
        let mut w = enc.write_header().expect("png header");
        w.write_image_data(&[0xC0u8; 64]).expect("png data");
    }
    buf
}

fn mrz_names(full: &str) -> (String, String) {
    let parts: Vec<&str> = full.split_whitespace().collect();
    if parts.is_empty() {
        return ("X".into(), "X".into());
    }
    let family = parts[parts.len() - 1].to_ascii_uppercase();
    let given = parts[..parts.len() - 1].join("<").to_ascii_uppercase();
    (family, if given.is_empty() { "X".into() } else { given })
}

fn pad_alpha(s: &str, n: usize) -> String {
    let mut t: String = s
        .chars()
        .filter(|c| c.is_ascii_alphabetic())
        .flat_map(|c| c.to_uppercase())
        .collect();
    t.truncate(n);
    while t.len() < n {
        t.push('<');
    }
    t
}

fn pad_alnum(s: &str, n: usize) -> String {
    let mut t: String = s
        .chars()
        .filter(|c| c.is_ascii_alphanumeric())
        .flat_map(|c| c.to_uppercase())
        .collect();
    t.truncate(n);
    while t.len() < n {
        t.push('<');
    }
    t
}

#[allow(non_snake_case)]
fn yyMMdd(iso: &str) -> String {
    let Some(c) = crate::normalize::parse_date_loose(iso) else {
        return "000000".into();
    };
    format!("{}{}{}", &c[2..4], &c[5..7], &c[8..10])
}

fn td3_mrz(
    iss: &str,
    family: &str,
    given: &str,
    doc: &str,
    nat: &str,
    birth: &str,
    sex: char,
    exp: &str,
) -> (String, String) {
    let mut l1 = format!("P<{iss}{family}<<{given}");
    l1.retain(|c| c.is_ascii_uppercase() || c == '<' || c.is_ascii_digit());
    l1.truncate(44);
    while l1.len() < 44 {
        l1.push('<');
    }
    let doc_cd = mrz_check(doc);
    let birth_cd = mrz_check(birth);
    let exp_cd = mrz_check(exp);
    let opt = "<".repeat(14);
    let opt_cd = mrz_check(&opt);
    let mut l2 = format!("{doc}{doc_cd}{nat}{birth}{birth_cd}{sex}{exp}{exp_cd}{opt}{opt_cd}");
    let composite = format!("{doc}{doc_cd}{birth}{birth_cd}{exp}{exp_cd}{opt}{opt_cd}");
    let comp_cd = mrz_check(&composite);
    l2.push(comp_cd);
    l2.truncate(44);
    (l1, l2)
}

fn mrz_check(data: &str) -> char {
    const W: [u32; 3] = [7, 3, 1];
    let mut sum = 0u32;
    for (i, c) in data.chars().enumerate() {
        let v = match c {
            '0'..='9' => c as u32 - '0' as u32,
            'A'..='Z' => c as u32 - 'A' as u32 + 10,
            _ => 0,
        };
        sum += v * W[i % 3];
    }
    char::from(b'0' + (sum % 10) as u8)
}

fn slug(s: &str) -> String {
    let t: String = s
        .chars()
        .filter(|c| c.is_ascii_alphanumeric())
        .flat_map(|c| c.to_lowercase())
        .collect();
    if t.is_empty() {
        "x".into()
    } else {
        t
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::maskv1::IdentityFields;

    #[test]
    fn passport_pdf_has_mrz_and_header() {
        let p = Persona {
            fields: Some(IdentityFields {
                full_name: "Dana Cohen".into(),
                family_name: "Cohen".into(),
                given_name: "Dana".into(),
                date_of_birth: "1985-06-02".into(),
                passport_number: "Z11223344".into(),
                passport_country: "US".into(),
                nationality: "US".into(),
                ..Default::default()
            }),
            ..Default::default()
        };
        let doc = generate_synthetic(DocumentKind::Passport, &p, &[], "");
        assert!(doc.bytes.starts_with(b"%PDF-1.4"));
        let s = String::from_utf8_lossy(&doc.bytes);
        assert!(s.contains("Dana Cohen"));
        assert!(s.contains("P<US"));
        assert!(s.contains("Z11223344"));
        assert!(doc.filename.contains("cohen"));
    }

    #[test]
    fn mrz_check_digit_known() {
        // ICAO example fragment: document L898902C3 → check 6
        assert_eq!(mrz_check("L898902C3"), '6');
    }
}
