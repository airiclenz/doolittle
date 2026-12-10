---
title: "Before changing the design: which decisions are required, which are working assumptions, and who decides"
labels: [decision, process]
---

The design is not finished. Apart from the decisions marked **required**, everything is a
starting position that the owner expects to discuss and change.

- Each decision is a child Note of this one, labelled `required` (stated by the owner) or
  `working-assumption` (proposed in the first design session, open to revision).
- Challenge working assumptions when the sibling repositories (capcom, apogee) or new
  information suggest something better. Raise that with the owner; never deviate silently.
- Open questions are Issues with ids `q1-...` to `q18-...`, below `open-questions`, in
  status `parked` until the owner decides. Work through them with the owner: research the
  options, lay out the trade-offs and make a recommendation. The decision is the owner's.
- Record each outcome as a Note here (a new decision, or an update to an existing one),
  then close the question issue and move the issues that waited on it forward.
- File issues for work that is settled; work that depends on an open question waits on
  that question's issue.

Most likely to change: `d3-remote-via-tailscale` and `d7-tailnet-no-accounts` depend on how
remote access is solved (`q18-remote-access`); `d7-tailnet-no-accounts` and
`d11-task-tools-only` depend on the undecided scope (`q16` and `q17`; `q15` is decided in `d19-spaces-single-user`).
