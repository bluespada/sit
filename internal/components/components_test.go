package components

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

func collectText(e ranch.Element, out *[]string) {
	switch v := e.(type) {
	case ranch.Box:
		for _, child := range v.Children {
			collectText(child, out)
		}
	case ranch.ScrollView:
		collectText(v.Child, out)
	case ranch.Text:
		*out = append(*out, v.Child)
	case Highlighted:
		for _, line := range v.Lines {
			*out = append(*out, lineText(line))
		}
	case ranch.Input:
		*out = append(*out, "input:"+v.Value)
	}
}

func rendered(e ranch.Element) string {
	var parts []string
	collectText(e, &parts)
	return strings.Join(parts, "\n")
}

func sampleChanges() []git.Change {
	return []git.Change{
		{Path: "b.go", Code: 'M', Staged: false},
		{Path: "a.go", Code: 'M', Staged: true},
		{Path: "new.txt", Code: '?', Staged: false},
	}
}

func TestFilesShouldOrderStagedThenUnstagedThenUntracked(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil, nil)

	files.SetChanges(sampleChanges())

	got := files.Changes()
	if len(got) != 3 || got[0].Path != "a.go" || !got[0].Staged || got[1].Path != "b.go" || got[2].Path != "new.txt" {
		t.Fatalf("changes = %+v, want staged a.go, unstaged b.go, untracked new.txt", got)
	}
}

func TestFilesRenderShouldShowTreeAndSelection(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil, nil)
	files.SetChanges([]git.Change{
		{Path: "internal/app/app.go", Code: '?', Staged: false},
		{Path: "internal/app/shell.go", Code: '?', Staged: false},
	})
	files.SelectVisible(3)

	got := rendered(files.Render())

	for _, want := range []string{"▾ internal/", "  ▾ app/", "▸ ?? app.go", "?? shell.go"} {
		if !strings.Contains(got, want) {
			t.Fatalf("files view missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "internal/app/app.go") {
		t.Fatalf("files view should show nested files by basename:\n%s", got)
	}
}

func TestFilesMoveShouldCenterCursorAndClamp(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil, nil)
	changes := make([]git.Change, 0, 12)
	for i := range 12 {
		changes = append(changes, git.Change{Path: string(rune('a'+i)) + ".go", Code: '?', Staged: false})
	}
	files.SetChanges(changes)

	files.Move(8)
	scroll := files.state.ScrollPos.Get()
	if scroll != 6 {
		t.Fatalf("scroll = %d after move, want 6 centered", scroll)
	}

	for range 20 {
		files.Move(1)
	}
	if got := files.Cursor(); got != 11 {
		t.Fatalf("cursor = %d at bottom, want 11", got)
	}
}

func TestFilesScrollShouldMoveViewportAndClamp(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil, nil)
	changes := make([]git.Change, 0, 30)
	for i := range 30 {
		changes = append(changes, git.Change{Path: string(rune('a'+i%26)) + ".go", Code: '?', Staged: false})
	}
	files.SetChanges(changes)

	files.Scroll(2)
	if got := files.state.ScrollPos.Get(); got != 2 {
		t.Fatalf("scroll = %d, want 2", got)
	}

	files.Scroll(1000)
	maxOffset := 31 - panelInner(30)
	if got := files.state.ScrollPos.Get(); got != maxOffset {
		t.Fatalf("scroll = %d, want clamped %d", got, maxOffset)
	}

	files.ScrollTo(0)
	if got := files.state.ScrollPos.Get(); got != 0 {
		t.Fatalf("scroll = %d after fraction 0, want 0", got)
	}
}

func TestFilesScrollShouldShowScrollBarThenHideWhenIdle(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil, nil)
	files.SetChanges(sampleChanges())

	first, _ := findFirstScroll(files.Render())
	if !first.HideScrollBar {
		t.Fatal("scrollbar should start hidden")
	}

	files.Scroll(1)
	second, _ := findFirstScroll(files.Render())
	if second.HideScrollBar {
		t.Fatal("scrollbar should show after scrolling")
	}

	files.scrollBar.visible.Set(false)
	third, _ := findFirstScroll(files.Render())
	if !third.HideScrollBar {
		t.Fatal("scrollbar should hide again when idle")
	}
}

func TestFilesSelectShouldNotScrollViewport(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil, nil)
	changes := make([]git.Change, 0, 40)
	for i := range 40 {
		changes = append(changes, git.Change{Path: string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".go", Code: '?', Staged: false})
	}
	files.SetChanges(changes)
	files.Scroll(5)

	files.Select(0)

	if got := files.state.ScrollPos.Get(); got != 5 {
		t.Fatalf("scroll = %d after click select, want unchanged 5", got)
	}
	if got := files.Cursor(); got != 0 {
		t.Fatalf("cursor = %d, want 0", got)
	}
}

