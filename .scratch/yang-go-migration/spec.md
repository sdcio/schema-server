# Migration from goyang to yang-go

Status: phase 1 implemented, not released

schema-server compiles YANG with a fork of `goyang` and works around its gaps in many places. This spec replaces it with `yang-go`, then replaces the protobuf contract and the store. Terms are defined in [CONTEXT.md](../../CONTEXT.md). The reasons for the two main decisions are in [ADR 0002](../../docs/adr/0002-compile-with-yang-go.md) and [ADR 0003](../../docs/adr/0003-separate-storage-and-transport.md).

## Goals

- Values that follow RFC 7950 and RFC 7951, not the behaviour of `goyang`.
- No `goyang` workarounds, and in the end no legacy in the contract.
- RPCs, actions and notifications available to data-server.
- Many schemas at once, including several of the size of Juniper, with fast lookups under constant load.

## Not in scope

- Filtering by `if-feature`. All nodes stay visible for now. It is planned for later, so the conditions must be kept.
- The use of `when`, RPCs and actions in data-server. Only the schema data for them is provided here.
- Overrides of diagnostic codes in the configuration.

## Order of work

| Phase | Content | Result |
|---|---|---|
| 0 | Changes in yang-go | A tagged release on GitHub |
| 1 | New compiler, current protobuf | A schema-server release; consumers do not change for the protobuf |
| 2 | New protobuf and new store | One coordinated release of schema-server, data-server, config-server, sdc-lite and sdctl |

There is no release with both compilers and no time with two versions of the protobuf in parallel.

## Phase 0: changes in yang-go

1. **Search paths:** an import that is not listed is looked up in search paths, as an include is today, and is added as an Import-Only Module, transitively.
2. **Promotion:** an imported module becomes implemented if an `augment`, a leafref `path` or a deviation of an implemented module refers to its nodes (RFC 7950 §5.6.5).
3. **Never implemented:** the caller can name files that must not be implemented. They still provide types and groupings. An augment into such a module and a deviation of it are skipped with a warning; a leafref into it has no target, also with a warning.
4. **Tolerances, only under `Tolerant`:** a bad `key` in a grouping that nothing uses (`arista-rcf` in Arista 4.31.1F), and whitespace around a default (`"10 "` in `sonic-asic-sensors`).

5. **More tolerances under `Tolerant`**, each with a warning: a deviation whose target does not exist is skipped, an `if-feature` with an undefined feature has no effect, and an import of a revision that is not there uses the newest one.

schema-server must depend on a tagged version. A local `replace` cannot be merged, so the work of phase 1 stays on one branch until yang-go has a tag.

## Phase 1: the new compiler

### Module selection

- `files` without `excludes` are Implemented Modules.
- `directories` are search paths. What is found there is import-only, or promoted by the rule above. A module whose nodes are wanted for their own sake belongs in `files`.
- An entry in `directories` that is a file also makes the directory of that file a search path, as today.
- The directory of a file in `files` is a search path too, as today.
- If an import names a revision that is not there, the newest one is used, with a warning.
- `excludes` keep a file out of the model. If an import or include needs it, it is used as a "never implemented" file, so that the model loads.
- Of several revisions of a module, the newest is implemented. `goyang` can pick an older one at random.
- The file system given to yang-go contains only the configured files and directories, never `/`. yang-go searches it for submodules: SR Linux took 14 s with `/` and 0.12 s with the model directory.

### Compilation and errors

- The policy is `Tolerant`.
- An error that remains means that there is no schema. The error of `CreateSchema` lists such diagnostics with file, line and code, up to 6 KB, because gRPC clients drop larger errors. The log has the rest. Users work around it with `excludes` or a patch module.
- Warnings are logged through `logr`, as a count for each code.
- At most two schemas are loaded at a time by default. The limit is configurable and does not affect queries.

### Values

| Value | Rule | Source |
|---|---|---|
| Module name and prefix | The module that uses the grouping, not the one that defines it | RFC 7950 §7.13, RFC 7951 §4 |
| Module of an identity from a submodule | The main module | RFC 7951 §4, §6.8 |
| Inverted patterns | Reported | RFC 7950 §9.4.6 |
| Elements of a case | The data nodes, also those of inner choices | RFC 7950 §7.9.2 |
| Typedef default | Not on a mandatory leaf | RFC 7950 §7.6.1 |
| Default of a key leaf | None | RFC 7950 §7.8.2 |
| Units | Those of the leaf, or else those of the typedef | RFC 7950 §7.3.3 for the leaf, not stated for the typedef |
| Ranges | An integer without a range gets the full range of its type | As today |
| Deviations | They change only their target, not other users of the same grouping | RFC 7950 §7.20.3 |
| Path of a leafref | A prefix decides which of several nodes with the same name is the target | RFC 7950 §6.4.1 |
| `not-supported` nodes | Hidden in children, keys, choices, mandatory lists and expanded paths, but still used to resolve the type of a leafref | |
| Leafref without a target | The target type is `string`, and a warning is logged | |
| Reference | May also list state leaves | |

