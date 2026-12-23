# Separate the stored schema from the transport protobuf

The persistent store holds finished protobuf messages, so every change of the contract also changes the stored data. schema-server will have three layers: the yang-go schema, which exists only while loading; an internal node record, which the store holds; and the transport protobuf, which is made for each request.

Schemas stay on disk because a server can have many of them at once. A compiled Juniper schema keeps about 440 MB in memory, and lookups on disk take about 10 to 20 µs. A cache of limited size holds the records in use.

**Considered:** the compiled yang-go schemas in memory without a store (rejected: too much memory with many large schemas); compiled schemas in memory, dropped and compiled again on demand (rejected: seconds of delay for a lookup); protobuf messages in the store as today (rejected: ties storage to the contract). The price of this decision is a third model and its mapping.
