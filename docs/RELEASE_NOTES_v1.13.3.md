# ORCA Nova v1.13.3

Stable Windows portable patch.

- Generate explicit LibXC meta-GGA method definitions for M06-2X and TPSSh in TD-DFT root optimization (W3/W4/W5).
- Reject known incompatible native meta-GGA excited-state gradient inputs before execution, including older drafts. Unverified dispersion combinations are blocked.
- Preserve ordinary ground-state and UKS triplet calculations (W2/B3) and vertical TD-DFT behavior.
- Support common Batch functional edits for automatically generated LibXC blocks while protecting arbitrary user-defined method blocks.
- Diagnose meta-GGA excited-state gradient aborts with targeted recovery guidance.
- Add backend and input-generation regression coverage.

Windows Portable Build at 6aefa156 passed. Release requires browser regression and packaged Windows EXE/API smoke checks. Licensed ORCA execution of the LibXC inputs is not yet verified. Independent continuation of T1 after an S1 failure is not implemented in this patch.
