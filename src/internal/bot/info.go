// Modified for the Russian inline menu, home edition 2.3.0-ru2 (2026-12-20).

package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

// info sends a card for each torrent ID, with buttons, and keeps the last
// one up to date for a while.
func (b *Bot) info(ctx context.Context, r *request) {
	if len(r.args) == 0 {
		b.reply(ctx, r, "После /info укажи номер торрента.")
		return
	}

	for _, id := range r.args {
		torrentID, err := strconv.Atoi(id)
		if err != nil {
			b.reply(ctx, r, "Укажи номер торрента вместо «"+esc(id)+"».")
			continue
		}
		t, err := b.cardTorrent(ctx, torrentID)
		switch {
		case errors.Is(err, errNoTorrent):
			b.reply(ctx, r, fmt.Sprintf("Торрент №%d не найден.", torrentID))
		case err != nil:
			b.replyError(ctx, r, "info", err)
		default:
			b.sendCard(ctx, r.place(), t)
		}
	}
}
