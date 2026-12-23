# 08: Path functions and lists of nodes

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** `ToPath`, `ExpandPath`, `GetSchemaElements` and `GetSchemaDetails` work with the new compiler as they do today.

**Blocked by:** 04, 07

**Status:** ready-for-agent

- [ ] The existing path test passes with the new compiler; the other three functions have no tests today and get them
- [ ] Keys, choices and nodes of several modules are covered
- [ ] Unsupported nodes are not in expanded paths
- [ ] Expanded paths are the same on every run
