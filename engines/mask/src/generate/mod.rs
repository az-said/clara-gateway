//! Persona and task-scoped surrogate generation (§6.2, ADR 0004 Option B).

mod fakecard;
mod wordlists;

pub use fakecard::{generate as generate_card, is_denied as bin_denied, FakeCard};

use crate::commonv1::{MappingEntry, SurrogateScope};
use crate::mapping::{self, build_entry};
use crate::maskv1::{IdentityFields, KeyMaterial, Persona, PostalAddress};
use crate::normalize::canonical;
use crate::rng::Prng;
use crate::types::PiiType;

#[derive(Debug, thiserror::Error)]
pub enum GenerateError {
    #[error("missing persona key")]
    MissingPersonaKey,
    #[error("could not generate a collision-free surrogate for {0} after 32 attempts")]
    Collision(String),
}

/// Option B: `personaKey(employee, provider) = HMAC(root, employee | provider)`.
/// Callers mix the provider into the key before `generate_persona`.
pub fn persona_key(root: &[u8], employee_id: &str, provider_id: &str) -> Vec<u8> {
    crate::rng::hmac(root, &[employee_id.as_bytes(), provider_id.as_bytes()]).to_vec()
}

/// Derive the persistent persona from the employee's real identity.
/// The caller supplies `keys.persona_key` already mixed with the provider
/// (`persona_key(root, employee, provider)`, ADR 0004 Option B).
pub fn generate_persona(
    real: &IdentityFields,
    keys: &KeyMaterial,
    forbidden: &[String],
    decoy_domain: &str,
) -> Result<Persona, GenerateError> {
    if keys.persona_key.is_empty() {
        return Err(GenerateError::MissingPersonaKey);
    }
    let domain = relay_domain(decoy_domain);
    let mut entries: Vec<MappingEntry> = Vec::new();
    let mut fields = IdentityFields::default();

    let full = if !real.full_name.is_empty() {
        real.full_name.clone()
    } else {
        format!("{} {}", real.given_name, real.family_name)
            .trim()
            .to_string()
    };
    if !full.is_empty() {
        let sur = unique(
            PiiType::PersonName,
            SurrogateScope::Persona,
            &full,
            &keys.persona_key,
            &entries,
            forbidden,
            |rng| {
                format!(
                    "{} {}",
                    rng.pick(wordlists::GIVEN),
                    rng.pick(wordlists::FAMILY)
                )
            },
        )?;
        let parts: Vec<&str> = sur.split_whitespace().collect();
        fields.given_name = parts.first().unwrap_or(&"").to_string();
        fields.family_name = parts.get(1).unwrap_or(&"").to_string();
        fields.full_name = sur.clone();
        entries.push(build_entry(
            PiiType::PersonName,
            SurrogateScope::Persona,
            &full,
            &sur,
        ));
    }
    if !real.email.is_empty() {
        let sur = unique(
            PiiType::Email,
            SurrogateScope::Persona,
            &real.email,
            &keys.persona_key,
            &entries,
            forbidden,
            |rng| {
                format!(
                    "{}.{}.{}@{}",
                    slug(&fields.given_name),
                    slug(&fields.family_name),
                    rng.hex(4),
                    domain
                )
            },
        )?;
        fields.email = sur.clone();
        entries.push(build_entry(
            PiiType::Email,
            SurrogateScope::Persona,
            &real.email,
            &sur,
        ));
    }
    if !real.phone_e164.is_empty() {
        let sur = unique(
            PiiType::Phone,
            SurrogateScope::Persona,
            &real.phone_e164,
            &keys.persona_key,
            &entries,
            forbidden,
            |rng| {
                // +1 555 010 xxxx — NANP 555 area is unassigned (fiction). Distinct
                // from canary shape (+1 NXX 555 xxxx).
                format!("+1555010{}", rng.digits(4))
            },
        )?;
        fields.phone_e164 = sur.clone();
        entries.push(build_entry(
            PiiType::Phone,
            SurrogateScope::Persona,
            &real.phone_e164,
            &sur,
        ));
    }
    if !real.date_of_birth.is_empty() {
        let sur = unique(
            PiiType::DateOfBirth,
            SurrogateScope::Persona,
            &real.date_of_birth,
            &keys.persona_key,
            &entries,
            forbidden,
            |rng| shift_dob(&real.date_of_birth, rng),
        )?;
        fields.date_of_birth = sur.clone();
        entries.push(build_entry(
            PiiType::DateOfBirth,
            SurrogateScope::Persona,
            &real.date_of_birth,
            &sur,
        ));
    }
    if let Some(addr) = &real.address {
        if !addr.line1.is_empty() {
            let sur = unique(
                PiiType::StreetAddress,
                SurrogateScope::Persona,
                &addr.line1,
                &keys.persona_key,
                &entries,
                forbidden,
                |rng| {
                    let (city, st, zip) = *rng.pick(wordlists::CITY_US);
                    format!(
                        "{} {} {}, {}, {} {}",
                        rng.range_inclusive(100, 9900),
                        rng.pick(wordlists::STREET),
                        rng.pick(wordlists::STREET_KIND),
                        city,
                        st,
                        zip
                    )
                },
            )?;
            // Only line1 is a mapped street address; city/region/country stay
            // (quasi-identifiers / same-country rule).
            let line1 = sur.split(',').next().unwrap_or(&sur).trim().to_string();
            fields.address = Some(PostalAddress {
                line1: line1.clone(),
                line2: String::new(),
                city: addr.city.clone(),
                region: addr.region.clone(),
                postal_code: addr.postal_code.clone(),
                country: addr.country.clone(),
            });
            entries.push(build_entry(
                PiiType::StreetAddress,
                SurrogateScope::Persona,
                &addr.line1,
                &line1,
            ));
        }
    }
    if !real.passport_number.is_empty() {
        let sur = unique(
            PiiType::PassportNumber,
            SurrogateScope::Persona,
            &real.passport_number,
            &keys.persona_key,
            &entries,
            forbidden,
            |rng| format!("{}{}", rng.upper_letters(1), rng.digits(8)),
        )?;
        fields.passport_number = sur.clone();
        fields.passport_country = real.passport_country.clone();
        fields.nationality = real.nationality.clone();
        entries.push(build_entry(
            PiiType::PassportNumber,
            SurrogateScope::Persona,
            &real.passport_number,
            &sur,
        ));
    } else {
        fields.passport_country = real.passport_country.clone();
        fields.nationality = real.nationality.clone();
    }

    let holder = if fields.full_name.is_empty() {
        "CARDHOLDER".into()
    } else {
        fields.full_name.clone()
    };
    let mut crng = Prng::new(&keys.persona_key, &[b"card", holder.as_bytes()]);
    let card = generate_card(&mut crng, &holder, &real.card_brand, forbidden);
    fields.cardholder_name = holder.clone();
    fields.card_brand = card.brand.clone();
    if !real.cardholder_name.is_empty() && real.cardholder_name != full {
        entries.push(build_entry(
            PiiType::PersonName,
            SurrogateScope::Persona,
            &real.cardholder_name,
            &holder,
        ));
    }

    Ok(Persona {
        decoy_email: fields.email.clone(),
        relay_phone_e164: fields.phone_e164.clone(),
        fields: Some(fields),
        card: Some(crate::maskv1::FakeCard {
            pan: card.pan.clone(),
            expiry_month: card.expiry_month.clone(),
            expiry_year: card.expiry_year.clone(),
            cvv: card.cvv.clone(),
            cardholder_name: card.cardholder_name.clone(),
            brand: card.brand.clone(),
        }),
        mappings: {
            let mut e = entries;
            e.push(build_entry(
                PiiType::CardPan,
                SurrogateScope::Persona,
                "pending-real-pan",
                &card.pan,
            ));
            // The real PAN is not in IdentityFields (PCI: it lives in vault).
            // This mapping's real_canonical is a placeholder the vault overwrites
            // when the employee's card is stored. Surrogate PAN is what the agent sees.
            e.last_mut().unwrap().real_canonical.clear();
            e.last_mut().unwrap().real_variants.clear();
            e.push(build_entry(
                PiiType::CardExpiry,
                SurrogateScope::Persona,
                "",
                &format!("{}/{}", &card.expiry_month, &card.expiry_year[2..]),
            ));
            e.last_mut().unwrap().real_canonical.clear();
            e.last_mut().unwrap().real_variants.clear();
            e
        },
    })
}

