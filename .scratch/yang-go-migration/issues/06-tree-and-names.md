# 06: Names, choices and the shape of the tree

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** Containers and lists are returned with the right children, keys, choices, mandatory children, `must` statements and `if-feature` conditions, and with the module name and prefix of the module that uses a grouping.

**Blocked by:** 03

**Status:** resolved

- [x] A node from a grouping of another module has the module name and prefix of the module that uses the grouping
- [x] Keys are in the order of the `key` statement; `ToPath` depends on it and the fingerprint does not compare it
- [x] The elements of a case include the data nodes of inner choices
- [x] If several modules add the same name, the node of the parent's module wins, then the first by module name, with `ietf` and `iana` last, and a warning is logged
- [x] What is returned for anydata and anyxml nodes is the same as today, or the difference is noted for ticket 13
- [x] RPCs and notifications are not returned, and `if-feature` does not hide nodes
- [x] The description of a module comes from `Module.Description()`, and `RetainAST` is no longer set
- [x] Each rule has a test that loads modules and reads the nodes from a store
