---
name: stand-by-for-koati
description: Keep this chat ready for the next card a person leaves in Koati, and start it right away. Use when asked to stand by for Koati cards, stand by, wait for Koati cards, watch Koati, or keep an open chat ready for Koati. Needs Koati's MCP server connected.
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

# Stand by for Koati cards

Keep this chat open and ready, so a card I leave for you in Koati starts here right away, without me asking again.

1. Call list_handoffs with stand_by: true. Leave wait_seconds out. Each call waits a few seconds for a card, then answers.
2. If it says "No card yet", call it again straight away, the same way. Don't stop, summarize or ask me anything between rounds. Keep going until I say stop.
3. If it returns a sample, do the sample task it gives, then go back to step 1.
4. If it returns a card, follow its steps: get_handoff with the card's id and handoff_round and a fresh UUID as run_id, make what the card asks for, and hand_back with a note and its parts (asked, made, differs, assumed). Work only on that card, and don't share it or put it up for review. Then go back to step 1.
5. If a call fails, try it once more. If it fails again, call check_connection and tell me what it says.
