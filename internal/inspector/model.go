package inspector

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// FocusPane indicates which pane has focus.
type FocusPane int

const (
	FocusSource FocusPane = iota
	FocusTree
)

// SyncOrigin indicates the source of the last sync event.
type SyncOrigin int

const (
	SyncNone SyncOrigin = iota
	SyncFromSource
	SyncFromTree
)

// Model is the top-level bubbletea model for the inspector.
type Model struct {
	// Data
	filename   string
	sourceText string
	parseErr   error
	index      *Index

	// UI state
	focus      FocusPane
	syncOrigin SyncOrigin
	width      int
	height     int

	// Source pane state
	sourceCursorLine int // 0-based
	sourceCursorCol  int // 0-based
	sourceScrollY    int // first visible line (0-based)
	sourceLines      []string
	highlightStart   int // 1-based offset or 0 for none
	highlightEnd     int // 1-based offset exclusive or 0

	// Tree pane state
	treeSelectedIdx  int      // index into visibleNodes
	treeScrollY      int      // first visible row (0-based)
	treeVisibleNodes []NodeID // cached visible node list

	// Selected node
	selectedNodeID NodeID // -1 for none
}

// NewModel creates a new inspector model.
func NewModel(filename, sourceText string, program interface{}, parseErr error, index *Index) Model {
	lines := strings.Split(sourceText, "\n")

	m := Model{
		filename:       filename,
		sourceText:     sourceText,
		parseErr:       parseErr,
		index:          index,
		sourceLines:    lines,
		selectedNodeID: -1,
		focus:          FocusSource,
	}

	if index != nil {
		m.selectedNodeID = index.RootID
		m.refreshTreeVisible()
	}

	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKey(msg)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "tab":
		if m.focus == FocusSource {
			m.focus = FocusTree
		} else {
			m.focus = FocusSource
		}
		return m, nil

	case "j", "down":
		if m.focus == FocusSource {
			m.sourceMoveCursor(1, 0)
			m.syncSourceToTree()
		} else {
			m.treeMoveSelection(1)
			m.syncTreeToSource()
		}
		return m, nil

	case "k", "up":
		if m.focus == FocusSource {
			m.sourceMoveCursor(-1, 0)
			m.syncSourceToTree()
		} else {
			m.treeMoveSelection(-1)
			m.syncTreeToSource()
		}
		return m, nil

	case "h", "left":
		if m.focus == FocusSource {
			m.sourceMoveCursor(0, -1)
			m.syncSourceToTree()
		} else {
			// Collapse node
			m.treeCollapseSelected()
		}
		return m, nil

	case "l", "right":
		if m.focus == FocusSource {
			m.sourceMoveCursor(0, 1)
			m.syncSourceToTree()
		} else {
			// Expand node
			m.treeExpandSelected()
		}
		return m, nil

	case "enter":
		if m.focus == FocusTree {
			m.syncTreeToSource()
		}
		return m, nil

	case " ":
		if m.focus == FocusTree {
			m.treeToggleSelected()
		}
		return m, nil

	case "g":
		if m.focus == FocusSource {
			m.sourceCursorLine = 0
			m.sourceCursorCol = 0
			m.sourceScrollY = 0
			m.syncSourceToTree()
		} else {
			m.treeSelectedIdx = 0
			m.treeScrollY = 0
			m.syncTreeToSource()
		}
		return m, nil

	case "G":
		if m.focus == FocusSource {
			m.sourceCursorLine = len(m.sourceLines) - 1
			m.sourceCursorCol = 0
			m.ensureSourceCursorVisible()
			m.syncSourceToTree()
		} else {
			if len(m.treeVisibleNodes) > 0 {
				m.treeSelectedIdx = len(m.treeVisibleNodes) - 1
				m.ensureTreeSelectionVisible()
				m.syncTreeToSource()
			}
		}
		return m, nil

	case "ctrl+d":
		if m.focus == FocusSource {
			m.sourceMoveCursor(m.sourceViewportHeight()/2, 0)
			m.syncSourceToTree()
		} else {
			m.treeMoveSelection(m.treeViewportHeight() / 2)
			m.syncTreeToSource()
		}
		return m, nil

	case "ctrl+u":
		if m.focus == FocusSource {
			m.sourceMoveCursor(-m.sourceViewportHeight()/2, 0)
			m.syncSourceToTree()
		} else {
			m.treeMoveSelection(-m.treeViewportHeight() / 2)
			m.syncTreeToSource()
		}
		return m, nil
	}

	return m, nil
}

