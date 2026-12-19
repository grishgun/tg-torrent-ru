package bot

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/go-telegram/bot/models"
)

func checkedCap(t *testing.T, view *previewPanel) string {
	t.Helper()
	var selected string
	for _, row := range view.Markup.InlineKeyboard {
		for _, button := range row {
			if strings.HasPrefix(button.Text, "✅ ") {
				if selected != "" || button.Style != "success" {
					t.Fatalf("bad selected buttons: %v", view.Markup)
				}
				selected = button.Text
			}
		}
	}
	return selected
}

func TestDownloadCapWritesOnlyStandardDownloadLimit(t *testing.T) {
	for _, tc := range []struct {
		action, display, session string
		want                     map[string]any
	}{
		{"25", "25 МБ/с", `{"speed-limit-down":25000,"speed-limit-down-enabled":true}`, map[string]any{"speed-limit-down-enabled": true, "speed-limit-down": 25000.0}},
		{"30", "30 МБ/с", `{"speed-limit-down":30000,"speed-limit-down-enabled":true}`, map[string]any{"speed-limit-down-enabled": true, "speed-limit-down": 30000.0}},
		{"35", "35 МБ/с", `{"speed-limit-down":35000,"speed-limit-down-enabled":true}`, map[string]any{"speed-limit-down-enabled": true, "speed-limit-down": 35000.0}},
		{"off", "Unlim", `{"speed-limit-down":35000,"speed-limit-down-enabled":false}`, map[string]any{"speed-limit-down-enabled": false}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			b, ft, rpc := buttonBot(t)
			rpc.set(func() { rpc.session = tc.session })
			for range 2 {
				b.handleCallbackQuery(context.Background(), pressFrom(12345, "p:cap:"+tc.action))
				v := ft.captureView(t, "99")
				if sel := checkedCap(t, v); sel != "✅ "+tc.display {
					t.Fatalf("got %q for %s", sel, tc.action)
				}
			}
			writes := rpc.requestBodies("session-set")
			if len(writes) != 2 || ft.callCount("sendMessage") != 0 || ft.callCount("answerCallbackQuery") != 2 {
				t.Fatal("unexpected message or RPC count")
			}
			for _, w := range writes {
				var req struct {
					Args map[string]any `json:"arguments"`
				}
				if err := json.Unmarshal([]byte(w), &req); err != nil || !reflect.DeepEqual(req.Args, tc.want) {
					t.Fatalf("unexpected settings change %s", w)
				}
			}
		})
	}
}

func TestDownloadCapReadOnlyAndExternalValues(t *testing.T) {
	b, ft, rpc := buttonBot(t)
	for _, tc := range []struct{ session, want, check string }{
		{`{"speed-limit-down":12345,"speed-limit-down-enabled":true}`, "12345 КБ/с", ""},
		{`{"speed-limit-down":25000,"speed-limit-down-enabled":true,"alt-speed-enabled":true,"alt-speed-down":720}`, "720 КБ/с", "✅ 25 МБ/с"},
		{`{"speed-limit-down":0,"speed-limit-down-enabled":false}`, "без ограничений", "✅ Unlim"},
		{`{"speed-limit-down-enabled":true}`, "Не удалось", ""},
		{`{}`, "Не удалось", ""},
	} {
		rpc.set(func() { rpc.session = tc.session })
		b.handleCallbackQuery(context.Background(), pressFrom(12345, "p:cap"))
		v := ft.captureView(t, "99")
		if !strings.Contains(v.Text, tc.want) || checkedCap(t, v) != tc.check {
			t.Fatalf("wrong state: %s %v", v.Text, v.Markup)
		}
	}
	b.handleCallbackQuery(context.Background(), pressFrom(12345, "p:more"))
	if rpc.methodCount("session-set") != 0 || ft.callCount("sendMessage") != 0 {
		t.Fatal("view caused a write")
	}
}

func TestDownloadCapInvalidRequests(t *testing.T) {
	b, ft, rpc := buttonBot(t)
	initial := rpc.methodCount("session-get")
	for _, action := range []string{"p:cap:", "p:cap:0", "p:cap:1", "p:cap:off:25", "p:cap:25:", "p:cap:25000", "p:cap:25.0", "p:cap:-35", "p:cap:Unlim", "p:cap:refresh"} {
		b.handleCallbackQuery(context.Background(), pressFrom(12345, action))
	}
	b.handleCallbackQuery(context.Background(), pressFrom(654321, "p:cap:25"))
	cb := pressFrom(12345, "p:cap:off")
	cb.Message.Message = nil
	cb.Message.InaccessibleMessage = &models.InaccessibleMessage{MessageID: 99, Chat: models.Chat{ID: 42}}
	b.handleCallbackQuery(context.Background(), cb)
	if rpc.methodCount("session-set") != 0 || rpc.methodCount("session-get") != initial || ft.callCount("editMessageText") != 0 {
		t.Fatal("invalid cap callback was acted on")
	}
}

func TestDownloadCapVerification(t *testing.T) {
	for _, reject := range []string{"session-set", "session-get", ""} {
		b, ft, rpc := buttonBot(t)
		rpc.set(func() {
			rpc.rejectMethod = reject
			rpc.session = `{"speed-limit-down":35000,"speed-limit-down-enabled":true}`
		})
		b.handleCallbackQuery(context.Background(), pressFrom(12345, "p:cap:25"))
		v := ft.captureView(t, "99")
		if reject != "" {
			if !strings.Contains(v.Text, "Не удалось подтвердить") || checkedCap(t, v) != "" {
				t.Fatal(v.Text)
			}
			rpc.set(func() { rpc.rejectMethod = "" })
			b.handleCallbackQuery(context.Background(), pressFrom(12345, v.button(t, "p:cap")))
			v = ft.captureView(t, "99")
		} else if !strings.Contains(v.Text, "другое значение") {
			t.Fatal(v.Text)
		}
		if checkedCap(t, v) != "✅ 35 МБ/с" || rpc.methodCount("session-set") != 1 {
			t.Fatal("readback or retry is incorrect")
		}
	}
}
