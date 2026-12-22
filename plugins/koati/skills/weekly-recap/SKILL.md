---
name: weekly-recap
description: Draft a recap of what shipped on a Koati board, what is blocked, and which decisions are due. Use when asked for a weekly recap, a Friday update, a status update for a client, or what got done on a board. Needs Koati's MCP server connected.
---

# Write the Friday recap

1. Establish the board and reporting dates. Use the past week when the person gives no dates.
2. Read the available cards. When Koati tools are available, use `list_cards` with `delivered_since` and `delivered_before` for completed work and a separate call for unfinished work. Follow `next_cursor` with the same filters to read further pages.
3. Summarize what shipped, blockers, and decisions or next steps that need a person. Use delivery dates and shareable links where available. State which part of the board the recap covers if some cards are unavailable.
4. Return a client-ready draft for review. Keep internal notes and unshared work in separate team notes.
