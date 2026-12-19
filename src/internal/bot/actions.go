// Modified for the Russian inline menu, home edition 2.3.0-ru2 (2026-12-20).

package bot

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/pyed/transmission"
	"github.com/pyed/transmission-telegram/v2/internal/redact"
)

const addOptionsUsage = "Папку задаёт <code>d=/downloads/complete</code>, метку — <code>l=video</code>. Можно задать несколько меток. " +
	"Добавь <code>paused</code>, чтобы оставить торрент на паузе. Папка и метки не должны содержать пробелы, а метки — ещё и запятые."

// addOptions are what /add's arguments, and a .torrent file's caption, may
// set besides the links.
type addOptions struct {
	dir    string
	labels []string
	paused bool
}

// parseAddOptions takes the options out of /add's arguments, or a caption's
// words: d= (or dir=) for the download folder, l= (or label=) for a label,
// and paused. It returns the other arguments, and a description of the
// first option it cannot take.
func parseAddOptions(args []string) (rest []string, options addOptions, problem string) {
	for _, arg := range args {
		key, value, isOption := strings.Cut(arg, "=")
		lowered := strings.ToLower(key)
		switch {
		case !isOption && strings.EqualFold(arg, "paused"):
			options.paused = true
		case !isOption:
			rest = append(rest, arg)
		case strings.HasPrefix(strings.ToLower(arg), "magnet:") || strings.Contains(key, "://"):
			// A link's own query has "=" in it.
			rest = append(rest, arg)
		case (lowered == "d" || lowered == "dir") && value != "":
			options.dir = value
		case (lowered == "l" || lowered == "label") && value != "" && !strings.Contains(value, ","):
			options.labels = append(options.labels, value)
		default:
			if problem == "" {
				problem = "Неизвестный параметр «" + esc(arg) + "». " + addOptionsUsage
			}
		}
	}
	return rest, options, problem
}

// describe says what the options did, for the reply to an add.
func (o addOptions) describe() string {
	var parts []string
	if o.dir != "" {
		parts = append(parts, "в <code>"+esc(o.dir)+"</code>")
	}
	if len(o.labels) > 0 {
		parts = append(parts, "метки "+esc(strings.Join(o.labels, ", ")))
	}
	if o.paused {
		parts = append(parts, "на паузе")
	}
	if len(parts) == 0 {
		return ""
	}
	return " · " + strings.Join(parts, " · ")
}

// add adds torrents by URL or magnet link, with the options given among
// them.
func (b *Bot) add(ctx context.Context, r *request) {
	links, options, problem := parseAddOptions(r.args)
	if problem != "" {
		b.reply(ctx, r, problem)
		return
	}
	if len(links) == 0 {
		b.reply(ctx, r, "Пришли magnet-ссылку, файл .torrent или прямую ссылку на него.")
		return
	}

	for _, link := range links {
		torrent, duplicate, err := b.addTorrent(ctx, transmission.AddTorrentOptions{Filename: &link}, options)
		if err != nil {
			b.replyError(ctx, r, "Добавление торрента", err)
			continue
		}
		if duplicate {
			b.replyAdded(ctx, r, torrent, alreadyAdded(torrent))
			continue
		}

		added := fmt.Sprintf("✅ <b>Торрент добавлен</b> <code>%d</code> %s", torrent.ID, esc(torrent.Name))
		if info, err := b.Client.GetTorrent(torrent.ID, ctx); err == nil && info.SizeWhenDone > 0 {
			added += " (" + size(info.SizeWhenDone) + ")"
		}
		b.replyAdded(ctx, r, torrent, added+options.describe())
	}
}

// addResult is torrent-add's answer: the torrent Transmission added, or
// the one it already had.
type addResult struct {
	Added     *transmission.TorrentAdded `json:"torrent-added"`
	Duplicate *transmission.TorrentAdded `json:"torrent-duplicate"`
}

