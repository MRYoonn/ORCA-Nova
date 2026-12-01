# ORCA Nova v1.12.0-rc.3

- The Windows backend starts each ORCA stage in a private Job Object before resuming its initial thread. Cancelling or exiting that backend cleans up the owned process tree. Queue profile locking prevents two backends from dispatching the same saved queue. An interrupted job loads into a paused queue and retains completed stages and prior attempt history.
- Batch drafts can attach GBW, Hessian and CUBE files. The final review displays the SHA-256 of the staged files and ORCA executable. Batch verifies the executable and supported INP file references before launch. Stage receipts record verified input and output hashes and the producing stage. Existing retry result folders are preserved.
- Batch / Queue offers opt-in installation test drafts for SP, Opt, Opt/Freq, charged doublets, triplet, TD-DFT and optional PAL2. The local per-attempt report identifies the executable and records the version observed in OUT. The test drafts start excluded, so enabling them and approving the INPs remain separate actions.

## Known limitations

Installed licensed ORCA 6.0.1, 6.1.x and 7 were unavailable for candidate verification. Windows process tests use Mock descendants. An actual Windows reboot, real MPI configurations and licensed NEB-TS/IRC and GBW/Hessian engine handoffs remain unverified. Recognized staged inputs use local filenames and bounded attachments, and ordinary jobs explicitly attach their input GBW. Research calculations must independently verify their reference data, scientific convergence and validity of the chosen method.
