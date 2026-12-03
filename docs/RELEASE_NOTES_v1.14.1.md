# ORCA Nova v1.14.1

Stable Windows Portable update.

- Add editable personal notes to quick presets and the calculation library. Notes can be searched and also appear in the Batch preset picker.
- Keep notes in the user configuration directory, separate from the application binaries. Editing notes does not change preset IDs, calculation settings or generated INP.
- Add backend coverage for persistence across application instances and a release-gated browser test for editing, search and unchanged INP.

The release workflow tests the Windows package and the browser behavior before publishing. A physical Windows in-place update with existing user data and licensed ORCA calculations are not covered by this release gate.
