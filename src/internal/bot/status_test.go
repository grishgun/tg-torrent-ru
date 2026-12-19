// Modified for the Russian inline menu, home edition 2.3.0-ru2 (2026-12-20).

package bot

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pyed/transmission"
	"github.com/pyed/transmission-telegram/v2/internal/config"
	"github.com/pyed/transmission-telegram/v2/internal/state"
)

// statusBot is a bot whose master is 12345, with three torrents, one of
// them failing, and a download limit, at 14:05.
func statusBot(t *testing.T) (*Bot, *fakeTelegram, *fakeTransmission) {
	t.Helper()
	ft := newFakeTelegram(t)
	fts := newFakeTransmission(t)
	fts.session = `{"version":"test","download-dir":"/downloads","speed-limit-down":500,"speed-limit-down-enabled":true,` +
		`"speed-limit-up":20,"alt-speed-down":40,"alt-speed-up":10}`
	fts.stats = `{"downloadSpeed":2000000,"uploadSpeed":3000,"current-stats":{"downloadedBytes":5000000000,"uploadedBytes":7000000}}`
	fts.answers = map[string]string{"free-space": `{"path":"/downloads","size-bytes":1200000000000}`}
	fts.torrents = transmission.Torrents{
		{ID: 1, Status: transmission.StatusDownloading, Name: "Linux & <test>", RateDownload: 2000000, PercentDone: .125, Eta: 3700},
		{ID: 2, Status: transmission.StatusSeeding, Error: transmission.ErrorTrackerError},
		{ID: 3, Status: transmission.StatusStopped},
	}
	client, err := transmission.New(fts.URL+"/transmission/rpc", "", "")
	if err != nil {
		t.Fatalf("failed to create transmission client: %v", err)
	}
	b := newTestBot(t, ft.newBot(t), client)
	b.Config.Masters = config.MasterSlice{"12345"}
	b.now = func() time.Time { return time.Date(2026, 10, 25, 14, 5, 0, 0, time.Local) }
	return b, ft, fts
}

// savedStatus is chat 42's status message, 0 for none.
func savedStatus(b *Bot) int {
	var messageID int
	b.State.Read(func(data *state.Data) { messageID = data.Status[at(42)] })
	return messageID
}

func TestRenderStatus(t *testing.T) {
	b, _, fts := statusBot(t)
	want := "<b>📥 2,0 МБ/с  ·  📤 3,0 кБ/с</b>\n" +
		"Всего 3 · загрузок 1 · раздач 1\n" +
		"⚠️ С ошибками 1\n" +
		"💾 Свободно 1,2 ТБ\n\n" +
		"🔹 <b>Linux &amp; &lt;test&gt;</b>\n" +
		"12,5% · ↓ 2,0 МБ/с · ⏳ 1 ч 1 мин\n\n" +
		"Лимиты ↓ 500 кБ/с · ↑ без лимита\n" +
		"За сеанс ↓ 5,0 ГБ · ↑ 7,0 МБ\n" +
		"<i>Обновлено в 14:05:00</i>"
	if got := b.renderStatus(context.Background()).display(); got != want {
		t.Fatalf("status =\n%s\nwant\n%s", got, want)
	}

	// In turtle mode, its limits are the ones that count.
	fts.set(func() {
		fts.session = `{"version":"test","speed-limit-down":500,"speed-limit-down-enabled":true,` +
			`"alt-speed-enabled":true,"alt-speed-down":40,"alt-speed-up":10}`
		fts.torrents = fts.torrents[:1]
	})
	got := b.renderStatus(context.Background()).display()
	for _, line := range []string{"🐢 Лимиты ↓ 40 кБ/с · ↑ 10 кБ/с", "Всего 1 · загрузок 1 · раздач 0\n"} {
		if !strings.Contains(got, line) {
			t.Errorf("turtle-mode status lacks %q:\n%s", line, got)
		}
	}

	// Free space Transmission cannot tell is left out.
	fts.set(func() { fts.answers = map[string]string{"free-space": `{"size-bytes":-1}`} })
	if got := b.renderStatus(context.Background()).display(); strings.Contains(got, "💾 Свободно") {
		t.Errorf("status = %q", got)
	}
}

func TestRenderStatusWhenTransmissionIsDown(t *testing.T) {
	ft := newFakeTelegram(t)
	// New gives a client even when Transmission does not answer.
	client, _ := transmission.New("http://127.0.0.1:1/transmission/rpc", "user", "secret")
	b := newTestBot(t, ft.newBot(t), client)
	got := b.renderStatus(context.Background()).display()
	if !strings.Contains(got, "🔴 Transmission не отвечает. ") || !strings.Contains(got, "Обновлено в ") || strings.Contains(got, "secret") {
		t.Fatalf("status = %q", got)
	}
	checkTelegramHTML(t, got)
}

