# ORCA Nova v1.13.0-rc.2

- Use the OUT-based PCET square to assign X–H, oxidized X–H, deprotonated X and the H-atom-abstracted radical. The analyzer verifies atom, charge and electron balance and compares both sequential thermodynamic paths with the direct CPET free-energy sum. It records the specified reservoir sources, temperature and standard state.
- Review proposed atom counterparts in selected results, then save labels such as C2 or N3 to each result. The comparison preserves signed Mulliken or Löwdin populations and reports absent values. Export selected comparisons as CSV or Excel and the zero-centered spin plot as SVG or PNG.
- Includes the one-electron wizard and OUT-backed electrochemistry from [RC.1](https://github.com/MRYoonn/ORCA-Nova/releases/tag/v1.13.0-rc.1).

## Known limitations

The PCET square supports the oxidative X–H cycle and requires explicitly sourced H⁺ and electron free energies. Optional BDFE uses an independently supplied H-atom free energy. The module does not calculate kinetics, validate a specific reaction mechanism, or screen reagent combinations. Atom correspondence remains a user-confirmed assignment. Covalent-neighbor suggestions cannot resolve all symmetry or chemistry changes. Real licensed ORCA engine runs and uracil-family label acceptance remain unverified. The Stable release remains v1.11.0.
