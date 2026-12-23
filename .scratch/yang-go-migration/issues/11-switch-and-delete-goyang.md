# 11: Switch to yang-go and delete goyang

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** schema-server compiles with yang-go, and `goyang` is gone. This ticket and 12 to 14 are released together.

**Blocked by:** 04, 05, 06, 07, 08, 09

**Status:** ready-for-agent

- [ ] `goyang` is no longer in `go.mod`, and neither is the option to choose a compiler
- [ ] The workarounds listed under Code in the spec are deleted, with the tests that only covered them
- [ ] The remaining tests pass with yang-go; each changed expectation names the rule in the spec, such as the test that expects a leafref without a target to fail
- [ ] Example configurations and documentation follow the new meaning of `directories`
