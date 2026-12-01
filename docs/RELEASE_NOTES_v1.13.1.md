# ORCA Nova v1.13.1

Stable Windows Portable patch release.

- Batch / Queue shared settings now include Dispersion (Keep, None, D3BJ, D3ZERO, D4) and Integration Grid (Keep, Auto, DEFGRID1/2/3).
- Auto grid selects DEFGRID3 for M06-2X. Bulk edits preserve charge, multiplicity, XYZ references and unrelated input text, and are reviewed before applying.
- Preflight rejects the unsupported ORCA 6 M062X + D4 simple-keyword combination, including the legacy M06-2X spelling, and warns when DEFGRID3 is missing.
- Bulk editing rejects ambiguous custom method/dispersion/grid settings and redundant explicit dispersion for supported built-in-dispersion methods.
- Added backend and browser regression coverage. E5 reduction workflow and the existing v1.13.0 research tools remain available.

## Validation

[Windows build e6a2ea2](https://github.com/MRYoonn/ORCA-Nova/actions/runs/46565880064) passed Go tests, vet, embedded JavaScript validation and packaged Windows EXE/API smoke testing. Direct INP transformation checks passed. The browser regression was updated but a separate full browser run has not been confirmed. Licensed ORCA execution is not verified. The versioned release workflow must pass before publication.

Existing saved drafts are not silently rewritten; select the molecules, choose Dispersion=None and Grid=Auto or DEFGRID3, review and apply.
