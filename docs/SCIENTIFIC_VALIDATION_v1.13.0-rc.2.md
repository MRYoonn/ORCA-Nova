# ORCA Nova v1.13.0-rc.2 scientific validation

| Evidence | Scope |
| --- | --- |
| PCET arithmetic | An independent four-state fixture checks both pathway signs, the CPET endpoint sum, arithmetic closure, BDFE and pKa conversion at 298.15 K. Inconsistent composition, charge, electron count, spin parity, temperature, engine version and missing Gibbs are rejected. Closure tests arithmetic and does not validate a mechanism. |
| Atom labels | A permuted-water graph distinguishes the unique oxygen and returns both equivalent hydrogen candidates. Saved mappings preserve negative spin and select exactly one population scheme. A changed evidence digest invalidates the assignment. Chromium covers review, confirmation and CSV, Excel, SVG and PNG export. |
| Redox arithmetic and parser integration | One-electron sign and unit fixtures, local OUT evidence checks and stage-receipt tampering tests run with this source. |
| Public ORCA 6.1.1 output regressions | Water SP and Opt/Freq, ethane scan, benzene TD-DFT and triplet oxygen. [Pinned fixture provenance](https://github.com/MRYoonn/ORCA-Nova/blob/v1.13.0-rc.2/docs/REAL_ORCA_GOLDEN_VALIDATION.md) |
| Packaged Windows | Candidate-specific evidence is in `WINDOWS_RELEASE_SMOKE.json`. |
| Licensed engine | ORCA 6.0.1, 6.1.x and 7 live calculation and independent scientific validation remain unverified. |
