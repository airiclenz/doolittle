---
title: "D12: the frontend is a TypeScript web app served by the hub"
labels: [decision, working-assumption]
---

Working assumption. A browser tab is the first client on all three desktop platforms. 


## Framework

Decided by the owner on 2026-12-10, answering `q10-frontend-framework` (required): **React with
Vite**, built to a static single-page app that the hub embeds and serves. No server-side rendering
and no Node at runtime, so no Next.js or similar framework.

Reasons: the largest ecosystem for keyboard-first use and re-ordering, the framework AI agents
write most reliably, and React Native stays open as a mobile fallback should
`evaluate-tauri-mobile` reject Tauri. Libraries named while deciding, not yet chosen:
cmdk (command palette), dnd-kit (re-ordering), TanStack Query (server state with the event
stream). `frontend-setup` picks them.

Rejected: Svelte 5 (smaller ecosystem, less agent fluency, no native-mobile path), SolidJS (the
same, more so).
