---
title: "The product name is provisional (doolittle first, gumdrop-spider fallback): keep a rename cheap"
labels: [naming, rule]
---

The name is written in lower case like capcom and apogee and has an aviation or spaceflight
origin. The owner has not made a final decision (issue `q1-product-name`).

**First choice: doolittle.** Named after Jimmy Doolittle, the aviation pioneer who made the
first flight on instruments alone. The name reads as "do little", which is the promise of a
task manager with an AI doing the legwork. Keep the double "o".

**Fallback: gumdrop-spider.** The call signs of the two Apollo 9 spacecraft, the first
crewed flight on which command module and lunar module flew together. Gumdrop, the command
module, stays in orbit and brings the crew home: the datastore (capcom). Spider, the lunar
module, goes out and does the work: the AI (apogee). They only work as a pair. Whichever
name wins, Gumdrop and Spider can be used as internal component names.

## Rule: keep a rename cheap

A rename is possible under either name. Keep the name out of things that are expensive to
change: Go package names, API paths and file formats, where a neutral term works. Treat the
repository name, the Go module path and the binary name as provisional.

The check results for each candidate are in `name-check-results`; the full naming session
is in `naming-history`.
