//! Stage 2: deterministic detectors. Everything found here is PII with
//! probability 1 (spec §6.1). Regex proposes, a validator confirms.

use super::Span;
use crate::normalize::{digits_only, parse_date_loose};
use crate::types::{DetectionStage, PiiType};
use regex::Regex;
use std::sync::LazyLock;

macro_rules! re {
    ($name:ident, $s:expr) => {
        static $name: LazyLock<Regex> = LazyLock::new(|| Regex::new($s).expect("valid regex"));
    };
}

re!(EMAIL, r"[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}");
// Digit groups separated by spaces/dashes/dots: candidate card numbers.
re!(CARDISH, r"\b(?:\d[ \-.]?){12,18}\d\b");
re!(
    PHONE,
    r"(?:\+\d{1,3}[\s.\-]?)?(?:\(\d{2,4}\)[\s.\-]?|\d{2,4}[\s.\-])\d{3,4}[\s.\-]?\d{3,4}\b|\+\d{7,15}\b"
);
re!(
    IBAN,
    r"\b[A-Z]{2}\d{2}(?:[ ]?[A-Z0-9]{4}){2,7}(?:[ ]?[A-Z0-9]{1,4})?\b"
);
re!(SSN, r"\b\d{3}-\d{2}-\d{4}\b");
re!(UK_NIN, r"\b[A-CEGHJ-PR-TW-Z]{2}\d{6}[A-D]\b");
re!(AADHAAR, r"\b[2-9]\d{3}[ \-]?\d{4}[ \-]?\d{4}\b");
re!(
    PASSPORT_LABELLED,
    r"(?i)\bpassport(?:\s*(?:no|number|num|#|nr))?\.?\s*[:#]?\s*([A-Z0-9]{6,9})\b"
);
re!(PASSPORT_SHAPE, r"\b[A-Z]{1,2}\d{7,8}\b");
re!(
    API_KEYS,
    r"\b(?:sk-[A-Za-z0-9_\-]{20,}|sk_(?:live|test)_[A-Za-z0-9]{16,}|AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{36}|gho_[A-Za-z0-9]{36}|xox[baprs]-[A-Za-z0-9\-]{10,}|AIza[0-9A-Za-z_\-]{35})\b"
);
re!(
    SECRET_LABELLED,
    r"(?i)\b(?:api[_ \-]?key|secret[_ \-]?key|access[_ \-]?token|bearer)\b\s*[:=]?\s*([A-Za-z0-9_\-./+=]{16,})"
);
re!(
    PASSWORD_LABELLED,
    r"(?i)\b(?:password|passwd|pwd|passcode)\b\s*(?:is|was)?\s*[:=]?\s*(\S{4,})"
);
re!(
    DOB_LABELLED,
    r"(?i)\b(?:dob|d\.o\.b\.|date of birth|birth ?date|birthday|born(?: on)?)\b\s*[:#]?\s*([0-9]{1,4}[./\-][0-9]{1,2}[./\-][0-9]{1,4}|[0-9]{1,2}\s+[A-Za-z]{3,9}\.?,?\s+[0-9]{4}|[A-Za-z]{3,9}\.?\s+[0-9]{1,2},?\s+[0-9]{4}|[0-9]{2}[A-Za-z]{3}[0-9]{2,4}|[0-9]{8})"
);
re!(
    CVV_LABELLED,
    r"(?i)\b(?:cvv2?|cvc2?|csc|cid|security code|card verification)\b\s*(?:is|number)?\s*[:#]?\s*(\d{3,4})\b"
);
re!(
    EXPIRY_LABELLED,
    r"(?i)\b(?:exp(?:iry|ires|iration)?(?:\s*date)?)\b\.?\s*[:#]?\s*((?:0[1-9]|1[0-2])\s*/\s*(?:\d{2}|20\d{2}))\b"
);
re!(
    OTP_LABELLED,
    r"(?i)\b(?:otp|one[\- ]time (?:code|passcode|password)|verification code|security code|2fa code|auth(?:entication)? code)\b\s*(?:is|:)?\s*(\d{4,8})\b"
);
re!(
    PNR_LABELLED,
    r"(?i)\b(?:pnr|booking (?:reference|ref|code)|confirmation (?:number|code|no)|record locator|reservation (?:code|number))\b\s*(?:is|:|#)?\s*([A-Z0-9]{5,8})\b"
);
re!(
    LOYALTY_LABELLED,
    r"(?i)\b(?:frequent[\- ]flyer|loyalty|member(?:ship)?|miles(?:\s*&\s*more)?|skymiles|aadvantage|mileageplus)\s*(?:no|number|num|id|#)?\.?\s*[:#]?\s*([A-Z0-9]{6,14})\b"
);
re!(
    MRZ_TD3,
    r"P<[A-Z]{3}[A-Z0-9<]{39}\s*\n?\s*[A-Z0-9<]{9}\d[A-Z]{3}\d{7}[MFX<]\d{7}[A-Z0-9<]{14}\d\d"
);

