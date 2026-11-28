//! Thin wrappers around the generated enums with the behaviour the engine
//! needs (string names for keys/golden files, numeric-type checks).

pub use crate::commonv1::{DetectionStage, DetectorMode, PiiType, SurrogateScope};

impl PiiType {
    /// Stable snake-free name used in HMAC labels and golden files.
    pub fn label(self) -> &'static str {
        match self {
            PiiType::Unspecified => "UNSPECIFIED",
            PiiType::PersonName => "PERSON_NAME",
            PiiType::Email => "EMAIL",
            PiiType::Phone => "PHONE",
            PiiType::DateOfBirth => "DATE_OF_BIRTH",
            PiiType::StreetAddress => "STREET_ADDRESS",
            PiiType::PassportNumber => "PASSPORT_NUMBER",
            PiiType::NationalId => "NATIONAL_ID",
            PiiType::CardPan => "CARD_PAN",
            PiiType::CardExpiry => "CARD_EXPIRY",
            PiiType::CardCvv => "CARD_CVV",
            PiiType::Iban => "IBAN",
            PiiType::CredentialPassword => "CREDENTIAL_PASSWORD",
            PiiType::OneTimeCode => "ONE_TIME_CODE",
            PiiType::ApiSecret => "API_SECRET",
            PiiType::LoyaltyNumber => "LOYALTY_NUMBER",
            PiiType::BookingReference => "BOOKING_REFERENCE",
            PiiType::IdentityDocumentScan => "IDENTITY_DOCUMENT_SCAN",
            PiiType::FinancialDocument => "FINANCIAL_DOCUMENT",
            PiiType::SecurityAnswer => "SECURITY_ANSWER",
        }
    }

    pub fn from_label(s: &str) -> Option<Self> {
        let s = s.trim_start_matches("PII_TYPE_");
        [
            PiiType::PersonName,
            PiiType::Email,
            PiiType::Phone,
            PiiType::DateOfBirth,
            PiiType::StreetAddress,
            PiiType::PassportNumber,
            PiiType::NationalId,
            PiiType::CardPan,
            PiiType::CardExpiry,
            PiiType::CardCvv,
            PiiType::Iban,
            PiiType::CredentialPassword,
            PiiType::OneTimeCode,
            PiiType::ApiSecret,
            PiiType::LoyaltyNumber,
            PiiType::BookingReference,
            PiiType::IdentityDocumentScan,
            PiiType::FinancialDocument,
            PiiType::SecurityAnswer,
        ]
        .into_iter()
        .find(|t| t.label() == s)
    }

    /// Types whose canonical form is a digit string and which the DLP
    /// digit-projection must also catch.
    pub fn is_numeric(self) -> bool {
        matches!(
            self,
            PiiType::Phone | PiiType::CardPan | PiiType::Iban | PiiType::NationalId
        )
    }

    /// Types that never get a surrogate: they are intercepted by secure
    /// input or blocked outright, never shown to the agent in any form.
    pub fn is_secret(self) -> bool {
        matches!(
            self,
            PiiType::CardCvv
                | PiiType::CredentialPassword
                | PiiType::OneTimeCode
                | PiiType::ApiSecret
                | PiiType::SecurityAnswer
        )
    }

    /// Types that belong to the employee's persistent persona when they
    /// match the employee's enrolled identity. Anything else detected in a
    /// task is task-scoped.
    pub fn is_persona_candidate(self) -> bool {
        matches!(
            self,
            PiiType::PersonName
                | PiiType::Email
                | PiiType::Phone
                | PiiType::DateOfBirth
                | PiiType::StreetAddress
                | PiiType::PassportNumber
                | PiiType::NationalId
                | PiiType::CardPan
                | PiiType::CardExpiry
                | PiiType::LoyaltyNumber
        )
    }
}