// addTorrent adds a torrent with options, and reports whether Transmission
// already had it, which it then leaves as it was; pyed/transmission's
// AddTorrent answers both the same way. Labels are set by a request of
// their own: torrent-add takes them only from Transmission 4.0, torrent-set
// from 3.00.
func (b *Bot) addTorrent(ctx context.Context, add transmission.AddTorrentOptions, options addOptions) (*transmission.TorrentAdded, bool, error) {
	if options.dir != "" {
		add.DownloadDir = &options.dir
	}
	// Stage on pause so even a tiny file gets the stop policy first.
	paused := true
	add.Paused = &paused
	var result addResult
	if err := b.Client.Execute(ctx, "torrent-add", add, &result); err != nil {
		return nil, false, err
	}
	switch {
	case result.Added != nil:
		if err := b.startDownloads(ctx, []string{result.Added.HashString}, options.labels, options.paused); err != nil {
			return nil, false, fmt.Errorf("Торрент %q добавлен. %w", result.Added.Name, err)
		}
		return result.Added, false, nil
	case result.Duplicate != nil:
		return result.Duplicate, true, nil
	}
	return nil, false, errors.New("Transmission не добавил торрент.")
}

func alreadyAdded(torrent *transmission.TorrentAdded) string {
	return fmt.Sprintf("📋 <b>Торрент уже в списке</b> <code>%d</code> %s", torrent.ID, esc(torrent.Name))
}

// receiveTorrent adds a .torrent file sent as a document.
func (b *Bot) receiveTorrent(ctx context.Context, r *request) {
	if r.message == nil || r.message.Document == nil {
		return // has no document
	}

	file, err := b.API.GetFile(ctx, &tgbot.GetFileParams{
		FileID: r.message.Document.FileID,
	})
	if err != nil {
		b.replyError(ctx, r, "Получение файла", err)
		return
	}

	// Download the file in this process and add it by raw metainfo. The
	// Telegram file URL contains the bot token, so it must never be handed
	// to Transmission; downloading in-process keeps that credential from
	// being disclosed to Transmission.
	data, err := downloadTelegramFile(ctx, b.API.FileDownloadLink(file))
	if err != nil {
		b.Logger.Warn("Telegram file download failed", "error", err)
		b.replyError(ctx, r, "Получение файла", err)
		return
	}

	// A caption's options apply; other words in it are a note, and ignored.
	_, options, _ := parseAddOptions(strings.Fields(r.message.Caption))
	metainfo := base64.StdEncoding.EncodeToString(data)
	torrent, duplicate, err := b.addTorrent(ctx, transmission.AddTorrentOptions{MetaInfo: &metainfo}, options)
	if err != nil {
		b.replyError(ctx, r, "Добавление торрента", err)
		return
	}
	if duplicate {
		b.replyAdded(ctx, r, torrent, alreadyAdded(torrent))
		return
	}

	b.replyAdded(ctx, r, torrent, fmt.Sprintf("✅ <b>Торрент добавлен</b> <code>%d</code> %s", torrent.ID, esc(torrent.Name))+options.describe())
}

// maxTorrentDownloadSize is the largest .torrent file we will download from
// Telegram; real .torrent files are small, so anything bigger is rejected.
const maxTorrentDownloadSize = 10 << 20 // 10 MiB

// torrentDownloadClient has an explicit timeout for Telegram file downloads;
// the passed context can still cancel the download earlier.
var torrentDownloadClient = &http.Client{Timeout: 60 * time.Second}

// downloadTelegramFile downloads a Telegram file by URL. The URL contains the
// bot token, so it must only ever be requested from this process.
func downloadTelegramFile(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, privateDownloadError{cause: err}
	}
	resp, err := torrentDownloadClient.Do(req)
	if err != nil {
		return nil, privateDownloadError{cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Не удалось получить файл из Telegram. Ответ сервера — %s.", resp.Status)
	}
	// Read at most maxTorrentDownloadSize+1 bytes so an oversize response is
	// detected without buffering it unboundedly.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxTorrentDownloadSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTorrentDownloadSize {
		return nil, fmt.Errorf("Файл .torrent превышает лимит в %d байт", maxTorrentDownloadSize)
	}
	return data, nil
}