/// Generate a task-scoped surrogate for a newly detected value.
pub fn generate_task_surrogate(
    ty: PiiType,
    real: &str,
    task_key: &[u8],
    existing: &[MappingEntry],
    forbidden: &[String],
) -> Result<String, GenerateError> {
    unique(
        ty,
        SurrogateScope::Task,
        real,
        task_key,
        existing,
        forbidden,
        |rng| default_surrogate(ty, rng),
    )
}

fn unique(
    ty: PiiType,
    _scope: SurrogateScope,
    real: &str,
    key: &[u8],
    existing: &[MappingEntry],
    forbidden: &[String],
    gen: impl Fn(&mut Prng) -> String,
) -> Result<String, GenerateError> {
    let canon = canonical(ty, real);
    for attempt in 0..32u32 {
        let mut rng = Prng::new(
            key,
            &[
                ty.label().as_bytes(),
                canon.as_bytes(),
                &attempt.to_be_bytes(),
            ],
        );
        let s = gen(&mut rng);
        if !mapping::collides(&s, ty, existing, forbidden)
            && crate::normalize::normalize_v1(&s) != crate::normalize::normalize_v1(&canon)
        {
            return Ok(s);
        }
    }
    Err(GenerateError::Collision(ty.label().into()))
}

fn default_surrogate(ty: PiiType, rng: &mut Prng) -> String {
    match ty {
        PiiType::PersonName => format!(
            "{} {}",
            rng.pick(wordlists::GIVEN),
            rng.pick(wordlists::FAMILY)
        ),
        PiiType::Email => format!(
            "{}.{}.{}@{}",
            rng.pick(wordlists::GIVEN).to_lowercase(),
            rng.pick(wordlists::FAMILY).to_lowercase(),
            rng.hex(4),
            relay_domain("")
        ),
        PiiType::Phone => format!("+1555010{}", rng.digits(4)),
        PiiType::DateOfBirth => format!(
            "{}-{:02}-{:02}",
            1960 + rng.below(40),
            1 + rng.below(12),
            1 + rng.below(28)
        ),
        PiiType::StreetAddress => {
            let (city, st, zip) = *rng.pick(wordlists::CITY_US);
            format!(
                "{} {} {}, {}, {} {}",
                rng.range_inclusive(100, 9900),
                rng.pick(wordlists::STREET),
                rng.pick(wordlists::STREET_KIND),
                city,
                st,
                zip
            )
        }
        PiiType::PassportNumber | PiiType::NationalId => {
            format!("{}{}", rng.upper_letters(1), rng.digits(8))
        }
        PiiType::CardPan => generate_card(rng, "CARDHOLDER", "visa", &[]).pan,
        PiiType::CardExpiry => format!("{:02}/{:02}", 1 + rng.below(12), 30 + rng.below(8)),
        PiiType::Iban => format!("GB82WEST{}{}", rng.digits(8), rng.digits(8)),
        PiiType::BookingReference => {
            const A: &[u8] = b"ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
            (0..6)
                .map(|_| char::from(A[rng.below(A.len() as u32) as usize]))
                .collect()
        }
        PiiType::LoyaltyNumber => rng.digits(9),
        _ => format!("X{}", rng.hex(8)),
    }
}

