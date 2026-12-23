# 02: Hide the compiler from the stores

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A prefactoring without a change in behaviour. The stores and the server get a compiled schema through one small interface that has no `goyang` types: load from a configuration, look up a node, list nodes, resolve and expand paths. A second compiler can then be added beside the first.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] No package outside of `pkg/schema` imports `goyang`; today both stores do
- [ ] Both stores use the interface
- [ ] The existing tests pass without changes; the internal tests of `pkg/schema` stay until ticket 11
