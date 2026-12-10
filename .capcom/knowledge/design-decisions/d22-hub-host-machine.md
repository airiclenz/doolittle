---
title: "D22: the hub runs on a small always-on Linux machine, separate from the model server; v1 ships a systemd unit"
labels: [decision, required, deployment]
---

Required, decided by the owner on 2026-12-10. Answers `q7-hub-host-machine`.

The reference deployment is a small, low-power, always-on Linux machine, such as a Raspberry Pi 5,
that hosts the hub and its data repositories (`d19-spaces-single-user`). It is not the model
server and not a desktop or laptop.

- **Separate from the model server.** The hub reaches the model through its configured endpoint
  (`d21-assistant-model-latency`), so tasks stay available while the model server is busy,
  rebooting or swapping models (`d10-works-without-ai`), and the hub never competes with
  inference for the machine.
- **Always on** (`d4-hub-thin-clients`): the scheduler and remote clients need it.
- **Fast enough:** capcom's own measurement on a Raspberry Pi 5 (Note `building-blocks`): reads
  140 to 200 ms at 10,000 Issues.
- **First version:** Linux builds for arm64 and amd64, and a systemd unit (`hub-system-service`).
  Service files for macOS or Windows hosts are not excluded; whether they come is
  `q16-deployment-forms`'s question.
- Backing up its data repositories is the push-only remote or the host's own backup
  (`d14-personal-data-repo`).

Rejected: the model server as host (tasks go down with it), a desktop as host (not always on).
