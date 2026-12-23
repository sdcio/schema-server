# 13: Load the vendor models and explain every difference

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** The output of the new build is compared with the baselines, once before the release. The result is a short report in this folder: each kind of difference, the rule in the spec that explains it, and how many nodes it concerns.

**Blocked by:** 01, 11; yang-go 04

**Status:** ready-for-agent

- [ ] No difference is left without a rule; a fault becomes a fix or a ticket that blocks the release
- [ ] The example `Schema` resources of config-server for SR Linux, SR OS, Juniper and Arista load, including Arista 4.33.0F
- [x] The OpenConfig models of SR Linux 25.10.3, which `goyang` cannot load, load with yang-go
- [x] The report has the load time and the peak memory of both builds