func TestBranchesSelectShouldNotScrollViewport(t *testing.T) {
	branches := NewBranches(state.NewLayout(), nil, nil)
	items := make([]Branch, 0, 40)
	for i := range 40 {
		items = append(items, Branch{Name: string(rune('a'+i%26)) + string(rune('a'+i/26))})
	}
	branches.SetItems(items)
	branches.Scroll(4)

	branches.Select(0)

	if got := branches.state.ScrollPos.Get(); got != 4 {
		t.Fatalf("scroll = %d after click select, want unchanged 4", got)
	}
}

func TestCommitsSelectShouldNotScrollViewport(t *testing.T) {
	commits := NewCommits(state.NewLayout(), nil, nil)
	items := make([]Commit, 0, 40)
	for i := range 40 {
		items = append(items, Commit{Hash: string(rune('a' + i%26))})
	}
	commits.SetItems(items)
	commits.Scroll(4)

	commits.Select(0)

	if got := commits.state.ScrollPos.Get(); got != 4 {
		t.Fatalf("scroll = %d after click select, want unchanged 4", got)
	}
}

func TestFilesShouldCollapseAndExpandSelectedFolder(t *testing.T) {
	layout := state.NewLayout()
	files := NewFiles(layout, nil, nil)
	changes := []git.Change{
		{Path: "internal/app/app.go", Code: '?', Staged: false},
		{Path: "internal/app/shell.go", Code: '?', Staged: false},
	}
	files.SetChanges(changes)

	if got := len(files.rows()); got != 6 {
		t.Fatalf("expanded rows = %d, want header, root, two dirs, two files", got)
	}
	files.SelectVisible(1)
	if !files.Activate() {
		t.Fatal("folder selection should activate")
	}
	if got := len(files.rows()); got != 3 {
		t.Fatalf("collapsed rows = %d, want header, root, internal", got)
	}
	selection, ok := files.Selection()
	if !ok || !selection.Dir || selection.Path != "internal" {
		t.Fatalf("selection = %+v/%v, want internal dir", selection, ok)
	}
	if !files.Activate() {
		t.Fatal("second activate should expand")
	}
	if got := len(files.rows()); got != 6 {
		t.Fatalf("re-expanded rows = %d, want 6", got)
	}
}

func TestFilesRenderShouldWireWheelAndScrollbar(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil, nil)
	scroll, ok := findFirstScroll(files.Render())
	if !ok {
		t.Fatal("no scroll view in files panel")
	}
	if scroll.OnScroll == nil || scroll.OnScrollTo == nil {
		t.Fatal("files scroll view does not handle mouse wheel or scrollbar")
	}
}

func TestFilesRenderShouldWireSidebarResize(t *testing.T) {
	var gotDelta int
	files := NewFiles(state.NewLayout(), nil, func(delta int) { gotDelta = delta })
	box, ok := findResizable(files.Render())
	if !ok {
		t.Fatal("files panel is not resizable")
	}
	if box.Resize&ranch.ResizeRight == 0 {
		t.Fatal("files panel does not expose right edge")
	}
	box.OnResize(ranch.Size{Width: 4})
	if gotDelta != 4 {
		t.Fatalf("resize delta = %d, want 4", gotDelta)
	}
}

func TestBranchesRenderShouldShowCurrentAndMove(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusBranches)
	branches := NewBranches(layout, nil, nil)
	branches.SetItems([]Branch{{Name: "main", Current: true}, {Name: "dev"}})

	branches.Move(1)

	if got := branches.Cursor(); got != 1 {
		t.Fatalf("cursor = %d, want 1", got)
	}
	got := rendered(branches.Render())
	for _, want := range []string{"main *", "▸ dev"} {
		if !strings.Contains(got, want) {
			t.Fatalf("branches view missing %q:\n%s", want, got)
		}
	}
}

func TestCommitsRenderShouldColorPushedGreenAndUnpushedYellow(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil, nil)
	commits.SetItems([]Commit{{Hash: "c1", Subject: "first", Pushed: false}, {Hash: "c2", Subject: "second", Pushed: true}})

	tree := commits.Render()
	if got := rendered(tree); !strings.Contains(got, "c1 first") || !strings.Contains(got, "c2 second") {
		t.Fatalf("commit rows missing:\n%s", got)
	}
	unpushed, ok := rowColorOf(tree, "c1 first")
	if !ok || unpushed != ranch.ColorYellow {
		t.Fatalf("unpushed color = %v/%v, want yellow", unpushed, ok)
	}
	pushed, ok := rowColorOf(tree, "c2 second")
	if !ok || pushed != ranch.ColorGreen {
		t.Fatalf("pushed color = %v/%v, want green", pushed, ok)
	}
}

