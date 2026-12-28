# Koati helper

A small program on your own computer that starts your own Claude Code or Codex (ChatGPT) when you leave Koati a card, on your own plan. Built on [Laravel Go](https://go.laravel.com) (v0.2.0, Go 1.27) for its console, HTTP client and process runner. No web server, database or queue.

```bash
go build -ldflags "-s -w -X main.Version=0.2.1" -o koati-helper .
```

- `koati-helper watch` checks in with Koati every few seconds and starts the assistant the card was left for, in `~/Koati`: `claude -p … --permission-mode auto`, or `codex exec --json … --approve-for-me` with Koati's own tools allowed. One card and one run at a time, 45 minutes at most, output to `~/.koati/helper.log`. Each card keeps a session with each assistant (`~/.koati/sessions.json`), so a card that comes back carries on where it was (`--resume`, `codex exec resume`). `assistants.go` has what's known about each assistant.
- `koati-helper connect` adds Koati to Codex and opens the browser to sign in. `install` does it too. ChatGPT's Mac app and Codex share those settings.
- `koati-helper install` / `uninstall` start or stop it as a macOS background service (launchd, `app.koati.helper`). On a Mac the helper lives at `~/.koati/koati-helper` and launchd runs `~/.koati/Koati.app`, whose own program (`launcher/`, Swift) hands straight over to it, so Login Items reads "Koati". The app carries Koati's icon (`icon/`, drawn by `icon/render.mjs` from koati's tiles), but Login Items shows it only once the app is signed with a Developer ID and registered through SMAppService (`loginItemReady` in `mac.go`; see koati's `docs/helper.md`).
- `koati-helper status` says whether it's running, and whether each assistant is found, signed in and connected to Koati. It never checks in, so it never claims a card.

Settings come from `~/.koati/helper.env` (mode 600), written by the install line in Koati: `KOATI_HELPER_KEY` and `KOATI_HELPER_URL`. `KOATI_HELPER_HOME` and `KOATI_HELPER_WORKDIR` move those folders, for testing.

## Mac timer

Open Koati.app, choose **Connect**, and confirm the matching code under **Your time** in the browser. The timer uses Koati's shared clock. Stopped time can be attached to work in the browser. Choose a corner under **Position** in the Koati menu bar menu. The timer does not need an assistant key or a Claude install.

For a local preview, build the universal launcher and package it for your Koati preview server. Use a fresh output directory.

```sh
./launcher/build.sh
./launcher/package-preview.sh /tmp/koati-timer-preview http://localhost:8899
```

The local preview uses its own bundle identifier and does not register a login item.

For a downloadable feature preview, build the universal launcher and create a DMG and ZIP for the Koati server where testers will pair.

```sh
./launcher/build.sh
./launcher/package-preview.sh /tmp/koati-timer-release https://koati.app 0.1.0
```

The download is ad hoc signed and unnotarized. Drag Koati Timer to Applications and try to open it. If macOS prompts, follow [Apple’s Open Anyway instructions](https://support.apple.com/en-us/102445) for Koati Timer. Choose **Connect** and confirm the matching code in Koati. The Mac timer needs macOS 13 or later.

Once the native pairing endpoint is deployed, publish the DMG and its SHA-256 checksum with the Helper releases and set `KOATI_MAC_TIMER_DOWNLOAD_URL` to the DMG. The same download can serve everyone.