/// Run every deterministic detector. Output may overlap; the caller
/// resolves overlaps.
pub fn detect(text: &str) -> Vec<Span> {
    let mut out = Vec::new();
    let mut push = |s: usize, e: usize, ty: PiiType| {
        out.push(Span {
            start: s,
            end: e,
            ty,
            confidence: 1.0,
            stage: DetectionStage::Deterministic,
            rule_field: String::new(),
        })
    };

    for m in EMAIL.find_iter(text) {
        push(m.start(), m.end(), PiiType::Email);
    }
    for m in MRZ_TD3.find_iter(text) {
        push(m.start(), m.end(), PiiType::IdentityDocumentScan);
    }
    for m in API_KEYS.find_iter(text) {
        push(m.start(), m.end(), PiiType::ApiSecret);
    }
    for c in SECRET_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        push(g.start(), g.end(), PiiType::ApiSecret);
    }
    for c in PASSWORD_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        push(g.start(), g.end(), PiiType::CredentialPassword);
    }
    for m in IBAN.find_iter(text) {
        if iban_valid(m.as_str()) {
            push(m.start(), m.end(), PiiType::Iban);
        }
    }

    // Cards before phones so a 16-digit PAN is never read as two phones.
    // Even Luhn-invalid card-shaped runs reserve their range so phones
    // cannot be carved out of them.
    let mut card_ranges: Vec<(usize, usize)> = vec![];
    for m in CARDISH.find_iter(text) {
        let d = digits_only(m.as_str());
        if (13..=19).contains(&d.len()) {
            card_ranges.push((m.start(), m.end()));
            if luhn_valid(&d) && brand_plausible(&d) {
                push(m.start(), m.end(), PiiType::CardPan);
            }
        }
    }
    for c in CVV_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        push(g.start(), g.end(), PiiType::CardCvv);
    }
    for c in EXPIRY_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        push(g.start(), g.end(), PiiType::CardExpiry);
    }
    for m in SSN.find_iter(text) {
        if ssn_plausible(m.as_str()) {
            push(m.start(), m.end(), PiiType::NationalId);
        }
    }
    for m in UK_NIN.find_iter(text) {
        push(m.start(), m.end(), PiiType::NationalId);
    }
    for m in AADHAAR.find_iter(text) {
        let d = digits_only(m.as_str());
        if d.len() == 12
            && verhoeff_valid(&d)
            && !card_ranges
                .iter()
                .any(|(s, e)| m.start() < *e && *s < m.end())
        {
            push(m.start(), m.end(), PiiType::NationalId);
        }
    }
    for m in PHONE.find_iter(text) {
        let d = digits_only(m.as_str());
        let inside_card = card_ranges
            .iter()
            .any(|(s, e)| m.start() < *e && *s < m.end());
        if (10..=15).contains(&d.len())
            && !inside_card
            && !digit_adjacent(text, m.start(), m.end())
            && d.len() != 16
        {
            // 13–16 digit Luhn-invalid runs are leftover card-shaped, not phones.
            if d.len() >= 13 && !luhn_valid(&d) {
                continue;
            }
            push(m.start(), m.end(), PiiType::Phone);
        }
    }
    for c in DOB_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        if parse_date_loose(g.as_str()).is_some() {
            push(g.start(), g.end(), PiiType::DateOfBirth);
        }
    }
    for c in OTP_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        push(g.start(), g.end(), PiiType::OneTimeCode);
    }
    for c in PASSPORT_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        if g.as_str().chars().any(|c| c.is_ascii_digit()) {
            push(g.start(), g.end(), PiiType::PassportNumber);
        }
    }
    for m in PASSPORT_SHAPE.find_iter(text) {
        push(m.start(), m.end(), PiiType::PassportNumber);
    }
    for c in PNR_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        push(g.start(), g.end(), PiiType::BookingReference);
    }
    for c in LOYALTY_LABELLED.captures_iter(text) {
        let g = c.get(1).unwrap();
        if g.as_str().chars().any(|c| c.is_ascii_digit()) {
            push(g.start(), g.end(), PiiType::LoyaltyNumber);
        }
    }
    out
}

