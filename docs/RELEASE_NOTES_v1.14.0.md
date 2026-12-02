# ORCA Nova v1.14.0

Stable Windows Portable release.

- Adds redox workflow presets E6, E8, E9, E10 and E11, and manual-input calculators for SET, effective BDFE, competitive binding, Marcus electron transfer and relative proton transfer.
- Adds a multi-species Batch wizard for competitive and ternary association, oxidative PCET squares and relative pKa. Preview and confirm separate XYZ structures, charges and multiplicities before generating drafts. The wizard checks atom and charge balance and can add vertical TD-DFT screening for eligible singlet complexes.
- Adds OUT-based competitive and ternary association analysis with convergence, minimum-frequency and common settings checks, explicit 1 atm to 1 M correction, and optional ideal fractions from free-ligand concentrations.

## Verification and limits

[Windows Portable Build](https://github.com/MRYoonn/ORCA-Nova/actions/runs/46923310978) and [browser regression](https://github.com/MRYoonn/ORCA-Nova/actions/runs/46923311377) passed on the feature PR. The release workflow separately verifies the versioned package before publication.

Licensed ORCA engine execution of the new workflows has not been validated. Vertical TD-DFT screening does not establish an exciplex, and thermodynamic quantities do not establish a kinetic mechanism. NTO/CT analysis and excited-state optimization/state tracking are not part of this release.
