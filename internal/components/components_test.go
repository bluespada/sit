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
	case ranch.ListView:
		for i := 0; i < v.Count; i++ {
			if row := v.Row(i); row != nil {
				collectText(row, out)
			}
		}
	case ranch.Text:
		*out = append(*out, v.Child)
	case ranch.Spans:
		for _, line := range v.Lines {
			var b strings.Builder
			for _, span := range line {
				b.WriteString(span.Text)
			}
			*out = append(*out, b.String())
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
	files := NewFiles(state.NewLayout(), nil)

	files.SetChanges(sampleChanges())

	got := files.Changes()
	if len(got) != 3 || got[0].Path != "a.go" || !got[0].Staged || got[1].Path != "b.go" || got[2].Path != "new.txt" {
		t.Fatalf("changes = %+v, want staged a.go, unstaged b.go, untracked new.txt", got)
	}
}

func TestFilesRenderShouldShowTreeAndSelection(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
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
	files := NewFiles(state.NewLayout(), nil)
	changes := make([]git.Change, 0, 12)
	for i := range 12 {
		changes = append(changes, git.Change{Path: string(rune('a'+i)) + ".go", Code: '?', Staged: false})
	}
	files.SetChanges(changes)

	files.Move(8)
	scroll := files.state.ScrollPos.Get()
	if scroll != 5 {
		t.Fatalf("scroll = %d after move, want 5 centered", scroll)
	}

	for range 20 {
		files.Move(1)
	}
	if got := files.Cursor(); got != 11 {
		t.Fatalf("cursor = %d at bottom, want 11", got)
	}
}

func TestFilesScrollShouldHandOffsetToEngine(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	changes := make([]git.Change, 0, 30)
	for i := range 30 {
		changes = append(changes, git.Change{Path: string(rune('a'+i%26)) + ".go", Code: '?', Staged: false})
	}
	files.SetChanges(changes)

	files.state.ScrollPos.Set(4)
	view, ok := findFirstScroll(files.Render())
	if !ok {
		t.Fatal("no scroll view in files panel")
	}
	if view.Offset != files.state.ScrollPos {
		t.Fatal("scroll view does not share the files offset store")
	}
	if view.Offset.Get() != 4 {
		t.Fatalf("offset = %d, want 4", view.Offset.Get())
	}
}

func TestFilesRenderShouldAutoHideScrollBar(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())

	view, ok := findFirstScroll(files.Render())
	if !ok {
		t.Fatal("no scroll view in files panel")
	}
	if view.Style.ScrollBar != ranch.ScrollBarThin {
		t.Fatalf("scrollbar = %v, want thin", view.Style.ScrollBar)
	}
	if view.Style.HideAfter != scrollBarIdle {
		t.Fatalf("hide after = %v, want %v", view.Style.HideAfter, scrollBarIdle)
	}
}

func TestFilesSelectShouldNotScrollViewport(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	changes := make([]git.Change, 0, 40)
	for i := range 40 {
		changes = append(changes, git.Change{Path: string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".go", Code: '?', Staged: false})
	}
	files.SetChanges(changes)
	files.state.ScrollPos.Set(5)

	files.SelectVisible(0)

	if got := files.state.ScrollPos.Get(); got != 5 {
		t.Fatalf("scroll = %d after click select, want unchanged 5", got)
	}
	if got := files.Cursor(); got != 0 {
		t.Fatalf("cursor = %d, want 0", got)
	}
}

func TestBranchesSelectShouldNotScrollViewport(t *testing.T) {
	branches := NewBranches(state.NewLayout(), nil)
	items := make([]Branch, 0, 40)
	for i := range 40 {
		items = append(items, Branch{Name: string(rune('a'+i%26)) + string(rune('a'+i/26))})
	}
	branches.SetItems(items)
	branches.state.ScrollPos.Set(4)

	branches.Select(0)

	if got := branches.state.ScrollPos.Get(); got != 4 {
		t.Fatalf("scroll = %d after click select, want unchanged 4", got)
	}
}

func TestCommitsSelectShouldNotScrollViewport(t *testing.T) {
	commits := NewCommits(state.NewLayout(), nil)
	items := make([]Commit, 0, 40)
	for i := range 40 {
		items = append(items, Commit{Hash: string(rune('a' + i%26))})
	}
	commits.SetItems(items)
	commits.state.ScrollPos.Set(4)

	commits.Select(0)

	if got := commits.state.ScrollPos.Get(); got != 4 {
		t.Fatalf("scroll = %d after click select, want unchanged 4", got)
	}
}