// privateDownloadError retains the underlying error for errors.Is/As while
// ensuring its token-bearing Telegram URL is never rendered in a log or chat.
type privateDownloadError struct {
	cause error
}

func (e privateDownloadError) Error() string {
	return "Не удалось скачать файл из Telegram."
}

func (e privateDownloadError) Unwrap() error {
	return e.cause
}

// del removes torrents, keeping their data.
func (b *Bot) del(ctx context.Context, r *request) {
	b.remove(ctx, r, "Убрать из списка", false)
}

// deldata removes torrents and deletes their data, once a button confirms
// it; "confirm" as the last argument deletes at once, for scripts.
func (b *Bot) deldata(ctx context.Context, r *request) {
	if n := len(r.args); n > 0 && strings.EqualFold(r.args[n-1], "confirm") {
		b.remove(ctx, r.withArgs(r.args[:n-1]), "Удаление с файлами", true)
		return
	}
	if len(r.args) == 0 {
		b.reply(ctx, r, "Укажи номер торрента, чтобы удалить его вместе с файлами.")
		return
	}
	torrents, problems, ok := b.torrentsNamed(ctx, r, "Удаление с файлами")
	if !ok {
		return
	}
	if len(torrents) == 0 {
		b.reply(ctx, r, summary("", nil, problems))
		return
	}
	refs := make([]torrentRef, len(torrents))
	for i, t := range torrents {
		refs[i] = torrentRef{id: t.ID, fingerprint: torrentFingerprint(t.HashString)}
	}
	keyboard := &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		{Text: "🗑 Удалить с SSD", CallbackData: "dd:yes"}, {Text: "✖ Отмена", CallbackData: "dd:no"},
	}}}
	messageID, _ := b.send(ctx, r.place(), deletionQuestion(torrents, problems), keyboard)
	if messageID != 0 {
		b.rememberScreen(screenKey{r.chatID, messageID}, &screen{command: "deldata", remove: refs})
	}
}

// deletionQuestion is /deldata's question: one message, which its buttons
// need, with long names cut, and when it still does not fit, a count of the
// torrents left out.
func deletionQuestion(torrents transmission.Torrents, problems []string) string {
	heading := "⚠️ <b>Удалить торренты вместе с файлами?</b> Файлы на SSD будут удалены безвозвратно."
	room := maxMessageLength - renderedLength(heading) - 1
	var body string
	for _, limit := range nameLimits {
		lines := make([]string, 0, len(torrents)+len(problems))
		for _, t := range torrents {
			lines = append(lines, fmt.Sprintf("<code>%d</code> %s (%s)", t.ID, esc(shorten(t.Name, limit)), size(t.SizeWhenDone)))
		}
		for _, problem := range problems {
			lines = append(lines, "⚠️ "+problem)
		}
		if body = fitBlocksIn(lines, "\n", room); body == strings.Join(lines, "\n") {
			break
		}
	}
	return heading + "\n" + body
}

