package ui

import "testing"

func TestBrowserLayoutSplitsAvailableHeightTablePriorityFirst(t *testing.T) {
	cases := []struct {
		termHeight             int
		wantTable, wantPreview int
	}{
		{24, 16, 5},
		{100, 73, 24},
		{10, 5, 3}, // below both floors: floors win even though they overlap
		{0, 5, 3},
	}
	for _, c := range cases {
		gotTable, gotPreview := browserLayout(c.termHeight)
		if gotTable != c.wantTable || gotPreview != c.wantPreview {
			t.Fatalf("browserLayout(%d) = (%d, %d), want (%d, %d)", c.termHeight, gotTable, gotPreview, c.wantTable, c.wantPreview)
		}
	}
}

func TestHandoverPickLayoutWidensListForLongEntriesAndFloorsPreview(t *testing.T) {
	cases := []struct {
		termWidth, longest    int
		wantList, wantPreview int
	}{
		{80, 10, 20, 58},
		{40, 30, 34, 20},
	}
	for _, c := range cases {
		gotList, gotPreview := handoverPickLayout(c.termWidth, c.longest)
		if gotList != c.wantList || gotPreview != c.wantPreview {
			t.Fatalf("handoverPickLayout(%d, %d) = (%d, %d), want (%d, %d)", c.termWidth, c.longest, gotList, gotPreview, c.wantList, c.wantPreview)
		}
	}
}

func TestHandoverPromptLayoutClampsPromptWidthAndFloorsPreview(t *testing.T) {
	cases := []struct {
		termWidth               int
		wantPrompt, wantPreview int
	}{
		{90, 30, 58},
		{30, 30, 20},
		{300, 60, 238},
	}
	for _, c := range cases {
		gotPrompt, gotPreview := handoverPromptLayout(c.termWidth)
		if gotPrompt != c.wantPrompt || gotPreview != c.wantPreview {
			t.Fatalf("handoverPromptLayout(%d) = (%d, %d), want (%d, %d)", c.termWidth, gotPrompt, gotPreview, c.wantPrompt, c.wantPreview)
		}
	}
}

func TestHandoverPaneHeightFloorsOnTinyOrNegativeInput(t *testing.T) {
	cases := []struct{ termHeight, want int }{
		{24, 21},
		{3, 3},
		{-5, 3},
	}
	for _, c := range cases {
		if got := handoverPaneHeight(c.termHeight); got != c.want {
			t.Fatalf("handoverPaneHeight(%d) = %d, want %d", c.termHeight, got, c.want)
		}
	}
}
