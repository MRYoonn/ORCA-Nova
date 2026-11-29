# ORCA Nova v1.12.0-rc.3 scientific validation

| Evidence | Scope |
| --- | --- |
| Public ORCA 6.1.1 OUT parser regression | Water SP and Opt/Freq, ethane scan, benzene TD-DFT and triplet oxygen. The fixture IDs, sources and independently asserted values are in [Real ORCA Golden Validation](https://github.com/MRYoonn/ORCA-Nova/blob/v1.12.0-rc.3/docs/REAL_ORCA_GOLDEN_VALIDATION.md). |
| Mock processes and synthetic evidence | Verify Queue dispatch, process-tree isolation, approval binding, tamper detection, stage receipts and recovery. The acceptance report distinguishes mock/test-mode checks from installed-engine evidence. |
| Windows packaged application | The separate `WINDOWS_RELEASE_SMOKE.json` records the exact source commit, checksum verification, application launch, native WebView2, authenticated local API and Preflight. |
| Licensed engine execution | Unverified for ORCA 6.0.1, ORCA 6.1.x and ORCA 7. Installation test drafts have been checked for input validation and report classification. |

An installed Windows ORCA can generate local acceptance evidence through Batch / Queue. Select the requested cases, review the inputs, and preserve each `ORCA_ACCEPTANCE.json` with its OUT and INP. The engine version is taken from OUT and associated with the approved executable digest. PAL2 requires a matching local MPI installation. Validate physical state, basis-set suitability and the intended stationarity separately before using numerical results in research.
