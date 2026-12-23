# 14: Test with data-server on a device and release

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** The release of phase 1. data-server configures a real SR Linux through the new schema-server with JSON_IETF, since the changed module names alter what is sent. This needs a person with a lab, and the tagged release of yang-go.

**Blocked by:** 10, 12, 13; a tagged release of yang-go, with yang-go 05

**Status:** ready-for-human

- [ ] `go.mod` requires the tagged version and has no local `replace`
- [ ] data-server passes its own tests with the new schema-server
- [ ] Reading and writing work on an SR Linux with JSON_IETF, including nodes whose module name changed
- [ ] The release notes name the changed values, the meaning of `directories`, and tell users to clear the database of the schema store and to create their schemas again
