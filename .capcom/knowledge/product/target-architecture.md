---
title: "The target architecture: one hub service with thin clients"
labels: [product, architecture]
---

A first draft from the design session, open to change. It rests on the working assumptions
`d4-hub-thin-clients` to `d8-one-operation-layer`.

```
Desktop app          Mobile app (later)        Other agents
(Mac/Win/Linux)      (over Tailscale)          (any MCP client)
      |                     |                        |
      +---------------------+------------------------+
                            |
        +-------------------v--------------------+
        |  Hub service: one Go binary, tailnet   |
        |                                        |
        |  API layer: REST, event stream, MCP    |
        |                                        |
        |  Task core      AI engine   Scheduler  |
        |  (capcom)       (apogee)    (reminders,|
        |                             briefings) |
        +------|--------------|------------------+
               |              |
        Task store        LLM server
        (markdown in git) (local llama.cpp)
```

- **Clients** hold no business logic and no authoritative data. They render state and send
  operations to the hub.
- **Hub service** owns the data and the AI. It is the only component that touches the task
  store or the model server.
- **Task core** wraps capcom and adds what a personal task manager needs on top.
- **AI engine** is the embedded apogee engine, restricted to task operations.
- **Scheduler** triggers reminders and recurring AI runs such as a daily plan.

Option (c) of issue `q18-remote-access` (each device keeps a full copy and syncs it) would
replace this hub-centred shape.
