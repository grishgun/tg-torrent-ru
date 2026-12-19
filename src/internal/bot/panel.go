// Home edition for transmission-telegram 2.3.0. Russian inline dashboard.
package bot

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"
	"github.com/pyed/transmission"
	"github.com/pyed/transmission-telegram/v2/internal/notify"
	"github.com/pyed/transmission-telegram/v2/internal/state"
)

type panelButton = models.InlineKeyboardButton
type panelKeyboard = models.InlineKeyboardMarkup

const panelPageSize = 5

func buttonRU(text, action string) panelButton {
	return panelButton{Text: text, CallbackData: "p:" + action}
}
func backRU(action string) panelButton                { return buttonRU("‹ Назад", action) }
func refreshRU(action string) panelButton             { return buttonRU("🔄 Обновить", action) }
func keyboardRU(rows ...[]panelButton) *panelKeyboard { return &panelKeyboard{InlineKeyboard: rows} }
func oneRU(btn panelButton) []panelButton             { return []panelButton{btn} }

func panelHome() (string, *panelKeyboard) {
	add := buttonRU("➕ Добавить", "add")
	add.Style = "primary"
	return "<b>Домашние торренты</b>\n\nПришли файл <b>.torrent</b> или magnet-ссылку прямо в чат. Чтобы посмотреть прогресс, открой список торрентов.", keyboardRU(
		[]panelButton{add, buttonRU("📋 Все торренты", "list:0")},
		[]panelButton{buttonRU("📊 Статистика", "stats"), buttonRU("⚙️ Ещё", "more")})
}

func panelMore() (string, *panelKeyboard) {
	return "<b>Ещё</b>\n\nПроверь загрузки и место на SSD, настрой уведомления или скорость.", keyboardRU(
		[]panelButton{buttonRU("📥 Загрузки", "downs:0"), buttonRU("📤 Раздачи", "seeding:0")},
		[]panelButton{buttonRU("⏸ На паузе", "paused:0"), buttonRU("⚠️ Ошибки", "errors:0")},
		[]panelButton{buttonRU("💾 Место на SSD", "disk"), buttonRU("🔔 Уведомления", "alerts")},
		oneRU(buttonRU("🚀 Ограничение скорости", "cap")),
		oneRU(backRU("home")))
}

func (b *Bot) openPanel(ctx context.Context, r *request) {
	b.pendingAdd(r.place(), 0)
	text, kb := panelHome()
	b.send(ctx, r.place(), text, kb)
}

// The add prompt only decides which message to edit. It grants no permissions
// and cannot submit anything. Only a private chat can have an active prompt.
type addPrompt struct {
	messageID int
	until     time.Time
}

func (b *Bot) pendingAdd(place state.Place, messageID int) int {
	b.screensMu.Lock()
	defer b.screensMu.Unlock()
	now := time.Now()
	for k, a := range b.prompts {
		if now.After(a.until) {
			delete(b.prompts, k)
		}
	}
	prev := b.prompts[place]
	delete(b.prompts, place)
	if messageID > 0 && len(b.prompts) < maxScreens {
		if b.prompts == nil {
			b.prompts = make(map[state.Place]addPrompt)
		}
		b.prompts[place] = addPrompt{messageID, now.Add(15 * time.Minute)}
	}
	return prev.messageID
}

func (b *Bot) replyAdded(ctx context.Context, r *request, t *transmission.TorrentAdded, text string) {
	buttons := []panelButton{}
	if t.HashString != "" {
		buttons = append(buttons, buttonRU("📂 Открыть", fmt.Sprintf("open:home:0:%d:%s", t.ID, torrentFingerprint(t.HashString))))
	}
	buttons = append(buttons, buttonRU("🏠 В меню", "home"))
	kb := keyboardRU(buttons)
	if msg := b.pendingAdd(r.place(), 0); msg != 0 {
		if err := b.edit(ctx, r.chatID, msg, text, kb); err == nil {
			return
		}
	}
	// No prompt, or the user already removed it. A direct upload still works.
	b.send(ctx, r.place(), text, kb)
}

var listTitlesRU = map[string]string{
	"list": "📋 Все торренты", "downs": "📥 Загрузки", "paused": "⏸ На паузе", "seeding": "📤 Раздачи", "errors": "⚠️ Ошибки",
}