// --- Source pane methods ---

func (m *Model) sourceMoveCursor(dy, dx int) {
	m.sourceCursorLine += dy
	m.sourceCursorCol += dx

	// Clamp line
	if m.sourceCursorLine < 0 {
		m.sourceCursorLine = 0
	}
	if m.sourceCursorLine >= len(m.sourceLines) {
		m.sourceCursorLine = len(m.sourceLines) - 1
	}

	// Clamp column
	lineLen := len(m.sourceLines[m.sourceCursorLine])
	if m.sourceCursorCol < 0 {
		m.sourceCursorCol = 0
	}
	if m.sourceCursorCol > lineLen {
		m.sourceCursorCol = lineLen
	}

	m.ensureSourceCursorVisible()
}

func (m *Model) ensureSourceCursorVisible() {
	vpHeight := m.sourceViewportHeight()
	if vpHeight <= 0 {
		return
	}
	if m.sourceCursorLine < m.sourceScrollY {
		m.sourceScrollY = m.sourceCursorLine
	}
	if m.sourceCursorLine >= m.sourceScrollY+vpHeight {
		m.sourceScrollY = m.sourceCursorLine - vpHeight + 1
	}
}

func (m *Model) sourceViewportHeight() int {
	h := m.height - 4 // header + status + help + border
	if h < 1 {
		h = 1
	}
	return h
}

// sourceCursorOffset returns the 1-based byte offset for the current cursor position.
func (m *Model) sourceCursorOffset() int {
	offset := 0
	for i := 0; i < m.sourceCursorLine && i < len(m.sourceLines); i++ {
		offset += len(m.sourceLines[i]) + 1 // +1 for \n
	}
	col := m.sourceCursorCol
	if m.sourceCursorLine < len(m.sourceLines) && col > len(m.sourceLines[m.sourceCursorLine]) {
		col = len(m.sourceLines[m.sourceCursorLine])
	}
	offset += col
	return offset + 1 // 1-based
}

// --- Tree pane methods ---

func (m *Model) refreshTreeVisible() {
	if m.index != nil {
		m.treeVisibleNodes = m.index.VisibleNodes()
	}
}

func (m *Model) treeMoveSelection(delta int) {
	if len(m.treeVisibleNodes) == 0 {
		return
	}
	m.treeSelectedIdx += delta
	if m.treeSelectedIdx < 0 {
		m.treeSelectedIdx = 0
	}
	if m.treeSelectedIdx >= len(m.treeVisibleNodes) {
		m.treeSelectedIdx = len(m.treeVisibleNodes) - 1
	}
	m.selectedNodeID = m.treeVisibleNodes[m.treeSelectedIdx]
	m.ensureTreeSelectionVisible()
}

func (m *Model) treeToggleSelected() {
	if m.index == nil || len(m.treeVisibleNodes) == 0 {
		return
	}
	id := m.treeVisibleNodes[m.treeSelectedIdx]
	m.index.ToggleExpand(id)
	m.refreshTreeVisible()
	// Keep selected index valid
	if m.treeSelectedIdx >= len(m.treeVisibleNodes) {
		m.treeSelectedIdx = len(m.treeVisibleNodes) - 1
	}
}

