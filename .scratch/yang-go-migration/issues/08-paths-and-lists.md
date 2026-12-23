# 08: Path functions and lists of nodes

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** `ToPath`, `ExpandPath`, `GetSchemaElements` and `GetSchemaDetails` work with the new compiler as they do today.

**Blocked by:** 04, 07

**Status:** resolved

- [x] The existing path test passes with the new compiler; the other three functions have no tests today and get them
- [x] Keys, choices and nodes of several modules are covered
- [x] Unsupported nodes are not in expanded paths
- [x] Expanded paths are the same on every run
