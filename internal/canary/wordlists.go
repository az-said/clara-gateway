package canary

// Word lists for canary generation. This file is the one place in the
// repository where canary surnames legitimately appear on their own, so the
// canary gate excludes exactly this file (see Makefile / ci.yml). Keep the
// surnames uncommon: a family name alone is a scan variant (ADR 0017).

// Deliberately uncommon but plausible names, so a family name on its own
// is distinctive enough to scan for without false positives on prose.
var givenNames = []string{
	"Marisol", "Thaddeus", "Oriana", "Leopold", "Isadora", "Casimir", "Perpetua",
	"Evander", "Rosalind", "Octavian", "Seraphine", "Lysander", "Philomena",
	"Bartholomew", "Clementine", "Ignatius", "Theodora", "Peregrine", "Wilhelmina",
	"Cornelius", "Anneliese", "Fitzgerald", "Guinevere", "Montgomery", "Ottoline",
}

var familyNames = []string{
	"Quintrell", "Vashenko", "Oyelaran", "Brandvold", "Castellanos-Reyes", "Thorsby",
	"Mackelroy", "Ferrante", "Dunwoody", "Szczepanik", "Halvorsen", "Okonkwo-Baptiste",
	"Pemberton", "Villanueva", "Ashcombe", "Rutherford-Pike", "Delacroix", "Winterbourne",
	"Kovalenko", "Abernathy", "Marchetti", "Stroudwater", "Fairweather", "Nakashima-Holt",
	"Blackwood", "Castlereagh", "Hargreaves", "Lindqvist", "Pettigrew", "Zimmermann",
}

var streetNames = []string{
	"Harrowgate", "Pellbrook", "Windermere", "Castlebar", "Ashgrove", "Thistlewood",
	"Larkspur", "Quarry Hill", "Brightwater", "Fennimore", "Oakhurst", "Saltmarsh",
}

var streetKinds = []string{"Lane", "Avenue", "Road", "Court", "Drive", "Terrace"}