// /status pins a message that describes Transmission, without notifying
// anyone, and remembers it; a new /status replaces the chat's last one.
func TestStatusPinsAndReplaces(t *testing.T) {
	b, ft, _ := statusBot(t)
	ctx := context.Background()
	b.status(ctx, req())
	if texts := ft.sentTexts(); len(texts) != 1 || texts[0] != b.renderStatus(ctx).display() {
		t.Fatalf("sent %q", texts)
	}
	if pins := ft.sentPins(); !slices.Equal(pins, []string{"1 true"}) {
		t.Fatalf("pins = %q", pins)
	}
	if got := savedStatus(b); got != 1 {
		t.Fatalf("saved status = %d", got)
	}

	b.status(ctx, req())
	if edits := ft.editsOf("1"); len(edits) != 1 || edits[0] != "📊 Новая сводка в следующем сообщении." {
		t.Fatalf("the old status became %q", edits)
	}
	if got := ft.callCount("unpinChatMessage"); got != 1 {
		t.Fatalf("unpins = %d", got)
	}
	if pins := ft.sentPins(); !slices.Equal(pins, []string{"1 true", "2 true"}) {
		t.Fatalf("pins = %q", pins)
	}
	if got := savedStatus(b); got != 2 {
		t.Fatalf("saved status = %d", got)
	}
}

// A failed pin must not be remembered as a successful one.
func TestStatusThatCannotBePinned(t *testing.T) {
	b, ft, _ := statusBot(t)
	ctx := context.Background()
	ft.script("pinChatMessage", `{"ok":false,"error_code":400,"description":"Bad Request: not enough rights to manage pinned messages in the chat"}`)
	b.status(ctx, req())
	if edits := ft.editsOf("1"); len(edits) != 1 || !strings.Contains(edits[0], "Не удалось закрепить сводку. bad request, Bad Request: not enough rights") {
		t.Fatalf("edits %q", edits)
	}
	if got := savedStatus(b); got != 0 {
		t.Fatalf("saved failed status = %d", got)
	}
	b.checkStatus(ctx)
	if edits := ft.editsOf("1"); len(edits) != 1 {
		t.Fatalf("failed pin still updating: %q", edits)
	}
	b.status(ctx, req())
	ft.script("pinChatMessage", `{"ok":true,"result":false}`)
	b.status(ctx, req())
	if savedStatus(b) != 2 || ft.callCount("unpinChatMessage") != 0 {
		t.Fatalf("failed replacement lost old pin, saved status = %d", savedStatus(b))
	}
}

// Status messages are brought up to date; one that was deleted, or whose
// chat the bot left, is no longer updated, but one Telegram failed to edit
// for another reason is.
func TestStatusUpdatesUntilItIsGone(t *testing.T) {
	b, ft, fts := statusBot(t)
	ctx := context.Background()
	b.checkStatus(ctx)
	if got := fts.methodCount("session-stats"); got != 0 {
		t.Fatalf("with no status message, Transmission was asked %d times", got)
	}

	b.status(ctx, req())
	fts.set(func() { fts.stats = `{"downloadSpeed":1000}` })
	b.checkStatus(ctx)
	if edits := ft.editsOf("1"); len(edits) != 1 || !strings.HasPrefix(edits[0], "<b>📥 1,0 кБ/с  ·  📤") {
		t.Fatalf("edits = %q", edits)
	}

	ft.script("editMessageText", `{"ok":false,"error_code":400,"description":"Bad Request: something went wrong"}`)
	b.checkStatus(ctx)
	if got := savedStatus(b); got != 1 {
		t.Fatalf("after a passing failure, the saved status = %d", got)
	}

	for _, gone := range []string{
		`{"ok":false,"error_code":400,"description":"Bad Request: message to edit not found"}`,
		`{"ok":false,"error_code":403,"description":"Forbidden: bot was kicked from the group chat"}`,
		`{"ok":false,"error_code":400,"description":"Bad Request: group chat was upgraded to a supergroup chat","parameters":{"migrate_to_chat_id":-1001}}`,
	} {
		b.status(ctx, req())
		ft.script("editMessageText", gone)
		b.checkStatus(ctx)
		if got := savedStatus(b); got != 0 {
			t.Fatalf("after %s, the saved status = %d", gone, got)
		}
	}

	// A status that ended meanwhile is left alone.
	edits := ft.callCount("editMessageText")
	if err := b.updateStatus(ctx, at(42), 1, statusSnapshot{text: "x"}, false); err != nil || ft.callCount("editMessageText") != edits {
		t.Fatalf("updating an ended status: %v", err)
	}
}