// confirmDeletion answers /deldata's question: dd:yes deletes the torrents
// it named, those that are still the same torrents, and dd:no deletes
// nothing. Either answers the question for good, so a second tap does
// nothing.
func (b *Bot) confirmDeletion(ctx context.Context, p *press) {
	sc, ok := b.screenOf(p)
	if !ok || sc.command != "deldata" {
		b.answerCallback(ctx, p.query.ID, "Запрос устарел. Повтори команду удаления.", true)
		return
	}
	b.forgetScreen(p)
	if len(p.args) != 1 || p.args[0] != "yes" {
		b.answerCallback(ctx, p.query.ID, "Удаление отменено", false)
		b.editPressed(ctx, p, "Торренты и файлы сохранены.", nil)
		return
	}

	ids := make([]int, len(sc.remove))
	for i, ref := range sc.remove {
		ids[i] = ref.id
	}
	found, err := b.Client.GetTorrentsByIDs(ctx, ids, "id", "name", "hashString")
	if err != nil {
		b.answerCallback(ctx, p.query.ID, "Ошибка Transmission · "+redact.Error(err), true)
		b.editPressed(ctx, p, "Ошибка Transmission. Проверь список торрентов перед повторным удалением.", nil)
		return
	}
	var torrents transmission.Torrents
	var problems []string
	for _, ref := range sc.remove {
		index := slices.IndexFunc(found, func(t *transmission.Torrent) bool {
			return t.ID == ref.id && torrentFingerprint(t.HashString) == ref.fingerprint
		})
		if index < 0 {
			problems = append(problems, fmt.Sprintf("<code>%d</code> пропущен. Торрент исчез или под этим номером уже другая раздача.", ref.id))
			continue
		}
		torrents = append(torrents, found[index])
	}
	if len(torrents) > 0 {
		if err := b.Client.RemoveTorrents(ctx, true, torrents.GetIDs()...); err != nil {
			b.answerCallback(ctx, p.query.ID, "Ошибка Transmission · "+redact.Error(err), true)
			b.editPressed(ctx, p, "Ошибка Transmission. Проверь список торрентов перед повторным удалением.", nil)
			return
		}
	}
	b.answerCallback(ctx, p.query.ID, "Удалено", false)
	b.editPressed(ctx, p, summary("Удалено вместе с файлами", torrents, problems), nil)
}

// remove removes the torrents named by ID, with their data or not, and
// replies once.
func (b *Bot) remove(ctx context.Context, r *request, name string, deleteData bool) {
	if len(r.args) == 0 {
		b.reply(ctx, r, "Укажи номер торрента для удаления.")
		return
	}
	torrents, problems, ok := b.torrentsNamed(ctx, r, name)
	if !ok {
		return
	}
	if len(torrents) > 0 {
		if err := b.Client.RemoveTorrents(ctx, deleteData, torrents.GetIDs()...); err != nil {
			b.replyError(ctx, r, name, err)
			return
		}
	}
	done := "Убрано из списка. Файлы сохранены"
	if deleteData {
		done = "Удалено вместе с файлами"
	}
	b.reply(ctx, r, summary(done, torrents, problems))
}

// stop stops torrents, or all of them.
func (b *Bot) stop(ctx context.Context, r *request) {
	b.act(ctx, r, "Пауза", b.Client.StopAll, b.Client.StopTorrents, "На паузе")
}

// start starts torrents, or all of them. Telegram sends a bare /start when
// someone opens a chat with the bot, which opens the dashboard.
func (b *Bot) start(ctx context.Context, r *request) {
	if len(r.args) == 0 {
		b.openPanel(ctx, r)
		return
	}
	b.resumeDownloads(ctx, r)
}

// check verifies torrents, or all of them.
func (b *Bot) check(ctx context.Context, r *request) {
	b.act(ctx, r, "Проверка", b.Client.VerifyAll, b.Client.VerifyTorrents, "Проверка запущена")
}

// act runs stop or check on the torrents named by ID, in one
// request, or on every torrent for "all", in any case, and replies once.
func (b *Bot) act(ctx context.Context, r *request, name string,
	all func(...context.Context) error, some func(context.Context, ...int) error, done string) {
	if len(r.args) == 0 {
		b.reply(ctx, r, "Укажи номера торрентов или <code>all</code>, чтобы выбрать все.")
		return
	}

	if strings.EqualFold(r.args[0], "all") {
		if err := all(ctx); err != nil {
			b.replyError(ctx, r, name, err)
			return
		}
		b.reply(ctx, r, "<b>"+done+"</b> · все торренты")
		return
	}

	torrents, problems, ok := b.torrentsNamed(ctx, r, name)
	if !ok {
		return
	}
	if len(torrents) > 0 {
		if err := some(ctx, torrents.GetIDs()...); err != nil {
			b.replyError(ctx, r, name, err)
			return
		}
	}
	b.reply(ctx, r, summary(done, torrents, problems))
}

