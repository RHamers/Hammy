package ui

const (
	defaultTermWidth  = 80
	defaultTermHeight = 24

	minTableRows     = 5
	minPreviewHeight = 3
	chromeLines      = 3 // header/footer/error line(s) View() renders outside the table+preview block

	minHandoverListWidth    = 20
	minHandoverPreviewWidth = 20
	handoverGutter          = 2

	minPromptWidth = 30
	maxPromptWidth = 60
)

// browserLayout splits the usable terminal height between the session table
// and the preview pane. The preview gets a quarter of the space; the table
// gets the rest. Both have minimum heights, and the table takes priority.
func browserLayout(termHeight int) (tableHeight, previewHeight int) {
	avail := termHeight - chromeLines
	previewHeight = max(avail/4, minPreviewHeight)
	tableHeight = max(avail-previewHeight, minTableRows)
	return tableHeight, previewHeight
}

// handoverPickLayout sizes the handover picker's list column to fit the
// longest entry (plus cursor and padding), and gives the rest of the width to
// the preview column.
func handoverPickLayout(termWidth, longestEntryLen int) (listWidth, previewWidth int) {
	listWidth = max(longestEntryLen+4, minHandoverListWidth)
	previewWidth = max(termWidth-listWidth-handoverGutter, minHandoverPreviewWidth)
	return listWidth, previewWidth
}

// handoverPromptLayout sizes the prompt column to a third of the terminal
// width, clamped to [minPromptWidth, maxPromptWidth], and gives the rest to
// the preview column.
func handoverPromptLayout(termWidth int) (promptWidth, previewWidth int) {
	promptWidth = min(max(termWidth/3, minPromptWidth), maxPromptWidth)
	previewWidth = max(termWidth-promptWidth-handoverGutter, minHandoverPreviewWidth)
	return promptWidth, previewWidth
}

// handoverPaneHeight returns the height available to the handover pane once
// the chrome lines are removed, floored at minPreviewHeight.
func handoverPaneHeight(termHeight int) int {
	return max(termHeight-chromeLines, minPreviewHeight)
}