func panelParent(key string) string {
	switch key {
	case "stats", "list", "add", "more":
		return "home"
	}
	return "more"
}
func panelUnavailable(key, action string) (string, *panelKeyboard) {
	msg := "Не удалось получить данные от Transmission. Проверь, запущен ли контейнер, и повтори запрос."
	if key == "disk" {
		msg = "Не удалось проверить место в папке загрузок. Проверь подключение SSD и доступ Transmission к папке."
	}
	return msg, keyboardRU([]panelButton{backRU(panelParent(key)), refreshRU(action)})
}

func (b *Bot) panelDisk(ctx context.Context) (string, *panelKeyboard) {
	sess, err := b.Client.GetSession(ctx)
	if err != nil || sess.DownloadDir == "" {
		return panelUnavailable("disk", "disk")
	}
	free, total, err := b.Client.FreeSpace(ctx, sess.DownloadDir)
	if err != nil || free < 0 {
		return panelUnavailable("disk", "disk")
	}
	msg := "💾 <b>Место на SSD</b>\n\nСвободно   <b>" + statusSize(uint64(free)) + "</b>"
	if total > 0 && total >= free {
		used := total - free
		frac := float64(used) / float64(total)
		msg += fmt.Sprintf(" из %s\nЗанято   %s\n<code>%s</code>  %.0f%%", statusSize(uint64(total)), statusSize(uint64(used)), progressBar(frac, 12), 100*frac)
	}
	msg += "\n\nПапка загрузок\n<code>" + esc(shorten(sess.DownloadDir, 200)) + "</code>"
	return msg, keyboardRU([]panelButton{backRU("more"), refreshRU("disk")})
}

func (b *Bot) pinnedStatus(place state.Place) int {
	var id int
	b.State.Read(func(d *state.Data) { id = d.Status[place] })
	return id
}

// The separate pinned message survives navigation in the dashboard.
// Replaying a button never creates a second pin or removes a newer one.
func (b *Bot) panelStats(ctx context.Context, place state.Place) (string, *panelKeyboard) {
	id := b.pinnedStatus(place)
	button := buttonRU("📌 Закрепить скорость", "pin:on")
	hint := "Закрепи сводку, чтобы видеть скорость и прогресс каждые 5 секунд во время загрузки."
	if id > 0 {
		button = buttonRU("📍 Открепить сводку", fmt.Sprintf("pin:off:%d", id))
		hint = "📌 Сводка закреплена. При загрузке скорость обновляется каждые 5 секунд."
	}
	kb := keyboardRU(oneRU(button), []panelButton{backRU("home"), refreshRU("stats")})
	stats, err := b.Client.GetStats(ctx)
	if err != nil {
		msg, _ := panelUnavailable("stats", "stats")
		return msg + "\n\n" + hint, kb
	}
	msg := fmt.Sprintf("📊 <b>Статистика</b>\n\nВсего торрентов   <b>%d</b>\nАктивных   %d     Остановлено   %d\n\n<b>Скорость сейчас</b>\n↓ %s    ↑ %s\n\n<b>За текущий сеанс</b>\nПолучено   %s\nОтдано   %s\n\n<b>За всё время</b>\nПолучено   %s\nОтдано   %s",
		stats.TorrentCount, stats.ActiveTorrentCount, stats.PausedTorrentCount, statusRate(stats.DownloadSpeed), statusRate(stats.UploadSpeed),
		statusSize(stats.CurrentStats.DownloadedBytes), statusSize(stats.CurrentStats.UploadedBytes), statusSize(stats.CumulativeStats.DownloadedBytes), statusSize(stats.CumulativeStats.UploadedBytes))
	return msg + "\n\n<i>" + hint + "</i>", kb
}

