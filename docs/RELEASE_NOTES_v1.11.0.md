# ORCA Nova v1.11.0

Stable Windows Portable release for the Batch / Queue editor.

- Open a molecule from the compact list and edit each calculation stage in the INP panel. Modified drafts are saved locally and restored when the app restarts. Replacing an individual Modified draft with a preset requires confirmation.
- Apply common Functional, Basis Set, Solvation, Solvent, SCF, and Optimization settings to selected molecules after reviewing the before-and-after INPs. Each stage keeps its Charge and Multiplicity.
- Review the final INPs prepared by the backend before submitting the Batch. The preview shows differences from the selected settings. The Queue keeps the reviewed input, waits when available RAM falls, and checks the saved file before launching ORCA.
- Enable Auto PAL/MaxCore per modified molecule to allocate its CPU and RAM while retaining the rest of its INP.

The release is built and smoke-tested on Windows. Regression tests cover a mixed neutral/radical-anion Batch, SMD to CPCM, TightOpt, automatic allocation of edited INPs, and exact file contents read by a mock ORCA process. Licensed ORCA calculation tests were unavailable for this release.

[Windows verification](https://github.com/MRYoonn/ORCA-Nova/actions/runs/46216768931) · [Chromium verification](https://github.com/MRYoonn/ORCA-Nova/actions/runs/46216768929)