func (m *Model) treeExpandSelected() {
	if m.index == nil || len(m.treeVisibleNodes) == 0 {
		return
	}
	id := m.treeVisibleNodes[m.treeSelectedIdx]
	n := m.index.Nodes[id]
	if n != nil && n.HasChildren() && !n.Expanded {
		n.Expanded = true
		m.refreshTreeVisible()
	}
}

func (m *Model) treeCollapseSelected() {
	if m.index == nil || len(m.treeVisibleNodes) == 0 {
		return
	}
	id := m.treeVisibleNodes[m.treeSelectedIdx]
	n := m.index.Nodes[id]
	if n != nil && n.HasChildren() && n.Expanded {
		n.Expanded = false
		m.refreshTreeVisible()
	} else if n != nil && n.ParentID >= 0 {
		// Move to parent if leaf or already collapsed
		m.selectedNodeID = n.ParentID
		for i, vid := range m.treeVisibleNodes {
			if vid == m.selectedNodeID {
				m.treeSelectedIdx = i
				break
			}
		}
		m.ensureTreeSelectionVisible()
	}
}

func (m *Model) ensureTreeSelectionVisible() {
	vpHeight := m.treeViewportHeight()
	if vpHeight <= 0 {
		return
	}
	if m.treeSelectedIdx < m.treeScrollY {
		m.treeScrollY = m.treeSelectedIdx
	}
	if m.treeSelectedIdx >= m.treeScrollY+vpHeight {
		m.treeScrollY = m.treeSelectedIdx - vpHeight + 1
	}
}

func (m *Model) treeViewportHeight() int {
	h := m.height - 4 // header + status + help + border
	if h < 1 {
		h = 1
	}
	return h
}

// --- Sync methods ---

func (m *Model) syncSourceToTree() {
	if m.index == nil {
		return
	}
	offset := m.sourceCursorOffset()
	best := m.index.NodeAtOffset(offset)
	if best != nil {
		m.selectedNodeID = best.ID
		m.syncOrigin = SyncFromSource

		// Ensure ancestors are expanded so node is visible
		m.index.ExpandTo(best.ID)
		m.refreshTreeVisible()

		// Find the node in visible list
		for i, vid := range m.treeVisibleNodes {
			if vid == best.ID {
				m.treeSelectedIdx = i
				break
			}
		}
		m.ensureTreeSelectionVisible()

		// Set highlight
		m.highlightStart = best.Start
		m.highlightEnd = best.End
	}
}

func (m *Model) syncTreeToSource() {
	if m.index == nil || len(m.treeVisibleNodes) == 0 {
		return
	}
	id := m.treeVisibleNodes[m.treeSelectedIdx]
	m.selectedNodeID = id
	n := m.index.Nodes[id]
	if n == nil {
		return
	}
	m.syncOrigin = SyncFromTree

	// Move source cursor to start of selected node
	m.highlightStart = n.Start
	m.highlightEnd = n.End
	m.sourceCursorLine = n.StartLine - 1
	m.sourceCursorCol = n.StartCol - 1
	m.ensureSourceCursorVisible()
}

// --- View ---

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Initializing..."
	}

	// Layout: header, two panes side by side, status, help
	headerHeight := 1
	statusHeight := 1
	helpHeight := 1
	contentHeight := m.height - headerHeight - statusHeight - helpHeight
	if contentHeight < 1 {
		contentHeight = 1
	}

	leftWidth := m.width / 2
	rightWidth := m.width - leftWidth

	header := m.renderHeader()
	leftPane := m.renderSourcePane(leftWidth, contentHeight)
	rightPane := m.renderTreePane(rightWidth, contentHeight)
	status := m.renderStatusBar()
	help := m.renderHelp()

	content := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)

	return lipgloss.JoinVertical(lipgloss.Left, header, content, status, help)
}