/// SSA rules: area not 000/666/9xx, group not 00, serial not 0000.
fn ssn_plausible(s: &str) -> bool {
    let p: Vec<&str> = s.split('-').collect();
    p.len() == 3
        && p[0] != "000"
        && p[0] != "666"
        && !p[0].starts_with('9')
        && p[1] != "00"
        && p[2] != "0000"
}

fn digit_adjacent(text: &str, start: usize, end: usize) -> bool {
    let before = text[..start]
        .chars()
        .next_back()
        .map(|c| c.is_ascii_digit())
        .unwrap_or(false);
    let after = text[end..]
        .chars()
        .next()
        .map(|c| c.is_ascii_digit())
        .unwrap_or(false);
    before || after
}

/// Luhn check over a digit string.
pub fn luhn_valid(digits: &str) -> bool {
    if digits.is_empty() || !digits.bytes().all(|b| b.is_ascii_digit()) {
        return false;
    }
    let mut sum = 0u32;
    let mut alt = false;
    for b in digits.bytes().rev() {
        let mut d = (b - b'0') as u32;
        if alt {
            d *= 2;
            if d > 9 {
                d -= 9;
            }
        }
        sum += d;
        alt = !alt;
    }
    sum % 10 == 0
}

/// Issuer prefix sanity: real brand IINs, plus the `999` prefix reserved
/// for Clara canaries (ADR 0017) so the pipeline is testable end to end.
pub fn brand_plausible(d: &str) -> bool {
    let p2: u32 = d[..2].parse().unwrap_or(0);
    let p4: u32 = d[..4.min(d.len())].parse().unwrap_or(0);
    d.starts_with('4')
        || (51..=55).contains(&p2)
        || (2221..=2720).contains(&p4)
        || d.starts_with("34")
        || d.starts_with("37")
        || d.starts_with("6011")
        || d.starts_with("65")
        || (644..=649).contains(&d[..3].parse().unwrap_or(0))
        || (3528..=3589).contains(&p4)
        || d.starts_with("36")
        || d.starts_with("38")
        || d.starts_with("999")
}

/// IBAN mod-97 check.
pub fn iban_valid(s: &str) -> bool {
    let compact: String = s
        .chars()
        .filter(|c| c.is_alphanumeric())
        .collect::<String>()
        .to_uppercase();
    if compact.len() < 15 || compact.len() > 34 {
        return false;
    }
    let rearranged = format!("{}{}", &compact[4..], &compact[..4]);
    let mut rem: u32 = 0;
    for c in rearranged.chars() {
        let v = if c.is_ascii_digit() {
            c as u32 - '0' as u32
        } else {
            c as u32 - 'A' as u32 + 10
        };
        rem = if v >= 10 {
            (rem * 100 + v) % 97
        } else {
            (rem * 10 + v) % 97
        };
    }
    rem == 1
}

