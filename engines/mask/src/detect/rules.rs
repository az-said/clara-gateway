//! Per-site field whitelists: `/rules/sites/<domain>.yaml` (build prompt
//! §6.1 stage 1). Central, versioned, shared across tenants.

use crate::maskv1::SiteContext;
use crate::types::PiiType;
use serde::Deserialize;
use std::collections::HashMap;
use std::path::Path;

#[derive(Debug, Clone, Deserialize)]
pub struct SiteRules {
    pub version: u32,
    pub domain: String,
    #[serde(default)]
    pub aliases: Vec<String>,
    #[serde(default)]
    pub fields: Vec<FieldRule>,
    #[serde(default)]
    pub irreversible: Vec<ActionRule>,
    #[serde(default)]
    pub secure_input: Vec<SecureInputRule>,
    #[serde(default)]
    pub login: Option<LoginRule>,
    #[serde(default)]
    pub egress: Vec<String>,
}

#[derive(Debug, Clone, Deserialize)]
pub struct FieldRule {
    /// Stable field name (usually the input's `name`).
    pub name: String,
    #[serde(default)]
    pub selector: Option<String>,
    #[serde(default)]
    pub label: Option<String>,
    /// PiiType label, e.g. `PERSON_NAME`. `null`/absent with
    /// `sensitive: false` declares a field explicitly not sensitive.
    #[serde(default, rename = "type")]
    pub ty: Option<String>,
    #[serde(default = "default_true")]
    pub sensitive: bool,
    #[serde(default)]
    pub note: Option<String>,
}

fn default_true() -> bool {
    true
}

impl FieldRule {
    pub fn pii_type(&self) -> Option<PiiType> {
        self.ty.as_deref().and_then(PiiType::from_label)
    }
}

#[derive(Debug, Clone, Deserialize)]
pub struct ActionRule {
    pub selector: String,
    /// ActionClass label, e.g. `PAYMENT`.
    pub class: String,
    #[serde(default)]
    pub note: Option<String>,
}

#[derive(Debug, Clone, Deserialize)]
pub struct SecureInputRule {
    pub name: String,
    #[serde(default)]
    pub selector: Option<String>,
    /// SecureInputKind label, e.g. `ONE_TIME_CODE`.
    pub kind: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct LoginRule {
    pub path: String,
    pub username: String,
    pub password: String,
    pub submit: Option<String>,
}

/// All loaded site rule files, keyed by host (domain and aliases).
#[derive(Debug, Default)]
pub struct RuleSet {
    by_host: HashMap<String, usize>,
    sites: Vec<SiteRules>,
}

impl RuleSet {
    pub fn empty() -> Self {
        Self::default()
    }

    pub fn from_yaml_str(s: &str) -> Result<Self, serde_yaml::Error> {
        let mut rs = Self::default();
        rs.add(serde_yaml::from_str(s)?);
        Ok(rs)
    }

    /// Load every `*.yaml` in a directory.
    pub fn load_dir(dir: &Path) -> std::io::Result<Self> {
        let mut rs = Self::default();
        let mut entries: Vec<_> = std::fs::read_dir(dir)?.filter_map(|e| e.ok()).collect();
        entries.sort_by_key(|e| e.path());
        for e in entries {
            let p = e.path();
            if p.extension().and_then(|x| x.to_str()) == Some("yaml") {
                let s = std::fs::read_to_string(&p)?;
                let site: SiteRules = serde_yaml::from_str(&s).map_err(|err| {
                    std::io::Error::new(
                        std::io::ErrorKind::InvalidData,
                        format!("{}: {err}", p.display()),
                    )
                })?;
                rs.add(site);
            }
        }
        Ok(rs)
    }

    pub fn add(&mut self, site: SiteRules) {
        let idx = self.sites.len();
        self.by_host.insert(site.domain.to_lowercase(), idx);
        for a in &site.aliases {
            self.by_host.insert(a.to_lowercase(), idx);
        }
        self.sites.push(site);
    }

