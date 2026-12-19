package ytm

import "testing"

// The first shelf may be songs, and official mood lists can follow a community section.
func TestEditorialShelves(t *testing.T) {
	item := func(id string) any {
		return map[string]any{"musicTwoRowItemRenderer": map[string]any{
			"navigationEndpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "VL" + id}},
		}}
	}
	lists := editorialShelves([]shelf{
		{Title: "歌曲"},
		{Title: "精选播放列表", Items: []any{item("RDCLAKone"), item("PLunknown")}},
		{Title: "社区播放列表", Items: []any{item("RDCLAKcommunity")}},
		{Title: "心流状态", Items: []any{item("RDCLAKone"), item("RDCLAKtwo")}},
	})
	if len(lists) != 2 || lists[0].ID != "RDCLAKone" || lists[1].ID != "RDCLAKtwo" {
		t.Fatalf("got %+v", lists)
	}
}

// A region's charts page lists its charts, and its artists with their
// rank and how it moved, which are not taken for charts.
func TestChartArtists(t *testing.T) {
	resp := fixture(t, "charts.json")
	if lists := chartsOf(resp, func(string) bool { return true }); len(lists) != 3 {
		t.Fatalf("%d charts", len(lists))
	}
	got := chartArtistsOf(resp)
	if len(got) != 4 {
		t.Fatalf("%d artists", len(got))
	}
	first := got[0]
	if first.ID != "UCL2MDNdwEtV6aYUgNjFQGZA" || first.Name != "周杰倫" || first.Rank != 1 || first.Trend != 0 || first.Avatar == "" || first.Subscribers != "344万位订阅者" {
		t.Errorf("first: %+v", first)
	}
	if got[2].Rank != 3 || got[2].Trend != 1 || got[3].Rank != 4 || got[3].Trend != -1 {
		t.Errorf("trends: %+v, %+v", got[2], got[3])
	}
}

// An artist's page leads to the mix of their radio.
func TestArtistRadio(t *testing.T) {
	if id := radioOf(fixture(t, "artist.json")); id != "RDEM7iJSFZr_urdXyX1DSQiswA" {
		t.Errorf("radio %q", id)
	}
}

// A mix started from no song keeps the order YouTube plays it in: led by
// a song paired with a video, a song without one would be taken for the
// seed, and moved first.
func TestMixOrder(t *testing.T) {
	resp := fixture(t, "radio.json")
	panel := find(dig(resp, "contents"), "playlistPanelRenderer").(map[string]any)
	items := arr(panel, "contents")
	panel["contents"] = append([]any{items[2]}, items[:2]...)
	want := tracksOf(arr(panel, "contents"))
	if want[0].VideoID == "" || want[1].VideoID != "" {
		t.Fatalf("the fixture no longer leads with a paired song: %+v", want[:2])
	}
	got, _ := parseRadio(resp, "", true)
	if len(got) != len(want) {
		t.Fatalf("%d tracks, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID {
			t.Errorf("%d: %s, want %s", i, got[i].ID, want[i].ID)
		}
	}
}
