# Koati for your assistant

Koati's connector and its routine, in one install. Claude reads the cards your team left for it, makes the work in the tools you've connected, and hands each one back to a person — it never shares, approves or marks anything done.

In Claude Code:

```
/plugin marketplace add heyderekj/koati-assistant
/plugin install koati@koati
```

Then sign in to Koati when Claude asks. Ask it to "go through Koati", or run the routine on a schedule.

Nothing here does anything Koati's connector doesn't already do. The plugin holds five things: the server's address, the routine (word for word the same as Koati's own, at `/assistant/skill.md`), hooks that tell the card where Claude has got to, a **Second look** helper, and two everyday skills:

- **Put this in Koati.** Paste a Slack thread, an email or call notes, and each ask goes in your Inbox in the words it was said, for you to sort. It never makes a card.
- **Weekly recap.** What shipped on a board, what is waiting and on whom, and what needs a decision, as a draft you can send.

## The finish line

Before a card goes back, the routine takes it over three stops: **Tidy** (only what was asked), **On brand** (the kit, its rules and parts, and the site's brand check when it has one) and **Second look** (a fresh read against the ask, the brief, the agreements and the rules). Claude says each stop on the card as it goes, and fixes what they find.

For the Second look, the plugin brings a `second-look` agent: Claude hands it only the ask, the brief, the agreements and rules, and where the finished work is, never its own notes, so the read is fresh. It reads and answers with up to three findings, each quoting where its rule comes from. It changes nothing.

If somebody on the team writes on the card while Claude works on it, the next hook answers with what they wrote, once, and Claude takes it into the work. Nobody has to take the card back to say one more thing.

## What the hooks send

While Claude Code works on a card left for it, the card says **Working**, **Waiting for permission in Claude Code** (you answer the prompt in Claude Code, never in Koati) or **Stopped**. The hooks call Koati's `report_activity` tool over the same sign-in.

They only start once a session works on Koati:

- **After one of Koati's own tools** (`get_handoff`, `report_progress` and the rest). The hooks in `plugins/koati/hooks/hooks.json` say which card. That alone shows **Working**, and "last heard" after 10 quiet minutes.
- **Once you ask Claude to go through Koati.** The routine's own hooks (in `plugins/koati/skills/go-through-koati/SKILL.md`) follow prompts, tool calls, permission prompts and turns ending for the rest of that session. That's what adds **Waiting for permission** and **Stopped**.

Any other session, in any other project, sends Koati nothing.

They send three things only:

- Claude Code's session id. Koati keeps a hash of it.
- The event's name: a prompt, a tool call, a permission prompt, a turn ending, the session ending.
- After one of Koati's own tools, the card it was called on, with the pickup round and run that Koati gave out for it.

Never your prompts, commands, file paths or file contents. What comes back is only ever what a person wrote on the card Claude is working on. Koati notes nothing about a session that never touches a card left for Claude. Turn them off by disabling the plugin from `/plugin`.

## Gemini CLI

This repository is also a Gemini CLI extension (`gemini-extension.json`):

```
gemini extensions install https://github.com/heyderekj/koati-assistant
```

Then run `/mcp auth koati` and sign in. It brings the same server, the same routine (`skills/go-through-koati/`), the set-up skill (`skills/set-up-koati/`), the two everyday skills, a `/koati` command and `GEMINI.md`.

Its hooks (`hooks/hooks.json`, running `gemini/koati-hook.sh`) give a card the same **Working**, **Waiting** and **Stopped**. A command hook can't use the sign-in, so they need a hooks key: in Koati, open Settings → Your assistant → More ways to connect → Live progress on cards → Gemini CLI, press Make the install command, and run the one line it shows. It keeps the key in `~/.koati/hooks.env`, readable only by you. A `KOATI_KEY=…` in a `.env` beside the extension, or in your shell, still works. The key can only report what Gemini is doing on a card. Without it the hooks do nothing.

Gemini runs an extension's hooks in every session, so the script keeps a marker per session: only a session that has called one of Koati's tools on a card sends anything, and it sends the same three things as above. The script always answers Gemini with `{}`, so Koati being slow or down never holds Gemini up.

The Antigravity CLI reads Gemini's servers from `~/.gemini/config/mcp_config.json`:

```json
{ "mcpServers": { "koati": { "serverUrl": "https://koati.app/mcp/koati/plugin" } } }
```

## Every other assistant

The repository itself is also an [Agent Plugin](https://agent-plugins.org), the shared format from OpenAI, Microsoft, Amazon, Cursor and Vercel: `plugin.json`, `mcp.json` with Koati's address, and the routine in `skills/`. An assistant that takes Agent Plugins (at launch: ChatGPT, Codex, Cursor, GitHub Copilot, VS Code and Kiro) can add Koati from this repository's address, then sign in. It has no hooks, because the format has none, so the card hears what the assistant reports itself.

It also holds `skills/set-up-koati/`, which checks the sign-in, then asks when to pick up cards and which tools to connect. OpenAI's plugin docs say ChatGPT opens it when somebody presses Set up after installing (`onboardingSkill` in `plugin.json`); that starts once a version that carries it is listed. In the other apps, ask to "set up Koati".

`skills/put-this-in-koati/` and `skills/weekly-recap/` are the same files as in `plugins/koati/skills/`. Change both copies together. The recap is a copy of `resources/assistant/skills/weekly-recap/` in Koati's own repository, so change it there first.

`plugin.json` also holds Koati's listing in ChatGPT (`extensions.com.openai`: the words, links and icon), and `openai/` what only that listing's ZIP needs: how ChatGPT signs in and the review's test cases. To put a new version there, raise `version` in `plugin.json`, change `release_notes`, run `bash scripts/build-openai-zip.sh`, and upload the ZIP on Koati's page at platform.openai.com/plugins.

It is built to the 1.0.0 schemas. It has not been installed in each of those apps yet.

## Codex and Grok Build

The same card states, for the other assistants: `codex/` holds hooks for Codex, and `grok/` a hook script for Grok Build. Each folder's README says how to set it up.

## The MCP Registry

`server.json` is Koati's entry in the [official MCP Registry](https://modelcontextprotocol.io/registry/about), as `app.koati/koati`. Other directories copy from there, so it is the one place to change the listing. To publish it, run `bash scripts/publish-registry.sh` on your own computer: the first run prints a DNS record for koati.app, and the next one publishes. Raise `version` in `server.json` each time the listing changes. The key is `~/.koati/mcp-registry.pem`: copy it to a new computer, or let the script make another and remove the old DNS record.
