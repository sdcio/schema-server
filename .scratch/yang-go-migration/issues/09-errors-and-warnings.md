# 09: Useful errors and warnings when a schema loads

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A user whose models have an error sees in the response of `CreateSchema` what is wrong and where. Findings that do not stop the load are logged.

**Blocked by:** 03

**Status:** resolved

- [x] Models are compiled with the `Tolerant` policy
- [x] If errors remain, there is no schema, and the error lists them with file, line and code, up to 6 KB; the log has the rest
- [x] Warnings are logged through `logr` as a count for each code
- [x] A failed load leaves nothing behind in either store, also if it fails while the persistent store is written
