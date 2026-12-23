# 12: Rebuild schemas from an older version

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A server that starts with a store from an earlier release rebuilds its schemas, so that no client gets values from the old compiler without a sign of it.

**Blocked by:** 10, 11

**Status:** ready-for-agent

- [ ] A stored schema has a format version; one without it is old
- [ ] An old schema is rebuilt from the file lists in the store
- [ ] Uploaded schemas are rebuilt too, from the files that the upload left on disk
- [ ] A store that is opened read-only is not rebuilt, and a warning is logged
- [ ] The rebuild respects the limit of ticket 10
- [ ] If the rebuild fails, for example because the files are gone, the old schema stays and an error is logged
- [ ] Replacing or deleting one schema does not make the load of another one fail. Badger blocks all writes while it drops a prefix ("Writes are blocked"), so two loads at once can fail today
- [ ] A stop during the rebuild leaves the old or the new schema, never a mix. Reload deletes the old schema before it adds the new one today, so it cannot be used as it is
- [ ] A schema with the current version is not compiled again at the start
