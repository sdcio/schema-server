# Fingerprint

This program records everything that schema-server returns for a set of models. It is used once, to compare the output of `goyang` with that of `yang-go`. It is not part of CI.

- `dump` loads a set into the persistent store and writes every node with all of its fields as text.
- `compare` reads two of these files and groups the differences by field.

The program uses only the interface of the store and the protobuf. The same source therefore also builds in an older version of schema-server.

## Get the models

Put the models into one directory, here `$MODELS`. Each row is one subdirectory of it, with the content of the given directory of the repository.

| Subdirectory | Repository | Commit | Directory | Release |
|---|---|---|---|---|
| `srlinux` | https://github.com/nokia/srlinux-yang-models | `3c947b32d22f86ea5673b1604ce6543ee0fefa92` | `srlinux-yang-models` | 24.3.1 |
| `srlinux-25.10` | https://github.com/nokia/srlinux-yang-models | `88426807fe17b7d03773be732f89a8c69ef75186` | `srlinux-yang-models` | 25.10.3 |
| `sros` | https://github.com/nokia/7x50_YangModels | `f4daa08b619a98afcf05a4f76dd8596bbedb6d64` | `YANG` | 25.7.R1 |
| `junos` | https://github.com/Juniper/yang | `7a619c35c7d59d87fc224d96bd215aaa4e02ed25` | `24.2/24.2R1.17/native/conf-and-rpcs` | 24.2R1.17 |
| `eos` | https://github.com/aristanetworks/yang | `f7fc5de3d80aa32de403f067b625dd8db633ca34` | `EOS-4.31.1F` | 4.31.1F |
| `standard` | https://github.com/YangModels/yang | `2827d0dae8946b7e3248cd4fc1db63e672229215` | `standard` | |
| `arista-yang-patch/EOS-4.31.1F` | https://github.com/sdcio/arista-yang-patch | `f6618f35a88691672c032be19c5efd33930d7c8b` | `EOS-4.31.1F` | 4.31.1F |

This function fetches one row, without the history and the rest of the repository:

```bash
fetch() { # subdirectory, repository, commit, directory
  local tmp; tmp=$(mktemp -d)
  git init -q "$tmp"
  git -C "$tmp" fetch -q --depth 1 --filter=blob:none "$2" "$3"
  git -C "$tmp" remote add origin "$2"
  git -C "$tmp" config remote.origin.promisor true
  git -C "$tmp" sparse-checkout set "$4"
  git -C "$tmp" checkout -q "$3"
  mkdir -p "$MODELS/$1" && cp -r "$tmp/$4/." "$MODELS/$1/" && rm -rf "$tmp"
}

fetch sros https://github.com/nokia/7x50_YangModels f4daa08b619a98afcf05a4f76dd8596bbedb6d64 YANG
```

## Write the files

schema-server compiles with `yang-go` now. The baselines of `goyang` come from a build of commit `d75761833129d0b2264ef25ef850b9d59ea2c7fa`, which added this program.

[sets.yaml](sets.yaml) has the files, directories and excludes of each set. Another file can be given with `--sets`.

```bash
go build -o /tmp/fingerprint ./tests/fingerprint
/tmp/fingerprint dump --models "$MODELS" --set sros-25.7.R1 -o sros-25.7.R1.txt.gz
```

With `goyang`, Juniper needs about 8 GB of memory and a minute, and the other sets less than 1 GB and 15 seconds.

Do not commit models or baselines. Write down the commit of schema-server next to the baselines.

## Compare

```bash
/tmp/fingerprint compare --examples 5 old.txt.gz new.txt.gz
```

The exit code is 1 if the files differ. `--examples 0` shows every difference.

A node that only one file has is counted for its module. Only the topmost of such nodes are shown. The lists of names in the parent, such as `children`, then differ as well.

## What is in the text

- **Fields:** a field that is not in the text has the empty value of the protobuf: `false`, `0` or an empty text or list.
- **Leaves:** they are nodes of their own, so the parent only has their names. If the copy in the parent is not the same as the node itself, the node has fields that start with `in_parent.` or `not_in_parent.`.
- **Order:** children, keys, fields, leaf-lists, mandatory children, children with defaults, case elements and references are sorted. All other lists keep the order of the store.
- **Order of keys:** it is lost, although the store returns the keys in the order of the `key` statement. Check it apart from this program.
- **`lookup_failed`:** the parent lists the node, but the store does not find it.
- **`unlisted`:** the store has the node, but the parent does not list it. The program finds this only for anydata and anyxml, by their names in the models. No baseline of `goyang` has such a node.

## What is not in the text

- **anydata and anyxml as a kind:** the store returns them as containers without children. The head of the text has the names of those in the models.
- **RPCs, actions and notifications:** the store does not have them. With `goyang` it has them as containers, those for RPCs without children.
- **Choices and cases as nodes:** they are only in `choice_info` of the parent. The nodes of a nested choice are elements of the outer case. With `goyang`, there is only the name of the nested choice.

## What `goyang` returns at random

Only Arista differs between runs. `arista-platform-augments` and `arista-sand-hardware-drop-counters` both add a container `arista` at `/openconfig-platform:components/component/integrated-circuit/pipeline-counters/drop/vendor`. One of them wins, and the nodes of the other are missing. There are two baselines for it. To check another set, run `dump` twice and compare the files.
