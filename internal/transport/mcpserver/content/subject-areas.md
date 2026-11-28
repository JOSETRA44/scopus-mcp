# Scopus Subject Area Codes

Use these codes with the `SUBJAREA(code)` field in any `scopus_search` query
to restrict results to a specific discipline.

## Life Sciences & Health

| Code | Subject Area |
|------|-------------|
| `AGRI` | Agricultural and Biological Sciences |
| `BIOC` | Biochemistry, Genetics and Molecular Biology |
| `DENT` | Dentistry |
| `HEAL` | Health Professions |
| `IMMU` | Immunology and Microbiology |
| `MEDI` | Medicine |
| `NEUR` | Neuroscience |
| `NURS` | Nursing |
| `PHAR` | Pharmacology, Toxicology and Pharmaceutics |
| `VETE` | Veterinary |

## Physical Sciences & Engineering

| Code | Subject Area |
|------|-------------|
| `CENG` | Chemical Engineering |
| `CHEM` | Chemistry |
| `COMP` | Computer Science |
| `EART` | Earth and Planetary Sciences |
| `ENER` | Energy |
| `ENGI` | Engineering |
| `ENVI` | Environmental Science |
| `MATE` | Materials Science |
| `MATH` | Mathematics |
| `PHYS` | Physics and Astronomy |

## Social Sciences & Humanities

| Code | Subject Area |
|------|-------------|
| `ARTS` | Arts and Humanities |
| `BUSI` | Business, Management and Accounting |
| `DECI` | Decision Sciences |
| `ECON` | Economics, Econometrics and Finance |
| `PSYC` | Psychology |
| `SOCI` | Social Sciences |

## Multidisciplinary

| Code | Subject Area |
|------|-------------|
| `MULT` | Multidisciplinary |

## Usage Examples

```
# Computer science papers on NLP, post-2018
TITLE-ABS-KEY("natural language processing") AND SUBJAREA(COMP) AND PUBYEAR > 2018

# Medical trials on diabetes treatments
TITLE-ABS-KEY(diabetes AND treatment) AND SUBJAREA(MEDI) AND DOCTYPE(ar)

# Environmental economics papers
TITLE-ABS-KEY("carbon pricing") AND (SUBJAREA(ECON) OR SUBJAREA(ENVI))

# Cross-disciplinary AI + medicine
TITLE-ABS-KEY("artificial intelligence") AND (SUBJAREA(COMP) OR SUBJAREA(MEDI))
```
