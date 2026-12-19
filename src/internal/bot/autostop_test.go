// Home edition. Verify RPC targeting and the completion guard.
package bot

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/pyed/transmission"
)

func TestPanelAutoStopIsScoped(t *testing.T) {
	b, ft, rpc := buttonBot(t)
	ctx := context.Background()
	rpc.addAnswer = `{"torrent-added":{"id":7,"name":"Linux","hashString":"` + testHash + `"}}`
	b.handleUpdate(ctx, nil, message("magnet:?xt=urn:btih:"+testHash))
	if len(rpc.addRequests()) != 1 || !strings.Contains(rpc.addRequests()[0], `"paused":true`) {
		t.Fatal(rpc.addRequests())
	}
	var ordered []string
	for _, m := range rpc.rpcMethods {
		if m == "torrent-add" || m == "torrent-set" || m == "torrent-start" || m == "session-set" {
			ordered = append(ordered, m)
		}
	}
	if !slices.Equal(ordered, []string{"torrent-add", "torrent-set", "torrent-start"}) {
		t.Fatal(ordered)
	}
	if err := b.StopFinished(ctx, []string{testHash}); err != nil {
		t.Fatal(err)
	}
	if got := rpc.requestBodies("torrent-stop"); len(got) != 1 || got[0] != `{"method":"torrent-stop","arguments":{"ids":["`+testHash+`"]}}` {
		t.Fatal(got)
	}
	for _, hashes := range [][]string{nil, {}, {"invalid"}, {testHash, ""}} {
		if b.StopFinished(ctx, hashes) == nil || b.startDownloads(ctx, hashes, nil, false) == nil {
			t.Fatal("unscoped request")
		}
	}
	if rpc.methodCount("torrent-stop") != 1 || rpc.methodCount("torrent-start") != 1 || rpc.methodCount("torrent-set") != 1 {
		t.Fatal("unexpected RPC")
	}
	rpc.set(func() {
		tr := rpc.torrents[0]
		tr.Status = transmission.StatusStopped
		tr.PercentDone = 1
		tr.MetadataPercentComplete = 1
	})
	b.handleUpdate(ctx, nil, message("/start all"))
	b.handleUpdate(ctx, nil, message("/start 7"))
	b.handleCallbackQuery(ctx, pressFrom(12345, "a:start:7:"+fp))
	if rpc.methodCount("torrent-start") != 1 || rpc.methodCount("torrent-set") != 1 {
		t.Fatal("an already completed torrent restarted")
	}
	if !strings.Contains(ft.captureView(t, "99").Text, "Раздача остановлена") {
		t.Fatal("missing stopped state")
	}
	rpc.set(func() {
		rpc.torrents = append(rpc.torrents, &transmission.Torrent{ID: 33, HashString: strings.Repeat("b", 40), Name: "Part", PercentDone: .8, MetadataPercentComplete: 1})
	})
	b.handleUpdate(ctx, nil, message("/start all"))
	if commands := rpc.requestBodies("torrent-start"); len(commands) != 2 || commands[1] != `{"method":"torrent-start","arguments":{"ids":["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]}}` {
		t.Fatal(commands)
	}
}

func TestPanelAutoStopFailsClosed(t *testing.T) {
	b, ft, rpc := buttonBot(t)
	rpc.addAnswer = `{"torrent-added":{"id":7,"name":"Linux","hashString":"` + testHash + `"}}`
	rpc.rejectMethod = "torrent-set"
	b.handleUpdate(context.Background(), nil, message("magnet:?xt=urn:btih:"+testHash))
	if rpc.methodCount("torrent-start") != 0 || rpc.methodCount("torrent-set") != 1 || !strings.Contains(strings.Join(ft.sentTexts(), " "), "автоостановку") {
		t.Fatal(rpc.rpcMethods, ft.sentTexts())
	}
}
