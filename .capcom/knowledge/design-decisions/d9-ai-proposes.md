---
title: "D9: the AI proposes structured changes; the user approves them before they apply"
labels: [decision, working-assumption]
---

Working assumption. The AI's write tools record structured changes into a proposal instead
of writing them. The proposal waits in the hub until the user accepts it, in whole or in
part, and only then do its changes apply. There is no apogee approval step: the write tools
declare themselves read-only, so apogee asks no Approver before a call runs.
`q17-assistant-reach` may change the approval model.
