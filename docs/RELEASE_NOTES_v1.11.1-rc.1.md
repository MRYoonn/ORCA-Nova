# ORCA Nova v1.11.1-rc.1

Windows Preview for the first Batch stabilization and OUT diagnostics changes.

- Batch retains the molecule list and per-stage INP editor. Line numbers, syntax colors, Undo/Redo, literal search and replace, and draft duplication are available. Duplicates start excluded from execution.
- Ctrl/Shift selection, resizable editor and list, immediate charge/multiplicity parity feedback, and a draft-save check on normal WebView2 exit.
- Verify submitted INPs, initial XYZ, generated XYZ and the Triplet workflow GBW before consuming them. Reused checkpoints with recorded digests are checked. Older completed jobs without digest records use the existing stage revalidation. OUT creation refuses to overwrite an existing file.
- OUT diagnostics identify supported error patterns with original line references and review guidance. Scientific input edits remain user controlled. Normal termination, SCF and optimization evidence are recorded independently.

The candidate uses mock-process, browser, Windows EXE and public OUT parser tests. Licensed ORCA execution requires an installed engine and remains unverified in the cloud. Queue lifecycle extensions, full arbitrary Hessian/external reference provenance, and the next research workspaces remain in development.
