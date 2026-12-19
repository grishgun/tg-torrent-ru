// Modified for the Russian inline menu, home edition 2.3.0-ru2 (2026-12-20).

package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-telegram/bot/models"
	"github.com/pyed/transmission"
	"github.com/pyed/transmission-telegram/v2/internal/redact"
	"github.com/pyed/transmission-telegram/v2/internal/state"
)

// cardFields are the torrent fields a card shows.
var cardFields = []string{
	"id", "hashString", "name", "status", "error", "errorString", "percentDone", "metadataPercentComplete",
	"haveValid", "haveUnchecked", "sizeWhenDone", "rateDownload", "rateUpload", "uploadRatio", "eta",
	"downloadedEver", "uploadedEver", "addedDate", "downloadDir", "trackers", "labels",
	"peersConnected", "peersSendingToUs", "peersGettingFromUs",
}

// errNoTorrent is the answer for a torrent ID Transmission does not have.
var errNoTorrent = errors.New("Торрент с таким номером не найден")

// cardTorrent fetches what a card shows of one torrent.
func (b *Bot) cardTorrent(ctx context.Context, id int) (*transmission.Torrent, error) {
	torrents, err := b.Client.GetTorrentsByIDs(ctx, []int{id}, cardFields...)
	if err != nil {
		return nil, err
	}
	if len(torrents) == 0 {
		return nil, errNoTorrent
	}
	return torrents[0], nil
}

// torrentFingerprint is the start of a torrent's info-hash, which buttons
// carry with its ID: Transmission gives IDs anew when it restarts, so an old
// button could otherwise act on another torrent.
func torrentFingerprint(hash string) string {
	const fingerprintLength = 16
	hash = strings.ToLower(strings.TrimSpace(hash))
	if len(hash) > fingerprintLength {
		return hash[:fingerprintLength]
	}
	return hash
}

// cardKeyboard is a card's buttons, the same however the torrent changes,
// so that a live card keeps them: back returns to the list the card was
// opened from.
func cardKeyboard(t *transmission.Torrent, back bool) *models.InlineKeyboardMarkup {
	data := func(action string) string {
		return fmt.Sprintf("a:%s:%d:%s", action, t.ID, torrentFingerprint(t.HashString))
	}
	rows := [][]models.InlineKeyboardButton{
		{{Text: "⏸ Пауза", CallbackData: data("stop")}, {Style: "success", Text: "▶ Продолжить", CallbackData: data("start")}},
		{{Text: "🔄 Обновить", CallbackData: data("refresh")}, {Text: "✔ Проверить", CallbackData: data("verify")}},
		{{Text: "📡 Найти пиров", CallbackData: data("reannounce")},
			{Text: "📂 Файлы", CallbackData: fmt.Sprintf("fl:%d:%s:0", t.ID, torrentFingerprint(t.HashString))}},
		{{Text: "🗑 Из списка", CallbackData: data("remove")}, {Style: "danger", Text: "🗑 Удалить с SSD", CallbackData: data("removedata")}},
	}
	if finishedDownload(t) {
		// Avoid offering a button that restarts a completed download.
		if t.Status == transmission.StatusStopped {
			rows = rows[1:]
		} else {
			rows[0] = rows[0][:1]
		}
	}
	if back {
		rows = append(rows, []models.InlineKeyboardButton{{Text: "‹ Назад", CallbackData: "back"}})
	} else {
		rows = append(rows, oneRU(buttonRU("🏠 В меню", "home")))
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// removalKeyboard asks to confirm removing a torrent, with or without its
// data.
func removalKeyboard(t *transmission.Torrent, withData bool) *models.InlineKeyboardMarkup {
	fp := torrentFingerprint(t.HashString)
	yes := models.InlineKeyboardButton{Style: "danger", Text: "Убрать из списка", CallbackData: fmt.Sprintf("y:remove:%d:%s", t.ID, fp)}
	if withData {
		yes = models.InlineKeyboardButton{Style: "danger", Text: "Удалить с SSD", CallbackData: fmt.Sprintf("y:removedata:%d:%s", t.ID, fp)}
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		yes, {Text: "Отмена", CallbackData: fmt.Sprintf("n:%d:%s", t.ID, fp)},
	}}}
}

// sendCard sends a torrent's card as a new message, with buttons, and keeps
// it up to date for a while.
func (b *Bot) sendCard(ctx context.Context, to state.Place, t *transmission.Torrent) {
	keyboard := cardKeyboard(t, false)
	messageID, to, _ := b.sendIn(ctx, to, torrentCard(t, true), keyboard)
	b.liveCard(ctx, to.Chat, messageID, t.ID, keyboard)
}

// liveCard keeps a card up to date.
func (b *Bot) liveCard(ctx context.Context, chatID int64, messageID, id int, keyboard models.ReplyMarkup) {
	card := func(live bool) func() string {
		return func() string {
			t, err := b.cardTorrent(ctx, id)
			if err != nil {
				return "" // skip this update
			}
			return torrentCard(t, live)
		}
	}
	b.startLive(ctx, chatID, messageID, "torrent card", card(true), card(false), keyboard)
}

