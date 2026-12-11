# **doolittle** - a personal AI task manager on your own hardware

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

> **Status: early development.** A hub skeleton exists, but no task features yet, so there
> is nothing to install or use. This README describes what doolittle is meant to become.
> The design is still open, and most of it may change.

**A task manager with an AI that does the legwork, and data that stays yours.**

doolittle is a task manager with an AI assistant that helps you capture, sort, prioritise
and plan your todos. Your tasks are plain markdown files in a git repository you own. The
AI runs on your own model server. Nothing goes to a cloud service.

It combines two existing open-source projects:

- **[capcom](https://github.com/airiclenz/capcom)** stores the tasks: one markdown file per
  task, versioned in git.
- **[apogee](https://github.com/airiclenz/apogee)** is the AI: an agent built mainly for
  local models such as llama.cpp, Ollama, LM Studio and vLLM.

The name is from aviation: Jimmy Doolittle made the first flight on instruments alone. And
it reads as "do little", which is the promise. The name is not final yet.

**Contents:** [The idea](#the-idea) · [How it will work](#how-it-will-work) ·
[Principles](#principles) · [Roadmap](#roadmap) · [Open questions](#open-questions) ·
[Contributing](#contributing) · [License](#license)

## The idea

You write "call the dentist next week and renew the car insurance before it expires". The
assistant turns that into two tasks with dates and shows them to you. You accept, change or
reject them. Each morning it can suggest a plan for the day. It sorts your inbox into
projects and proposes priorities. It never changes anything without asking.

And when the model server is slow or switched off, you still have a complete task manager.

## How it will work

```
Desktop app          Mobile app (later)        Other agents
(Mac/Win/Linux)      (over a private network)  (any MCP client)
      |                     |                        |
      +---------------------+------------------------+
                            |
        +-------------------v--------------------+
        |  Hub service: one Go binary            |
        |                                        |
        |  API layer: REST, event stream, MCP    |
        |                                        |
        |  Task core      AI engine   Scheduler  |
        |  (capcom)       (apogee)    (reminders,|
        |                             briefings) |
        +------|--------------|------------------+
               |              |
        Task store        LLM server
        (markdown in git) (local model)
```

- **The hub** is one always-on service on a machine you own. It holds your tasks and talks
  to your model server. It is the only part that touches either.
- **The clients** only show your tasks and send changes to the hub. First a web app in the
  browser, then a desktop app for macOS, Windows and Linux, and later iOS and Android.
- **Remote access** goes over a private network such as Tailscale, so your phone reaches
  the hub from outside your home without opening it to the internet.
- **Other AI agents** can read and change your tasks through MCP, if you let them.

## Principles

- **Your data is plain files.** Tasks live in their own git repository in capcom's format.
  You can read them in any editor, and git gives you full history and undo.
- **The AI proposes, you decide.** Every change the assistant suggests is shown to you
  first. Nothing is applied until you accept it.
- **It works without the AI.** Every task operation works when the model server is down.
  The AI features step back; the task manager does not.
- **Local first.** Your own hardware, your own model. No account and no cloud service.
- **Desktop first, mobile later.** Mobile apps must be possible without a redesign, but
  they come after the desktop.

## Roadmap

A hub skeleton exists: it loads its configuration, opens or creates the data repository of
each configured space, binds the configured addresses and answers a health check. No task features are built yet. The work is planned in phases:

| Phase | Content |
|-------|---------|
| 0 | Groundwork: check how capcom and apogee can be embedded in one Go program |
| 1 | Data model: tasks with due dates, start dates and recurrence; areas, projects, inbox |
| 2 | The hub service, without AI: task operations, REST API, live updates |
| 3 | The first client: a web app with inbox, today, upcoming and project views |
| 4 | AI: capture from free text, inbox triage, daily plan, memory |
| 5 | Desktop app: tray icon, quick-capture hotkey, notifications |
| 6 | Reminders, and an MCP server for other agents |
| 7 | Mobile apps for iOS and Android |

## Open questions

Some basic choices are still open. Among them:

- Is this a tool for one person only, or also for a household or shared lists?
- Only self-hosted, or other ways to run it too?
- Should the assistant only manage tasks, or also act on them, for example by doing
  research?
- How do phones reach your data: a private network, or a full copy on each device that
  syncs?
- Must the mobile apps work offline?
- The final name: doolittle or gumdrop-spider.

## Contributing

The project is at an early stage: a hub skeleton exists, but no task features yet. The most
useful contribution now is a thought on the design. Open an issue on GitHub.

The development work is tracked with capcom inside this repository: the issues are in
`.capcom/issues/`, and the design decisions and notes in `.capcom/knowledge/`. With
[capcom installed](https://github.com/airiclenz/capcom#install):

```sh
capcom ready                     # the work that can start now
capcom list --tree               # all issues, by phase
capcom know tree                 # the design notes and decisions
capcom know show design-decisions
```

`AGENTS.md` has the instructions for AI coding agents working in this repository.

## License

[MIT](LICENSE) © 2026 Airic Lenz