func TestFilesShouldCollapseAndExpandSelectedFolder(t *testing.T) {
	layout := state.NewLayout()
	files := NewFiles(layout, nil)
	changes := []git.Change{
		{Path: "internal/app/app.go", Code: '?', Staged: false},
		{Path: "internal/app/shell.go", Code: '?', Staged: false},
	}
	files.SetChanges(changes)

	if got := len(files.rows()); got != 5 {
		t.Fatalf("expanded rows = %d, want root, two dirs, two files", got)
	}
	files.SelectVisible(1)
	if !files.Activate() {
		t.Fatal("folder selection should activate")
	}
	if got := len(files.rows()); got != 2 {
		t.Fatalf("collapsed rows = %d, want root, internal", got)
	}
	selection, ok := files.Selection()
	if !ok || !selection.Dir || selection.Path != "internal" {
		t.Fatalf("selection = %+v/%v, want internal dir", selection, ok)
	}
	if !files.Activate() {
		t.Fatal("second activate should expand")
	}
	if got := len(files.rows()); got != 5 {
		t.Fatalf("re-expanded rows = %d, want 5", got)
	}
}

func TestFilesRenderShouldShareOffsetStoreWithEngine(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	scroll, ok := findFirstScroll(files.Render())
	if !ok {
		t.Fatal("no scroll view in files panel")
	}
	if scroll.Offset == nil {
		t.Fatal("files scroll view has no offset store for engine wheel and bar handling")
	}
}

func TestBranchesRenderShouldShowCurrentAndMove(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusBranches)
	branches := NewBranches(layout, nil)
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
	commits := NewCommits(layout, nil)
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

func rowStyleOf(e ranch.Element, text string) (ranch.TextStyle, bool) {
	switch v := e.(type) {
	case ranch.ScrollView:
		return rowStyleOf(v.Child, text)
	case ranch.Box:
		for _, child := range v.Children {
			if got, ok := rowStyleOf(child, text); ok {
				return got, true
			}
		}
	case ranch.Text:
		if strings.Contains(v.Child, text) {
			return v.Style, true
		}
	}
	return ranch.TextStyle{}, false
}

func TestCommitsRenderShouldShowRows(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil)
	commits.SetItems([]Commit{{Hash: "c1", Subject: "first"}, {Hash: "c2", Subject: "second"}})

	got := rendered(commits.Render())

	for _, want := range []string{"▸ c1 first", "c2 second"} {
		if !strings.Contains(got, want) {
			t.Fatalf("commits view missing %q:\n%s", want, got)
		}
	}
}

func TestCommitsRenderShouldShowGraphPrefix(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil)
	commits.SetItems([]Commit{{Hash: "c1", Subject: "first", Graph: "* "}})

	got := rendered(commits.Render())

	if !strings.Contains(got, "▸ * c1 first") {
		t.Fatalf("commits view missing graph prefix:\n%s", got)
	}
}

func TestPreviewRenderShouldVirtualizeRowsWithListView(t *testing.T) {
	layout := state.NewLayout()
	preview := NewPreview(layout)
	preview.Set("Diff · a.go", HighlightDiff("+a\n+b\n+c\n", "a.go"), true)

	list, ok := findPreviewList(preview.Render())
	if !ok {
		t.Fatal("preview should render rows with a ListView")
	}
	if list.Count != 3 || list.RowHeight != 1 {
		t.Fatalf("count=%d rowHeight=%d, want 3 rows of height 1", list.Count, list.RowHeight)
	}
	if list.Offset != preview.state.ScrollPos {
		t.Fatal("list should share the preview offset store")
	}
	if list.Style.HideAfter != scrollBarIdle || list.Style.ScrollBar != ranch.ScrollBarThin {
		t.Fatalf("style = %+v, want thin auto-hide scrollbar", list.Style)
	}
}

func findPreviewList(e ranch.Element) (ranch.ListView, bool) {
	switch v := e.(type) {
	case ranch.ListView:
		return v, true
	case ranch.Box:
		for _, child := range v.Children {
			if found, ok := findPreviewList(child); ok {
				return found, true
			}
		}
	}
	return ranch.ListView{}, false
}