/// Verhoeff check digit (Aadhaar).
pub fn verhoeff_valid(digits: &str) -> bool {
    const D: [[u8; 10]; 10] = [
        [0, 1, 2, 3, 4, 5, 6, 7, 8, 9],
        [1, 2, 3, 4, 0, 6, 7, 8, 9, 5],
        [2, 3, 4, 0, 1, 7, 8, 9, 5, 6],
        [3, 4, 0, 1, 2, 8, 9, 5, 6, 7],
        [4, 0, 1, 2, 3, 9, 5, 6, 7, 8],
        [5, 9, 8, 7, 6, 0, 4, 3, 2, 1],
        [6, 5, 9, 8, 7, 1, 0, 4, 3, 2],
        [7, 6, 5, 9, 8, 2, 1, 0, 4, 3],
        [8, 7, 6, 5, 9, 3, 2, 1, 0, 4],
        [9, 8, 7, 6, 5, 4, 3, 2, 1, 0],
    ];
    const P: [[u8; 10]; 8] = [
        [0, 1, 2, 3, 4, 5, 6, 7, 8, 9],
        [1, 5, 7, 6, 2, 8, 3, 0, 9, 4],
        [5, 8, 0, 3, 7, 9, 6, 1, 4, 2],
        [8, 9, 1, 6, 0, 4, 3, 5, 2, 7],
        [9, 4, 5, 3, 1, 2, 6, 8, 7, 0],
        [4, 2, 8, 6, 5, 7, 3, 9, 0, 1],
        [2, 7, 9, 3, 8, 0, 6, 4, 1, 5],
        [7, 0, 4, 6, 9, 1, 3, 2, 5, 8],
    ];
    let mut c = 0u8;
    for (i, b) in digits.bytes().rev().enumerate() {
        c = D[c as usize][P[i % 8][(b - b'0') as usize] as usize];
    }
    c == 0
}

/// Verhoeff check digit for a digit string (used by tests and the
/// synthetic-ID generator).
pub fn verhoeff_check_digit(digits: &str) -> u8 {
    const D: [[u8; 10]; 10] = [
        [0, 1, 2, 3, 4, 5, 6, 7, 8, 9],
        [1, 2, 3, 4, 0, 6, 7, 8, 9, 5],
        [2, 3, 4, 0, 1, 7, 8, 9, 5, 6],
        [3, 4, 0, 1, 2, 8, 9, 5, 6, 7],
        [4, 0, 1, 2, 3, 9, 5, 6, 7, 8],
        [5, 9, 8, 7, 6, 0, 4, 3, 2, 1],
        [6, 5, 9, 8, 7, 1, 0, 4, 3, 2],
        [7, 6, 5, 9, 8, 2, 1, 0, 4, 3],
        [8, 7, 6, 5, 9, 3, 2, 1, 0, 4],
        [9, 8, 7, 6, 5, 4, 3, 2, 1, 0],
    ];
    const P: [[u8; 10]; 8] = [
        [0, 1, 2, 3, 4, 5, 6, 7, 8, 9],
        [1, 5, 7, 6, 2, 8, 3, 0, 9, 4],
        [5, 8, 0, 3, 7, 9, 6, 1, 4, 2],
        [8, 9, 1, 6, 0, 4, 3, 5, 2, 7],
        [9, 4, 5, 3, 1, 2, 6, 8, 7, 0],
        [4, 2, 8, 6, 5, 7, 3, 9, 0, 1],
        [2, 7, 9, 3, 8, 0, 6, 4, 1, 5],
        [7, 0, 4, 6, 9, 1, 3, 2, 5, 8],
    ];
    const INV: [u8; 10] = [0, 4, 3, 2, 1, 5, 6, 7, 8, 9];
    let mut c = 0u8;
    for (i, b) in digits.bytes().rev().enumerate() {
        c = D[c as usize][P[(i + 1) % 8][(b - b'0') as usize] as usize];
    }
    INV[c as usize]
}

#[cfg(test)]
mod tests {
    use super::*;

    fn types_in(text: &str) -> Vec<(String, PiiType)> {
        super::super::resolve_overlaps(detect(text))
            .into_iter()
            .map(|s| (s.text(text).to_string(), s.ty))
            .collect()
    }

