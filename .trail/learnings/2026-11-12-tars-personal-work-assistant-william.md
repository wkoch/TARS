---
title: TARS personal work assistant
author: William
date: 2026-11-12
id: l-70b2542f
scope: repo
status: active
touches:
  - docs/planta-fase1.html
  - docs/arquitetura.html
  - docs/teste-porta-7879.ps1
  - docs/spec-v0.1.md
  - AGENTS.md
---

## Decided
TARS is the user's personal work assistant (Go single binary + SQLite + HTMX, no frontend build), planned as of 2026-11-11, still in phase 1 (diagrams only). Planning doc: docs/planta-fase1.html, published at https://claude.ai/artifact/4pAdD9WfutXrTqC9x2QWxa

Decisions: no Evernote (projects/tasks live in TARS); WhatsApp out of v1; the assistant never contacts anyone (read-only, no SMTP); OpenRouter with ZDR only (governance already cleared); boss gets a read-only user over the LAN; rules and weights configurable in the app; phone notes arrive by email with [TARS] in the subject or by pasting.

Sources: Expresso email over IMAP (user is in TIC and has an IMAP MCP); tickets in Expresso Workflow (eGroupWare, no API, list loaded by AJAX via connector.js); protocols in eProtocolo (spiweb, "Minhas pendências" is server-rendered with cell IDs `<code>_<field>`, "Protocolos no local" uses AJAX telaInicial.do?action=ajaxListarProtocolosNoLocal). The capture plan is a browser extension.

**Why:** the user is overwhelmed across platforms and wants low-effort prototypes, not heavy discovery work.

## Watch out
keep proposals lean and prototype-first; don't ask for diaries or incident lists.

Architecture (phase 2, 2026-11-11): docs/arquitetura.html, published at https://claude.ai/artifact/LEH751QAGwnhzzyoVTVrKW. Key choices: HTML parsed in Go (extension only ships table HTML), two listeners (127.0.0.1:7878 full, LAN :7879 boss read-only router), IMAP via EXAMINE, append-only event table feeds the dashboard, secrets in OS keychain. Open: work PC OS, whether unpacked extensions are allowed, LAN port, what the boss sees.
…

_From Claude Code's memory of this repo, last updated Nov 11._
