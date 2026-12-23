# Fingerprint report

This report compares the `goyang` build (commit `35fb5b8`) with the `yang-go` build (commit `8de1b08`, `yang-go` commit `9829829`). The points that it found are closed, and the sets were loaded again with `yang-go` commit `7aa7ac7`: only the default of the key leaf has changed. The models are those of [tests/fingerprint](../../tests/fingerprint/README.md).

## Result

- Every difference in the six sets has an explanation. The rules are in the table of the spec.
- One fault was found and fixed: a key leaf with its own `default` still reported it. Both builds did this, so the comparison does not show it.
- The example resource for SR Linux 24.10.1 loads, but one deviation of the patch of sdcio is skipped, because its path is wrong.
- The other examples for SR OS, Juniper and Arista load, and so do the OpenConfig models of SR Linux 25.10.3.
- The new build is faster and needs less memory for each set.

## How it was checked

A third compiler, `pyang` 2.6.1, compiled each set. A throwaway program compared every node of the new build with it, not only the nodes that differ. It checked: module, prefix, namespace, kind, config, type, patterns, identities, target type of leafrefs, units, default, mandatory, min and max elements, keys and their order, choices and cases, and references. It then checked each single difference against its rule. For example, the old module name must be the module that defines the grouping, and the new one the module that `pyang` gives.

