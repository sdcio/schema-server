# 07: Unsupported nodes and leafrefs

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** Nodes that a deviation marks as `not-supported` are hidden from clients, but leafrefs that point to them still get the right type. A leafref whose target does not exist does not stop the load.

**Blocked by:** 05, 06; yang-go 03

**Status:** ready-for-agent

- [ ] An unsupported node is missing from children, keys, choices and mandatory lists
- [ ] A lookup of exactly such a node fails with an error that says that the device does not support it, different from the error for an unknown path; this also works in the persistent store and after a restart
- [ ] A leafref to an unsupported node has the type of that node
- [ ] A leafref without a target, including one into an excluded module, has the target type `string`, never an empty one, and a warning is logged
- [ ] The reference list of a leaf may also have state leaves
