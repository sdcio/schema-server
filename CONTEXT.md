# schema-server

Compiles the YANG models of network devices and answers questions about their nodes for data-server and other clients.

## Language

### Models

**Schema**:
The compiled YANG models of one device type and release, identified by name, vendor and version.
_Avoid_: Model, YANG set

**Implemented Module**:
A module whose data nodes, RPCs and notifications are part of the **Schema**.
_Avoid_: Main module, active module

**Import-Only Module**:
A module that other modules use for types, groupings and identities, and whose nodes are not part of the **Schema**.
_Avoid_: Dependency, library module

**Promotion**:
The change of an imported module to an **Implemented Module** because an implemented one augments, deviates or points to its nodes.

**Excluded Module**:
A module that is never an **Implemented Module**. It may still serve as an **Import-Only Module** if the **Schema** cannot load without it.
_Avoid_: Ignored module, removed module

**Search Path**:
A place where imports and includes are looked up. Being there does not make a module part of the **Schema**.
_Avoid_: Models directory

**Diagnostic**:
A finding of the compiler about a model, with severity, code and place.
_Avoid_: Parse error, log line

### Nodes

**Data Node**:
A container, list, leaf, leaf-list, anydata or anyxml, which can have an instance on the device. Choices, cases and RPCs are not data nodes.
_Avoid_: Entry, element

**Unsupported Node**:
A node that a deviation of the vendor marks as `not-supported`. It is hidden from clients.
_Avoid_: Deleted node

**Qualified Name**:
The name of a node with that of its module, as in `ietf-interfaces:interfaces`. The module is the one the node belongs to, not the one whose grouping defines it.
_Avoid_: Prefixed name

**Node Record**:
What schema-server stores about one node, independent of how it is sent to clients.
_Avoid_: Schema element
