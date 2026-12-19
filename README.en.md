<p align="center">
  <img src="assets/logo.png" width="116" height="116" alt="TG Torrent RU logo">
</p>
<h1 align="center">TG Torrent RU</h1>
<p align="center"><b>Control your home Transmission server from Telegram</b></p>
<p align="center"><a href="README.md">Русский</a> · English　|　<a href="docs/routeros.en.md">MikroTik / WinBox</a> · <a href="docs/deploy.en.md">Docker Compose</a> · <a href="https://github.com/grishgun/tg-torrent-ru/releases/tag/v2.3.0-ru4">Download v2.3.0-ru4</a></p>

Send a `.torrent` file or a magnet link from your phone. Transmission downloads the files to your home drive while the bot shows progress and lets you know when they are ready. When you get home, copy the files over your LAN. Your PC can stay off, and the Transmission web interface can stay private.

<p align="center"><img src="assets/preview.png" width="100%" alt="Russian Telegram interface showing the main menu, an Ubuntu download and the speed presets"></p>

[Try the offline demo](https://github.com/grishgun/tg-torrent-ru/releases/download/v2.3.0-ru4/demo.html) · [Command reference](src/README.md) · [Build from source](docs/build.en.md)

**The bot UI is in Russian.** Both setup guides are available in English and Russian. To explore the interface, download `demo.html` and open it locally. The demo uses sample data, requires no token and makes no network requests.

## Choose a deployment

| Where you want to run the bot | Start here |
|---|---|
| **ARM64 MikroTik with an SSD** | [Step-by-step WinBox guide](docs/routeros.en.md) covering network isolation, mounts, installation, upgrades and rollback. Requires RouterOS container support and the `container` package. |
| **Home server or NAS with Docker** | [Docker Compose guide](docs/deploy.en.md) with a Compose file, example environment and a local build from source. |
| **Existing Transmission server** | Keep the current files and download directory. Connect the bot to your RPC endpoint using [RouterOS](docs/routeros.en.md#bot-setup) or [Compose](docs/deploy.en.md). |

You need a token from [@BotFather](https://t.me/BotFather), your numeric Telegram user ID and a reachable Transmission RPC endpoint. To find your ID, temporarily use `TT_MASTERS=1`, send `/start` in a private chat, replace `1` with your ID and restart the bot. If you already know your ID, set it directly.

The [tg-ru4-ros.tar](https://github.com/grishgun/tg-torrent-ru/releases/download/v2.3.0-ru4/tg-ru4-ros.tar) image contains the Linux ARM64 bot and its runtime files. Run Transmission separately. Before importing, compare the archive against [SHA256SUMS](https://github.com/grishgun/tg-torrent-ru/releases/download/v2.3.0-ru4/SHA256SUMS).

## Using the bot

Send `/menu` to open the dashboard. Navigation updates one Telegram message. **Назад** takes you back.

| Button | What it does |
|---|---|
| ➕ **Добавить** · Add | Accepts a `.torrent` file or magnet link. You can also send either directly in chat. A tracker discussion page is not a torrent file. |
| 📋 **Все торренты** · All torrents | Open a torrent to check speed and ETA, pause or resume the download, select files and set priorities. |
| 📊 **Статистика** · Statistics | Check transfer rates, session totals and lifetime traffic. Pin a summary that refreshes roughly every five seconds while downloading. |
| ⚙️ **Ещё** · More | Browse queues and errors, check free space in the download directory, manage alerts and set the download limit. |

### Share bandwidth with other devices

Open **Ещё → 🚀 Ограничение скорости**. Choose **25, 30 or 35 MB/s** (200, 240 or 280 Mbps) or **Unlim** to disable the normal session download cap. The check mark reflects the value confirmed by Transmission.

The limit applies across all downloads in normal mode. Upload and per-torrent limits remain unchanged. If Turtle mode is active, its alternative limits take precedence.

### When a download finishes

Completion and connection loss/recovery alerts are on by default. You can also enable torrent error and low-space alerts under **Ещё → Уведомления**.

The bot sets a zero seed ratio target on torrents it adds or resumes. Its watcher also stops completed seeds configured with that target. Uploads can still occur during downloads. Check your tracker's seeding policy before using this setup.

After moving a file to your PC, use **Из списка → Убрать из списка** to remove only the task. **Удалить с SSD** requests deletion of data on the server and asks for confirmation in the torrent card. Configure SMB file access separately if needed.

## Access and storage

- The bot polls Telegram over outbound HTTPS. Keep RPC on a trusted network and port 9091 closed to the internet.
- Use a private chat and numeric IDs in `TT_MASTERS`. Authorized users can delete data. Keep tokens, passwords, `.env`, `state.json`, router exports and personal logs private.
- Persist `/config/state.json` for chat preferences and pinned status. Stop the bot and back up the file before an upgrade. Run one polling instance per token.

## Credits

An independent Russian-language edition of [pyed/transmission-telegram v2.3.0](https://github.com/pyed/transmission-telegram). This edition adds an inline menu, automatic seeding stops and speed presets. Thanks to the upstream contributors.

[Apache License 2.0](LICENSE) · [Attribution and changes](NOTICE) · [Third-party notices](pack/licenses/) · [Release notes](RELEASE.md)