// torrentsNamed finds, in one request, the torrents whose IDs the command
// was given, in the order given, and describes the arguments that name
// none. It replies itself, and returns false, when Transmission fails.
func (b *Bot) torrentsNamed(ctx context.Context, r *request, name string) (transmission.Torrents, []string, bool) {
	var ids []int
	var problems []string
	for _, arg := range r.args {
		id, err := strconv.Atoi(arg)
		switch {
		case err != nil || id <= 0:
			problems = append(problems, "«"+esc(arg)+"» — не номер торрента")
		case !slices.Contains(ids, id):
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, problems, true
	}
	found, err := b.Client.GetTorrentsByIDs(ctx, ids, "id", "name", "hashString", "sizeWhenDone", "status", "metadataPercentComplete", "percentDone")
	if err != nil {
		b.replyError(ctx, r, name, err)
		return nil, nil, false
	}
	var torrents transmission.Torrents
	for _, id := range ids {
		index := slices.IndexFunc(found, func(t *transmission.Torrent) bool { return t.ID == id })
		if index < 0 {
			problems = append(problems, fmt.Sprintf("Торрент №%d не найден", id))
			continue
		}
		torrents = append(torrents, found[index])
	}
	return torrents, problems, true
}

// summary replies to an action on torrents: which it was done to, and the
// arguments that named none.
func summary(done string, torrents transmission.Torrents, problems []string) string {
	var lines []string
	if len(torrents) > 0 {
		lines = append(lines, "<b>"+done+"</b>")
		for _, t := range torrents {
			lines = append(lines, fmt.Sprintf("<code>%d</code> %s", t.ID, esc(t.Name)))
		}
	}
	for _, problem := range problems {
		lines = append(lines, "⚠️ "+problem)
	}
	return strings.Join(lines, "\n")
}

// move has Transmission move torrents' data to another folder: /move
// <id…> <folder>. The leading arguments that are numbers are IDs, and the
// rest is the folder, which may have spaces.
func (b *Bot) move(ctx context.Context, r *request) {
	ids := 0
	for ids < len(r.args) {
		if _, err := strconv.Atoi(r.args[ids]); err != nil {
			break
		}
		ids++
	}
	if ids == 0 || ids == len(r.args) {
		b.reply(ctx, r, "Укажи номера торрентов, затем папку. Например <code>/move 5 7 /downloads/complete/Кино</code>.")
		return
	}
	folder := strings.Join(r.args[ids:], " ")
	torrents, problems, ok := b.torrentsNamed(ctx, r.withArgs(r.args[:ids]), "Перемещение")
	if !ok {
		return
	}
	if len(torrents) > 0 {
		if err := b.Client.SetTorrentLocation(ctx, folder, true, torrents.GetIDs()...); err != nil {
			b.replyError(ctx, r, "Перемещение", err)
			return
		}
	}
	b.reply(ctx, r, summary("Перемещение в <code>"+esc(folder)+"</code>", torrents, problems))
}

// reannounce asks trackers for peers now, for torrents or all of them.
func (b *Bot) reannounce(ctx context.Context, r *request) {
	if len(r.args) == 0 {
		b.reply(ctx, r, "Укажи номера торрентов или <code>all</code>, чтобы выбрать все.")
		return
	}

	if strings.ToLower(r.args[0]) == "all" {
		torrents, err := b.Client.GetTorrents(ctx)
		if err != nil {
			b.replyError(ctx, r, "Поиск пиров", err)
			return
		}
		if err := b.Client.ReannounceTorrents(ctx, torrents.GetIDs()...); err != nil {
			b.replyError(ctx, r, "Поиск пиров", err)
			return
		}
		b.reply(ctx, r, "📡 Запрос трекерам отправлен для всех торрентов.")
		return
	}

	// The torrents are looked up first, so that the reply names them, and
	// says which IDs name none rather than counting them as done.
	torrents, problems, ok := b.torrentsNamed(ctx, r, "Поиск пиров")
	if !ok {
		return
	}
	if len(torrents) > 0 {
		if err := b.Client.ReannounceTorrents(ctx, torrents.GetIDs()...); err != nil {
			b.replyError(ctx, r, "Поиск пиров", err)
			return
		}
	}
	b.reply(ctx, r, summary("📡 Поиск пиров через трекеры", torrents, problems))
}
