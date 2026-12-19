// Home edition. Wire tests use private, in-process fakes for both APIs.
package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-telegram/bot/models"
	"github.com/pyed/transmission"
)

type wirePanel struct{ id, text, markup string }
type previewPanel struct {
	Text   string            `json:"text"`
	Markup panelKeyboard     `json:"markup"`
	Next   map[string]string `json:"next"`
}

func (ft *fakeTelegram) captureView(t *testing.T, id string) *previewPanel {
	t.Helper()
	ft.mu.Lock()
	defer ft.mu.Unlock()
	if len(ft.panels) == 0 {
		t.Fatal("no panel")
	}
	w := ft.panels[len(ft.panels)-1]
	if w.id != id {
		t.Fatalf("expected message %q, got %q with %s", id, w.id, w.text)
	}
	v := &previewPanel{Text: w.text, Next: map[string]string{}}
	if err := json.Unmarshal([]byte(w.markup), &v.Markup); err != nil {
		t.Fatalf("invalid markup: %v, %q, %q", err, w.markup, w.text)
	}
	if len(v.Markup.InlineKeyboard) == 0 || len([]rune(w.text)) > 4096 {
		t.Fatal(w.text)
	}
	for _, row := range v.Markup.InlineKeyboard {
		for _, btn := range row {
			if len(btn.CallbackData) == 0 || len(btn.CallbackData) > 64 || btn.Text == "" || strings.HasPrefix(btn.Text, "/") {
				t.Fatalf("bad button: %+v", btn)
			}
		}
	}
	return v
}

func (v *previewPanel) button(t *testing.T, prefix string) string {
	t.Helper()
	var partial string
	for _, row := range v.Markup.InlineKeyboard {
		for _, btn := range row {
			if btn.CallbackData == prefix {
				return prefix
			}
			if partial == "" && strings.HasPrefix(btn.CallbackData, prefix) {
				partial = btn.CallbackData
			}
		}
	}
	if partial != "" {
		return partial
	}
	t.Fatalf("no button %q in %+v", prefix, v.Markup)
	return ""
}