- **SR Linux, SR OS, Juniper:** the new build and `pyang` agree on every value.
- **Arista:** they agree except where `pyang` refuses a deviation of the sdcio patch that deletes `type` or `mandatory`, or reports its leafref to `sequence-id` as an error. These places were checked by hand in the YANG source. One value was wrong, see [Open](#open).
- **Not checked with `pyang`:** `must`, `if-feature`, ranges, lengths, enums, bits, presence, order of entries and descriptions. Both builds return the same for them, except for the descriptions in the row "Same name from two modules".

## Differences

The numbers are nodes. A node can be in several rows. Arista is compared with the baseline `platform-augments`. The other baseline differs only in the row "Same name from two modules" and in 6 nodes fewer for "Module that uses the grouping".

| Difference | SR Linux 24.3.1 native | SR Linux 24.3.1 OpenConfig | SR Linux 25.10.3 native | SR OS 25.7.R1 | Juniper 24.2R1.17 | Arista 4.31.1F |
|---|---|---|---|---|---|---|
| Module that uses the grouping | 2062 | 6980 | 2468 | 0 | 0 | 8398 |
| Main module instead of submodule | 354 | 512 | 354 | 0 | 0 | 528 |
| Module of an identity of a submodule | 0 | 8 | 0 | 0 | 0 | 10 |
| Units of the typedef | 64 | 364 | 76 | 1233 | 0 | 406 |
| Units of the leaf itself | 670 | 654 | 992 | 9172 | 21998 | 881 |
| Inverted patterns | 0 | 0 | 92 | 0 | 0 | 0 |
| References from state leaves | 20 | 348 | 32 | 63 | 0 | 444 |
| Typedef default of a key leaf | 0 | 0 | 2 | 51 | 0 | 5 |
| Elements of a case | 0 | 0 | 0 | 0 | 48 | 0 |
| Modules that are only imported, with their nodes | 6 | 39 | 6 | 56 | 1 | 2 |
| RPCs | 0 | 0 | 0 | 0 | 0 | 13 |
| `max-elements` of a deviation | 0 | 0 | 0 | 0 | 0 | 31 |
| Target of a leafref in another module | 0 | 0 | 0 | 0 | 0 | 2 |
| Same name from two modules | 0 | 0 | 0 | 0 | 0 | 0 or 72 |

The list of modules in the root and the list of children of `ietf-netconf` also differ. This follows from the modules and RPCs that are gone.

### Rules and examples

- **Module that uses the grouping:** RFC 7950 7.13. Name and prefix change, and in 4 nodes of both OpenConfig sets also the namespace. `/openconfig-acl:acl/acl-sets/acl-set/acl-entries/acl-entry/input-interface/interface-ref` was in `openconfig-interfaces` and is now in `openconfig-acl`.
- **Main module instead of submodule:** RFC 7951 4. `/openconfig-qos:qos/queues` had the name of a submodule and is now in `openconfig-qos`. This also changes the prefix if the submodule has another one, as in `srl_nokia-ospf-lsdb`.
- **Module of an identity of a submodule:** the identities of `openconfig-bgp-errors` are now in `openconfig-bgp-types`, the module that it belongs to.
- **Units of the typedef:** `/openconfig-system:system/cpus/cpu/state/nice/max-time` now has `nanoseconds`.
- **Units of the leaf itself:** the old build returned no units for any leaf. `/srl_nokia-acl:acl/policers/policer/max-burst` has `units "bytes"` in the YANG source and now returns it. RFC 7950 7.3.3.
- **Inverted patterns:** `/srl_nokia-system:system/srv6/default-source-address` has two patterns, and the one with `invert-match` is now marked.
- **References from state leaves:** no reference is lost. Every new one comes from a leaf or leaf-list with `config false`. `/srl_nokia-interfaces:interface/name` is an example.
- **Typedef default of a key leaf:** RFC 7950 7.8.2. All 58 leaves are keys, and the old default came from the typedef. `/nokia-state:state/mvpn-extranet/source-mvpn` is an example.
- **Elements of a case:** the name of an inner choice is replaced by its data nodes. In `/junos-conf-root:configuration/dynamic-profiles/interfaces/interface`, `per-unit-scheduler-choice` is now `per-unit-scheduler` and `no-per-unit-scheduler`.
- **Modules that are only imported:** none of them is in `files`, and no implemented module refers to their nodes. Examples are `junos-common-types` and `ietf-interfaces` in the OpenConfig models of SR Linux. For Arista, `ietf-interfaces` and `ietf-netconf` stay, because they are promoted.
- **RPCs:** all 13 are RPCs of `ietf-netconf`, such as `/ietf-netconf:commit`.
- **`max-elements` of a deviation:** RFC 7950 7.20.3. A deviation changes only its target. `goyang` also changed other users of the same grouping. A deviation limits `/openconfig-system:system/dns/config/search` to 6, and `goyang` also limited `/openconfig-access-points:access-points/access-point/system/dns/config/search`. For all 31 nodes, a deviated node from the same line of YANG has the old value.
- **Target of a leafref in another module:** RFC 7950 6.4.1. `higher-layer-if` and `lower-layer-if` in `/ietf-interfaces:interfaces/interface` refer to `/if:interfaces/if:interface/if:name`. `goyang` ignored the prefix and used the `name` of `openconfig-interfaces`. The target type is now `string`, as in `ietf-interfaces`.
- **Same name from two modules:** `arista-platform-augments` and `arista-sand-hardware-drop-counters` both add a container `arista` below `/openconfig-platform:components/component/integrated-circuit/pipeline-counters/drop/vendor`. The first by module name now always wins. `goyang` picked one at random. In one baseline it is the same one. In the other, 64 nodes are gone, 2 are new and 6 have changed.

## Example resources of config-server

The files were laid out as config-server does it, with the same files, directories and excludes.

| Resource | `yang-go` | `goyang` |
|---|---|---|
| SR Linux 24.10.1 | loads, a deviation is skipped | loads |
| SR OS 24.10.R1 | loads | loads |
| Juniper EX, MX, NFX, QFX 23.2R1 | all load | all load |
| Arista 4.31.1F | loads | loads |
| Arista 4.33.0F | loads | loads |
| IP Infusion OcNOS SP 7.0.0 | loads, a feature is not defined | loads |
| OpenConfig of SR Linux 25.10.3, no example resource | loads | fails |

Two resources failed at first. They load since `yang-go` accepts both faults with a warning.

**SR Linux 24.10.1:** the error was

```
deviations/srl_nokia/models/network-instance/srl_nokia-bgp-evpn-deviations.yang:26: there is no node
"/srl_nokia-netinst:network-instance/srl_nokia-netinst:protocols/srl_nokia-netinst:bgp-evpn/srl_nokia-netinst:bgp-instance/srl_nokia-netinst:id" (unknown_child_name)
```

- The nodes `bgp-instance` and `id` come from an augment of `srl_nokia-bgp-evpn`, so they need its prefix. The patch uses that of `srl_nokia-network-instance`. `pyang` reports the same error. `goyang` ignores prefixes and applies the deviation.
- With the correct prefix and import in a copy, the resource loads, and the leafref is the one that the patch wants.
- With an exclude for this file it also loads, but the patch is then missing.
- The branches `v24.10`, `v24.10system0prefixcount`, `v25.3` and `v25.7` of `srlinux-yang-patch` have the same path.

**IP Infusion OcNOS SP 7.0.0:** the ticket does not ask for it. The error was

```
ipi/system/ipi-bgnos-update-notifications.yang:60: feature "feature-list:HAVE_BGNOS_CUSTOM" is not defined (unknown_feature)
```

- No file in the directory that the resource takes from the vendor defines this feature. The module asks for a revision of `feature-list` that is not there either.
- Only a notification uses it, and phase 1 leaves out notifications. With an exclude for this file the resource loads.

**OpenConfig of SR Linux 25.10.3:** `openconfig-srl-deviations` imports `srl_nokia-common`, so `srl_nokia/models` must be in `directories`, next to `ietf` and `iana`. Without it, both builds report the missing module. With it, `goyang` still fails: "tried to deviate delete a default statement with a non-matching keyword". The new build has 4763 nodes, and `pyang` agrees with all their values.

## Time and memory

`CreateSchema` with the persistent store, from the call to its return. One process for each run and one run at a time. The values are the median of three runs. Juniper has two runs, and the table shows both. The memory is the peak of the process. Other work ran on the machine at the same time.

| Set | Time, `goyang` | Time, `yang-go` | Peak, `goyang` | Peak, `yang-go` |
|---|---|---|---|---|
| SR Linux 24.3.1 native | 0.50 s | 0.29 s | 182 MB | 139 MB |
| SR Linux 24.3.1 OpenConfig | 0.50 s | 0.26 s | 189 MB | 136 MB |
| SR Linux 25.10.3 native | 0.74 s | 0.41 s | 239 MB | 157 MB |
| SR OS 25.7.R1 | 4.62 s | 2.80 s | 846 MB | 527 MB |
| Juniper 24.2R1.17 | 17.4 s, 17.2 s | 15.0 s, 14.8 s | 7.7 GB, 7.3 GB | 2.2 GB, 2.4 GB |
| Arista 4.31.1F | 0.70 s | 0.36 s | 243 MB | 148 MB |

One of the runs for SR Linux 24.3.1 native with `yang-go` had a peak of 214 MB. Five more runs had 138 to 139 MB.

In the Juniper examples, about two thirds of the time is spent writing the store.

## Open

**The patch for SR Linux** needs the correct prefix in `srlinux-yang-patch`. Until then, its deviation of the leafref `id` has no effect. The log of schema-server has only the number of such warnings; the debug log names the deviation.

## Closed since the check

- **SR Linux 24.10.1 and OcNOS:** `yang-go` skips a deviation without a target, and an undefined feature has no effect.
- **Default of a key leaf:** a key with a `default` statement of its own still reported it. RFC 7950 7.8.2 says that it is ignored. It concerned one node of Arista, `/openconfig-interfaces:interfaces/interface/subinterfaces/subinterface/index`.
- **The spec** has rows for the three kinds of differences that had none.