func rowColorOf(e ranch.Element, text string) (ranch.Color, bool) {
	switch v := e.(type) {
	case ranch.ScrollView:
		return rowColorOf(v.Child, text)
	case ranch.Box:
		for _, child := range v.Children {
			if got, ok := rowColorOf(child, text); ok {
				return got, true
			}
		}
	case ranch.Text:
		if strings.Contains(v.Child, text) {
			return v.Style.Color, true
		}
	}
	return 0, false
}

func TestCommitsRenderShouldShowRows(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil, nil)
	commits.SetItems([]Commit{{Hash: "c1", Subject: "first"}, {Hash: "c2", Subject: "second"}})

	got := rendered(commits.Render())

	for _, want := range []string{"▸ c1 first", "c2 second"} {
		if !strings.Contains(got, want) {
			t.Fatalf("commits view missing %q:\n%s", want, got)
		}
	}
}

func TestPreviewSetShouldResetOrClampScroll(t *testing.T) {
	preview := NewPreview(state.NewLayout(), nil, nil)
	lines := HighlightDiff("+a\n+b\n+c\n", "a.go")

	preview.Set("Diff · a.go", lines, true)
	preview.Scroll(1)
	if got := preview.Offset(); got != 0 {
		t.Fatalf("offset = %d in short content, want 0", got)
	}

	preview.Set("Diff · a.go", lines, true)
	got := rendered(preview.Render())
	for _, want := range []string{"+a", "+b", "+c"} {
		if !strings.Contains(got, want) {
			t.Fatalf("preview missing %q:\n%s", want, got)
		}
	}
}

func TestPreviewShouldRewrapWhenLayoutWidthChanges(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(140)
	layout.Height.Set(30)
	preview := NewPreview(layout, nil, nil)
	lines := HighlightDiff("+aaaa bbbb cccc dddd eeee ffff\n", "a.go")
	preview.Set("Diff · a.go", lines, true)

	if got := len(preview.wrapped(lines)); got != 1 {
		t.Fatalf("wide wrapped rows = %d, want 1", got)
	}

	layout.Width.Set(55)
	if got := len(preview.wrapped(lines)); got < 2 {
		t.Fatalf("narrow wrapped rows = %d, want wrapped at narrow width", got)
	}
}

func TestPreviewRenderShouldShowPlaceholderWhenEmpty(t *testing.T) {
	preview := NewPreview(state.NewLayout(), nil, nil)

	if got := rendered(preview.Render()); !strings.Contains(got, "no preview") {
		t.Fatalf("preview missing placeholder:\n%s", got)
	}
}

func TestFooterRenderShouldShowNoticeOrInput(t *testing.T) {
	footer := NewFooter(state.NewLayout(), nil, nil)
	footer.SetNotice("staged b.go", false)
	if got := rendered(footer.Render()); !strings.Contains(got, "staged b.go") {
		t.Fatalf("footer missing notice:\n%s", got)
	}

	footer.SetEditing(true)
	footer.SetDraft("fix")
	got := rendered(footer.Render())
	if !strings.Contains(got, "input:fix") {
		t.Fatalf("footer missing draft input:\n%s", got)
	}
}

func TestFooterRenderShouldShowPaneHint(t *testing.T) {
	layout := state.NewLayout()
	footer := NewFooter(layout, nil, nil)

	layout.Focus.Set(state.FocusBranches)
	if got := rendered(footer.Render()); !strings.Contains(got, "enter checkout") {
		t.Fatalf("branches hint missing:\n%s", got)
	}

	layout.Focus.Set(state.FocusCommits)
	if got := rendered(footer.Render()); !strings.Contains(got, "scroll diff") {
		t.Fatalf("commits hint missing:\n%s", got)
	}

	layout.Focus.Set(state.FocusFiles)
	if got := rendered(footer.Render()); !strings.Contains(got, "d discard") {
		t.Fatalf("files hint missing:\n%s", got)
	}
}

func TestHeaderRenderShouldShowHeadAndSync(t *testing.T) {
	header := NewHeader(state.NewLayout())
	header.Set(HeaderInfo{RepoName: "demo", Branch: "main", Head: "abc1234", Upstream: "origin/main", Ahead: 2})

	got := rendered(header.Render())

	for _, want := range []string{"demo", "main @ abc1234", "↑2 to push"} {
		if !strings.Contains(got, want) {
			t.Fatalf("header missing %q:\n%s", want, got)
		}
	}
}

