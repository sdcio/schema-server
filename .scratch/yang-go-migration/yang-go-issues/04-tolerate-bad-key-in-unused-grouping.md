# Tolerate a bad key in an unused grouping

Status: implemented in yang-go
Blocked by: none

## What

`arista-rcf-rcf-open-config.yang` lines 41 and 61 in Arista 4.31.1F name a key leaf that is not in the list, in groupings that nothing uses. `goyang` loads it. Under `Tolerant`, report this as a warning if the grouping is not used. A used grouping keeps the error.

## Done when

- The Arista 4.31.1F set of the example in config-server compiles under `Tolerant` without excluding `arista-rcf`.
- `Strict`, and a used grouping under `Tolerant`, still give an error.