    #[test]
    fn emails_phones_cards() {
        let t = types_in("Contact alice.chen@example.com or +1 (212) 555-0147; card 4539 5787 6362 1486 exp 12/30 cvv 123");
        assert!(t.contains(&("alice.chen@example.com".into(), PiiType::Email)));
        assert!(t.contains(&("+1 (212) 555-0147".into(), PiiType::Phone)));
        assert!(t.contains(&("4539 5787 6362 1486".into(), PiiType::CardPan)));
        assert!(t.contains(&("12/30".into(), PiiType::CardExpiry)));
        assert!(t.contains(&("123".into(), PiiType::CardCvv)));
    }

    #[test]
    fn card_is_not_two_phones_and_non_luhn_is_ignored() {
        let t = types_in("4539 8721 0045 1183 is not a card");
        assert!(!t.iter().any(|(_, ty)| *ty == PiiType::CardPan), "{t:?}");
        // A 16-digit run must not be split into phone-sized groups.
        assert!(!t.iter().any(|(_, ty)| *ty == PiiType::Phone), "{t:?}");
    }

    #[test]
    fn canary_prefix_pan_detected() {
        let t = types_in("pan 9990123456789018");
        assert!(t.iter().any(|(_, ty)| *ty == PiiType::CardPan), "{t:?}");
    }

    #[test]
    fn labelled_fields() {
        let t = types_in("DOB: 03/14/1987. Passport No. X91827364. password: hunter22! PNR: XK9P2Q. Your verification code is 482913.");
        assert!(t.contains(&("03/14/1987".into(), PiiType::DateOfBirth)));
        assert!(t.contains(&("X91827364".into(), PiiType::PassportNumber)));
        assert!(t.contains(&("hunter22!".into(), PiiType::CredentialPassword)));
        assert!(t.contains(&("XK9P2Q".into(), PiiType::BookingReference)));
        assert!(t.contains(&("482913".into(), PiiType::OneTimeCode)));
    }

    #[test]
    fn travel_dates_are_not_dob() {
        let t = types_in("Depart 2026-11-02, return 2026-11-09.");
        assert!(!t.iter().any(|(_, ty)| *ty == PiiType::DateOfBirth));
    }

    #[test]
    fn ids_and_secrets() {
        let t = types_in("SSN 123-45-6789, NIN AB123456C, IBAN GB82 WEST 1234 5698 7654 32, key sk-abcdefghijklmnopqrstuvwxyz0123");
        assert!(t.contains(&("123-45-6789".into(), PiiType::NationalId)));
        assert!(t.contains(&("AB123456C".into(), PiiType::NationalId)));
        assert!(t.contains(&("GB82 WEST 1234 5698 7654 32".into(), PiiType::Iban)));
        assert!(t
            .iter()
            .any(|(s, ty)| s.starts_with("sk-") && *ty == PiiType::ApiSecret));
    }

    #[test]
    fn mrz_block() {
        let mrz = "P<UTOERIKSSON<<ANNA<MARIA<<<<<<<<<<<<<<<<<<<\nL898902C36UTO7408122F1204159ZE184226B<<<<<10";
        let t = types_in(mrz);
        assert!(t.iter().any(|(_, ty)| *ty == PiiType::IdentityDocumentScan));
    }

    #[test]
    fn validators() {
        assert!(luhn_valid("4539578763621486"));
        assert!(!luhn_valid("4539578763621487"));
        assert!(iban_valid("GB82 WEST 1234 5698 7654 32"));
        assert!(!iban_valid("GB82 WEST 1234 5698 7654 33"));
        let body = "23674126903";
        let full = format!("{body}{}", verhoeff_check_digit(body));
        assert!(verhoeff_valid(&full));
        let bad = format!("{body}{}", (verhoeff_check_digit(body) + 1) % 10);
        assert!(!verhoeff_valid(&bad));
        let t = types_in(&format!(
            "Aadhaar {} {} {}",
            &full[..4],
            &full[4..8],
            &full[8..]
        ));
        assert!(t.iter().any(|(_, ty)| *ty == PiiType::NationalId), "{t:?}");
    }
}
