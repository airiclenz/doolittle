---
title: "D7: first version listens on the tailnet only and has no accounts; keep the actor explicit"
labels: [decision, working-assumption]
---

Working assumption for the first version. The hub listens only on the Tailscale interface,
and Tailscale membership is the authentication.

- Keep the notion of "who is acting" explicit in the operation layer, so that users or
  accounts can be added later if `q15-multi-user` or `q16-deployment-forms` go
  that way.
- If `q18-remote-access` moves away from a private network, the hub needs authentication of
  its own (for example a per-device token). Do not build anything that assumes the network
  is the only gate.


Q15 is decided (`d19-spaces-single-user`): no accounts in the first version. Besides the actor,
every operation also names a space. A second person would come in as a person behind each
device's credential, with access to some spaces.
