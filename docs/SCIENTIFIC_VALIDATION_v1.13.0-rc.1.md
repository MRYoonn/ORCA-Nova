# ORCA Nova v1.13.0-rc.1 scientific validation

| Evidence | Scope |
| --- | --- |
| Independent numerical fixtures | 0.25 Eh oxidation and −0.20 Eh reduction differences verify both signs, eV and kcal/mol conversion, absolute-electrode subtraction and experimental error. Additional checks reject different XYZ, optimized geometries in vertical mode and unphysical spin parity. |
| Synthetic OUT and Mock ORCA | Test actual local OUT/INP lookup, hash checking, input approvals, Queue cancellation and recovery. The redox fixtures are synthetic and have no value as chemical reference data. |
| Public ORCA 6.1.1 OUT | Golden parsing covers water SP and Opt/Freq, ethane scan, benzene TD-DFT, and triplet oxygen. See [fixture sources and asserted values](https://github.com/MRYoonn/ORCA-Nova/blob/v1.13.0-rc.1/docs/REAL_ORCA_GOLDEN_VALIDATION.md). |
| Packaged Windows application | `WINDOWS_RELEASE_SMOKE.json` contains candidate source commit, checksum verification, Windows EXE, WebView2, authenticated API and Preflight results. |
| Licensed local ORCA engines | ORCA 6.0.1, 6.1.x and 7 engine execution and numerical redox validation are unverified. |

The analyzer defines Δ as transformed-state energy minus reference-state energy. For one-electron solution estimates, E(oxidation) uses +ΔG/e and E(reduction) uses −ΔG/e. Each subtracts the supplied absolute potential of the reference electrode. The caller supplies entries for the same solvent, temperature, standard state and electron convention. The estimates contain no automatic solvent or standard-state conversion.