- **Lookup of a hidden node:** the error says that the device does not support it.
- **Same name from several modules:** the node of the module of the parent wins, then the first by module name, with `ietf` and `iana` last. A warning is logged. Phase 2 removes this limit.
- **Modules of the root:** only Implemented Modules. `goyang` also lists those that are only imported.
- **Root:** `__root__` and one container for each module stay until phase 2.
- **RPCs and notifications:** they are left out in phase 1. Today they appear as containers, which nothing uses.

### Code

- All `goyang` workarounds are deleted: the synthetic tree, the reference annotations, leafref normalisation, the choice and case walks, the reading of `Extra`, and prefix resolution.
- The exported functions of `pkg/schema` that use `goyang` types change without a compatibility layer.
- The mapping to the current protobuf is in `pkg/schema`, which also selects the modules and reports the diagnostics. Phase 2 replaces only the mapping.

### Existing stores

The store has one format version. A store that has data but no version, or another version, is refused at the start, also if it is read-only, and nothing in it is changed. The error tells the user to delete the content of the directory and to create the schemas again. Nothing is migrated.

### Fingerprint

A program outside of CI writes the normalised protobuf output of the `goyang` build and of the new one, and compares them, once before the cutover. It covers SR Linux with native and OpenConfig models, SR OS, Juniper and Arista. Every difference must match a rule in this spec.

`goyang` cannot load every set, such as the OpenConfig models of SR Linux 25.10.3. Such a set is only checked to load with yang-go.

### Done when

- The fingerprint has no unexplained difference.
- The existing tests pass, and there are tests for each rule under Module selection and Values.
- The example `Schema` resources of config-server for SR Linux, SR OS, Juniper and Arista load.
- data-server has been tested against a real SR Linux with JSON_IETF. The changed module names alter what is sent: they concern about 2,400 of 12,000 nodes in 24.3.1.
- `goyang` is no longer in `go.mod`.

## Phase 2: the new contract and store

### Layers

1. **yang-go schema:** exists only while a schema is loaded.
2. **Internal node record:** what the store holds, one for each node. The store has a new format version, and one with another version is refused as in phase 1.
3. **Transport protobuf:** made from the record for each request, in one mapping package.

### Store

- There is one implementation, on disk by default. Tests and sdc-lite use the same one with its database in memory.
- A cache of recently used records is shared by all schemas and has a configurable size. If it is full, a lookup goes to the disk. It never compiles again.
- Schemas that are loaded stay available while others load.

### Messages

- One message for each kind: container, list, leaf, leaf-list, choice with its cases, anydata, anyxml, RPC, action and notification. Choices can be nested.
- The root is its own message with the modules. `__root__` is gone.
- Every node and every reference to a child has its module name.
- `must` and `when` have their text and a map from prefix to module.
- A leafref has its path as written and the path of its target.
- `if-feature` conditions are kept as text.

### Lookup

- A path element is `name` or `module:name`. A plain name works while it is unique. Otherwise the error lists the candidates.
- RPCs, actions and notifications use the same lookup, such as `/ietf-netconf:edit-config/input/target`. They are listed apart from data nodes.
- `ToPath` stays. `ExpandPath` is removed; its last use in data-server ended in February 2025.

### Diagnostics

`Diagnostic` has severity, code, file, line, path and text. The responses to create, reload and schema details have a list of them, and a failed load has them as error details. config-server can show them on the `Schema` resource.

### Cutover

- The new service has a new name, and the old one is deleted in the same release. An old client gets "unimplemented" instead of data that it misreads.
- The owner of sdc-tui, which is outside of the sdcio organisation, is told before the release.

### Done when

- All five projects work with the new service, and the old service, messages and mapping are deleted.
- Several schemas of the size of Juniper, under constant random lookups, are no slower than the store of today. The same program measures both on the same machine.

## Measurements

One run on one developer machine, for orientation. "Create" includes writing the store, "compile" does not.

| Models | Create today | Process today | Compile, yang-go | Heap kept, yang-go |
|---|---|---|---|---|
| SR Linux 25.10.3 | 0.7 s | 0.3 GB | 0.3 s | 13 MB |
| SR OS 25.7.R1 | 4.8 s | 0.8 GB | 1.5 s | 75 MB |
| Juniper 24.2R1.17 | 17.3 s | 7.6 GB | 4.3 s | 442 MB |

Random lookups in the store of today, with 55,000 paths of SR OS, no cache and no gRPC: 73,000 a second with one caller and 231,000 with eight, at a median of 11 and 12 µs.

## Related work

The branch `fix/augment-merge-schema-server` handles equal names from several modules for Cisco IOS-XR with `goyang`. Its rules for ambiguous names are the model for the lookup in phase 2. Its changes to `goyang` are not needed any more. IOS-XR has not been tested with yang-go.
