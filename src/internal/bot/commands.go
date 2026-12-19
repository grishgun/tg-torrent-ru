// Modified for the Russian inline menu, home edition 2.3.0-ru2 (2026-12-20).

package bot

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/pyed/transmission-telegram/v2/internal/state"
)

// command is one of the bot's commands.
type command struct {
	name    string
	aliases []string
	args    string // how its arguments are written in /help, if it takes any
	help    string // what it does, for /help and Telegram's command menu
	run     func(*Bot, context.Context, *request)
}

// commandSection is a heading of /help and the commands under it.
type commandSection struct {
	title    string
	commands []command
}

// commandTable is every command, in the order /help and the command menu
// show them. It is the one list: dispatch, /help, and the menu come from it.
// It is a function, not a variable, because /help reads it.
func commandTable() []commandSection {
	return []commandSection{
		{"Списки торрентов", []command{
			{"list", []string{"li", "ls"}, "[tracker]", "Все торренты или поиск по трекеру", (*Bot).list},
			{"head", []string{"he"}, "[n]", "Первые торренты со скоростями", (*Bot).head},
			{"tail", []string{"ta"}, "[n]", "Последние торренты со скоростями", (*Bot).tail},
			{"active", []string{"ac"}, "", "Активные передачи", (*Bot).active},
			{"downs", []string{"dg"}, "", "Загрузки и очередь", (*Bot).downs},
			{"seeding", []string{"sd"}, "", "Раздачи", (*Bot).seeding},
			{"paused", []string{"pa"}, "", "На паузе", (*Bot).paused},
			{"checking", []string{"ch"}, "", "Проверка данных", (*Bot).checking},
			{"errors", []string{"er"}, "", "Ошибки", (*Bot).errors},
			{"latest", []string{"la"}, "[n]", "Новые торренты", (*Bot).latest},
			{"search", []string{"se"}, "<words>", "Поиск по названию", (*Bot).search},
			{"labels", nil, "[label|-]", "Метки", (*Bot).labels},
			{"queue", []string{"qu"}, "[top|up|down|bottom <id…>]", "Очередь загрузок", (*Bot).queue},
			{"info", []string{"in"}, "<id…>", "Карточка торрента", (*Bot).info},
			{"files", []string{"fi"}, "<id>", "Выбрать файлы и приоритеты", (*Bot).files},
		}},
		{"Управление торрентами", []command{
			{"add", []string{"ad"}, "<link…> [d=folder] [l=label] [paused]", "Добавить ссылку или отправить файл в чат", (*Bot).add},
			{"stop", []string{"sp"}, "<id…|all>", "Приостановить", (*Bot).stop},
			{"start", []string{"st"}, "<id…|all>", "Открыть меню, с номером — продолжить загрузку", (*Bot).start},
			{"check", []string{"ck"}, "<id…|all>", "Проверить файлы", (*Bot).check},
			{"move", []string{"mv"}, "<id…> <folder>", "Переместить", (*Bot).move},
			{"setlabel", nil, "<id…> <label…|->", "Назначить метку", (*Bot).setlabel},
			{"reannounce", []string{"ra"}, "<id…|all>", "Запросить пиров", (*Bot).reannounce},
			{"del", []string{"rm"}, "<id…>", "Убрать из списка, оставив файлы", (*Bot).del},
			{"deldata", nil, "<id…> [confirm]", "Удалить вместе с файлами", (*Bot).deldata},
		}},
		{"Статистика и настройки", []command{
			{"status", nil, "[off]", "Закрепить сводку или отключить её", (*Bot).status},
			{"digest", nil, "[HH:MM [weekly|monthly]|now|off]", "Настроить отчёты", (*Bot).digest},
			{"speed", []string{"ss"}, "", "Текущая скорость", (*Bot).speed},
			{"stats", []string{"sa"}, "", "Статистика", (*Bot).stats},
			{"count", []string{"co"}, "", "Количество по состояниям", (*Bot).count},
			{"trackers", []string{"tr"}, "", "Трекеры", (*Bot).trackers},
			{"sort", []string{"so"}, "[rev] <method>", "Сортировка", (*Bot).sort},
			{"turtle", []string{"alt", "tu"}, "[on|off|schedule …|limits …]", "Альтернативные лимиты", (*Bot).turtle},
			{"free", []string{"space", "disk"}, "[path]", "Свободное место", (*Bot).free},
			{"port", nil, "", "Проверить входящие подключения", (*Bot).port},
			{"limit", nil, "[down N] [up N] | off", "Лимиты скорости, КБ/с", (*Bot).limit},
			{"downlimit", []string{"dl"}, "[KB/s|off]", "Лимит загрузки, КБ/с", (*Bot).downlimit},
			{"uplimit", []string{"ul"}, "[KB/s|off]", "Лимит отдачи, КБ/с", (*Bot).uplimit},
			{"downloaddir", []string{"dd"}, "<path>", "Задать папку для загрузок", (*Bot).downloaddir},
			{"notify", nil, "[on|off|<kind> on|off]", "Уведомления", (*Bot).notify},
			{"whoami", nil, "", "Мой номер и номер чата", (*Bot).whoami},
			{"version", []string{"ver"}, "", "Версии бота и Transmission", (*Bot).version},
			{"help", nil, "", "Список команд", (*Bot).help},
		}},
	}
}