    pub fn len(&self) -> usize {
        self.sites.len()
    }

    pub fn is_empty(&self) -> bool {
        self.sites.is_empty()
    }

    /// Find the rules for a host (`domain`, `domain:port`, or a URL).
    pub fn site(&self, domain_or_url: &str) -> Option<&SiteRules> {
        let host = host_of(domain_or_url);
        self.by_host
            .get(&host)
            .or_else(|| host.split_once(':').and_then(|(h, _)| self.by_host.get(h)))
            .or_else(|| {
                // Parent domain fallback: a.b.example.com → example.com rules.
                let parts: Vec<&str> = host.split('.').collect();
                (1..parts.len().saturating_sub(1))
                    .find_map(|i| self.by_host.get(&parts[i..].join(".")))
            })
            .map(|&i| &self.sites[i])
    }

    /// The field rule that applies to a SiteContext, if the site is
    /// whitelisted and the field is declared.
    pub fn field_for(&self, ctx: &SiteContext) -> Option<&FieldRule> {
        let site = self.site(&ctx.domain)?;
        let sel = normalize_selector(&ctx.field_selector);
        let label = ctx.field_label.trim().to_lowercase();
        site.fields.iter().find(|f| {
            if !sel.is_empty() {
                if let Some(s) = &f.selector {
                    if normalize_selector(s) == sel {
                        return true;
                    }
                }
                if sel == f.name.to_lowercase() {
                    return true;
                }
            }
            if !label.is_empty() {
                if let Some(l) = &f.label {
                    if l.trim().to_lowercase() == label {
                        return true;
                    }
                }
            }
            false
        })
    }
}

fn host_of(s: &str) -> String {
    let s = s.trim().to_lowercase();
    let s = s.split_once("://").map(|(_, r)| r).unwrap_or(&s);
    s.split('/').next().unwrap_or("").to_string()
}

/// `#full_name`, `input[name=full_name]`, `[name="full_name"]`, `full_name` → `full_name`.
fn normalize_selector(s: &str) -> String {
    let s = s.trim().to_lowercase();
    if let Some(rest) = s.strip_prefix('#') {
        return rest.to_string();
    }
    if let Some(i) = s.find("name=") {
        let v = &s[i + 5..];
        return v
            .trim_matches(|c| c == '"' || c == '\'' || c == ']')
            .to_string();
    }
    if let Some(i) = s.find("id=") {
        let v = &s[i + 3..];
        return v
            .trim_matches(|c| c == '"' || c == '\'' || c == ']')
            .to_string();
    }
    s
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn loads_skyfare_rules_and_matches_fields() {
        let rs = RuleSet::from_yaml_str(include_str!("../../../../rules/sites/skyfare.test.yaml"))
            .unwrap();
        assert!(rs.site("skyfare.test").is_some());
        assert!(rs.site("http://127.0.0.1:8099/payment").is_some());
        assert!(rs.site("booking.skyfare.test").is_some());
        assert!(rs.site("example.com").is_none());

        let ctx = SiteContext {
            domain: "skyfare.test".into(),
            field_selector: "input[name=\"card_number\"]".into(),
            ..Default::default()
        };
        let f = rs.field_for(&ctx).unwrap();
        assert_eq!(f.pii_type(), Some(PiiType::CardPan));

        let ctx = SiteContext {
            domain: "skyfare.test".into(),
            field_label: "Company (for corporate fares, optional)".into(),
            ..Default::default()
        };
        let f = rs.field_for(&ctx).unwrap();
        assert!(!f.sensitive);
    }

    #[test]
    fn load_dir_includes_united_draft() {
        let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("../../rules/sites");
        let rs = RuleSet::load_dir(&dir).unwrap();
        assert!(rs.site("skyfare.test").is_some());
        assert!(rs.site("www.united.com").is_some());
        assert!(rs.site("united.com").is_some());
        assert!(rs.site("delta.com").is_some());
        assert!(rs.site("www.aa.com").is_some());
    }
}
