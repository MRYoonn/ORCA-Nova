# ORCA Nova v1.13.2

Stable Windows portable patch.

- Batch common calculation settings preserve the existing per-molecule preset, stages, charge and multiplicity.
- Preset replacement is now separate, explicitly selected and confirmed, restricted to selected unmodified drafts.
- Result-folder opening requests a separate Windows Explorer window rather than navigating an existing one.
- Adds a W2 regression test and a browser regression release gate. The release also requires Windows backend tests, packaging and EXE/API smoke tests.

Limitations: licensed ORCA execution and actual Explorer window behavior on a user's Windows desktop are not verified by these automated tests.
