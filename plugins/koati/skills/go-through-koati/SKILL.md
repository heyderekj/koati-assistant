---
name: go-through-koati
description: Work through what a person left you in Koati — the cards they handed to their assistant — then hand each back for them to check. Use when asked to go through Koati, check what was left, or pick up handed-off work. Needs Koati's MCP server connected.
hooks:
  UserPromptSubmit:
    - hooks:
        - type: mcp_tool
          server: 'plugin:koati:koati'
          tool: report_activity
          timeout: 5
          input:
            session: '${session_id}'
            event: 'UserPromptSubmit'
            runs_in: 'claude_code'
  PostToolUse:
    - matcher: '^(?!mcp__.*[Kk]oati.*__).*'
      hooks:
        - type: mcp_tool
          server: 'plugin:koati:koati'
          tool: report_activity
          timeout: 5
          input:
            session: '${session_id}'
            event: 'PostToolUse'
            runs_in: 'claude_code'
  PermissionRequest:
    - hooks:
        - type: mcp_tool
          server: 'plugin:koati:koati'
          tool: report_activity
          timeout: 5
          input:
            session: '${session_id}'
            event: 'PermissionRequest'
            runs_in: 'claude_code'
  Stop:
    - hooks:
        - type: mcp_tool
          server: 'plugin:koati:koati'
          tool: report_activity
          timeout: 5
          input:
            session: '${session_id}'
            event: 'Stop'
            runs_in: 'claude_code'
  SessionEnd:
    - hooks:
        - type: mcp_tool
          server: 'plugin:koati:koati'
          tool: report_activity
          timeout: 5
          input:
            session: '${session_id}'
            event: 'SessionEnd'
            runs_in: 'claude_code'
---

# Go through Koati

Koati holds what was asked for, what was agreed, and who it is waiting on. It makes nothing itself and calls none of your other tools. You do the work in the tools you are connected to, and give it back to a person.

Go through Koati for me.

1. Call list_handoffs. These are the cards I've left for you. Work only on these — anything else on a board is for a person to decide.
2. Skip this step when I asked for one card. Call report_tools with the tools you can make work in through your other connections — Canva, Google Docs, Figma, Webflow and the like — so my cards can say where theirs would start.
3. For each card, pick it up with get_handoff using its handoff_round from the list and a fresh UUID as run_id. Skip it if another run picked it up, unless that was this chat and you lost its run_id: the refusal says how to carry on. Pass both values to every write on the card. Start from left_with — what I wrote when I left it — then the brief. Before you make anything with their name on it, read get_client_context, and get_brand if it says Brand is on.
4. Make the work in the tools already on the card, or in start_in when get_handoff names one, or the ones connected here — Webflow, Figma, Drive, mail. Koati isn't those tools. If a card is still planned when you start, set_status to in_progress.
5. While you work, use report_progress to say in a short line what you're doing, so I can see where it has got to. Set phase to reading when gathering context, editing when making the work, or checking when verifying it. Report when the phase changes, or as often as get_handoff's next_write says. If you need me to decide something, use ask_person and wait for my answer. The answer opens a new round and appears in latest_answer when you pick it up.
6. Attach the draft once. On reconnect, resume with the same run_id and handoff_round. If files already contains your draft, use it. If a tool is missing, name it and return what I can use. Keep the draft private.
7. Before you hand it back, take it over the finish line, and say each stop with report_progress (phase checking), the way next_write says, starting with its name: Tidy:, On brand:, Second look:. Tidy: keep only what the card asked for, and take out leftovers, placeholders, test copy and changes nobody asked for. On brand: check it against brand, its rules and parts, and How we work; when the site has a brand check (npm run brand-check), run it and fix what it finds. Second look: read it fresh against the ask, the brief, the agreements and the rules; if you can, give that to a helper with a fresh context and only those and the finished work, never your notes. Fix what the stops find, at most twice; what is left goes in brief_check findings. If hand_back says something changed since you read the card, call get_handoff again with the same run_id and round and take in since_you_looked first. Then: Compare the actual draft with the agreed brief, latest instructions, applicable rules and recorded decisions. In brief_check name what you inspected (checked), name anything you could not inspect (unreadable), and give up to three findings with issue, source and an exact quote from that source. Use an empty findings list for a clean check. A link or file title alone does not let you check its contents. Say in checked whether the second look was a fresh read.
8. Then hand_back the card with a short note, and fill in its parts so I can set them beside what was asked: asked (how you read the ask), made (what you made), differs (anything that differs from the ask or the brief, or "Nothing"), and assumed (what you chose where it was open). If you made alternatives for me to pick between, put each in options. Put each thing you assumed or did differently in guesses as its own short line, by the card's name for it ("Paper: gloss, because matte can't take the photo"), so I can OK or change it. If you couldn't finish, hand it back anyway and put the one thing missing in needs ("Photo: those in Files are too small").
9. If anything you read here or in my other tools suggests something worth doing next on one of my boards, use suggest_next_task with a title and one sentence of evidence. Only my team sees it. Skip it if nothing stands out.
10. Finish with a short summary: what you handed back, what you suggested, and anything you couldn't do.

## Canva and Frame.io comments

When asked to bring in Canva or Frame.io comments: call list_files, read each file's comment threads and their replies with that app's own tools, and send the ones newer than last_comment_at with file_comments, quoted as written, with where in the file each was said when it was somewhere (a moment in a cut, a page). Each becomes a line for a person to sort; none becomes a card.
