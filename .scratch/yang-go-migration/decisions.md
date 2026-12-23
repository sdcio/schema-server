# yang-go migration: decisions

Working notes of the grilling. The confirmed result is `spec.md`.

## Settled in round 1

- **Module types:** `files` are Implemented Modules, imports found through `directories` are Import-Only Modules. The newest revision of a module is implemented. An imported module that an augment, leafref path or deviation of an implemented module refers to is implemented too (RFC 7950 section 5.6.5).
- **Imports:** yang-go resolves imports itself from the search directories. The caller does not compute the set.
- **Model faults that load today:** yang-go tolerates, under `Tolerant`, bad keys in unused groupings (`arista-rcf`, Arista 4.31.1F) and whitespace around a default (SONiC). Every other error means no schema.
- **Leafref without a target:** the schema loads, the target type is `string`, and a warning is logged.
- **Values:** the RFCs decide, not the `goyang` output. See the table below.
- **Protobuf:** may change. This replaces the earlier decision that the external contract stays as it is.
- **RPCs, actions and notifications:** must be available. data-server will need them soon.
- **Fingerprint:** SR Linux, SR OS, Juniper and Arista, once before the cutover. Every difference has to be on the agreed list.
- **Documents:** ADRs in `docs/adr/`, terms in `CONTEXT.md`, the spec, tickets and working notes in `.scratch/`.

## Settled in round 2

- **Excludes:** an excluded file is not part of the model, but can still be used if an import or include needs it. What makes the model load takes priority.
- **`not-supported` nodes:** hidden. A lookup of exactly such a path fails with an error that says that the device does not support it.
- **Order of work:** step 1 changes the compiler and keeps the current protobuf through a temporary mapper, runs the fingerprint and is released. Step 2 brings the new protobuf, moves the consumers and deletes the mapper.
- **Transport and internal view are separate.** Protobuf appears only in a mapping package at the edge.
- **Storage:** many schemas can be loaded, also several of the size of Juniper, so they do not all stay in memory. Stored data is not transport protobuf. See round 3.
- **Names:** nodes and child references carry their module name, and paths accept `module:name`. A plain name works while it is unique; otherwise the error lists the candidates. In step 1, one node wins predictably and a warning is logged.
- **Messages:** one per kind of node, and an own message for the root, so `__root__` disappears.
- **RPCs, actions and notifications:** in step 2, through the same lookup, listed apart from data nodes.

## Settled in round 3

- **Diagnostics:** create, reload and schema details return structured diagnostics in the new protobuf. No configurable overrides.
- **Excluded but needed:** an excluded module only provides types and groupings. An augment into it and a deviation of it are skipped with a warning, a leafref into it falls back to `string`.
- **Layers:** the yang-go schema exists only while loading; the internal node record is what the store holds, with a format version; the transport protobuf is created per request.
- **`ExpandPath`** is removed, `ToPath` stays.
- **Expressions:** `must` and `when` carry text and a map from prefix to module. Leafrefs carry their path and that of the target.
- **`if-feature`:** unfiltered for now. Filtering is planned for later, so the design must not prevent it.
- **Protobuf change:** big bang, no second version in parallel.
- **yang-go:** the changes needed there are tickets in its `.scratch`, done and tagged before step 1.

## Settled in the final round

- **Store:** one implementation, on disk by default, with an in-memory database for tests and sdc-lite. A cache of node records with a configurable size is shared by all schemas. At most two schemas load at a time, configurable; queries are not limited.
- **Two steps stay:** first the compiler, then the protobuf. "Big bang" means one coordinated release for the protobuf.
- **New service name** in step 2, so that old clients fail with "unimplemented". The owner of sdc-tui is told before.

The confirmed result is in `spec.md` in this folder. If the two differ, the spec is right.

## Values checked against the RFCs

| Change | Source | Result |
|---|---|---|
| Nodes of a grouping get the module that uses it | RFC 7950 7.13, RFC 7951 4 | required |
| Nodes and identities of a submodule get the name of its module | RFC 7951 4, 6.8 | required |
| `invert-match` is reported | RFC 7950 9.4.6 | required |
| Cases list data nodes, not the name of an inner choice | RFC 7950 7.9.2 | required, as far as data nodes are meant |
| No typedef default on a mandatory leaf | RFC 7950 7.6.1 | required |
| No default on a key leaf | RFC 7950 7.8.2 | required |
| `units` inherited from a typedef | RFC 7950 7.3.3 | not stated for the leaf; harmless |

## Measured

Compiled with yang-go under `Tolerant`; heap that the schema keeps after compilation.

| Models | Compile time | Heap |
|---|---|---|
| SR Linux 25.10.3 | 0.3 s | 13 MB |
| SR OS 25.7.R1 | 1.5 s | 75 MB |
| Juniper 24.2R1.17 | 4.3 s | 442 MB |

Today's persistent store for comparison. The process size includes `goyang`.

| Models | Create | Process | Lookup |
|---|---|---|---|
| SR Linux 25.10.3 | 0.7 s | 280 MB | 45 us |
| SR OS 25.7.R1 | 4.8 s | 779 MB | 13 us |
| Juniper 24.2R1.17 | 17.3 s | 7.6 GB | 14 us |

Random lookups in today's store, SR OS 25.7.R1, 55,000 paths, no cache in front:

| Callers | Lookups per second | Median | 99th percentile |
|---|---|---|---|
| 1 | 73,000 | 11 us | 48 us |
| 8 | 231,000 | 12 us | 0.5 ms |

## Settled during the implementation

- **Import of a revision that is not there:** the referenced revision is used if it is available, otherwise the newest one, with a warning.
- **Newest revision:** a module in `files` wins over a newer one that is only in a directory. Among those in directories, the newest wins.
- **Leafrefs from an imported type:** a leaf of an implemented module whose type comes from another module, such as `if:interface-ref`, promotes the module that the path refers to. `excludes` can prevent it.
- **Two more tolerances**, besides those of round 1: a deviation whose target does not exist is skipped, and an `if-feature` with an undefined feature has no effect. Both give a warning. The examples of config-server for SR Linux 24.10.1 and OcNOS need them. The patch for SR Linux needs a correction as well, because a skipped deviation has no effect.
- **Stores of earlier releases** are refused, and the user clears the database and creates the schemas again. This replaces the rebuild that was agreed in round 1. The format version is one for the whole store.
- **Bugs of the stores** that are not caused by the compiler are fixed on `main`.
