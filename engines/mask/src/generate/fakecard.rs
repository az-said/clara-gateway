//! Luhn-valid decoy PANs with a realistic brand prefix, rejected if they
//! land on a known test BIN or a known issued BIN (ADR 0006).

use crate::detect::deterministic::luhn_valid;
use crate::rng::Prng;

/// Well-known test / documentation BINs. Persona cards must not use these
/// or a checkout / detector will treat them as test data.
const TEST_BINS: &[&str] = &[
    "400000", "400001", "400002", "401288", "411111", "424242", "400005", "400006", "555555",
    "545454", "510510", "222100", "222300", "378282", "371449", "378734", "601111", "601100",
    "305693", "385200", "353011", "356600", "620000", "999000", "999001", "999999",
];

/// A starter issued-BIN denylist (major consumer ranges). Production
/// deployments should load a fuller list via `CLARA_MASK_ISSUED_BINS`.
const ISSUED_BINS: &[&str] = &[
    "400115", "404137", "414720", "426428", "440393", "450060", "453246", "455225", "471543",
    "473702", "510805", "512230", "520082", "521729", "522222", "532995", "540805", "542418",
    "544768", "547046", "552341", "554960", "371449", "378282", "601100", "601111",
];

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct FakeCard {
    pub pan: String,
    pub expiry_month: String,
    pub expiry_year: String,
    pub cvv: String,
    pub cardholder_name: String,
    pub brand: String,
}

pub fn generate(
    rng: &mut Prng,
    cardholder: &str,
    brand_hint: &str,
    extra_deny: &[String],
) -> FakeCard {
    let brand = match brand_hint.to_ascii_lowercase().as_str() {
        "mastercard" | "mc" => "Mastercard",
        "amex" | "american express" => "Amex",
        _ => "Visa",
    };
    let prefix: &[u8] = match brand {
        "Mastercard" => b"52",
        "Amex" => b"37",
        _ => b"4",
    };
    let len = if brand == "Amex" { 15 } else { 16 };
    let cvv_len = if brand == "Amex" { 4 } else { 3 };

    let mut pan = String::new();
    for attempt in 0..64u32 {
        let _ = attempt;
        let mut digits = String::from_utf8_lossy(prefix).into_owned();
        while digits.len() < len - 1 {
            digits.push(char::from(b'0' + rng.below(10) as u8));
        }
        digits.push(char::from(b'0' + luhn_check_digit(&digits)));
        let bin = &digits[..6.min(digits.len())];
        if is_denied(bin)
            || extra_deny
                .iter()
                .any(|d| d.starts_with(bin) || digits.starts_with(d.as_str()))
        {
            continue;
        }
        if digits.starts_with("999") {
            continue;
        }
        debug_assert!(luhn_valid(&digits));
        pan = digits;
        break;
    }
    if pan.is_empty() {
        // Should be unreachable with a 64-try space; last resort is a
        // documented fiction IIN that is neither test nor in the starter issued list.
        pan = luhn_complete("400050000000001");
    }

    let month = 1 + rng.below(12);
    let year = 2030 + rng.below(6);
    FakeCard {
        pan,
        expiry_month: format!("{month:02}"),
        expiry_year: format!("{year}"),
        cvv: rng.digits(cvv_len),
        cardholder_name: cardholder.to_string(),
        brand: brand.to_string(),
    }
}

pub fn is_denied(bin6: &str) -> bool {
    let b = if bin6.len() >= 6 { &bin6[..6] } else { bin6 };
    TEST_BINS
        .iter()
        .any(|t| b.starts_with(t) || t.starts_with(b))
        || ISSUED_BINS.contains(&b)
}

fn luhn_check_digit(digits_without_check: &str) -> u8 {
    // The check digit d makes luhn_valid(digits || d) true.
    for d in 0..10u8 {
        let mut s = digits_without_check.to_string();
        s.push(char::from(b'0' + d));
        if luhn_valid(&s) {
            return d;
        }
    }
    0
}

fn luhn_complete(partial15: &str) -> String {
    let mut s = partial15[..partial15.len().min(15)].to_string();
    while s.len() < 15 {
        s.push('0');
    }
    let d = luhn_check_digit(&s);
    s.push(char::from(b'0' + d));
    s
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::rng::Prng;

    #[test]
    fn luhn_and_not_denied() {
        let mut rng = Prng::new(b"persona-key", &[b"card", b"Alice Chen"]);
        let c = generate(&mut rng, "Dana Cohen", "visa", &[]);
        assert!(luhn_valid(&c.pan), "{}", c.pan);
        assert!(!c.pan.starts_with("999"));
        assert!(!is_denied(&c.pan[..6]));
        assert_eq!(c.brand, "Visa");
        assert_eq!(c.cvv.len(), 3);
        assert_eq!(c.cardholder_name, "Dana Cohen");
    }

    #[test]
    fn deterministic() {
        let mut a = Prng::new(b"k", &[b"card", b"x"]);
        let mut b = Prng::new(b"k", &[b"card", b"x"]);
        assert_eq!(
            generate(&mut a, "N", "visa", &[]),
            generate(&mut b, "N", "visa", &[])
        );
    }
}
