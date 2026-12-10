# doolittle: project brief

**Name:** doolittle (first choice) or gumdrop-spider (fallback). Not final; see
"The name" below and Q1
**What it is:** a personal AI task manager built on capcom and apogee
**Owner:** Airic Lenz
**Status:** Design in progress. This document captures the first design session and is
the starting point for continuing that work in this repository.
**Date:** 2026-12-10

## How to use this document

This brief is written for a coding agent that initialises this repository, continues
the design work together with the owner, and files capcom issues as the design settles.

The design is not finished. Apart from the few items marked **Required**, everything
here is a starting position that the owner expects to discuss and change.

- Sections 1 to 4 describe the product idea and a first architecture. Treat them as a
  draft to refine, not a specification.
- Section 5 lists decisions. Each one is marked **Required** (stated by the owner) or
  **Working assumption** (proposed in the first session, open to revision). Challenge
  working assumptions when the sibling repositories or new information suggest
  something better, and raise that with the owner rather than deviating silently.
- Section 6 lists open questions. Work through these with the owner: research options,
  lay out trade-offs and make a recommendation. The decision is the owner's. Record
  each outcome as a capcom note and update this brief.
- Section 7 lists the next steps, grouped into phases, at roughly issue granularity.
  File issues for work that is settled; keep work that depends on an open question
  as a draft or waiting issue.
- Section 8 lists facts that must be verified against the sibling repositories before
  work depends on them.

### Two different capcom stores: do not confuse them

capcom appears in this project in two unrelated roles:

1. **Development tracker for this repository.** The `.capcom/` directory in this repo
   holds the issues and notes for building the product. This is where you file tickets.
2. **Runtime datastore of the product.** The finished product stores the owner's personal
   tasks in a separate, dedicated data repository using capcom's file format. That
   repository does not exist yet and is never this one.

Personal task data must never be written into this repository's `.capcom/` directory.

## 1. What this product is

A task manager the owner is building for himself, with an AI assistant that helps
capture, organise, prioritise and plan todos. It combines two existing projects by the
same owner:

