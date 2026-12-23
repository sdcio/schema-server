# 05: Types and values of leaves

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** The type of a leaf or leaf-list and all of its values are returned by the rules under Values in the spec: ranges, lengths, patterns, enums, bits, unions, identities, units and defaults.

**Blocked by:** 03

**Status:** resolved

- [x] Inverted patterns are marked as inverted
- [x] An identity that a submodule defines has the name of the main module
- [x] A typedef default is not returned for a mandatory leaf, and no default for a key leaf
- [x] A leafref has the type of its target, also through other leafrefs, and the target lists the leaf as a reference
- [x] Units of a typedef are returned for the leaf
- [x] An integer without a range has the full range of its type
- [x] Each rule has a test that loads a module and reads the node from a store