func (m Model) renderHeader() string {
	style := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("62")).
		Width(m.width).
		Padding(0, 1)

	focusStr := "SOURCE"
	if m.focus == FocusTree {
		focusStr = "TREE"
	}

	title := fmt.Sprintf("File: %s", m.filename)
	mode := fmt.Sprintf("STATIC INSPECTOR [%s]", focusStr)
	gap := m.width - len(title) - len(mode) - 2
	if gap < 1 {
		gap = 1
	}

	return style.Render(title + strings.Repeat(" ", gap) + mode)
}

func (m Model) renderSourcePane(width, height int) string {
	var lines []string
	gutterWidth := len(fmt.Sprintf("%d", len(m.sourceLines))) + 1

	// Pane header
	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("240"))

	paneLabel := " SOURCE "
	if m.focus == FocusSource {
		headerStyle = headerStyle.Background(lipgloss.Color("33"))
	}
	headerLine := headerStyle.Render(paneLabel) + strings.Repeat("─", max(0, width-len(paneLabel)))
	lines = append(lines, padRight(headerLine, width))

	contentHeight := height - 1 // minus pane header
	if contentHeight < 1 {
		contentHeight = 1
	}

	// Compute highlight range as line/col for character-level precision
	var hlStartLine, hlStartCol, hlEndLine, hlEndCol int
	if m.highlightStart > 0 && m.highlightEnd > 0 && m.index != nil {
		hlStartLine, hlStartCol = m.index.offsetToLineCol(m.highlightStart)
		hlEndLine, hlEndCol = m.index.offsetToLineCol(m.highlightEnd)
	}

	hlStyle := lipgloss.NewStyle().Background(lipgloss.Color("236")).Foreground(lipgloss.Color("117"))
	cursorStyle := lipgloss.NewStyle().Reverse(true).Bold(true)
	gutterNormal := lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	gutterCursor := lipgloss.NewStyle().Foreground(lipgloss.Color("226")).Bold(true)

	for i := 0; i < contentHeight; i++ {
		lineIdx := m.sourceScrollY + i
		if lineIdx >= len(m.sourceLines) {
			lines = append(lines, strings.Repeat(" ", width))
			continue
		}

		lineNum := fmt.Sprintf("%*d ", gutterWidth, lineIdx+1)
		content := m.sourceLines[lineIdx]
		lineNo := lineIdx + 1 // 1-based

		isCursorLine := (lineIdx == m.sourceCursorLine)
		showCursor := isCursorLine && m.focus == FocusSource

		// Render gutter
		gs := gutterNormal
		if isCursorLine {
			gs = gutterCursor
		}
		gutter := gs.Render(lineNum)

		// Build content with per-character highlighting and cursor
		var rendered strings.Builder
		runes := []rune(content)
		for col := 0; col < len(runes); col++ {
			ch := string(runes[col])
			col1 := col + 1 // 1-based column

			isHL := false
			if hlStartLine > 0 {
				// Check if this character is within [hlStart, hlEnd)
				if lineNo > hlStartLine && lineNo < hlEndLine {
					isHL = true
				} else if lineNo == hlStartLine && lineNo == hlEndLine {
					isHL = col1 >= hlStartCol && col1 < hlEndCol
				} else if lineNo == hlStartLine {
					isHL = col1 >= hlStartCol
				} else if lineNo == hlEndLine {
					isHL = col1 < hlEndCol
				}
			}

			isCursorChar := showCursor && col == m.sourceCursorCol

			if isCursorChar {
				rendered.WriteString(cursorStyle.Render(ch))
			} else if isHL {
				rendered.WriteString(hlStyle.Render(ch))
			} else {
				rendered.WriteString(ch)
			}
		}

		// If cursor is at end of line, show a cursor block
		if showCursor && m.sourceCursorCol >= len(runes) {
			rendered.WriteString(cursorStyle.Render(" "))
		}

		lines = append(lines, padRight(gutter+rendered.String(), width))
	}

	return lipgloss.NewStyle().Width(width).MaxWidth(width).MaxWidth(width).Render(strings.Join(lines, "\n"))
}