func TestPreviewSetShouldResetOrClampScroll(t *testing.T) {
	preview := NewPreview(state.NewLayout())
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
	preview := NewPreview(layout)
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
	preview := NewPreview(state.NewLayout())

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

func TestMenuKeysShouldMoveAndAcceptSelection(t *testing.T) {
	menu := NewMenu()
	menu.Set("Discard · a.go", []string{"one", "two"})

	if !menu.OnKey(ranch.Key{Code: 'j'}) {
		t.Fatal("menu should consume j")
	}
	if got := menu.Selected(); got != 1 {
		t.Fatalf("selected = %d, want 1", got)
	}
	if !menu.OnKey(ranch.Key{Code: ranch.KeyEnter}) {
		t.Fatal("menu should consume enter")
	}
	if !menu.OnKey(ranch.Key{Code: ranch.KeyEsc}) {
		t.Fatal("menu should consume esc")
	}
	if menu.OnKey(ranch.Key{Code: 'c', Mods: ranch.ModCtrl}) {
		t.Fatal("menu should let ctrl+c reach the engine quit")
	}
}

func TestSidebarHeightsShouldFillGapWithFilesAndSnapBottomPanels(t *testing.T) {
	files, branches, commits := SidebarHeights(28, 3, 1, 1)

	if branches != 3 || commits != 3 {
		t.Fatalf("small panels = %d/%d, want 3/3", branches, commits)
	}
	if files != 22 {
		t.Fatalf("files height = %d, want remaining 22", files)
	}
	if files+branches+commits != 28 {
		t.Fatalf("total = %d, want body 28", files+branches+commits)
	}
}

func TestSidebarHeightsShouldKeepBottomPanelsVisibleWithTallFiles(t *testing.T) {
	files, branches, commits := SidebarHeights(28, 40, 1, 1)

	if files != 22 {
		t.Fatalf("files height = %d, want remaining 22", files)
	}
	if branches != 3 || commits != 3 {
		t.Fatalf("branches/commits = %d/%d, want 3/3", branches, commits)
	}
}

func TestPanelShouldShrinkToContent(t *testing.T) {
	layout := state.NewLayout()
	layout.BranchesHeight.Set(3)
	branches := NewBranches(layout, nil)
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
	preview := NewPreview(state.NewLayout())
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

func TestFilesRenderShouldMergeTrackedAndUntrackedWithoutHeaders(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())

	got := rendered(files.Render())
	if strings.Contains(got, "Staged") || strings.Contains(got, "Unstaged") || strings.Contains(got, "Untracked") {
		t.Fatalf("merged list should not show section headers:\n%s", got)
	}
	for _, want := range []string{"▸ M a.go", "  M b.go", "  ?? new.txt"} {
		if !strings.Contains(got, want) {
			t.Fatalf("merged list missing %q:\n%s", want, got)
		}
	}
}

func TestFilesRenderShouldDimUntrackedRows(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())

	tree := files.Render()
	untracked, ok := rowStyleOf(tree, "?? new.txt")
	if !ok || !untracked.Dim {
		t.Fatalf("untracked style = %+v/%v, want dim", untracked, ok)
	}
	tracked, ok := rowStyleOf(tree, "M b.go")
	if !ok || tracked.Dim || tracked.Color != ranch.ColorYellow {
		t.Fatalf("tracked style = %+v/%v, want yellow non-dim", tracked, ok)
	}

	files.SelectVisible(2)
	tree = files.Render()
	selected, ok := rowStyleOf(tree, "▸ ?? new.txt")
	if !ok || selected.Dim || !selected.Bold || selected.Color != ranch.ColorDefault {
		t.Fatalf("selected untracked style = %+v/%v, want bold default non-dim", selected, ok)
	}
}

func TestFilesMarkShouldTrackSelectedFileAndShowMarker(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())

	files.ToggleMark()

	got := rendered(files.Render())
	if strings.Contains(got, "●") {
		t.Fatalf("marked row should not use a bullet marker:\n%s", got)
	}
	style, ok := rowStyleOf(files.Render(), "M a.go")
	if !ok || style.Color != ranch.ColorDefault {
		t.Fatalf("marked row style = %+v/%v, want terminal default color", style, ok)
	}
	if bg := rowBackgroundOf(files.Render(), "M a.go"); bg != ranch.ColorHex(markedBackground) {
		t.Fatalf("marked row background = %v, want %q", bg, markedBackground)
	}
	other, ok := rowStyleOf(files.Render(), "M b.go")
	if !ok || other.Color != ranch.ColorYellow {
		t.Fatalf("unmarked row style = %+v/%v, want yellow", other, ok)
	}
	marked := files.MarkedChanges()
	if len(marked) != 1 || marked[0].Path != "a.go" {
		t.Fatalf("marked = %+v, want a.go", marked)
	}
}

func rowBackgroundOf(e ranch.Element, text string) ranch.Color {
	switch v := e.(type) {
	case ranch.ScrollView:
		return rowBackgroundOf(v.Child, text)
	case ranch.Box:
		for _, child := range v.Children {
			if t, ok := child.(ranch.Text); ok && strings.Contains(t.Child, text) {
				return v.Style.Background
			}
		}
		for _, child := range v.Children {
			if bg := rowBackgroundOf(child, text); bg != ranch.ColorDefault {
				return bg
			}
		}
	}
	return ranch.ColorDefault
}

