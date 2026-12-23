# 01: Record what the goyang build returns

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A developer runs a program on a set of models and gets a normalised text file with everything schema-server returns for it: every node, with all of its fields. The program uses only the interface of the store, so the same source also builds with the new compiler. A second command compares two such files and groups the differences by field. It is not part of CI.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] Two runs on the same models with the same build give the same file, or the program names what `goyang` returns at random
- [ ] The baseline comes from the persistent store, because the two stores name modules differently in paths
- [ ] Descriptions are included
- [ ] The text names what the store cannot list today: anydata and anyxml nodes, which no parent has as a child
- [ ] The order of children, keys and fields does not cause a difference
- [ ] Baselines exist for SR Linux 24.3.1 (native and OpenConfig), SR Linux 25.10.3 (native), SR OS 25.7.R1, Juniper 24.2R1.17 and Arista 4.31.1F, with the module lists that were used
- [ ] The commit of the `goyang` build is recorded with the baselines
- [ ] Models and baselines are not committed; a short text says how to get and repeat them