func (m Model) renderTreePane(width, height int) string {
	var lines []string

	// Pane header
	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("240"))

	paneLabel := " AST TREE "
	if m.focus == FocusTree {
		headerStyle = headerStyle.Background(lipgloss.Color("33"))
	}
	headerLine := headerStyle.Render(paneLabel) + strings.Repeat("─", max(0, width-len(paneLabel)))
	lines = append(lines, padRight(headerLine, width))

	contentHeight := height - 1
	if contentHeight < 1 {
		contentHeight = 1
	}

	if m.parseErr != nil {
		// Show parse error banner
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
		errMsg := fmt.Sprintf(" ⚠ %v", m.parseErr)
		lines = append(lines, padRight(errStyle.Render(errMsg), width))
		contentHeight-- // eat one line for error banner
	}

	if m.index == nil || len(m.treeVisibleNodes) == 0 {
		lines = append(lines, " (no AST)")
		for len(lines) < height {
			lines = append(lines, "")
		}
		return lipgloss.NewStyle().Width(width).MaxWidth(width).Render(strings.Join(lines, "\n"))
	}

	for i := 0; i < contentHeight; i++ {
		rowIdx := m.treeScrollY + i
		if rowIdx >= len(m.treeVisibleNodes) {
			lines = append(lines, strings.Repeat(" ", width))
			continue
		}

		nodeID := m.treeVisibleNodes[rowIdx]
		node := m.index.Nodes[nodeID]
		if node == nil {
			lines = append(lines, "")
			continue
		}

		// Build tree prefix
		indent := strings.Repeat("  ", node.Depth)
		expandMarker := " "
		if node.HasChildren() {
			if node.Expanded {
				expandMarker = "▼"
			} else {
				expandMarker = "▶"
			}
		}

		label := node.DisplayLabel()
		span := fmt.Sprintf(" [%d..%d]", node.Start, node.End)

		line := indent + expandMarker + " " + label + span

		isSelected := (nodeID == m.selectedNodeID)
		if isSelected {
			selStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("62")).
				Bold(true)
			line = selStyle.Render(line)
		}

		lines = append(lines, padRight(line, width))
	}

	return lipgloss.NewStyle().Width(width).MaxWidth(width).Render(strings.Join(lines, "\n"))
}

func (m Model) renderStatusBar() string {
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("236")).
		Width(m.width).
		Padding(0, 1)

	var parts []string

	if m.parseErr != nil {
		parts = append(parts, "⚠ parse error")
	} else {
		parts = append(parts, "✓ parse ok")
		if m.index != nil {
			parts = append(parts, fmt.Sprintf("nodes: %d", len(m.index.Nodes)))
		}
	}

	if m.selectedNodeID >= 0 && m.index != nil {
		n := m.index.Nodes[m.selectedNodeID]
		if n != nil {
			parts = append(parts, fmt.Sprintf("selected: %s [%d..%d] (%d:%d → %d:%d)",
				n.Kind, n.Start, n.End, n.StartLine, n.StartCol, n.EndLine, n.EndCol))
		}
	}

	parts = append(parts, fmt.Sprintf("cursor: %d:%d", m.sourceCursorLine+1, m.sourceCursorCol+1))

	return style.Render(strings.Join(parts, " │ "))
}

func (m Model) renderHelp() string {
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color("244")).
		Width(m.width).
		Padding(0, 1)

	return style.Render("Tab:switch pane │ j/k:up/down │ h/l:left/right │ Space:toggle │ Enter:jump │ g/G:top/bottom │ ^D/^U:page │ q:quit")
}

// truncateAnsi truncates a string that may contain ANSI escape sequences
// to the given visible width, preserving escape codes.
func truncateAnsi(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	return ansi.Truncate(s, maxWidth, "")
}

// padRight pads a (possibly ANSI-styled) string to exactly the given visible width.
func padRight(s string, width int) string {
	w := ansi.StringWidth(s)
	if w >= width {
		return truncateAnsi(s, width)
	}
	return s + strings.Repeat(" ", width-w)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