fn relay_domain(explicit: &str) -> String {
    let t = explicit.trim().trim_start_matches('@');
    if !t.is_empty() {
        return t.to_string();
    }
    std::env::var("CLARA_RELAY_DOMAIN")
        .ok()
        .map(|s| s.trim().trim_start_matches('@').to_string())
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| "relay.clara.example".into())
}

fn slug(s: &str) -> String {
    s.chars()
        .filter(|c| c.is_ascii_alphanumeric())
        .flat_map(|c| c.to_lowercase())
        .collect()
}

fn shift_dob(iso: &str, rng: &mut Prng) -> String {
    let Some(canon) = crate::normalize::parse_date_loose(iso) else {
        return format!(
            "{}-{:02}-{:02}",
            1975 + rng.below(20),
            1 + rng.below(12),
            1 + rng.below(28)
        );
    };
    let Ok(d) = time::Date::parse(
        &canon,
        &time::macros::format_description!("[year]-[month]-[day]"),
    ) else {
        return canon;
    };
    let year = d.year();
    let now_y = 2026;
    let age = now_y - year;
    let bracket = if age < 18 {
        0
    } else if age >= 65 {
        2
    } else {
        1
    };
    // Shift by up to ±1000 days, then clamp year into the same bracket.
    let delta = rng.range_inclusive(-1000, 1000);
    let shifted = d.checked_add(time::Duration::days(delta)).unwrap_or(d);
    let target_age = match bracket {
        0 => rng.range_inclusive(5, 17),
        2 => rng.range_inclusive(65, 85),
        _ => rng.range_inclusive(25, 60),
    };
    let y = now_y as i32 - target_age as i32;
    match time::Date::from_calendar_date(y, shifted.month(), shifted.day()) {
        Ok(out) => format!(
            "{:04}-{:02}-{:02}",
            out.year(),
            out.month() as u8,
            out.day()
        ),
        Err(_) => format!("{y:04}-06-15"),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn keys() -> KeyMaterial {
        KeyMaterial {
            persona_key: b"persona-key-32-bytes-minimum!!".to_vec(),
            task_key: b"task-key-32-bytes-minimum!!!!!!".to_vec(),
        }
    }

    #[test]
    fn persona_is_stable_and_not_real() {
        let real = IdentityFields {
            full_name: "Alice Chen".into(),
            email: "alice.chen@example.com".into(),
            phone_e164: "+12125550147".into(),
            date_of_birth: "1987-03-14".into(),
            passport_number: "X91827364".into(),
            passport_country: "US".into(),
            nationality: "US".into(),
            ..Default::default()
        };
        let a = generate_persona(&real, &keys(), &[], "relay.clara.example").unwrap();
        let b = generate_persona(&real, &keys(), &[], "relay.clara.example").unwrap();
        let fa = a.fields.as_ref().unwrap();
        let fb = b.fields.as_ref().unwrap();
        assert_eq!(fa.full_name, fb.full_name);
        assert_ne!(fa.full_name, "Alice Chen");
        assert!(fa.email.ends_with("@relay.clara.example"));
        assert!(fa.phone_e164.starts_with("+1555010"));
        assert_ne!(fa.passport_number, "X91827364");
        assert_eq!(fa.passport_country, "US");
        let card = a.card.as_ref().unwrap();
        assert!(crate::detect::deterministic::luhn_valid(&card.pan));
        assert_eq!(card.cardholder_name, fa.full_name);
    }

    #[test]
    fn empty_decoy_domain_uses_relay_default() {
        let real = IdentityFields {
            email: "alice.chen@example.com".into(),
            ..Default::default()
        };
        let a = generate_persona(&real, &keys(), &[], "").unwrap();
        assert!(a.fields.as_ref().unwrap().email.ends_with("@relay.clara.example"));
    }

    #[test]
    fn different_keys_different_personas() {
        let real = IdentityFields {
            full_name: "Alice Chen".into(),
            ..Default::default()
        };
        let mut k2 = keys();
        k2.persona_key[0] ^= 1;
        let a = generate_persona(&real, &keys(), &[], "").unwrap();
        let b = generate_persona(&real, &k2, &[], "").unwrap();
        assert_ne!(
            a.fields.as_ref().unwrap().full_name,
            b.fields.as_ref().unwrap().full_name
        );
    }

    #[test]
    fn option_b_provider_mixes_into_persona_key() {
        let root = b"tenant-root-32-bytes-minimum!!!!";
        let muse = persona_key(root, "e1", "openmuse");
        let instinct = persona_key(root, "e1", "instinct");
        assert_ne!(muse, instinct);
        assert_eq!(muse, persona_key(root, "e1", "openmuse"));
        let real = IdentityFields {
            full_name: "Alice Chen".into(),
            email: "alice.chen@example.com".into(),
            ..Default::default()
        };
        let mut km = keys();
        km.persona_key = muse;
        let a = generate_persona(&real, &km, &[], "").unwrap();
        km.persona_key = instinct;
        let b = generate_persona(&real, &km, &[], "").unwrap();
        assert_ne!(
            a.fields.as_ref().unwrap().full_name,
            b.fields.as_ref().unwrap().full_name
        );
        assert_ne!(
            a.fields.as_ref().unwrap().email,
            b.fields.as_ref().unwrap().email
        );
    }
}
