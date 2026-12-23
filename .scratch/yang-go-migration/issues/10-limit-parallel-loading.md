# 10: Limit how many schemas load at once

**Spec:** [Migration from goyang to yang-go](../spec.md), phase 1

**What to build:** A server with many schemas loads at most two at a time, so that memory stays limited. The number can be configured. This does not depend on the compiler.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] The limit applies to the start of the server, and to creating, reloading and uploading a schema
- [ ] The default is two, and the option is documented and checked
- [ ] After the start, lookups in loaded schemas work while others load. The server still answers only when all configured schemas are loaded, as today
- [ ] A request that waits ends when its context is cancelled or the time limit for calls (one minute by default) is reached, and the error says that it was waiting