// After a restart, the status messages saved before it are brought up to
// date at once.
func TestStartUpdatesSavedStatus(t *testing.T) {
	b, ft, _ := statusBot(t)
	if err := b.State.Update(func(data *state.Data) { data.Status = map[state.Place]int{at(42): 7} }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		b.Start(ctx)
		close(stopped)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for len(ft.editsOf("7")) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the saved status message was not updated")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-stopped
}

// /status off ends the chat's status message; Refresh brings it up to date
// at once, and says it is no longer updated under any other message.
func TestStatusOffAndRefresh(t *testing.T) {
	b, ft, fts := statusBot(t)
	ctx := context.Background()
	b.status(ctx, req("<x>"))
	b.status(ctx, req())

	fts.set(func() { fts.stats = `{"downloadSpeed":1000}` })
	b.handleCallbackQuery(ctx, pressOn(2, "sr"))
	b.handleCallbackQuery(ctx, pressOn(5, "sr"))
	if answers := ft.callbackAnswers(); !slices.Equal(answers, []string{"Обновлено", statusEndedNote}) {
		t.Fatalf("answers = %q", answers)
	}
	if edits := ft.editsOf("2"); len(edits) != 1 || !strings.Contains(edits[0], "📥 1,0 кБ/с") {
		t.Fatalf("the refreshed status = %q", edits)
	}

	b.status(ctx, req("OFF"))
	b.status(ctx, req("off"))
	b.handleCallbackQuery(ctx, pressOn(2, "sr"))
	texts := ft.sentTexts()
	want := []string{"Для сводки отправь /status, для отключения — /status off.", texts[1],
		"Сводка откреплена и больше не обновляется.", "Здесь нет активной сводки."}
	if !slices.Equal(texts, want) {
		t.Fatalf("sent %q", texts)
	}
	if edits := ft.editsOf("2"); edits[len(edits)-1] != statusEndedNote {
		t.Fatalf("the ended status = %q", edits)
	}
	if got := ft.callCount("unpinChatMessage"); got != 1 {
		t.Fatalf("unpins = %d", got)
	}
	if answers := ft.callbackAnswers(); answers[len(answers)-1] != statusEndedNote {
		t.Fatalf("answers = %q", answers)
	}
}

func TestStatusRefreshCadence(t *testing.T) {
	b, ft, fts := statusBot(t)
	ctx := context.Background()
	now := b.timeNow()
	b.now = func() time.Time { return now }
	if statusInterval != 5*time.Second {
		t.Fatalf("status interval %v", statusInterval)
	}
	b.status(ctx, req())
	now = now.Add(statusInterval)
	b.checkStatus(ctx)
	if edits := ft.editsOf("1"); len(edits) != 1 || !strings.Contains(edits[0], "14:05:05") {
		t.Fatalf("active status with unchanged speed: %q", edits)
	}
	fts.set(func() {
		fts.stats = "{}"
		fts.torrents = nil
	})
	now = now.Add(statusInterval)
	b.checkStatus(ctx)
	now = now.Add(5 * time.Minute)
	b.checkStatus(ctx)
	if edits := ft.editsOf("1"); len(edits) != 2 || !strings.Contains(edits[1], "Всего 0") {
		t.Fatalf("unexpected idle edits: %q", edits)
	}
	b.handleCallbackQuery(ctx, pressOn(1, "sr"))
	if edits := ft.editsOf("1"); len(edits) != 3 {
		t.Fatalf("missing manual refresh when idle: %q", edits)
	}
	now = now.Add(statusHeartbeat)
	b.checkStatus(ctx)
	if edits := ft.editsOf("1"); len(edits) != 4 {
		t.Fatalf("missing heartbeat: %q", edits)
	}
}

func TestStatusShowsTopThreeDownloads(t *testing.T) {
	b, _, fts := statusBot(t)
	fts.set(func() {
		fts.torrents = transmission.Torrents{
			{ID: 5, Status: transmission.StatusSeeding, Name: "Ignore", RateDownload: 200000},
			{ID: 4, Status: transmission.StatusDownloading, Name: "Fourth", RateDownload: 100},
			{ID: 3, Status: transmission.StatusDownloading, Name: "Third", RateDownload: 300, Eta: 64},
			{ID: 2, Status: transmission.StatusDownloading, Name: "Second", RateDownload: 300, Eta: -2},
			{ID: 1, Status: transmission.StatusDownloading, Name: "First\n" + strings.Repeat("😀", 200), RateDownload: 500, Eta: 90000},
		}
	})
	got := b.renderStatus(context.Background()).display()
	checkTelegramHTML(t, got)
	if strings.Count(got, "🔹") != 3 || strings.Contains(got, "Fourth") || strings.Contains(got, "Ignore") ||
		!strings.Contains(got, "First 😀") || !strings.Contains(got, "…</b>") ||
		!strings.Contains(got, "Second") || !strings.Contains(got, "Third") ||
		strings.Index(got, "First") > strings.Index(got, "Second") || strings.Index(got, "Second") > strings.Index(got, "Third") ||
		!strings.Contains(got, "время неизвестно") || !strings.Contains(got, "1 мин 4 с") || !strings.Contains(got, "1 д 1 ч") {
		t.Fatalf("active downloads: %q", got)
	}
}
