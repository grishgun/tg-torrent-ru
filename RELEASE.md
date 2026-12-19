## TG Torrent RU · 2.3.0-ru4

Первый публичный выпуск русскоязычной версии [pyed/transmission-telegram](https://github.com/pyed/transmission-telegram). Отправьте боту файл `.torrent` или magnet-ссылку и следите за загрузкой в закреплённом сообщении. В карточке можно выбирать файлы, менять приоритеты и управлять заданием. В меню **Ещё** доступны уведомления, место на диске и общий лимит скачивания **25 / 30 / 35 МБ/с / Unlim**.

**Перед установкой** учтите, что бот задаёт нулевой целевой коэффициент раздачи при добавлении и возобновлении загрузок. Если у трекера есть требования к раздаче, проверьте их. Перед обновлением остановите бота и сохраните копию `/config/state.json`.

[WinBox и RouterOS](https://github.com/grishgun/tg-torrent-ru/blob/v2.3.0-ru4/docs/routeros.ru.md) · [Docker Compose](https://github.com/grishgun/tg-torrent-ru/blob/v2.3.0-ru4/docs/deploy.ru.md) · [Сборка](https://github.com/grishgun/tg-torrent-ru/blob/v2.3.0-ru4/docs/build.ru.md)

---

First public release of this independent Russian-language edition. Send a torrent file or magnet link, track progress in a pinned summary and receive completion alerts. Choose files and priorities from a torrent card. Open **Ещё** to see available disk space and choose a global download limit of **25 / 30 / 35 MB/s / Unlim**.

**Before installing**, check your tracker's seeding rules. The bot applies a zero seed ratio target to downloads it adds or resumes. Stop the bot and back up `/config/state.json` before upgrading.

[WinBox and RouterOS](https://github.com/grishgun/tg-torrent-ru/blob/v2.3.0-ru4/docs/routeros.en.md) · [Docker Compose](https://github.com/grishgun/tg-torrent-ru/blob/v2.3.0-ru4/docs/deploy.en.md) · [Build instructions](https://github.com/grishgun/tg-torrent-ru/blob/v2.3.0-ru4/docs/build.en.md)

| Файл / File | Назначение / Purpose |
|---|---|
| `tg-ru4-ros.tar` | Образ бота ARM64 для RouterOS. Загружайте целиком. / ARM64 bot image for RouterOS. Import the TAR intact. |
| `SHA256SUMS` | Проверьте архив до установки. / Check the archive before importing. |
| `demo.html` | Откройте скачанный файл в браузере. / Offline demo with sample data. |
| `Source code` | Исходники и конфигурация Docker Compose. / Source and Docker Compose configuration. |

Transmission устанавливается отдельно. / Transmission runs separately.
