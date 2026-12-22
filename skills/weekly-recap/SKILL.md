---
name: weekly-recap
description: Draft a recap of what shipped on a Koati board, what is waiting and on whom, and which decisions are due. Use when asked for a weekly recap, a Friday update, a status update for a client, or what got done on a board.
---

# Write the Friday recap

1. Establish the board and reporting dates. Use the past week when the person gives no dates.
2. Read the available cards. When Koati tools are available, use `list_cards` with `delivered_since` and `delivered_before` for completed work and a separate call for unfinished work. Follow `next_cursor` with the same filters to read further pages.
3. Work out what is waiting from each card's status and due date: ready for review waits on a reviewer, changes requested waits on the team, and a past due date is late. Koati doesn't record why, so say a card is stuck only if its record says so. Read `get_card` for a link or a decision you want to name, and `get_client_context` for what was decided lately.
4. Summarize what shipped, what is waiting and on whom, and decisions or next steps that need a person. Use delivery dates and shareable links where available. State which part of the board the recap covers if some cards are unavailable.
5. Return a client-ready draft for review. Keep internal notes, and cards that aren't shared, in separate team notes.