func TestMenuRenderShouldShowOptionsAndCursor(t *testing.T) {
	menu := NewMenu()
	menu.Set("Discard · a.go", []string{"Unstage", "Discard staged changes"})
	menu.Move(1)

	got := rendered(menu.Render())

	for _, want := range []string{"▸ Discard staged changes", "  Unstage", "enter select"} {
		if !strings.Contains(got, want) {
			t.Fatalf("menu missing %q:\n%s", want, got)
		}
	}
}

func TestSidebarHeightsShouldFillGapWithFilesAndSnapBottomPanels(t *testing.T) {
	files, branches, commits, spacer := SidebarHeights(28, 3, 1, 1)

	if branches != 3 || commits != 3 {
		t.Fatalf("small panels = %d/%d, want 3/3", branches, commits)
	}
	if files != 22 {
		t.Fatalf("files height = %d, want remaining 22", files)
	}
	if spacer != 0 {
		t.Fatalf("spacer = %d, want 0", spacer)
	}
	if files+branches+commits != 28 {
		t.Fatalf("total = %d, want body 28", files+branches+commits)
	}
}

func TestSidebarHeightsShouldKeepBottomPanelsVisibleWithTallFiles(t *testing.T) {
	files, branches, commits, spacer := SidebarHeights(28, 40, 1, 1)

	if files != 22 {
		t.Fatalf("files height = %d, want remaining 22", files)
	}
	if branches != 3 || commits != 3 || spacer != 0 {
		t.Fatalf("branches/commits/spacer = %d/%d/%d, want 3/3/0", branches, commits, spacer)
	}
}

func TestPanelShouldShrinkToContent(t *testing.T) {
	layout := state.NewLayout()
	layout.BranchesHeight.Set(3)
	branches := NewBranches(layout, nil, nil)
	branches.SetItems([]Branch{{Name: "main", Current: true}})

	box, ok := findPanelBox(branches.Render())
	if !ok {
		t.Fatal("no panel box found")
	}
	if box.Style.Height != 3 {
		t.Fatalf("panel height = %d, want 3 (one row plus border)", box.Style.Height)
	}
}

func findPanelBox(e ranch.Element) (ranch.Box, bool) {
	box, ok := e.(ranch.Box)
	if !ok {
		return ranch.Box{}, false
	}
	if box.Style.Border != nil {
		return box, true
	}
	for _, child := range box.Children {
		if found, ok := findPanelBox(child); ok {
			return found, true
		}
	}
	return ranch.Box{}, false
}

func TestPreviewSetImageShouldReplaceCodeLines(t *testing.T) {
	preview := NewPreview(state.NewLayout(), nil, nil)
	preview.Set("Diff · a.go", HighlightDiff("+code\n", "a.go"), true)

	preview.SetImage("Diff · pic.png", "aGVsbG8=")

	if got := preview.Image(); got != "aGVsbG8=" {
		t.Fatalf("image = %q, want base64", got)
	}
	if got := len(preview.Lines()); got != 0 {
		t.Fatalf("lines = %d, want cleared", got)
	}
	if got := preview.Title(); got != "Diff · pic.png" {
		t.Fatalf("title = %q, want pic title", got)
	}
}

func containsImage(e ranch.Element) bool {
	switch v := e.(type) {
	case ranch.Image:
		return true
	case ranch.Box:
		for _, child := range v.Children {
			if containsImage(child) {
				return true
			}
		}
	case ranch.ScrollView:
		return containsImage(v.Child)
	}
	return false
}

func TestHelpModalShouldListShortcuts(t *testing.T) {
	got := rendered(HelpModal())

	for _, want := range []string{"resize sidebar", "stage or unstage", "press ? or esc to close"} {
		if !strings.Contains(got, want) {
			t.Fatalf("help modal missing %q:\n%s", want, got)
		}
	}
}

func findFirstScroll(e ranch.Element) (ranch.ScrollView, bool) {
	switch v := e.(type) {
	case ranch.Box:
		for _, child := range v.Children {
			if s, ok := findFirstScroll(child); ok {
				return s, true
			}
		}
	case ranch.ScrollView:
		return v, true
	}
	return ranch.ScrollView{}, false
}

func findResizable(e ranch.Element) (ranch.Box, bool) {
	switch v := e.(type) {
	case ranch.Box:
		if v.OnResize != nil {
			return v, true
		}
		for _, child := range v.Children {
			if found, ok := findResizable(child); ok {
				return found, true
			}
		}
	}
	return ranch.Box{}, false
}
