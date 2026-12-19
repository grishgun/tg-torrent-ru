// Home edition ru4. Global download presets for the Russian inline menu.
package bot

import (
	"context"
	"fmt"

	"github.com/pyed/transmission"
)

type capPreset struct {
	key  string
	kbps int64 // Transmission session-set uses decimal kB/s.
}

var capPresets = [...]capPreset{
	{"25", 25000}, {"30", 30000},
	{"35", 35000}, {"off", 0},
}

func findCapPreset(key string) (capPreset, bool) {
	for _, choice := range capPresets {
		if choice.key == key {
			return choice, true
		}
	}
	return capPreset{}, false
}

// Ask only for limits. A full session-get can also query filesystem capacity.
type capState struct {
	Enabled    *bool  `json:"speed-limit-down-enabled"`
	Rate       *int64 `json:"speed-limit-down"`
	AltEnabled bool   `json:"alt-speed-enabled"`
	AltRate    int64  `json:"alt-speed-down"`
}

func (s capState) matches(p capPreset) bool {
	if s.Enabled == nil {
		return false
	}
	if !*s.Enabled {
		return p.kbps == 0
	}
	return p.kbps > 0 && s.Rate != nil && *s.Rate == p.kbps
}

func capRate(rate int64) string {
	if rate >= 1000 && rate%1000 == 0 {
		return fmt.Sprintf("%d МБ/с", rate/1000)
	}
	return fmt.Sprintf("%d КБ/с", rate)
}

func capCaption(s capState) string {
	if !*s.Enabled {
		return "без ограничений"
	}
	return capRate(*s.Rate)
}

func capControls(s capState) *panelKeyboard {
	var buttons []panelButton
	for _, p := range capPresets {
		label := "Unlim"
		if p.kbps > 0 {
			label = capRate(p.kbps)
		}
		btn := buttonRU(label, "cap:"+p.key)
		if s.matches(p) {
			btn.Text = "✅ " + label
			btn.Style = "success"
		}
		buttons = append(buttons, btn)
	}
	return keyboardRU(buttons[:2], buttons[2:], []panelButton{backRU("more"), refreshRU("cap")})
}

const capTitle = "🚀 <b>Ограничение скорости</b>\n\n"

func unavailableCap(changed bool) (string, *panelKeyboard) {
	text := "Не удалось узнать лимит загрузки."
	if changed {
		text = "Не удалось подтвердить изменение лимита."
	}
	return capTitle + text + " Проверь связь с Transmission и нажми «Обновить».",
		keyboardRU([]panelButton{backRU("more"), refreshRU("cap")})
}

// Opening, navigating back and refreshing never modify Transmission. A tap
// sets an absolute value. Replaying a callback cannot invert the selection.
func (b *Bot) downloadCapPanel(ctx context.Context, choice *capPreset) (string, *panelKeyboard) {
	if choice != nil {
		enabled := choice.kbps > 0
		opts := transmission.SessionSetOptions{SpeedLimitDownEnabled: &enabled}
		if enabled {
			opts.SpeedLimitDown = &choice.kbps
		}
		if err := b.Client.SetSession(ctx, opts); err != nil {
			return unavailableCap(true)
		}
	}
	fields := []string{"speed-limit-down-enabled", "speed-limit-down", "alt-speed-enabled", "alt-speed-down"}
	var s capState
	err := b.Client.Execute(ctx, "session-get", map[string]any{"fields": fields}, &s)
	if err != nil || s.Enabled == nil || (*s.Enabled && (s.Rate == nil || *s.Rate < 0)) {
		return unavailableCap(choice != nil)
	}
	// Mark the value read back from Transmission, including changes by
	// another client. Alternative limits and upload settings stay untouched.
	text := capTitle + "Общий лимит для всех загрузок — <b>" + capCaption(s) + "</b>."
	if s.AltEnabled {
		text = capTitle + "🐢 Сейчас действует альтернативный лимит <b>" + capRate(s.AltRate) + "</b>.\n\nПосле отключения этого режима общий лимит загрузки — <b>" + capCaption(s) + "</b>."
	}
	if choice != nil && !s.matches(*choice) {
		text += "\n\n⚠️ Transmission вернул другое значение. Нажми «Обновить» для проверки."
	}
	text += "\n\nСкорость отдачи не меняется."
	return text, capControls(s)
}