func TestFilesMarkShouldIgnoreFolderRows(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges([]git.Change{{Path: "pkg/a.go", Code: '?', Staged: false}})

	files.ToggleMark()

	if files.HasMarks() {
		t.Fatalf("marks = %v, want none for folder row", files.state.Marks.Get())
	}
}

func TestFilesMarkRangeShouldMarkRowsBetweenCursorAndAnchor(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())

	files.ExtendMark(1)
	files.ExtendMark(1)

	marked := files.MarkedChanges()
	if len(marked) != 3 || marked[0].Path != "a.go" || marked[2].Path != "new.txt" {
		t.Fatalf("marked = %+v, want a.go through new.txt", marked)
	}
	tree := files.Render()
	for _, text := range []string{"M a.go", "M b.go", "?? new.txt"} {
		if bg := rowBackgroundOf(tree, text); bg != ranch.ColorHex(markedBackground) {
			t.Fatalf("%q background = %v, want %q", text, bg, markedBackground)
		}
		style, ok := rowStyleOf(tree, text)
		if !ok || style.Color != ranch.ColorDefault {
			t.Fatalf("%q style = %+v/%v, want terminal default color", text, style, ok)
		}
	}
}

func TestFilesMarksShouldDropPathsThatLeftTheChangeList(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())
	files.ToggleMark()

	files.SetChanges([]git.Change{{Path: "b.go", Code: 'M', Staged: false}})

	if files.HasMarks() {
		t.Fatalf("marks = %v, want empty after a.go disappeared", files.state.Marks.Get())
	}
}

func TestFilesClearMarksShouldDropMarksAndAnchor(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())
	files.ToggleMark()
	files.ExtendMark(1)

	files.ClearMarks()

	if files.HasMarks() || files.state.Anchor.Get() != -1 {
		t.Fatalf("marks=%v anchor=%d, want empty and -1", files.state.Marks.Get(), files.state.Anchor.Get())
	}
}

func TestPromptRenderShouldShowInitialValue(t *testing.T) {
	prompt := NewPrompt("Branch", "main")

	if got := rendered(prompt.Render()); !strings.Contains(got, "input:main") {
		t.Fatalf("prompt missing %q:\n%s", "input:main", got)
	}
}

func TestPromptOnKeyShouldConsumeTypingAndLetCtrlCThrough(t *testing.T) {
	prompt := NewPrompt("Branch", "")

	if !prompt.OnKey(ranch.Key{Code: 'q'}) {
		t.Fatal("prompt should consume printable keys")
	}
	if prompt.OnKey(ranch.Key{Code: 'c', Mods: ranch.ModCtrl}) {
		t.Fatal("prompt should let ctrl+c reach the engine quit")
	}
}

func TestConfirmRenderShouldShowMessageAndHints(t *testing.T) {
	confirm := NewConfirm("Delete", "Delete branch dev?")

	got := rendered(confirm.Render())

	for _, want := range []string{"Delete branch dev?", "y/enter confirm"} {
		if !strings.Contains(got, want) {
			t.Fatalf("confirm missing %q:\n%s", want, got)
		}
	}
}

func TestConfirmOnKeyShouldConsumeAllPlainKeys(t *testing.T) {
	confirm := NewConfirm("Delete", "sure?")

	for _, code := range []ranch.KeyCode{'y', 'n', ranch.KeyEnter, 'x'} {
		if !confirm.OnKey(ranch.Key{Code: code}) {
			t.Fatalf("confirm should consume %q", code)
		}
	}
	if confirm.OnKey(ranch.Key{Code: 'c', Mods: ranch.ModCtrl}) {
		t.Fatal("confirm should let ctrl+c reach the engine quit")
	}
}

func TestHelpModalShouldListShortcuts(t *testing.T) {
	got := rendered(HelpModal{}.Render())

	for _, want := range []string{"resize sidebar", "stage or unstage", "press ? or esc to close"} {
		if !strings.Contains(got, want) {
			t.Fatalf("help modal missing %q:\n%s", want, got)
		}
	}
}

func TestHelpModalKeysShouldConsumeAndClose(t *testing.T) {
	modal := HelpModal{}
	if !modal.OnKey(ranch.Key{Code: 'j'}) {
		t.Fatal("help should consume unhandled keys")
	}
	for _, code := range []ranch.KeyCode{ranch.KeyEsc, '?', 'q', 'Q'} {
		if !modal.OnKey(ranch.Key{Code: code}) {
			t.Fatalf("help should consume %q", code)
		}
	}
	if modal.OnKey(ranch.Key{Code: 'c', Mods: ranch.ModCtrl}) {
		t.Fatal("help should let ctrl+c reach the engine quit")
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
