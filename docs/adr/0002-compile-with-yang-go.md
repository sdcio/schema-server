# Compile YANG with yang-go instead of goyang

schema-server compiles YANG with `github.com/sdcio/yang-go`. The `goyang` fork has no resolved leafrefs, no common root, no inverted patterns and no way to keep equal names of different modules apart, so schema-server had a workaround for each. yang-go provides all of this and follows RFC 7950.

The values that schema-server returns therefore change where `goyang` was wrong. The most visible case is the module name of nodes from a grouping, which changes the JSON_IETF that data-server sends to devices. Where the two compilers differ, the RFC decides.

The compiler changes in a release of its own, with the protobuf as it is. This makes it possible to compare the output of both compilers and to explain every difference.

**Considered:** both compilers in one build, chosen by an option (rejected: two sets of behaviour to maintain); the compiler and the protobuf in one step (rejected: no comparison of the output, and a fault could come from either); more fixes in the `goyang` fork (rejected: its tree is the cause of most workarounds).
