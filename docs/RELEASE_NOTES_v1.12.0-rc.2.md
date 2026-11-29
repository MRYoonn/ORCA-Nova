# ORCA Nova v1.12.0-rc.2

This Windows preview includes the [v1.12.0-rc.1 Queue, recovery, and research-analysis changes](https://github.com/MRYoonn/ORCA-Nova/releases/tag/v1.12.0-rc.1).

- Export checked comparison rows and visible evidence columns to Excel (.xlsx). The compared energy and relative energy are numeric cells in the selected units, with blank cells for missing absolute energies or an unset reference. Calculations with incompatible settings keep their explanatory status.
- Duplicate selected Queue jobs into independent Batch drafts. Each copy retains its input and stage order and starts excluded from execution until you choose it for the final INP review. The originals are preserved.
- The Windows download includes a SHA-256 manifest and a runtime report for the packaged backend, authenticated local API, Preflight, and native WebView2 launch. Workbook output was checked in Chromium and read back with a spreadsheet reader.

Licensed ORCA 6.0.1, 6.1.x, and 7 engine execution remains unverified. The Windows Portable acceptance script accepts an installed, licensed ORCA executable for a local engine smoke test. Evidence-based estimates and the D9 transition-state review retain their existing scientific limitations.
