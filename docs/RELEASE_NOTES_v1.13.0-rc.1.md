# ORCA Nova v1.13.0-rc.1

This research preview includes the Windows and Queue stabilization from [v1.12.0-rc.3](https://github.com/MRYoonn/ORCA-Nova/releases/tag/v1.12.0-rc.3).

- The one-electron Research Wizard makes editable reference, oxidized and reduced job drafts from the same XYZ and selected method. It validates charge and multiplicity, and distinguishes fixed-geometry single points from separately optimized Opt/Freq jobs. Select the drafts you intend to run and approve their final INPs.
- The Electrochemistry Analyzer reads completed Queue OUT and INP evidence, checks the starting XYZ and method, and compares fixed-geometry electronic energies or same-temperature Gibbs energies from minima. For solution estimates it uses the explicitly supplied absolute electrode potential, source and standard state. Experimental error uses the same reference basis as provided by the user.

## Known limitations

This RC covers one-electron redox calculations. Internal standards, different solvation conventions, excited-state redox integration, composite corrections, complete PCET and atom mapping are additional work. Vertical mode reports an electronic-energy difference and applies no electrode or nonequilibrium-solvent correction. The solution expression uses the user's common electron free-energy convention and applies no automatic standard-state or solvent correction. ORCA 6.0.1, 6.1.x and 7 licensed engine execution remains unverified for this package.
