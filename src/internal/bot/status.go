// Modified for the Russian inline menu, home edition 2.3.0-ru2 (2026-12-20).

package bot

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/pyed/transmission"
	"github.com/pyed/transmission-telegram/v2/internal/redact"
	"github.com/pyed/transmission-telegram/v2/internal/state"
)

// A status message is one the bot pins in a chat and keeps up to date:
// speeds and limits, what Transmission transferred this session, torrents
// at work, and free space. A chat, or each topic of one, has one. They are
// saved in the state, so they stay up to date after a restart.

// Poll Transmission locally. Show the timestamp on every active download tick.
// A periodic heartbeat detects deleted messages, even when nothing changes.
const (
	statusInterval  = 5 * time.Second
	statusHeartbeat = 15 * time.Minute
)

// Cached only in memory under statusMu. Restarting forces one fresh edit.
type statusSnapshot struct {
	id     int
	text   string
	sent   time.Time
	active bool
}

func (s statusSnapshot) display() string {
	return s.text + "\n<i>Обновлено в " + s.sent.Format("15:04:05") + "</i>"
}

func (b *Bot) rememberStatus(place state.Place, snapshot statusSnapshot) {
	if b.statusCache == nil {
		b.statusCache = make(map[state.Place]statusSnapshot)
	}
	b.statusCache[place] = snapshot
}

// statusEndedNote is what a status message that is no longer updated is
// left saying, and what its Refresh button answers.
const statusEndedNote = "📊 Эта сводка больше не обновляется. Отправь /status для новой."

func statusKeyboard() *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{{Text: "🔄 Обновить", CallbackData: "sr"}}}}
}

// timeNow is the time; tests set b.now.
func (b *Bot) timeNow() time.Time {
	if b.now != nil {
		return b.now()
	}
	return time.Now()
}

// status answers /status with a status message, pinned, in place of the
// chat's or topic's earlier one; /status off ends it.
func (b *Bot) status(ctx context.Context, r *request) {
	switch strings.ToLower(strings.Join(r.args, " ")) {
	case "":
	case "off":
		if !b.stopStatus(ctx, r.place(), statusEndedNote) {
			b.reply(ctx, r, "Здесь нет активной сводки.")
			return
		}
		b.reply(ctx, r, "Сводка откреплена и больше не обновляется.")
		return
	default:
		b.reply(ctx, r, "Для сводки отправь /status, для отключения — /status off.")
		return
	}
	b.statusMu.Lock()
	defer b.statusMu.Unlock()
	// Only replace an existing pin after the new one succeeds.
	snapshot := b.renderStatus(ctx)
	messageID, place, err := b.sendIn(ctx, r.place(), snapshot.display(), statusKeyboard())
	if err != nil || messageID == 0 {
		return
	}
	snapshot.id = messageID
	err = b.retryTelegram(ctx, func() error {
		pinned, err := b.API.PinChatMessage(ctx, &tgbot.PinChatMessageParams{ChatID: place.Chat, MessageID: messageID, DisableNotification: true})
		if err == nil && !pinned {
			return fmt.Errorf("Telegram не подтвердил закрепление")
		}
		return err
	})
	if err != nil {
		note := "⚠️ Не удалось закрепить сводку. " + esc(redact.Error(err))
		if place.Chat < 0 {
			note += "\nПроверь, разрешено ли боту закреплять сообщения в группе."
		}
		if err := b.edit(ctx, place.Chat, messageID, note, nil); err != nil {
			b.reply(ctx, &request{chatID: place.Chat, topic: place.Topic}, note)
		}
		return
	}
	var old int
	if err := b.State.Update(func(data *state.Data) {
		if data.Status == nil {
			data.Status = make(map[state.Place]int)
		}
		old = data.Status[place]
		data.Status[place] = messageID
	}); err != nil {
		b.Logger.Warn("Could not save the status message; it stays up to date until the bot stops", "error", err)
	}
	b.rememberStatus(place, snapshot)
	if old != 0 && old != messageID {
		b.endStatusMessage(ctx, place.Chat, old, "📊 Новая сводка в следующем сообщении.")
	}
}

// stopStatus ends a chat's or topic's status message, if it has one: it is
// unpinned and left saying note. It reports whether there was one.
func (b *Bot) stopStatus(ctx context.Context, place state.Place, note string) bool {
	b.statusMu.Lock()
	defer b.statusMu.Unlock()
	return b.stopStatusLocked(ctx, place, note)
}

