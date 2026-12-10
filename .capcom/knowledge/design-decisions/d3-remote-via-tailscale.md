---
title: "D3: remote and mobile access goes through Tailscale, but the hub must not depend on it"
labels: [decision, working-assumption]
---

Working assumption. This is the owner's working thesis, not a requirement. Design the hub
so that it does not depend on Tailscale specifically: it should work behind any private
network or tunnel. Open: `q18-remote-access`.
