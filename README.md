# SCHEMA-SERVER

## build

```shell
make build
```

## run the server

```shell
./bin/schema-server
```

## upgrade to a release with yang-go

This release compiles the models with yang-go and does not use a persistent schema store of an earlier one. The server then does not start, and the error names the directory of the store.

1. Stop the server.
2. Delete the content of the directory that `path` of the `schema-store` names.
3. Start the new release. It loads the schemas in the configuration.
4. Create and upload all other schemas again.

Do the same before you go back to an earlier release. It does not check who wrote the store and would use the schemas of this one.

## choose the models of a schema

A schema in the configuration, and in a request to create one, has three lists of paths. [schema-server.yaml](schema-server.yaml) has examples.

```yaml
- name: srl
  vendor: Nokia
  version: 23.10.1
  files:
    - ./lab/common/yang/srl-23.10.1/srl_nokia/models
  directories:
    - ./lab/common/yang/srl-23.10.1/ietf
    - ./lab/common/yang/srl-23.10.1/openconfig/extensions
    - ./lab/common/yang/srl-23.10.1/openconfig/openconfig-extensions.yang
  excludes:
    - .*tools.*
```

- **`files`** are the modules of the device. All of them are part of the schema. A directory stands for all `.yang` files in and below it.
- **`directories`** are where imports and includes are looked up. A module that is only there provides types, groupings and identities, but its nodes are not part of the schema. If you want its nodes, list it in `files`.
- **`excludes`** are regular expressions. They match any part of the path of a file, not the name of the module. An excluded file is not part of the schema.

Some details:

- A module that is only in `directories` becomes part of the schema if a module of the schema augments it, deviates it, or has a leafref to one of its nodes. `excludes` prevents this.
- If an import needs an excluded file, the file is still used for its types, groupings and identities. Augments and deviations of it are skipped, and a leafref into it has the target type `string`.
- `directories` are also searched below. If an entry is a file, the directory of that file is searched. The directory of each file in `files` is searched too, but not the directories below it.
- If `files` has several revisions of a module, the newest one is part of the schema. A module in `files` wins over a newer revision in `directories`.
- If an import names a revision that is not there, the newest one is used.

If the models have an error, there is no schema, and the message names the files and lines. Exclude the broken file, or exclude it and list a corrected copy in `files`.

## run the client

### srl

```shell
# schema
version=23.3.2
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface[name=ethernet-1/1]/subinterface"
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface[name=ethernet-1/1]/subinterface" --all
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/acl/cpm-filter/ipv4-filter/entry/action/accept/rate-limit/system-cpu-policer"
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface/qos/output/scheduler"
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface/qos/output/scheduler/scheduler-policy"
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface/qos/output/scheduler/tier"
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface/qos/output/scheduler/tier/node"
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface/qos/output/scheduler/tier/node[node-number=*]"
bin/schemac schema get --name srl --version $version --vendor Nokia --path "/interface/qos/output/scheduler/tier/node/node-number"

bin/schemac schema to-path --name srl --version $version --vendor Nokia --cp interface,mgmt0,admin-state
bin/schemac schema to-path --name srl --version $version --vendor Nokia --cp acl,cpm-filter,ipv4-filter,entry,1,action,accept,rate-limit,system-cpu-policer
bin/schemac schema expand --name srl --version $version --vendor Nokia --path "interface[name=ethernet-1/1]"
bin/schemac schema expand --name srl --version $version --vendor Nokia --path "/interface/qos"
#
bin/schemac schema bench --name srl --version $version --vendor Nokia --path /
```

### SROS

```shell
bin/schemac schema get --name sros --version 22.10 --vendor Nokia --path /configure/system/name
bin/schemac schema get --name sros --version 22.10 --vendor Nokia --path /configure/service
bin/schemac schema get --name sros --version 22.10 --vendor Nokia --path /configure/filter/ip-filter/entry/match

bin/schemac schema to-path --name sros --version 22.10 --vendor Nokia --cp configure,service,vprn,srv1,interface
bin/schemac schema to-path --name sros --version 22.10 --vendor Nokia --cp configure,filter,ip-filter,filter-1,entry,1,action,nat
bin/schemac schema to-path --name sros --version 22.10 --vendor Nokia --path configure,filter,ip-filter,f1,entry,1,match

bin/schemac schema expand --name sros --version 22.10 --vendor Nokia --path /configure/service --xpath
bin/schemac schema expand --name sros --version 22.10 --vendor Nokia --path /configure/filter/ip-filter --xpath
#
bin/schemac schema bench --name sros --version 22.10 --vendor Nokia --path /configure
```

```shell
bin/schemac schema upload --name sros --version 22.10 --vendor Nokia \
--file lab/common/yang/sros_22.10/YANG/nokia-combined/ \
--dir lab/common/yang/sros_22.10/YANG
```

## License and Code of Conduct

Code is under the [Apache License 2.0](LICENSE), documentation is [CC BY 4.0](LICENSE-documentation).

The SDC project is following the [CNCF Code of Conduct](https://github.com/cncf/foundation/blob/main/code-of-conduct.md). More information and links about the CNCF Code of Conduct are [here](code-of-conduct.md).