func (b *Bot) stopStatusLocked(ctx context.Context, place state.Place, note string) bool {
	var messageID int
	b.State.Read(func(data *state.Data) { messageID = data.Status[place] })
	delete(b.statusCache, place)
	if messageID == 0 {
		return false
	}
	if err := b.State.Update(func(data *state.Data) { delete(data.Status, place) }); err != nil {
		b.Logger.Warn("Could not save the status message", "error", err)
	}
	b.endStatusMessage(ctx, place.Chat, messageID, note)
	return true
}

func (b *Bot) endStatusMessage(ctx context.Context, chatID int64, messageID int, note string) {
	noButtons := &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{}}
	if err := b.edit(ctx, chatID, messageID, note, noButtons); err != nil {
		b.Logger.Warn("Could not end the status message", "chat_id", chatID, "error", err)
	}
	err := b.retryTelegram(ctx, func() error {
		_, err := b.API.UnpinChatMessage(ctx, &tgbot.UnpinChatMessageParams{ChatID: chatID, MessageID: messageID})
		return err
	})
	if err != nil {
		b.Logger.Warn("Could not unpin the status message", "chat_id", chatID, "error", err)
	}
}

// watchStatus keeps status messages up to date until ctx ends, beginning
// with those saved before a restart.
func (b *Bot) watchStatus(ctx context.Context) {
	ticker := time.NewTicker(statusInterval)
	defer ticker.Stop()
	for {
		b.checkStatus(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// checkStatus brings every status message up to date. With none, it asks
// Transmission nothing.
func (b *Bot) checkStatus(ctx context.Context) {
	var places map[state.Place]int
	b.State.Read(func(data *state.Data) { places = maps.Clone(data.Status) })
	if len(places) == 0 {
		return
	}
	next := b.renderStatus(ctx)
	for _, place := range slices.SortedFunc(maps.Keys(places), state.Place.Compare) {
		b.updateStatus(ctx, place, places[place], next, false) // logs its own failure
	}
}

// updateStatus shows text in a chat's or topic's status message, if it
// still has one. When the message is gone, or the bot can no longer post in
// the chat, the status ends.
func (b *Bot) updateStatus(ctx context.Context, place state.Place, expected int, next statusSnapshot, force bool) error {
	b.statusMu.Lock()
	defer b.statusMu.Unlock()
	var messageID int
	b.State.Read(func(data *state.Data) { messageID = data.Status[place] })
	if messageID == 0 || messageID != expected {
		return nil
	}
	next.id = messageID
	if prev := b.statusCache[place]; !force && !next.active && prev.id == messageID && prev.text == next.text && next.sent.Sub(prev.sent) < statusHeartbeat {
		return nil
	}
	err := b.edit(ctx, place.Chat, messageID, next.display(), statusKeyboard())
	switch {
	case err == nil:
		b.rememberStatus(place, next)
	case statusGone(err):
		delete(b.statusCache, place)
		b.Logger.Info("Stopped updating a status message that is gone", "chat_id", place.Chat, "topic", place.Topic, "error", err)
		if saveErr := b.State.Update(func(data *state.Data) { delete(data.Status, place) }); saveErr != nil {
			b.Logger.Warn("Could not save the status message", "error", saveErr)
		}
	default:
		b.Logger.Warn("Could not update the status message", "chat_id", place.Chat, "topic", place.Topic, "error", err)
	}
	return err
}

// statusGone reports whether err says a status message can no longer be
// edited: it was deleted, or the bot can no longer post in its chat.
func statusGone(err error) bool {
	text := strings.ToLower(err.Error())
	return chatGone(err) || strings.Contains(text, "message to edit not found") ||
		strings.Contains(text, "message_id_invalid") || strings.Contains(text, "message can't be edited")
}

// refreshStatus brings a status message up to date at once: sr.
func (b *Bot) refreshStatus(ctx context.Context, p *press) {
	var place state.Place
	var found bool
	// Found by its ID, which is all Telegram tells of a message that is
	// too old to show the bot.
	b.State.Read(func(data *state.Data) {
		for where, messageID := range data.Status {
			if where.Chat == p.chatID && messageID == p.messageID {
				place, found = where, true
			}
		}
	})
	if !found {
		b.answerCallback(ctx, p.query.ID, statusEndedNote, true)
		return
	}
	if err := b.updateStatus(ctx, place, p.messageID, b.renderStatus(ctx), true); err != nil {
		b.answerCallback(ctx, p.query.ID, "Не удалось обновить сводку. "+redact.Error(err), true)
		return
	}
	b.answerCallback(ctx, p.query.ID, "Обновлено", false)
}

// Keep the frequent torrent-get request small.
var statusFields = []string{"id", "status", "error", "name", "percentDone", "rateDownload", "eta"}

var statusUnits = strings.NewReplacer("kB", "кБ", "MB", "МБ", "GB", "ГБ", "TB", "ТБ", "PB", "ПБ", "EB", "ЭБ", "B", "Б", ".", ",")

func statusSize(n uint64) string { return statusUnits.Replace(size(n)) }
func statusRate(n uint64) string { return statusSize(n) + "/с" }

func statusETA(seconds time.Duration) string {
	switch {
	case seconds < 0:
		return "время неизвестно"
	case seconds >= 86400:
		return fmt.Sprintf("%d д %d ч", seconds/86400, seconds/3600%24)
	case seconds >= 3600:
		return fmt.Sprintf("%d ч %d мин", seconds/3600, seconds/60%60)
	case seconds >= 60:
		return fmt.Sprintf("%d мин %d с", seconds/60, seconds%60)
	default:
		return fmt.Sprintf("%d с", seconds)
	}
}

// renderStatus describes Transmission now.
func (b *Bot) renderStatus(ctx context.Context) statusSnapshot {
	stats, err := b.Client.GetStats(ctx)
	var session *transmission.Session
	if err == nil {
		session, err = b.Client.GetSession(ctx)
	}
	var torrents transmission.Torrents
	if err == nil {
		torrents, err = b.Client.GetTorrentsByIDs(ctx, nil, statusFields...)
	}
	if err != nil {
		return statusSnapshot{text: "🔴 Transmission не отвечает. " + esc(redact.Error(err)), sent: b.timeNow()}
	}

	lines := []string{
		fmt.Sprintf("<b>📥 %s  ·  📤 %s</b>", statusRate(stats.DownloadSpeed), statusRate(stats.UploadSpeed)),
	}
	var active transmission.Torrents
	var seeding, errored int
	for _, t := range torrents {
		switch t.Status {
		case transmission.StatusDownloading:
			active = append(active, t)
		case transmission.StatusSeeding:
			seeding++
		}
		if t.Error != transmission.ErrorNone {
			errored++
		}
	}
	lines = append(lines, fmt.Sprintf("Всего %d · загрузок %d · раздач %d", len(torrents), len(active), seeding))
	if errored > 0 {
		lines = append(lines, fmt.Sprintf("⚠️ С ошибками %d", errored))
	}
	if free, ok := b.freeSpace(ctx, session.DownloadDir); ok {
		lines = append(lines, "💾 Свободно "+statusSize(free))
	}

	// Fastest first, stable on ties even when RPC returns a different order.
	slices.SortFunc(active, func(a, b *transmission.Torrent) int {
		return cmp.Or(cmp.Compare(b.RateDownload, a.RateDownload), cmp.Compare(a.ID, b.ID))
	})
	for _, t := range active[:min(3, len(active))] {
		name := strings.Join(strings.Fields(t.Name), " ")
		if name == "" {
			name = fmt.Sprintf("Торрент №%d", t.ID)
		}
		lines = append(lines, "", "🔹 <b>"+esc(shorten(name, 52))+"</b>",
			fmt.Sprintf("%s · ↓ %s · ⏳ %s", strings.ReplaceAll(percent(t.PercentDone), ".", ","), statusRate(t.RateDownload), statusETA(t.Eta)))
	}

	limit := func(normal int64, enabled bool, turtle int64) string {
		switch {
		case session.AltSpeedEnabled:
			return fmt.Sprintf("%d кБ/с", turtle)
		case enabled:
			return fmt.Sprintf("%d кБ/с", normal)
		}
		return "без лимита"
	}
	if session.AltSpeedEnabled || session.SpeedLimitDownEnabled || session.SpeedLimitUpEnabled {
		label := "Лимиты"
		if session.AltSpeedEnabled {
			label = "🐢 Лимиты"
		}
		lines = append(lines, "", fmt.Sprintf("%s ↓ %s · ↑ %s", label,
			limit(session.SpeedLimitDown, session.SpeedLimitDownEnabled, session.AltSpeedDown),
			limit(session.SpeedLimitUp, session.SpeedLimitUpEnabled, session.AltSpeedUp)))
	}
	lines = append(lines, fmt.Sprintf("За сеанс ↓ %s · ↑ %s", statusSize(stats.CurrentStats.DownloadedBytes), statusSize(stats.CurrentStats.UploadedBytes)))
	return statusSnapshot{text: strings.Join(lines, "\n"), sent: b.timeNow(), active: len(active) > 0}
}
