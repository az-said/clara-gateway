//! Stage 3: high-recall span proposer. Recall of the whole pipeline is
//! bounded by this stage, so it over-proposes on purpose and lets the
//! classifier say no. Tested explicitly (spec §6.1).

use super::classifier::Candidate;
use crate::types::PiiType;
use regex::Regex;
use std::sync::LazyLock;

macro_rules! re {
    ($name:ident, $s:expr) => {
        static $name: LazyLock<Regex> = LazyLock::new(|| Regex::new($s).expect("valid regex"));
    };
}

// Runs of 1–4 capitalised tokens (Unicode-aware), allowing O'Neil, Mc, hyphens, and particles.
re!(
    CAP_RUN,
    r"\b\p{Lu}[\p{L}'’\-]*(?:\s+(?:\p{Lu}[\p{L}'’\-]*|de|van|von|da|di|del|la|le|bin|al))*\b"
);
// Address-shaped: number + capitalised words + street kind.
re!(
    ADDRESS,
    r"\b\d{1,5}[A-Za-z]?\s+(?:\p{Lu}[\p{L}'\-]*\s+){1,4}(?:Street|St|Avenue|Ave|Road|Rd|Lane|Ln|Drive|Dr|Court|Ct|Terrace|Ter|Boulevard|Blvd|Place|Pl|Way|Square|Sq|Crescent|Close|Hill|Park)\b\.?(?:,?\s+(?:Apt|Suite|Unit|#)\s*\w+)?"
);
// Alphanumeric identifiers with both letters and digits.
re!(ALNUM_ID, r"\b[A-Z0-9]{6,14}\b");
// Digit runs (6+ digits, separators allowed) not already deterministic.
re!(DIGIT_RUN, r"\b\d(?:[\d \-.]{4,20})\d\b");
// CJK name-length runs.
re!(CJK_RUN, r"[\p{Han}\p{Hiragana}\p{Katakana}\p{Hangul}]{2,4}");
// Full dates (any style) — candidates for DOB when the classifier sees birth context.
re!(
    DATE_ANY,
    r"\b(?:\d{1,2}[./\-]\d{1,2}[./\-]\d{2,4}|\d{4}-\d{2}-\d{2}|\d{1,2}\s+[A-Z][a-z]{2,8}\.?,?\s+\d{4}|[A-Z][a-z]{2,8}\.?\s+\d{1,2},?\s+\d{4})\b"
);

const CONTEXT_CHARS: usize = 80;

/// Propose candidates over `text`. Output is sorted by start and may
/// overlap; the pipeline drops anything overlapping a deterministic span.
pub fn propose(text: &str) -> Vec<Candidate> {
    let mut out: Vec<Candidate> = Vec::new();
    let mut add = |s: usize, e: usize, hint: Option<PiiType>| {
        if e > s {
            out.push(Candidate {
                start: s,
                end: e,
                text: text[s..e].to_string(),
                context: context(text, s, e),
                hint,
            });
        }
    };
    for m in ADDRESS.find_iter(text) {
        add(m.start(), m.end(), Some(PiiType::StreetAddress));
    }
    for m in CAP_RUN.find_iter(text) {
        let words = m.as_str().split_whitespace().count();
        if words <= 4 && !is_stop_phrase(m.as_str()) {
            add(m.start(), m.end(), Some(PiiType::PersonName));
        }
    }
    for m in ALNUM_ID.find_iter(text) {
        let s = m.as_str();
        if s.bytes().any(|b| b.is_ascii_digit()) && s.bytes().any(|b| b.is_ascii_uppercase()) {
            add(m.start(), m.end(), None);
        }
    }
    for m in DIGIT_RUN.find_iter(text) {
        add(m.start(), m.end(), None);
    }
    for m in CJK_RUN.find_iter(text) {
        add(m.start(), m.end(), Some(PiiType::PersonName));
    }
    for m in DATE_ANY.find_iter(text) {
        add(m.start(), m.end(), Some(PiiType::DateOfBirth));
    }
    out.sort_by_key(|c| (c.start, std::cmp::Reverse(c.end)));
    out
}

fn context(text: &str, s: usize, e: usize) -> String {
    let mut cs = s.saturating_sub(CONTEXT_CHARS);
    while !text.is_char_boundary(cs) {
        cs -= 1;
    }
    let mut ce = (e + CONTEXT_CHARS).min(text.len());
    while !text.is_char_boundary(ce) {
        ce += 1;
    }
    text[cs..ce].to_string()
}

/// Capitalised phrases that are never names on their own. Small on purpose:
/// the classifier owns this decision; this only trims obvious noise.
fn is_stop_phrase(s: &str) -> bool {
    const STOP: &[&str] = &[
        "I",
        "The",
        "A",
        "An",
        "And",
        "Or",
        "But",
        "If",
        "Then",
        "When",
        "Please",
        "Thanks",
        "Thank",
        "Hi",
        "Hello",
        "Dear",
        "Yes",
        "No",
        "Ok",
        "Okay",
        "Book",
        "Find",
        "Search",
        "Pay",
        "Confirm",
        "Cancel",
        "Monday",
        "Tuesday",
        "Wednesday",
        "Thursday",
        "Friday",
        "Saturday",
        "Sunday",
        "January",
        "February",
        "March",
        "April",
        "May",
        "June",
        "July",
        "August",
        "September",
        "October",
        "November",
        "December",
        "Jan",
        "Feb",
        "Mar",
        "Apr",
        "Jun",
        "Jul",
        "Aug",
        "Sep",
        "Sept",
        "Oct",
        "Nov",
        "Dec",
        "USD",
        "EUR",
        "GBP",
        "PDF",
        "URL",
        "DOB",
        "PNR",
        "OTP",
        "CVV",
        "ID",
    ];
    STOP.contains(&s)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn proposes_names_addresses_ids() {
        let text = "Book for Alice Mei Chen at 1200 Harrowgate Lane, Apt 4B. Loyalty AB12CD34. 田中太郎 too.";
        let c = propose(text);
        let texts: Vec<&str> = c.iter().map(|c| c.text.as_str()).collect();
        assert!(texts.contains(&"Alice Mei Chen"), "{texts:?}");
        assert!(
            texts.iter().any(|t| t.starts_with("1200 Harrowgate Lane")),
            "{texts:?}"
        );
        assert!(texts.contains(&"AB12CD34"), "{texts:?}");
        assert!(texts.contains(&"田中太郎"), "{texts:?}");
    }

    #[test]
    fn recall_on_fixture_style_sentence() {
        // The canonical task sentence: every PII-bearing token must be proposed.
        let text = "/muse book flights from NYC to London, my name is Alice Chen, passport X91827364, born 14 March 1987";
        let c = propose(text);
        let texts: Vec<&str> = c.iter().map(|c| c.text.as_str()).collect();
        for want in ["Alice Chen", "X91827364", "14 March 1987"] {
            assert!(texts.contains(&want), "missing {want}: {texts:?}");
        }
    }
}
