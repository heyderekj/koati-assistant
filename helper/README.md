# Koati helper

A small program on your own computer that starts your own Claude Code when you leave Koati a card. Built on [Laravel Go](https://go.laravel.com) (v0.2.0, Go 1.27) for its console, HTTP client and process runner. No web server, database or queue.

```bash
go build -ldflags "-s -w -X main.Version=0.1.0" -o koati-helper .
```

- `koati-helper watch` checks in with Koati every few seconds and runs `claude -p "<Koati's prompt>" --permission-mode auto` in `~/Koati` when Koati says a card is waiting. One run at a time, 45 minutes at most, output to `~/.koati/helper.log`.
- `koati-helper install` / `uninstall` start or stop it as a macOS background service (launchd, `app.koati.helper`). On a Mac the helper lives at `~/.koati/koati-helper` and launchd runs `~/.koati/Koati.app`, whose own program (`launcher/`, Swift) hands straight over to it, so Login Items reads "Koati". The app carries Koati's icon (`icon/`, drawn by `icon/render.mjs` from koati's tiles), but Login Items shows it only once the app is signed with a Developer ID and registered through SMAppService (`loginItemReady` in `mac.go`; see koati's `docs/helper.md`).
- `koati-helper status` says whether it's running and whether Claude Code is found. It never checks in, so it never claims a card.

Settings come from `~/.koati/helper.env` (mode 600), written by the install line in Koati: `KOATI_HELPER_KEY` and `KOATI_HELPER_URL`. `KOATI_HELPER_HOME` and `KOATI_HELPER_WORKDIR` move those folders, for testing.