- **capcom** (https://github.com/airiclenz/capcom) as the underlying datastore.
- **apogee** (https://github.com/airiclenz/apogee) as the AI integration.

The owner's own setup is a personal data store and a personal AI server, reached from
other devices over Tailscale.

### The name

The name is written in lower case like capcom and apogee and has an aviation or
spaceflight origin. Two candidates are on the table and the owner has not made a
final decision.

**First choice: doolittle.** Named after Jimmy Doolittle, the aviation pioneer who
made the first flight on instruments alone. The name reads as "do little", which is
the promise of a task manager with an AI doing the legwork. Keep the double "o".

Check results (2026-12-10, web search only, not legal advice):

- No app or notable repository called Doolittle was found.
- The one-"o" spelling DOLITTLE is used by others. Most relevant: a US trademark
  application, serial number 97777195, filed in February 2023 for online task
  prioritisation and task management software. Its current status could not be
  confirmed, and no product from that applicant was found. Other DOLITTLE marks cover
  a pet services app and animal heart diagnostics; a DOOLITTLE mark covers toys.
- The owner's position: this is a free, MIT-licensed open-source tool, so the
  realistic worst case is a request to rename. That risk is accepted.
- Before any app store listing, look up the status of serial number 97777195 in the
  US trademark office's status search. If it is live, reconsider for that release.

**Fallback: gumdrop-spider.** These were the call signs of the two Apollo 9
spacecraft, the first crewed flight on which command module and lunar module flew
together. Gumdrop was the command module, which stays in orbit and brings the crew
home. Spider was the lunar module, the lander that goes out and does the work. The
mapping to this product: Gumdrop is the datastore (capcom), Spider is the AI (apogee),
and they only work as a pair.

A single web search on 2026-12-10 found no software or app using the name
gumdrop-spider. That is a quick check, not a clearance, but it is the only candidate
with nothing near it. Whichever name wins, the Gumdrop and Spider mapping can still
be used for internal component names.

Because a rename is possible under either name, avoid baking the name into things
that are expensive to change: keep it out of Go package names, API paths and file
formats where a neutral term works, and treat the repository and binary name as
provisional.

**Set aside: blue-shift.** The owner's earlier favourite. In astronomy, light from an
object moving towards the observer is shifted towards blue; for a task manager, that
is whatever is coming towards you. It was set aside because of the following check
results (2026-12-10, web search only, not legal advice):

- No task manager or todo app called Blueshift or blue-shift.
- The one-word form "Blueshift" is widely used in software. The most relevant is
  Blueshift Labs, an AI customer-engagement and marketing platform that holds
  registered US trademarks for BLUESHIFT in the software class. There are also
  registered marks for Blueshift Cybersecurity, and older, now dead, BLUESHIFT marks
  for personal productivity software.
- On code hosts: a C++ game engine, a Solana developer organisation, an unmaintained
  monitor colour-temperature tool (a counterpart to redshift) and a Ruby gem named
  `blue-shift`.

Consequences for blue-shift: fine for a personal and open-source project under the
owner's own namespace, but it cannot be owned exclusively, a bare search for it will
not find this project, and app store listings would need a qualifier.

Other candidates that came back clean in the same quick check: oberth-burn (an engine
burn does the most good at the fastest point of the orbit) and goddard-nell.

### Scope boundaries (not decided)

The first user is the owner, and the first design session assumed a narrow scope.
None of the following has been decided, so do not design anything in a way that rules
the wider option out without discussing it first:

- **One user or several.** The starting point is a tool for the owner alone. Whether
  it should later support other people, shared lists or a household is open (Q15).
- **Self-hosted only or also hosted.** The starting point is the owner's own hardware
  with no accounts. Whether other deployment forms should be possible is open (Q16).
- **How far the AI goes.** The starting point is an assistant that manages tasks.
  Whether it should also act on tasks, for example by doing research or running
  apogee's other capabilities, is open (Q17).

## 2. The two building blocks

Summarised from the project READMEs. Verify against the sibling checkouts (section 8).

### capcom

- A command-line issue tracker, task manager and knowledge base, written in Go and
  shipped as a single binary for Linux, macOS and Windows.
- One markdown file per issue with a YAML header: status, priority, labels,
  dependencies, related links. Parent and child issues are expressed by directory nesting.
- Custom statuses map onto five categories: `todo`, `doing`, `waiting`, `done`, `dropped`.
- Notes are small knowledge entries stored alongside the issues.
- Data is plain files versioned in git. A local SQLite index is a rebuildable cache.
- Interfaces: a CLI with plain-text output, a versioned JSON envelope (`--json`) and
  `KEY=VALUE` output (`--kv`). No HTTP API and no MCP server were described.

### apogee

- An open-source AI agent written in Go, built mainly for local models (llama.cpp,
  Ollama, LM Studio, vLLM) and also usable with OpenAI-compatible APIs.
- The core is an embeddable Go engine. The terminal UI, `apogee headless` and
  `apogee daemon` are front-ends on that same engine.
- Autonomy modes: Plan, Ask-Before, Allow-Edits, Auto.
- Supports MCP as a client, skills, sessions and parallel sub-agents.
- It does not serve an HTTP API of its own.

## 3. Requirements

| ID | Requirement | Source |
|----|-------------|--------|
| R1 | capcom is the datastore for tasks. | Owner |
| R2 | apogee provides the AI integration. | Owner |
| R3 | A UI that runs on macOS, Windows and Linux. | Owner |
| R4 | Mobile clients (iOS and Android) must be possible later without a redesign. | Owner |
| R5 | Mobile must be able to reach the personal data store and personal AI server from outside the home network. Tailscale is the working thesis for how, not a fixed choice (Q18). | Owner |
| R6 | It must work for the owner's own setup: a personal data store and a personal AI server. | Owner |
| R7 | The product has a name from aviation or spaceflight. Candidates: doolittle (first choice), gumdrop-spider (fallback). | Owner |

Single-user operation and self-hosting describe the owner's first use, not confirmed
limits of the product. See "Scope boundaries" in section 1.

## 4. Target architecture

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

- **Clients** hold no business logic and no authoritative data. They render state and
  send operations to the hub.
- **Hub service** owns the data and the AI. It is the only component that touches the
  task store or the model server.
- **Task core** wraps capcom and adds what a personal task manager needs on top.
- **AI engine** is the embedded apogee engine, restricted to task operations.
- **Scheduler** triggers reminders and recurring AI runs such as a daily plan.

## 5. Design decisions

### Required (stated by the owner)

- **D1.** Build on capcom for storage and apogee for AI (R1, R2).
- **D2.** Desktop first on all three platforms, mobile later (R3, R4).
- **D16.** The tool is open source under the MIT licence, like a public project from
  the start. Other people will therefore be able to run it, which bears on Q15 and Q16.

### Working assumptions (proposed in the first session, open to revision)

D3 and D7 depend on how remote access is solved (Q18). D7 and D11 depend on the
undecided scope boundaries (Q15 to Q17). These are the most likely to change.

- **D3. Remote and mobile access goes through Tailscale.** This is the owner's working
  thesis, not a requirement. Design the hub so that it does not depend on Tailscale
  specifically: it should work behind any private network or tunnel (Q18).

- **D4. Hub and thin clients.** One always-on service owns data and AI, and every UI is
  a thin client. Reason: R4 and R5 require the same data and AI to be reachable from
  several devices.
- **D5. The hub is a single Go binary.** capcom and apogee are both Go, so both can be
  embedded as libraries rather than run as separate processes.
- **D6. Embed, do not shell out.** Import the apogee engine and capcom packages
  directly. Calling the capcom CLI with `--json` is the fallback if its packages are
  not importable.
- **D7. Tailnet-only, no accounts (for the first version).** The hub listens only on
  the Tailscale interface and Tailscale membership is the authentication. Keep the
  notion of "who is acting" explicit in the operation layer so that users or accounts
  can be added later if Q15 or Q16 go that way. If Q18 moves away from a private
  network, the hub needs authentication of its own (for example a per-device token),
  so do not build anything that assumes the network is the only gate.
- **D8. One operation layer, three consumers.** Task operations (create, update, query,
  plan and so on) are defined once. The UI calls them over REST, the embedded AI engine
  receives them as its tools, and external agents reach them over MCP.
- **D9. The AI proposes, the user approves.** The AI returns structured changes that
  the UI shows for confirmation before they are applied. This corresponds to apogee's
  Ask-Before mode.
- **D10. Fully usable without AI.** Every task operation works when the model server is
  slow or unreachable. AI features degrade, the task manager does not.
- **D11. The AI engine starts with task tools only.** No shell access and no file
  editing in the first version. Whether the assistant gets further capabilities is
  open (Q17), so the tool set should be configurable rather than hard-wired.
- **D12. Web frontend in TypeScript, served by the hub.** A browser tab is the first
  client on all three desktop platforms.
- **D13. Tauri 2 as the native shell.** It adds tray icon, global quick-capture hotkey
  and notifications on desktop, and can target iOS and Android later with the same
  frontend. Its mobile support was described by its maintainers as usable but not
  first-class; re-evaluate before the mobile phase.
- **D14. Dedicated personal data repository.** Tasks live in their own git repository
  in capcom's format. The hub commits after each change, which gives history and undo.
- **D15. capcom notes are the AI's long-term memory** about the owner's projects and
  habits.

## 6. Open questions

These are the subject of the continued design work. Discuss them with the owner, and
file each as an issue so that the outcome is tracked.

| ID | Question | Why it matters |
|----|----------|----------------|
| Q1 | The name. doolittle is the first choice and gumdrop-spider the fallback; the owner has not made a final decision. Also open: the command name, the Go module path, the app store display name, and the trademark status check described under "The name" before any app store release. | Repo, binary and module names are needed in phase 0, so use doolittle provisionally and keep a rename cheap. |
| Q2 | Must mobile work offline, or is online over Tailscale enough? | Offline needs a local cache, queued changes and conflict handling in every layer. Decide before the API is frozen. |
| Q3 | How do reminders reach a phone without a cloud push service? | Candidate: the app schedules local notifications at each sync. Affects scheduler and mobile design. |
| Q4 | Where do due date, start date and recurrence live: in capcom's core model, or in an extension layer owned by this project? | capcom's issue header as read has no time fields. Decides whether phase 1 work happens in the capcom repo or here. |
| Q5 | Does capcom expose importable Go packages with a stable enough API? | Decides between D6 and its CLI fallback. |
| Q6 | Can the apogee engine be embedded with a custom tool set and its built-in shell and file tools disabled? | Required for D8 and D11. |
| Q7 | Which machine hosts the hub and the data repository? | Deployment, service management, backup. |
| Q8 | How do personal concepts (areas, projects, inbox, someday) map onto capcom's hierarchy, labels and statuses? | Data model for the whole product. |
| Q9 | Commit strategy for the data repository: one commit per operation, or batched? Is there a remote for backup? | History quality, performance, data safety. |
| Q10 | Which frontend framework within TypeScript? | Not decided; D12 only fixes the language and delivery. |
| Q11 | Which model runs the assistant, and what latency is acceptable for capture and planning? | Shapes how much the AI does inline versus in the background. |
| Q12 | Does the MCP endpoint need any protection beyond tailnet membership? | Other agents could modify personal tasks. |
| Q13 | How are concurrent edits from two clients handled? | Even a single user has several devices. |
| Q14 | HTTPS inside the tailnet (for example via Tailscale's own serving feature) or plain HTTP? | Some browser and mobile features require a secure context. |
| Q15 | Is this strictly a single-user tool, or should it later support several people, shared lists or a household? | Affects the data model, authentication (D7) and the data repository layout (D14). Cheap to keep open now, expensive to retrofit. |
| Q16 | Self-hosted on the owner's hardware only, or should other deployment forms be possible, including for other people who want to run it? | Affects D7, packaging, and how much setup the product may assume. Also relevant if the project is published like capcom and apogee. |
| Q17 | Does the assistant only manage tasks, or should it also act on them (research, drafting, running other apogee capabilities)? | Affects D11, the approval model in D9 and the security boundary of the hub. |
| Q18 | How do remote and mobile clients reach the data and the AI? Tailscale is the working thesis. Alternatives to evaluate: (a) another private network such as plain WireGuard or a self-hosted mesh; (b) a tunnel to a public HTTPS endpoint with authentication in the hub; (c) no remote access to the data at all: each device keeps a full copy and syncs it, for example through a git remote, with only AI requests going to the server. | Option (c) is a different architecture from D4 and would answer Q2 (offline) at the same time. Options (a) and (b) keep D4 and only change deployment and D7. Decide together with Q2. |

## 7. Next steps

Each bullet is intended to become one capcom issue. Phases can be parent issues.
Items marked **[capcom]** or **[apogee]** probably belong in those repositories rather
than this one; confirm with the owner before filing them there.

### Phase 0: Repository and groundwork

- Initialise the repository: Go module, MIT licence, README derived from this brief.
- Initialise capcom for development tracking in this repo and set up the agent hooks.
- File one issue per open question (Q1 to Q18), marked as waiting for an owner decision.
- Continue the design with the owner, starting with the scope boundaries (Q15 to Q17),
  since they affect the data model and the hub's security boundary.
- Record the decisions in section 5 as capcom notes (decision records).
- Verify the assumptions in section 8 and correct this brief where they are wrong.
- Spike: import capcom packages from a Go program and read and write an issue (answers Q5).
- Spike: embed the apogee engine with one custom tool and no built-in tools (answers Q6).

### Phase 1: Data model

- Define the personal task model: title, notes, status, priority, labels, due date,
  start date, recurrence, parent, dependencies.
- Decide and implement where time fields live (depends on Q4). **[capcom]** if in core.
- Define the mapping of areas, projects, inbox and someday (depends on Q8).
- Define the layout of the personal data repository and how it is created on first run.
- Implement recurrence: what happens when a recurring task is completed.

### Phase 2: Hub service without AI

- Skeleton service: configuration, logging, binding to the tailnet interface only.
- Task core: the operation layer from D8, backed by capcom, with tests.
- Git handling for the data repository (depends on Q9).
- REST API for all task operations.
- Event stream so that clients see changes made elsewhere.
- Run as a system service on the host machine (depends on Q7).

### Phase 3: First client

- Choose the frontend framework (Q10) and set up the build, embedded into the hub binary.
- Views: inbox, today, upcoming, project, single task.
- Quick capture, editing, completing, re-ordering.
- Keyboard-first operation on desktop.

### Phase 4: AI integration

- Embed the apogee engine in the hub and connect it to the model server.
- Expose the operation layer to the engine as its only tools (D8, D11).
- Proposal format: structured changes the UI can show and the user can accept or reject (D9).
- Natural-language capture: free text becomes one or more proposed tasks.
- Inbox triage: propose project, priority and dates for unsorted items.
- Daily plan and briefing, triggered by the scheduler.
- Assistant memory via capcom notes (D15).
- Graceful degradation when the model server is unavailable (D10).

### Phase 5: Desktop shell

- Tauri 2 shell around the web frontend for macOS, Windows and Linux.
- Tray icon, global quick-capture hotkey, native notifications.
- Packaging and updates for the three platforms.

### Phase 6: Reminders and MCP

- Scheduler: reminders for due and start dates, delivered to connected clients.
- MCP server exposing the operation layer to external agents (depends on Q12).

### Phase 7: Mobile (later)

- Re-evaluate Tauri 2 mobile support against alternatives.
- Decide offline behaviour (Q2) and reminder delivery (Q3) before any implementation.
- iOS and Android clients over Tailscale.

## 8. Assumptions to verify

The facts about capcom and apogee in this brief come from their READMEs as read in
autumn 2026. Check them against the sibling checkouts before relying on them:

- The exact fields in capcom's issue header, and whether any time-related fields exist.
- Whether capcom's Go packages are importable from another module, or internal.
- Whether a capcom store can live in a repository that is not a code project.
- The exact commands for initialising capcom and its agent hooks (`capcom --help`).
- The apogee engine's public Go API: tool registration, disabling built-in tools,
  autonomy modes, streaming output.
- Whether the apogee engine can run several sessions concurrently inside one process.
- The current state of Tauri 2 on iOS and Android.

## Appendix A: Naming history

This records the naming session of 2026-12-10 so that the reasoning is not lost if
the name is revisited. The current outcome is in "The name" in section 1.

All checks below were quick web searches on that day, usually one search per name.
"Clean" means that no product with that name turned up, not that the name is cleared.
None of this is legal advice.

### How the criteria developed

1. The owner asked for a space-related name, in keeping with capcom and apogee.
2. Single words were tried first. The good ones turned out to be heavily used.
3. Two short words fused together were tried next, in the style of capcom, to get
   something unique.
4. The owner then preferred two words joined by a hyphen, because that allows
   pairings of unrelated things, such as "red-shift".
5. Names of people and craft from spaceflight history were added as a source.
6. Finally the owner asked for a pilot or astronaut whose name contains a hint of
   "task" or "todo", which led to doolittle.

Working rules that emerged:

- Lower case, like capcom and apogee.
- Avoid the names of people who may still be living.
- A surname combined with a common word tends to collide with companies of the same
  surname.
- Good puns on common words are usually taken already; odd pairings come back clean.
- The owner's risk position: the tool is free and MIT licensed, so the realistic worst
  case of a name clash is a request to rename. Keep a rename cheap.

### Round 1: single words

| Name | Idea | Outcome |
|------|------|---------|
| FLIGHT | The Flight Director, who sets priorities while CAPCOM relays them | Best meaning, impossible to search for |
| FIDO | Flight Dynamics Officer, tracks where you are against where you should be | Collides with the passkey standard of the same name |
| GUIDO | Guidance Officer | Reads as a first name |
| Flightplan | The crew's task list on a timeline, updated through CAPCOM | Owner liked it. Checked: crowded, see below |
| Manifest | Everything on board for the mission | Generic in software |
| Ephemeris | A table of where each body will be at each time | Hard to spell |
| Perigee | The orbit point closest to Earth; pairs with apogee | Could read as a sub-feature of apogee |
| Lagrange | Points where things stay put with little effort | Not pursued |
| Delta-V | The budget of change a spacecraft can afford | Not pursued |
| Sol | A Mars day; rover work is planned sol by sol | Heavily used elsewhere |
| T-minus | Countdown to a deadline | Slightly stressful as a daily companion |
| Loop | The flight director's voice loop | Vague |
| Checklist | Owner's suggestion | Generic, unsearchable, undersells the AI. Better as a term inside the product |
| Cuff | The cuff checklist Apollo astronauts wore on the wrist | Checked: the name belongs to blood-pressure apps, plus a dating app |
| Preflight | The checklist run before launch | Implies only the planning phase |

Flightplan check: a project management tool and a task app already use the name; a
US trademark application for FLIGHTPLAN was filed in August 2026 for college
admissions planning software; a pilot flight-planning product claims FlightPlan as a
registered mark; an npm package installs a global `flightplan` command; aviation apps
dominate the term in app stores.

### Round 2: two words fused

| Name | Idea | Outcome |
|------|------|---------|
| Plancom | Flight plan plus "com"; sibling of capcom | No exact match found. Sounds a little corporate |
| Solplan | Sol plus plan: the plan for the day | No exact match, but sits next to solar-planning products and a solar inverter brand; "sol" is sun in Swedish |
| Nextburn | The next engine burn is the next action | No exact match. "Burn" leans towards fitness apps and burnout |
| Burnlist | A list of manoeuvres | Rejected: a "burner list" todo method and app already exist |
| Flightloop | The flight director's loop | Not checked |
| Goflight | "Go, Flight!", the answer in a go/no-go poll | Not checked; possibly a flight-simulation hardware brand |

### Round 3: hyphenated spaceflight phrases

Only blue-shift was checked in this round.

| Name | Idea |
|------|------|
| sun-sync | A sun-synchronous orbit passes the same spot at the same local time each day: daily rhythm, plus the "sync" pun |
| launch-window | The period in which something must happen or wait for the next chance |
| first-light | The first time a new telescope is opened to the sky; suits a morning plan |
| blue-shift | Light from an approaching object shifts towards blue: what is coming towards you |
| gravity-assist | Borrowing momentum from something bigger; the best metaphor for the AI part |
| delta-v | The budget of change you can afford |
| free-return | A trajectory that brings you home without further burns |
| small-step | Every task as one small step |
| max-q | The moment of greatest stress during ascent, after which it gets easier |
| splash-down | Mission complete |
| parking-orbit | Where a spacecraft waits before its next burn; a word for the backlog |

blue-shift was the owner's favourite and was set aside after its check; the findings
are in "The name" in section 1.

### Round 4: names from spaceflight history

| Name | Idea | Outcome |
|------|------|---------|
| gumdrop-spider | Call signs of the Apollo 9 command module and lunar module | Clean. Kept as fallback |
| oberth-burn | Hermann Oberth: an engine burn does the most good at the fastest point of the orbit | Clean. Nearest thing is an indie game called Oberth Effect |
| goddard-nell | Robert Goddard and the nickname of his early rockets | Clean as a pair. "Goddard" alone is used by a NASA centre and a preschool chain |
| odyssey-aquarius | Call signs of the Apollo 13 command module and its lifeboat lunar module | The pair is unused, but each word alone is used by many products |
| collins-orbit | Michael Collins, who kept the ship running in lunar orbit | Too close to Collins Aerospace, which ships a flight-planning app |
| karman-line | The boundary where space begins | Crowded: a pilot logbook app and a listed aerospace company use Karman |

### Round 5: a name with "task" or "todo" in it

No astronaut or notable pilot with "task" or "todo" in their name was found. The
near misses, all as wordplay:

| Name | Who | The pun | Note |
|------|-----|---------|------|
| Doolittle | Jimmy Doolittle, aviation pioneer | "Do little" | Chosen as first choice |
| Doi | Takao Doi, Japanese astronaut | "Do-i(t)" | Possibly still living |
| Duke | Charlie Duke, the CAPCOM voice during the Apollo 11 landing | None, but a direct link to capcom | Possibly still living |
| Worden | Al Worden, Apollo 15 | "Work" | Not pursued |
| Donn | Donn Eisele, Apollo 7 | "Done" | Not pursued |
| Titov / Tito | Gherman Titov; Dennis Tito | Nearest in sound to "todo" | A stretch |

A hyphenated variant, doolittle-duke, was mentioned and not pursued. The doolittle
check results are in "The name" in section 1.

### Ideas worth keeping regardless of the final name

- Gumdrop (stays in orbit, keeps everything safe) and Spider (goes out and does the
  work) as internal names for the datastore side and the AI side.
- "Checklist" and "mission" as vocabulary inside the product, for subtasks and projects.
- "Doolittle" as the name of a "do it for me" assistant mode, if the product ends up
  with a different name.
