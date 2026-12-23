# 04: Select modules from files, directories and excludes

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** The configuration of a schema decides which modules are part of it, by the rules under Module selection in the spec. A user who lists the files of a device and gives directories for imports gets the nodes of the files, and nothing else unless an implemented module refers to it.

**Blocked by:** 03; yang-go 01, 02 and 03

**Status:** ready-for-agent

- [ ] Files without excludes are implemented; a module that is only in a directory is import-only
- [ ] An imported module that is augmented, deviated or the target of a leafref is promoted
- [ ] An excluded file that an import or include needs is used, but adds no nodes
- [ ] The directory of a listed file is a search path too, as with `goyang`; other modules there are not implemented
- [ ] Of several revisions of a module, the newest is implemented, whatever the order of the files
- [ ] An entry in `directories` that is a file also makes its directory a search path
- [ ] The native models of SR Linux 25.10.3 load in about the time that yang-go alone needs
