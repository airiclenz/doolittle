---
title: "D8: task operations are defined once and serve REST, the AI engine and MCP"
labels: [decision, working-assumption]
---

Working assumption. Task operations (create, update, query, plan and so on) are defined
once. The UI calls them over REST, the embedded AI engine receives them as its tools, and
external agents reach them over MCP.