// registerCommands builds the dispatch map from the command table, by name
// and by alias.
func (b *Bot) registerCommands() {
	b.commands = make(map[string]commandFunc)
	b.commands["menu"] = b.openPanel
	b.commands["меню"] = b.openPanel
	for _, section := range commandTable() {
		for _, c := range section.commands {
			run := c.run
			handler := func(ctx context.Context, r *request) { run(b, ctx, r) }
			for _, name := range append([]string{c.name}, c.aliases...) {
				b.commands[name] = handler
			}
		}
	}
}

// helpText is the reply to /help.
func helpText() string {
	var text strings.Builder
	for i, section := range commandTable() {
		if i > 0 {
			text.WriteString("\n")
		}
		fmt.Fprintf(&text, "<b>%s</b>\n", esc(section.title))
		for _, c := range section.commands {
			text.WriteString("/" + c.name)
			if c.args != "" {
				text.WriteString(" " + esc(c.args))
			}
			text.WriteString(" — " + esc(c.help))
			text.WriteString("\n")
		}
	}
	text.WriteString("\nОткрыть панель — /menu. Для добавления отправь .torrent или magnet-ссылку.\nКоманда /deldata удаляет и файлы на диске.")
	return text.String()
}

func (b *Bot) help(ctx context.Context, r *request) {
	b.send(ctx, r.place(), helpText(), keyboardRU(oneRU(buttonRU("🏠 В меню", "home"))))
}

// menuCommands is the command menu Telegram shows when "/" is typed.
func menuCommands() []models.BotCommand {
	return []models.BotCommand{
		{Command: "menu", Description: "🏠 Открыть меню"},
		{Command: "list", Description: "📋 Все торренты"},
		{Command: "downs", Description: "📥 Текущие загрузки"},
		{Command: "free", Description: "💾 Место на SSD"},
		{Command: "status", Description: "📌 Закрепить сводку"},
		{Command: "help", Description: "📖 Все команды"},
	}
}

// earlierMenus are the command names of the menus earlier versions
// registered: v2.0 and v2.1.
var earlierMenus = [][]string{
	{"list", "head", "tail", "active", "downs", "seeding", "paused", "checking", "errors", "speed", "stats",
		"free", "turtle", "count", "help", "version"},
	{"list", "head", "tail", "active", "downs", "seeding", "paused", "checking", "errors", "latest", "search",
		"info", "add", "stop", "start", "check", "del", "deldata", "speed", "stats", "free", "turtle",
		"reannounce", "downlimit", "uplimit", "downloaddir", "sort", "trackers", "count", "help", "version"},
}

// registerMenu gives the bot its command menu, so that typing / in a chat
// lists the commands: when it has none, or has one this bot registered,
// from this version or an earlier one. A menu with other commands was set
// in BotFather by the owner, and is kept.
func (b *Bot) registerMenu(ctx context.Context) {
	current, err := b.API.GetMyCommands(ctx, &tgbot.GetMyCommandsParams{})
	if err != nil {
		b.Logger.Warn("Could not read the command menu", "error", err)
		return
	}
	menu := menuCommands()
	if slices.Equal(current, menu) {
		b.rememberMenu(menu)
		return
	}
	var registered []string
	b.State.Read(func(data *state.Data) { registered = data.Menu })
	names := commandNames(current)
	var legacy []string
	for _, section := range commandTable() {
		for _, c := range section.commands {
			legacy = append(legacy, c.name)
		}
	}
	ours := slices.Equal(names, legacy) || len(current) == 0 || slices.Equal(names, commandNames(menu)) || slices.Equal(names, registered) ||
		slices.ContainsFunc(earlierMenus, func(earlier []string) bool { return slices.Equal(names, earlier) })
	if !ours {
		b.Logger.Info("Keeping the command menu set in BotFather")
		return
	}
	if _, err := b.API.SetMyCommands(ctx, &tgbot.SetMyCommandsParams{Commands: menu}); err != nil {
		b.Logger.Warn("Could not set the command menu", "error", err)
		return
	}
	b.rememberMenu(menu)
	b.Logger.Info("Registered the command menu with Telegram")
}

// rememberMenu saves the commands of the menu the bot registered, so that a
// later version, whose commands differ, can tell it from one set in
// BotFather.
func (b *Bot) rememberMenu(menu []models.BotCommand) {
	names := commandNames(menu)
	var known bool
	b.State.Read(func(data *state.Data) { known = slices.Equal(data.Menu, names) })
	if known {
		return
	}
	if err := b.State.Update(func(data *state.Data) { data.Menu = names }); err != nil {
		b.Logger.Warn("Could not save the command menu", "error", err)
	}
}

func commandNames(menu []models.BotCommand) []string {
	names := make([]string, len(menu))
	for i, command := range menu {
		names[i] = command.Command
	}
	return names
}