func TestPanelJourney(t *testing.T) {
	ctx := context.Background()
	b, ft, rpc := buttonBot(t)
	// Fix only the demo capture clock. The HTML preview renders the viewer’s local time.
	b.now = func() time.Time { return time.Date(2026, 12, 20, 12, 30, 0, 0, time.UTC) }
	const name = "Ubuntu 26.04 LTS.iso"
	rpc.session = `{"version":"4.1.5","download-dir":"/downloads/complete"}`
	rpc.answers = map[string]string{"free-space": `{"size-bytes":398000000000,"total_size":512000000000}`}
	rpc.stats = `{"torrentCount":3,"activeTorrentCount":1,"pausedTorrentCount":2,"downloadSpeed":12500000,"uploadSpeed":320000,"current-stats":{"downloadedBytes":3720000000,"uploadedBytes":1500000000},"cumulative-stats":{"downloadedBytes":103720000000,"uploadedBytes":17500000000}}`
	rpc.addAnswer = fmt.Sprintf(`{"torrent-added":{"id":7,"name":%q,"hashString":%q}}`, name, testHash)
	rpc.torrents = transmission.Torrents{
		{ID: 7, HashString: testHash, Name: name, Status: transmission.StatusDownloading, PercentDone: .62, RateDownload: 12500000, RateUpload: 320000, SizeWhenDone: 6000000000, HaveValid: 3720000000, DownloadedEver: 3720000000, UploadedEver: 600000000, UploadRatio: .16, PeersConnected: 16, PeersSendingToUs: 9, PeersGettingFromUs: 3, MetadataPercentComplete: 1, Eta: 182, AddedDate: 1797696000},
		{ID: 6, HashString: strings.Repeat("b", 40), Name: "Debian 13 · netinst.iso", Status: transmission.StatusStopped, PercentDone: 1, RateUpload: 0, SizeWhenDone: 820000000, HaveValid: 820000000, DownloadedEver: 820000000, UploadedEver: 900000000, UploadRatio: 1.10, PeersConnected: 0, PeersGettingFromUs: 0, MetadataPercentComplete: 1, Eta: -1, AddedDate: 1797695000},
		{ID: 5, HashString: strings.Repeat("c", 40), Name: "Fedora Workstation.iso", Status: transmission.StatusStopped, PercentDone: .14, SizeWhenDone: 3000000000, HaveValid: 420000000, DownloadedEver: 420000000, MetadataPercentComplete: 1, Eta: -1, AddedDate: 1797606000}}
	for _, tor := range rpc.torrents {
		tor.DownloadDir = "/downloads/complete"
		tor.Files = []transmission.File{{Name: tor.Name, Length: int64(tor.SizeWhenDone), BytesCompleted: int64(tor.HaveValid)}}
		tor.FileStats = []transmission.FileStat{{Wanted: true}}
	}
	screens := map[string]*previewPanel{}
	send := func(s string) {
		u := message(s)
		u.Message.Chat.Type = models.ChatTypePrivate
		b.handleUpdate(ctx, nil, u)
	}
	send("/menu")
	screens["home"] = ft.captureView(t, "")
	rows := screens["home"].Markup.InlineKeyboard
	if len(rows) != 2 || len(rows[0]) != 2 || len(rows[1]) != 2 || rows[0][0].Text != "➕ Добавить" || rows[0][1].Text != "📋 Все торренты" || rows[1][0].Text != "📊 Статистика" || rows[1][1].Text != "⚙️ Ещё" {
		t.Fatalf("home layout: %v", rows)
	}
	press := func(from, prefix, dest string) *previewPanel {
		t.Helper()
		data := screens[from].button(t, prefix)
		before := ft.callCount("editMessageText")
		b.handleCallbackQuery(ctx, pressFrom(12345, data))
		wantEdits := 1
		if strings.HasPrefix(data, "p:pin:off:") {
			wantEdits = 2
		}
		if ft.callCount("editMessageText") != before+wantEdits {
			t.Fatalf("no single edit for %s / %s", from, data)
		}
		v := ft.captureView(t, "99")
		if old, ok := screens[dest]; ok && v.Text != old.Text {
			t.Fatalf("unexpected return to %s: %s", dest, v.Text)
		}
		if screens[dest] == nil {
			screens[dest] = v
		}
		screens[from].Next[data] = dest
		return v
	}
	a := press("home", "p:add", "add")
	if !strings.Contains(a.Text, ".torrent") || !strings.Contains(a.Text, "magnet:?") {
		t.Fatal(a.Text)
	}
	send("magnet:?xt=urn:btih:" + testHash)
	screens["added"] = ft.captureView(t, "99")
	if len(rpc.addRequests()) != 1 || !strings.Contains(screens["added"].Text, name) {
		t.Fatal(screens["added"].Text)
	}
	walkCard := func(card string) {
		press(card, "fl:", card+"-files")
		press(card+"-files", "fo:", card+"-file")
		press(card+"-file", "fl:", card+"-files")
		press(card+"-files", "c:", card)
		for _, action := range []string{"remove", "removedata"} {
			confirm := card + "-" + action
			press(card, "a:"+action+":", confirm)
			press(confirm, "n:", card)
		}
		if rpc.methodCount("torrent-remove") != 0 {
			t.Fatal("cancelling removal must not remove data")
		}
		press(card, "a:refresh:", card)
	}
	press("added", "p:open:home", "added-card")
	walkCard("added-card")
	press("added-card", "back", "home")
	press("added", "p:home", "home")
	press("add", "p:home", "home")
	press("home", "p:more", "more")
	// Walk every speed button on every speed screen. Preserve the rest
	// of the fake session so status, disk and pin tests stay independent.
	baseSession := rpc.session
	setCap := func(kbps int) {
		rpc.set(func() {
			rpc.session = fmt.Sprintf(`{"speed-limit-down-enabled":%t,"speed-limit-down":%d,"alt-speed-enabled":false,"alt-speed-down":50}`, kbps != 0, kbps)
		})
	}
	setCap(0)
	press("more", "p:cap", "cap")
	options := []struct {
		page, key string
		kbps      int
	}{
		{"cap-25", "25", 25000}, {"cap-30", "30", 30000}, {"cap-35", "35", 35000}, {"cap", "off", 0},
	}
	for _, choice := range options {
		setCap(choice.kbps)
		press("cap", "p:cap:"+choice.key, choice.page)
	}
	for _, from := range options {
		for _, to := range options {
			setCap(to.kbps)
			press(from.page, "p:cap:"+to.key, to.page)
		}
		setCap(from.kbps)
		press(from.page, "p:cap", from.page)
		press(from.page, "p:more", "more")
	}
	rpc.set(func() { rpc.session = baseSession })
	disk := press("more", "p:disk", "disk")
	if !strings.Contains(disk.Text, "/downloads/complete") || !strings.Contains(disk.Text, "Занято") {
		t.Fatal(disk.Text)
	}
	press("disk", "p:more", "more")
	press("home", "p:more", "more")
	for _, key := range []string{"list", "downs", "seeding", "paused", "errors", "stats", "alerts"} {
		src, route := "more", "p:"+key
		if key == "list" || key == "stats" {
			src = "home"
		}
		if listTitlesRU[key] != "" {
			route += ":0"
		}
		view := press(src, route, key)
		for _, row := range view.Markup.InlineKeyboard {
			for _, button := range row {
				if !strings.HasPrefix(button.CallbackData, "p:open:") {
					continue
				}
				card := key + "-" + strings.Split(button.CallbackData, ":")[4]
				cv := press(key, button.CallbackData, card)
				if !strings.Contains(cv.Text, "Пиров") {
					t.Fatal(cv.Text)
				}
				walkCard(card)
				press(card, "back", key)
			}
		}
		if key == "alerts" {
			// Visit every combination of the four independent switches.
			seen := map[int]bool{}
			stateName := func(n int) string {
				if n == 0 {
					return "alerts"
				}
				return fmt.Sprintf("toggle-%d", n)
			}
			var visit func(int)
			visit = func(n int) {
				seen[n] = true
				for i := range 4 {
					toggle := screens[stateName(n)].Markup.InlineKeyboard[i][0]
					m := n ^ (1 << i)
					other := press(stateName(n), toggle.CallbackData, stateName(m))
					if other.Markup.InlineKeyboard[i][0].Text == toggle.Text {
						t.Fatal("notification setting didn't change")
					}
					if !seen[m] {
						visit(m)
					}
					press(stateName(m), other.Markup.InlineKeyboard[i][0].CallbackData, stateName(n))
				}
			}
			visit(0)
		}
		press(key, "p:"+src, src)
	}
	press("more", "p:home", "home")
	if len(ft.sentTexts()) != 1 {
		t.Fatalf("unexpected additional messages: %v", ft.sentTexts())
	}
	press("home", "p:stats", "stats")
	press("stats", "p:pin:on", "stats-pinned")
	if savedStatus(b) == 0 || ft.callCount("pinChatMessage") != 1 {
		t.Fatal("pin failed")
	}
	// The live, separately pinned message was sent just before the panel was updated.
	ft.mu.Lock()
	w := ft.panels[len(ft.panels)-2]
	ft.mu.Unlock()
	pinned := &previewPanel{Text: w.text, Next: map[string]string{"sr": "pinned"}}
	if err := json.Unmarshal([]byte(w.markup), &pinned.Markup); err != nil {
		t.Fatal(err)
	}
	screens["pinned"] = pinned
	press("stats", "p:pin:on", "stats-pinned")
	if ft.callCount("pinChatMessage") != 1 {
		t.Fatal("replayed button created multiple pins")
	}
	press("stats-pinned", "p:pin:off:", "stats")
	if savedStatus(b) != 0 || ft.callCount("unpinChatMessage") != 1 {
		t.Fatal("unpin failed")
	}
	for k, view := range screens {
		for _, row := range view.Markup.InlineKeyboard {
			for _, btn := range row {
				if strings.HasPrefix(btn.CallbackData, "p:home") {
					view.Next[btn.CallbackData] = "home"
				}
				if strings.HasPrefix(btn.CallbackData, "p:more") {
					view.Next[btn.CallbackData] = "more"
				}
				if strings.HasPrefix(btn.CallbackData, "a:refresh:") || btn.Text == "🔄 Обновить" {
					view.Next[btn.CallbackData] = k
				}
			}
		}
	}
	if file := os.Getenv("TT_DEMO_FILE"); file != "" {
		raw, err := json.Marshal(screens)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPanelFileAndCancel(t *testing.T) {
	b, ft, rpc := buttonBot(t)
	ft.fileBytes = fakeTorrent
	ctx := context.Background()
	file := message("")
	file.Message.Chat.Type = models.ChatTypePrivate
	file.Message.Document = &models.Document{FileID: "test-file-id", FileName: "linux.torrent"}
	b.handleCallbackQuery(ctx, pressFrom(12345, "p:add"))
	b.handleUpdate(ctx, nil, file)
	if got := ft.captureView(t, "99"); !strings.Contains(got.Text, "Торрент добавлен") || len(rpc.addRequests()) != 1 {
		t.Fatal(got.Text)
	}
	b.handleCallbackQuery(ctx, pressFrom(12345, "p:add"))
	b.handleCallbackQuery(ctx, pressFrom(12345, "p:home"))
	b.handleUpdate(ctx, nil, file)
	if got := ft.captureView(t, ""); !strings.Contains(got.Text, "Торрент добавлен") || len(rpc.addRequests()) != 2 {
		t.Fatal(got.Text)
	}
}

func TestPanelAuthorizationAndInvalidActions(t *testing.T) {
	b, ft, rpc := buttonBot(t)
	ctx := context.Background()
	b.handleCallbackQuery(ctx, pressFrom(98765, "p:list:0"))
	for _, data := range []string{"p:remove:7", "p:list:-1", "p:alerts:unknown:on", "p:disk:now", "p:open:list:1", "p:open:home:0:7:incorrect", "p:open:home:0:7:" + strings.Repeat("a", 55)} {
		b.handleCallbackQuery(ctx, pressFrom(12345, data))
	}
	if ft.callCount("editMessageText") != 0 || len(ft.sentTexts()) != 0 || len(rpc.addRequests()) != 0 {
		t.Fatal("unexpected action or panel")
	}
	for _, m := range rpc.rpcMethods {
		if m != "torrent-get" && m != "session-get" {
			t.Fatal(m)
		}
	}
}

func TestPanelPageAndBack(t *testing.T) {
	b, ft, rpc := buttonBot(t)
	for i := 1; i <= 6; i++ {
		rpc.torrents = append(rpc.torrents, &transmission.Torrent{ID: i, Name: fmt.Sprintf("Item %d", i), HashString: fmt.Sprintf("%040d", i)})
	}
	press := func(action string) *previewPanel {
		b.handleCallbackQuery(context.Background(), pressFrom(12345, action))
		return ft.captureView(t, "99")
	}
	next := press("p:list:0").button(t, "p:list:1")
	second := press(next)
	if !strings.Contains(second.Text, "Страница 2 из 2") {
		t.Fatal(second.Text)
	}
	press(second.button(t, "p:open:list:1:"))
	if got := press("back"); got.Text != second.Text {
		t.Fatal(got.Text)
	}
}