// cardAction carries out a card's button: a:<action>:<id>:<fingerprint>.
func (b *Bot) cardAction(ctx context.Context, p *press) {
	if len(p.args) != 3 {
		b.answerCallback(ctx, p.query.ID, "Кнопка устарела. Открой карточку заново.", true)
		return
	}
	t, ok := b.pressedTorrent(ctx, p, p.args[1], p.args[2])
	if !ok {
		return
	}
	var err error
	var done string
	switch action := p.args[0]; action {
	case "stop":
		err, done = b.Client.StopTorrents(ctx, t.ID), "На паузе"
	case "start":
		if finishedDownload(t) {
			b.answerCallback(ctx, p.query.ID, "Торрент уже скачан. Раздачу не запускаю.", false)
			b.refreshCard(ctx, p, t.ID)
			return
		}
		err, done = b.startDownloads(ctx, []string{t.HashString}, nil, false), "Загрузка продолжится"
	case "verify":
		err, done = b.Client.VerifyTorrents(ctx, t.ID), "Проверка запущена"
	case "reannounce":
		err, done = b.Client.ReannounceTorrents(ctx, t.ID), "Запрос отправлен трекерам"
	case "refresh":
	case "remove", "removedata":
		withData := action == "removedata"
		question := "\n\n⚠️ <b>Убрать торрент из списка?</b> Файлы останутся на SSD."
		if withData {
			question = "\n\n⚠️ <b>Удалить торрент вместе с файлами?</b> Файлы на SSD будут удалены безвозвратно."
		}
		b.answerCallback(ctx, p.query.ID, "", false)
		b.editPressed(ctx, p, torrentCard(t, false)+question, removalKeyboard(t, withData))
		return
	default:
		b.answerCallback(ctx, p.query.ID, "Кнопка устарела. Открой карточку заново.", true)
		return
	}
	if err != nil {
		b.answerCallback(ctx, p.query.ID, "Ошибка Transmission · "+redact.Error(err), true)
		return
	}
	b.answerCallback(ctx, p.query.ID, done, false)
	b.refreshCard(ctx, p, t.ID)
}

// refreshCard shows a torrent's card, as it is now, in the pressed message.
func (b *Bot) refreshCard(ctx context.Context, p *press, id int) {
	t, err := b.cardTorrent(ctx, id)
	if err != nil {
		b.editPressed(ctx, p, "<b>Ошибка</b> · "+esc(redact.Error(err)), nil)
		return
	}
	b.editPressed(ctx, p, torrentCard(t, true), cardKeyboard(t, b.hasScreen(p)))
}

// confirmRemoval removes a torrent once its removal is confirmed:
// y:<remove|removedata>:<id>:<fingerprint>.
func (b *Bot) confirmRemoval(ctx context.Context, p *press) {
	if len(p.args) != 3 || (p.args[0] != "remove" && p.args[0] != "removedata") {
		b.answerCallback(ctx, p.query.ID, "Кнопка устарела. Открой карточку заново.", true)
		return
	}
	t, ok := b.pressedTorrent(ctx, p, p.args[1], p.args[2])
	if !ok {
		return
	}
	withData := p.args[0] == "removedata"
	if err := b.Client.RemoveTorrents(ctx, withData, t.ID); err != nil {
		b.answerCallback(ctx, p.query.ID, "Ошибка Transmission · "+redact.Error(err), true)
		return
	}
	done := fmt.Sprintf("🗑 <b>Торрент убран из списка. Файлы сохранены.</b> <code>%d</code> %s", t.ID, esc(t.Name))
	if withData {
		done = fmt.Sprintf("🗑 <b>Торрент и файлы удалены.</b> <code>%d</code> %s", t.ID, esc(t.Name))
	}
	b.answerCallback(ctx, p.query.ID, "Удалено", false)
	var markup models.ReplyMarkup = keyboardRU(oneRU(buttonRU("🏠 В меню", "home")))
	if b.hasScreen(p) {
		markup = &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{{Text: "‹ Назад", CallbackData: "back"}}}}
	}
	b.editPressed(ctx, p, done, markup)
}

// cancelRemoval goes back to the card: n:<id>:<fingerprint>.
func (b *Bot) cancelRemoval(ctx context.Context, p *press) {
	if len(p.args) != 2 {
		b.answerCallback(ctx, p.query.ID, "Кнопка устарела. Открой карточку заново.", true)
		return
	}
	t, ok := b.pressedTorrent(ctx, p, p.args[0], p.args[1])
	if !ok {
		return
	}
	b.answerCallback(ctx, p.query.ID, "Удаление отменено", false)
	b.editPressed(ctx, p, torrentCard(t, true), cardKeyboard(t, b.hasScreen(p)))
}
