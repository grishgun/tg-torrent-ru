# Команды TG Torrent RU

[Русский обзор](../README.md) · [English overview](../README.en.md) · [RouterOS](../docs/routeros.ru.md) · [Docker Compose](../docs/deploy.ru.md)

Откройте `/menu` для управления кнопками. Идентификаторы торрентов выдаёт текущий сеанс Transmission. После перезапуска получите свежий список через `/list`. Кнопки в карточке сверяют отпечаток торрента перед действием.

Use `/menu` for the Russian button interface. Use `/list` after a Transmission restart to get the current torrent IDs. The two removal actions have different effects. `/del` removes the task and keeps data. `/deldata` can delete files on the server.

<!-- BEGIN COMMANDS: made from internal/bot/commands.go; go test ./internal/bot -run TestREADMEListsEveryCommand -update rewrites it -->

**Списки торрентов**

| Command | Aliases | What it does |
|---|---|---|
| `/list [tracker]` | `/li`, `/ls` | Все торренты или поиск по трекеру |
| `/head [n]` | `/he` | Первые торренты со скоростями |
| `/tail [n]` | `/ta` | Последние торренты со скоростями |
| `/active` | `/ac` | Активные передачи |
| `/downs` | `/dg` | Загрузки и очередь |
| `/seeding` | `/sd` | Раздачи |
| `/paused` | `/pa` | На паузе |
| `/checking` | `/ch` | Проверка данных |
| `/errors` | `/er` | Ошибки |
| `/latest [n]` | `/la` | Новые торренты |
| `/search <words>` | `/se` | Поиск по названию |
| `/labels [label\|-]` | — | Метки |
| `/queue [top\|up\|down\|bottom <id…>]` | `/qu` | Очередь загрузок |
| `/info <id…>` | `/in` | Карточка торрента |
| `/files <id>` | `/fi` | Выбрать файлы и приоритеты |

**Управление торрентами**

| Command | Aliases | What it does |
|---|---|---|
| `/add <link…> [d=folder] [l=label] [paused]` | `/ad` | Добавить ссылку или отправить файл в чат |
| `/stop <id…\|all>` | `/sp` | Приостановить |
| `/start <id…\|all>` | `/st` | Открыть меню, с номером — продолжить загрузку |
| `/check <id…\|all>` | `/ck` | Проверить файлы |
| `/move <id…> <folder>` | `/mv` | Переместить |
| `/setlabel <id…> <label…\|->` | — | Назначить метку |
| `/reannounce <id…\|all>` | `/ra` | Запросить пиров |
| `/del <id…>` | `/rm` | Убрать из списка, оставив файлы |
| `/deldata <id…> [confirm]` | — | Удалить вместе с файлами |

**Статистика и настройки**

| Command | Aliases | What it does |
|---|---|---|
| `/status [off]` | — | Закрепить сводку или отключить её |
| `/digest [HH:MM [weekly\|monthly]\|now\|off]` | — | Настроить отчёты |
| `/speed` | `/ss` | Текущая скорость |
| `/stats` | `/sa` | Статистика |
| `/count` | `/co` | Количество по состояниям |
| `/trackers` | `/tr` | Трекеры |
| `/sort [rev] <method>` | `/so` | Сортировка |
| `/turtle [on\|off\|schedule …\|limits …]` | `/alt`, `/tu` | Альтернативные лимиты |
| `/free [path]` | `/space`, `/disk` | Свободное место |
| `/port` | — | Проверить входящие подключения |
| `/limit [down N] [up N] \| off` | — | Лимиты скорости, КБ/с |
| `/downlimit [KB/s\|off]` | `/dl` | Лимит загрузки, КБ/с |
| `/uplimit [KB/s\|off]` | `/ul` | Лимит отдачи, КБ/с |
| `/downloaddir <path>` | `/dd` | Задать папку для загрузок |
| `/notify [on\|off\|<kind> on\|off]` | — | Уведомления |
| `/whoami` | — | Мой номер и номер чата |
| `/version` | `/ver` | Версии бота и Transmission |
| `/help` | — | Список команд |

<details>
<summary>The command menu, for BotFather</summary>

The bot sets Telegram's command menu itself, and keeps one set in BotFather. To set it yourself, send `/setcommands` to [@BotFather](https://t.me/BotFather), choose the bot, and paste:

```text
menu - 🏠 Открыть меню
list - 📋 Все торренты
downs - 📥 Текущие загрузки
free - 💾 Место на SSD
status - 📌 Закрепить сводку
help - 📖 Все команды
```

</details>

<!-- END COMMANDS -->
