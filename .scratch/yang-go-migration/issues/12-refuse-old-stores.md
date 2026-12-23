# 12: Refuse a store from another release

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A server that starts with a store from another release stops with an error that says what to do, so that no client gets values from the old compiler without a sign of it. The user clears the database and creates the schemas again; nothing is migrated.

**Blocked by:** 10, 11

**Status:** resolved

- [x] The store has one format version, and a new, empty store gets the current one
- [x] A store with data but no version, or with another version, is refused at the start, also if it is opened read-only
- [x] The error names the directory, says that another release wrote the store, and tells the user to delete its content and to create the schemas again
- [x] A refused store is not changed; the check runs before stray nodes are removed
- [x] The version is never taken for a schema or a node when these are listed, looked up or deleted
- [x] The README has the step for the upgrade
- [x] Replacing or deleting one schema does not make the load of another one fail ("Writes are blocked" of Badger). Fixed with ticket 09
