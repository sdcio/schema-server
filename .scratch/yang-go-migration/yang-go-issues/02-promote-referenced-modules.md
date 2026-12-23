# Implement modules that implemented ones refer to

Status: implemented in yang-go
Blocked by: 01

## What

RFC 7950 section 5.6.5: if an implemented module uses a node of an imported module in an `augment` or a `path`, the imported one must be implemented. Do this for modules found through search paths, and also for targets of a deviation. Repeat until nothing changes, since a promoted module can refer to others. Modules that the caller lists as import-only are not promoted.

## Done when

- In Arista 4.31.1F, `ietf-netconf` is promoted because `arista-rpc-netconf` augments it.
- In the OpenConfig models of SR Linux 24.3.1, `ietf-interfaces` stays import-only.
- `Module.Conformance()` returns the result.
