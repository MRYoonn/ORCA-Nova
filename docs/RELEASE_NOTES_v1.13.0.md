# ORCA Nova v1.13.0

Stable Windows Portable release integrating v1.12 and v1.13 research features with E5.

- E5 Reduction Potential (SET): sequential oxidized/reduced Opt + Freq; q -> q-1, singlet -> doublet or default lower spin for open-shell precursors; optimized XYZ transfer and reduced-state Mulliken populations.
- E5 manual relative electrochemical calibration from four Gibbs energies; optional independently sourced reference potential vs SCE. No automatic OUT extraction in E5; existing OUT-backed electrochemistry is preserved.
- Integrates the RC history: Batch/Queue editing and restart, selected result exports and evidence comparisons, one-electron wizard, OUT-backed electrochemistry and oxidative PCET square, reviewed atom labels and signed spin population comparison.
- Includes RC Windows packaging, process containment, queue recovery and input integrity changes.

## Validation and limitations

The prior E5 Windows build (821a788) passed backend tests, vet, JavaScript validation and packaged EXE/API smoke checks. RC history was merged in PR #61; a DOM ID collision with the existing excited-state redox analyzer was corrected. The integrated scripts passed syntax checks and E5 charge/multiplicity and potential-sign arithmetic checks. The release workflow must build, test and smoke-test the integrated version before publishing.

Licensed ORCA engine calculations and molecule-specific spin/geometry validation are not verified. E5 selects a default spin state; alternatives require separate evaluation. Reference energies must use matching methods, solvent, temperature and standard state. Review all final INPs and OUTs. See [RC.2 validation scope](https://github.com/MRYoonn/ORCA-Nova/releases/tag/v1.13.0-rc.2).

[Integration PR](https://github.com/MRYoonn/ORCA-Nova/pull/61) · [Prior E5 Windows build](https://github.com/MRYoonn/ORCA-Nova/actions/runs/46558376224)