func (b *Bot) panelList(ctx context.Context, chatID int64, key string, page int) (string, *panelKeyboard) {
	l, err := b.listing(ctx, chatID, key, nil)
	if err != nil {
		return panelUnavailable(key, key+":0")
	}
	total := len(l.torrents)
	pages := max(1, (total+panelPageSize-1)/panelPageSize)
	page = max(0, min(page, pages-1))
	route := key + ":" + strconv.Itoa(page)
	title := "<b>" + listTitlesRU[key] + "</b>"
	kb := keyboardRU()
	if total == 0 {
		title += "\n\n" + l.none
		if key == "list" {
			title += "\nПришли .torrent или magnet-ссылку в чат."
		}
	} else {
		title += fmt.Sprintf("  ·  %d\n\nНажми на название, чтобы открыть карточку.", total)
		for _, t := range l.torrents[page*panelPageSize : min(total, (page+1)*panelPageSize)] {
			name := strings.Join(strings.Fields(t.Name), " ")
			if name == "" || name == "-" {
				name = fmt.Sprintf("Торрент №%d", t.ID)
			}
			label := statusIcon(t) + " "
			if t.PercentDone < 1 {
				label += fmt.Sprintf("%.0f%%  ", min(t.PercentDone*100, 99.0))
			}
			label += shorten(name, 37)
			kb.InlineKeyboard = append(kb.InlineKeyboard, oneRU(buttonRU(label, fmt.Sprintf("open:%s:%d:%s", route, t.ID, torrentFingerprint(t.HashString)))))
		}
		if pages > 1 {
			title += fmt.Sprintf("\n<i>Страница %d из %d</i>", page+1, pages)
			var nav []panelButton
			if page > 0 {
				nav = append(nav, buttonRU("← Предыдущая", fmt.Sprintf("%s:%d", key, page-1)))
			}
			if page+1 < pages {
				nav = append(nav, buttonRU("Следующая →", fmt.Sprintf("%s:%d", key, page+1)))
			}
			kb.InlineKeyboard = append(kb.InlineKeyboard, nav)
		}
	}
	kb.InlineKeyboard = append(kb.InlineKeyboard, []panelButton{backRU(panelParent(key)), refreshRU(route)})
	return title, kb
}

func (b *Bot) panelAlerts(place state.Place, kind, mode string) (string, *panelKeyboard) {
	var saveErr error
	if kind != "" {
		saveErr = b.State.Update(func(d *state.Data) {
			chooseNotifications(d, place, func(kinds []string) []string {
				out := slices.DeleteFunc(kinds, func(k string) bool { return k == kind })
				if mode == "on" {
					out = append(out, kind)
				}
				return out
			})
		})
	}
	var selected []string
	b.State.Read(func(d *state.Data) { selected = notify.KindsOf(d, place) })
	labels := map[string]string{notify.Completed: "Загрузка завершена", notify.Outages: "Связь с Transmission", notify.Errors: "Ошибки торрентов", notify.Disk: "Мало места на SSD"}
	kb := keyboardRU()
	for _, k := range notify.Kinds {
		prefix, next := "▫️ ", "on"
		if slices.Contains(selected, k) {
			prefix, next = "✅ ", "off"
		}
		kb.InlineKeyboard = append(kb.InlineKeyboard, oneRU(buttonRU(prefix+labels[k], "alerts:"+k+":"+next)))
	}
	kb.InlineKeyboard = append(kb.InlineKeyboard, oneRU(backRU("more")))
	msg := "🔔 <b>Уведомления</b>\n\nГалочкой отмечены включённые уведомления. Нажми на строку, чтобы изменить настройку для этого чата."
	if saveErr != nil {
		msg += "\n\n⚠️ Изменение действует до перезапуска. Проверь права записи в папку настроек бота."
	}
	return msg, kb
}

