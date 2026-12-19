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
