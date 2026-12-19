// Home edition. Enforce a zero seeding target on individual downloads.
package bot

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/pyed/transmission"
	"strings"
)

// RPC operations always target explicit info-hashes. Sending an omitted
// selector can affect every torrent; never do that, including after a restart.
func validTargets(hashes []string) error {
	if len(hashes) == 0 {
		return errors.New("Не выбраны торренты.")
	}
	for _, hash := range hashes {
		if _, err := hex.DecodeString(hash); err != nil || (len(hash) != 40 && len(hash) != 64) {
			return errors.New("Не удалось проверить идентификатор торрента.")
		}
	}
	return nil
}

// Configure before starting, including when a paused torrent is resumed.
// Transmission owns the target even when Telegram or the bot goes offline.
func (b *Bot) startDownloads(ctx context.Context, hashes, labels []string, paused bool) error {
	if err := validTargets(hashes); err != nil {
		return err
	}
	options := map[string]any{"ids": hashes, "seedRatioMode": transmission.SeedRatioModeCustom, "seedRatioLimit": 0.0}
	if len(labels) > 0 {
		options["labels"] = labels
	}
	if err := b.Client.Execute(ctx, "torrent-set", options, nil); err != nil {
		return fmt.Errorf("Не удалось настроить автоостановку. Запуск не запрошен. %w", err)
	}
	if paused {
		return nil
	}
	if err := b.Client.Execute(ctx, "torrent-start", map[string]any{"ids": hashes}, nil); err != nil {
		return fmt.Errorf("Не удалось подтвердить запуск. Проверь список торрентов. %w", err)
	}
	return nil
}

// StopFinished shortens the time to stop if Transmission has not yet
// enforced its own seeding ratio. The watcher selects completed seeds only.
func (b *Bot) StopFinished(ctx context.Context, hashes []string) error {
	if err := validTargets(hashes); err != nil {
		return err
	}
	return b.Client.Execute(ctx, "torrent-stop", map[string]any{"ids": hashes}, nil)
}

func finishedDownload(t *transmission.Torrent) bool {
	return t.Status == transmission.StatusSeeding || t.Status == transmission.StatusSeedPending || (t.MetadataPercentComplete >= 1 && t.PercentDone >= 1)
}

// Starting an already completed torrent may override its seeding target.
// Do not use torrent-start with an empty selection even for /start all.
func (b *Bot) resumeDownloads(ctx context.Context, r *request) {
	var found transmission.Torrents
	var problems []string
	if strings.EqualFold(r.args[0], "all") {
		var err error
		found, err = b.Client.GetTorrentsByIDs(ctx, nil, "id", "name", "hashString", "status", "metadataPercentComplete", "percentDone")
		if err != nil {
			b.replyError(ctx, r, "Запуск", err)
			return
		}
	} else {
		var ok bool
		found, problems, ok = b.torrentsNamed(ctx, r, "Запуск")
		if !ok {
			return
		}
	}
	var selected transmission.Torrents
	var targets []string
	skipped := 0
	for _, t := range found {
		if finishedDownload(t) {
			skipped++
			continue
		}
		selected = append(selected, t)
		targets = append(targets, t.HashString)
	}
	if len(selected) > 0 {
		if err := b.startDownloads(ctx, targets, nil, false); err != nil {
			b.replyError(ctx, r, "Запуск", err)
			return
		}
	}
	if skipped > 0 {
		problems = append(problems, fmt.Sprintf("Уже скачано · %d. Раздачу не запускаю.", skipped))
	}
	if len(selected) == 0 && len(problems) == 0 {
		b.reply(ctx, r, "Нет загрузок для запуска.")
		return
	}
	b.reply(ctx, r, summary("Запущено", selected, problems))
}
