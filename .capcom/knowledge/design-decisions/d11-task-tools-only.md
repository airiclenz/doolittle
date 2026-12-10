---
title: "D11: the AI engine starts with task tools only; keep the tool set configurable"
labels: [decision, required]
---

Decided by the owner on 2026-12-10. The first version gives the assistant task tools only:
no shell access and no file editing.

The hub hands apogee its own tool registry (`Config.Tools`). apogee then uses that registry
as it is and adds none of its built-in shell, file or network tools; `spike-apogee-embed`
confirmed it on the wire (log on `q6-apogee-embedding`). So the tool set is configurable by
construction: it is whatever the hub registers. Whether the assistant later gets further
capabilities is still open (`q17-assistant-reach`); that would add tools to the registry, not
change this mechanism.