// Route only the fixed dashboard vocabulary, after the normal master check.
// No button can dispatch a command by arbitrary name.
func (b *Bot) panelPress(ctx context.Context, p *press) {
	invalid := func() {
		b.answerCallback(ctx, p.query.ID, "Эта кнопка устарела. Открой меню заново.", true)
	}
	if p.chatID == 0 || p.messageID <= 0 || len(p.args) == 0 || len(p.query.Data) > 64 {
		invalid()
		return
	}
	key := p.args[0]
	if key == "open" {
		if len(p.args) != 5 || (listTitlesRU[p.args[1]] == "" && p.args[1] != "home") {
			invalid()
			return
		}
		page, err := strconv.Atoi(p.args[2])
		if err != nil || page < 0 {
			invalid()
			return
		}
		t, ok := b.pressedTorrent(ctx, p, p.args[3], p.args[4])
		if !ok {
			return
		}
		b.answerCallback(ctx, p.query.ID, "", false)
		b.rememberScreen(screenKey{p.chatID, p.messageID}, &screen{command: "panel", args: []string{p.args[1]}, page: page})
		b.editPressed(ctx, p, torrentCard(t, true), cardKeyboard(t, true))
		return
	}
	var render func() (string, *panelKeyboard)
	qctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	switch {
	case key == "home" && len(p.args) == 1:
		render = panelHome
	case key == "more" && len(p.args) == 1:
		render = panelMore
	case key == "add" && len(p.args) == 1:
		render = func() (string, *panelKeyboard) {
			return "➕ <b>Добавить торрент</b>\n\n📎 Нажми на скрепку и отправь файл <b>.torrent</b>.\n\n🔗 Или вставь в чат ссылку, которая начинается с <code>magnet:?</code>, и отправь её.\n\n<i>После скачивания раздача остановится. Файлы останутся на SSD.</i>", keyboardRU(oneRU(backRU("home")))
		}
	case key == "stats" && len(p.args) == 1:
		render = func() (string, *panelKeyboard) { return b.panelStats(qctx, p.place()) }
	case key == "pin" && ((len(p.args) == 2 && p.args[1] == "on") || (len(p.args) == 3 && p.args[1] == "off")):
		if p.query.Message.Message == nil {
			invalid()
			return
		}
		want := 0
		if p.args[1] == "off" {
			n, err := strconv.Atoi(p.args[2])
			if err != nil || n <= 0 {
				invalid()
				return
			}
			want = n
		}
		render = func() (string, *panelKeyboard) {
			place := p.place()
			if b.pinnedStatus(place) == want {
				if want == 0 {
					b.status(ctx, &request{chatID: place.Chat, topic: place.Topic})
				} else {
					b.stopStatus(ctx, place, statusEndedNote)
				}
			}
			after, done := context.WithTimeout(ctx, 7*time.Second)
			defer done()
			return b.panelStats(after, place)
		}
	case key == "cap" && len(p.args) == 1:
		render = func() (string, *panelKeyboard) { return b.downloadCapPanel(qctx, nil) }
	case key == "cap" && len(p.args) == 2:
		preset, ok := findCapPreset(p.args[1])
		if !ok || p.query.Message.Message == nil {
			invalid()
			return
		}
		render = func() (string, *panelKeyboard) { return b.downloadCapPanel(qctx, &preset) }
	case key == "disk" && len(p.args) == 1:
		render = func() (string, *panelKeyboard) { return b.panelDisk(qctx) }
	case key == "alerts" && len(p.args) == 1:
		render = func() (string, *panelKeyboard) { return b.panelAlerts(p.place(), "", "") }
	case key == "alerts" && len(p.args) == 3 && slices.Contains(notify.Kinds, p.args[1]) && (p.args[2] == "on" || p.args[2] == "off"):
		render = func() (string, *panelKeyboard) { return b.panelAlerts(p.place(), p.args[1], p.args[2]) }
	case listTitlesRU[key] != "" && len(p.args) == 2:
		page, err := strconv.Atoi(p.args[1])
		if err != nil || page < 0 {
			invalid()
			return
		}
		render = func() (string, *panelKeyboard) { return b.panelList(qctx, p.chatID, key, page) }
	default:
		invalid()
		return
	}
	b.answerCallback(ctx, p.query.ID, "", false)
	text, kb := render()
	if err := b.edit(ctx, p.chatID, p.messageID, text, kb); err != nil {
		b.Logger.Warn("Dashboard edit failed", "chat_id", p.chatID, "message_id", p.messageID)
		return
	}
	b.forgetScreen(p)
	if key == "add" && p.query.Message.Message != nil && p.query.Message.Message.Chat.Type == models.ChatTypePrivate {
		b.pendingAdd(p.place(), p.messageID)
	} else {
		b.screensMu.Lock()
		if b.prompts[p.place()].messageID == p.messageID {
			delete(b.prompts, p.place())
		}
		b.screensMu.Unlock()
	}
}
