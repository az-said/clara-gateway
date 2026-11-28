//! Persona word lists. Deliberately disjoint from the canary lists in
//! `internal/canary/wordlists.go` so a generated surrogate can never equal
//! a CI canary (collision rule, §6.2).

pub const GIVEN: &[&str] = &[
    "Dana", "Priya", "Elena", "Tomas", "Nadia", "Henrik", "Sofie", "Amir", "Leila", "Ruben",
    "Ines", "Viktor", "Camille", "Jonas", "Freya", "Omar", "Sabine", "Luca", "Noemi", "Pavel",
    "Yara", "Nils", "Hana", "Mateo", "Sigrid", "Ravi", "Elise", "Karim", "Mira", "Stefan",
];

pub const FAMILY: &[&str] = &[
    "Cohen",
    "Alvarez",
    "Bergstrom",
    "Ito",
    "Nkosi",
    "Novak",
    "Moreau",
    "Silva",
    "Johansson",
    "Rossi",
    "Kim",
    "Haddad",
    "Okada",
    "Petrov",
    "Duarte",
    "Nielsen",
    "Costa",
    "Hoffmann",
    "Ibrahim",
    "Walsh",
    "Berg",
    "Santos",
    "Khan",
    "Meier",
    "Okafor",
    "Tanaka",
    "Larsen",
    "Fernandez",
    "Yilmaz",
    "Nowak",
];

pub const STREET: &[&str] = &[
    "Cedar",
    "Maple",
    "Willow",
    "Harbor",
    "Summit",
    "Ridge",
    "Orchard",
    "Highland",
    "Meadow",
    "Canyon",
    "Brook",
    "Grove",
    "Valley",
    "Lakeview",
    "Pinecrest",
];

pub const STREET_KIND: &[&str] = &["Street", "Avenue", "Road", "Drive", "Way", "Place"];

pub const CITY_US: &[(&str, &str, &str)] = &[
    ("Hartford", "CT", "06103"),
    ("Boise", "ID", "83702"),
    ("Tacoma", "WA", "98402"),
    ("Durham", "NC", "27701"),
    ("Reno", "NV", "89501"),
    ("Omaha", "NE", "68102"),
    ("Tempe", "AZ", "85281"),
    ("Akron", "OH", "44308"),
    ("Spokane", "WA", "99201"),
    ("Tulsa", "OK", "74103"),
];
