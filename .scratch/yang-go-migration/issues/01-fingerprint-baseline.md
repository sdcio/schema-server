# 01: Record what the goyang build returns

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A developer runs a program on a set of models and gets a normalised text file with everything schema-server returns for it: every node, with all of its fields. The program uses only the interface of the store, so the same source also builds with the new compiler. A second command compares two such files and groups the differences by field. It is not part of CI.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] Two runs on the same models with the same build give the same file, or the program names what `goyang` returns at random
- [x] The baseline comes from the persistent store, because the two stores name modules differently in paths
- [x] Descriptions are included
- [x] The text names what the store cannot list today: anydata and anyxml nodes, which no parent has as a child
- [x] The order of children, keys and fields does not cause a difference
- [x] Baselines exist for SR Linux 24.3.1 (native and OpenConfig), SR Linux 25.10.3 (native), SR OS 25.7.R1, Juniper 24.2R1.17 and Arista 4.31.1F, with the module lists that were used
- [x] The commit of the `goyang` build is recorded with the baselines
- [x] Models and baselines are not committed; a short text says how to get and repeat them

## Result

The program is in [tests/fingerprint](../../../tests/fingerprint/README.md). The baselines come from commit 35fb5b8 and are kept outside of the repository.

- **Random:** only Arista differs between runs. Two modules add the same container, and `goyang` keeps one of them. There is a baseline for each result.
- **anydata and anyxml:** the criterion was based on a wrong assumption. The store does list these nodes, as children of the kind container. The text names them, and a node that no parent lists would be marked. No baseline has one.
- **Order of keys:** it is not compared, as the criterion asks. The store returns the keys in the order of the `key` statement, so the new compiler needs a separate test for it.
