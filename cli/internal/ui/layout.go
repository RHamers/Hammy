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

	// handoverBoxFrame is the border+padding overhead, in columns, of a
	// lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	// box: 2 columns for the rounded border's left/right edges, plus 2
	// columns for Padding(0, 1)'s left/right padding. Any width budget
	// meant for the box's rendered (outer) size must subtract this before
	// it's used as the box's inner content width.
	handoverBoxFrame = 4

	// defaultPromptWidth is the compose-prompt textarea's width when the
	// screen is a single box with no preview split (no handover file
	// picked).
	defaultPromptWidth = 76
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

// soloPromptWidth returns the compose-prompt textarea's width for the
// single-box screen (no handover file picked, so there's no preview
// split): defaultPromptWidth, clamped down only if the terminal itself is
// too narrow to fit a defaultPromptWidth-wide textarea inside the box's own
// border+padding frame.
func soloPromptWidth(termWidth int) int {
	return min(defaultPromptWidth, max(termWidth-handoverBoxFrame, minPromptWidth))
}
