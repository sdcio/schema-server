# 03: First module through yang-go, end to end

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A test loads one small module with a container, a list and a leaf through yang-go and gets the current protobuf for each node from a store. This adds the package that maps the yang-go schema to the current protobuf, which phase 2 deletes. `goyang` stays the default until ticket 11; only tests choose the new compiler.

**Blocked by:** 02

**Status:** ready-for-agent

- [ ] The module loads and its nodes are found in both stores
- [ ] `__root__` and one container for each module are returned as today
- [ ] yang-go gets a file system with only the configured files and directories, never `/`
- [ ] Only the mapping package uses both yang-go types and protobuf types
