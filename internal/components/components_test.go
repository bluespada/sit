package components

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch"
	kit "github.com/bluespada/ranch-ui-kit/components"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

func collectText(e ranch.Element, out *[]string) {
	switch v := e.(type) {
	case pillTitle:
		*out = append(*out, v.label)
		collectText(v.box, out)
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
	case kit.Badge:
		*out = append(*out, v.Text)
	case kit.Hints:
		for _, item := range v.Items {
			*out = append(*out, item.Key+item.Label)
		}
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

	for _, want := range []string{"▾ internal/", "  ▾ app/", "▸ ??", " app.go", "??", " shell.go"} {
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
	if view.Style.ScrollBarCustom.Paint == nil || view.Style.ScrollBarCustom.Width != 1 {
		t.Fatalf("scrollbar custom = %+v, want one-column thin bar", view.Style.ScrollBarCustom)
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
	for _, want := range []string{"main", "dev", "▸ ", " *"} {
		if !strings.Contains(got, want) {
			t.Fatalf("branches view missing %q:\n%s", want, got)
		}
	}
	if color, ok := rowColorOf(branches.Render(), " *"); !ok || color != ranch.ColorGreen {
		t.Fatalf("current branch marker color = %v/%v, want green", color, ok)
	}
	if color, ok := rowColorOf(branches.Render(), "main"); !ok || color != ranch.ColorHex(defaultFg) {
		t.Fatalf("branch name color = %v/%v, want default foreground", color, ok)
	}
}

func TestCommitsRenderShouldColorPushedGreenAndUnpushedYellow(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil)
	commits.SetItems([]Commit{{Hash: "c1", Subject: "first", Pushed: false}, {Hash: "c2", Subject: "second", Pushed: true}})

	tree := commits.Render()
	got := rendered(tree)
	for _, want := range []string{"c1", " first", "c2", " second"} {
		if !strings.Contains(got, want) {
			t.Fatalf("commit rows missing %q:\n%s", want, got)
		}
	}
	unpushed, ok := rowColorOf(tree, "c1")
	if !ok || unpushed != ranch.ColorYellow {
		t.Fatalf("unpushed color = %v/%v, want yellow", unpushed, ok)
	}
	pushed, ok := rowColorOf(tree, "c2")
	if !ok || pushed != ranch.ColorGreen {
		t.Fatalf("pushed color = %v/%v, want green", pushed, ok)
	}
	if subject, ok := rowColorOf(tree, "first"); !ok || subject != ranch.ColorHex(defaultFg) {
		t.Fatalf("subject color = %v/%v, want default foreground", subject, ok)
	}
}

func rowColorOf(e ranch.Element, text string) (ranch.Color, bool) {
	switch v := e.(type) {
	case pillTitle:
		return rowColorOf(v.box, text)
	case ranch.ScrollView:
		return rowColorOf(v.Child, text)
	case ranch.ListView:
		for i := 0; i < v.Count; i++ {
			if row := v.Row(i); row != nil {
				if got, ok := rowColorOf(row, text); ok {
					return got, true
				}
			}
		}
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
	case pillTitle:
		return rowStyleOf(v.box, text)
	case ranch.ScrollView:
		return rowStyleOf(v.Child, text)
	case ranch.ListView:
		for i := 0; i < v.Count; i++ {
			if row := v.Row(i); row != nil {
				if got, ok := rowStyleOf(row, text); ok {
					return got, true
				}
			}
		}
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

	for _, want := range []string{"▸ ", "c1", " first", "  ", "c2", " second"} {
		if !strings.Contains(got, want) {
			t.Fatalf("commits view missing %q:\n%s", want, got)
		}
	}
}

func TestCommitsRenderShouldShowGraphPrefix(t *testing.T) {
	saved := branchDrawing
	branchDrawing = false
	defer func() { branchDrawing = saved }()
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil)
	commits.SetItems([]Commit{{Hash: "c1", Subject: "first"}})

	got := rendered(commits.Render())

	if !strings.Contains(got, "▸ ○ ") || !strings.Contains(got, " c1") || !strings.Contains(got, " first") {
		t.Fatalf("commits view missing graph prefix:\n%s", got)
	}
}

func collectLineSpans(e ranch.Element, out *[]ranch.Span) {
	switch v := e.(type) {
	case pillTitle:
		collectLineSpans(v.box, out)
	case ranch.Box:
		for _, child := range v.Children {
			collectLineSpans(child, out)
		}
	case ranch.ScrollView:
		collectLineSpans(v.Child, out)
	case ranch.ListView:
		for i := 0; i < v.Count; i++ {
			if row := v.Row(i); row != nil {
				collectLineSpans(row, out)
			}
		}
	case ranch.Spans:
		for _, line := range v.Lines {
			*out = append(*out, line...)
		}
	}
}

func TestCommitsRenderShouldMarkMergeAndColorLanes(t *testing.T) {
	saved := branchDrawing
	branchDrawing = false
	defer func() { branchDrawing = saved }()
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil)
	commits.SetItems([]Commit{
		{Hash: "m1", Subject: "merge", Parents: []string{"a1", "b1"}},
		{Hash: "a1", Subject: "main", Parents: []string{"root"}},
		{Hash: "b1", Subject: "side", Parents: []string{"root"}},
		{Hash: "root", Subject: "root"},
	})

	tree := commits.Render()
	got := rendered(tree)
	for _, want := range []string{"◎", "○", "│", "─"} {
		if !strings.Contains(got, want) {
			t.Fatalf("graph missing %q:\n%s", want, got)
		}
	}
	var spans []ranch.Span
	collectLineSpans(tree, &spans)
	colors := map[string]ranch.Color{}
	for _, span := range spans {
		if _, seen := colors[span.Text]; !seen {
			colors[span.Text] = span.Style.Color
		}
	}
	if got := colors["◎"]; got != ranch.ColorHex(graphLaneColors[0]) {
		t.Fatalf("merge node color = %v, want lane 0", got)
	}
	if got := colors["│"]; got != ranch.ColorHex(graphLaneColors[1]) {
		t.Fatalf("lane color = %v, want lane 1", got)
	}
}

func TestCommitsRenderShouldUseBranchDrawingSymbols(t *testing.T) {
	saved := branchDrawing
	branchDrawing = true
	defer func() { branchDrawing = saved }()
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusCommits)
	commits := NewCommits(layout, nil)
	commits.SetItems([]Commit{
		{Hash: "m1", Subject: "merge", Parents: []string{"a1", "b1"}},
		{Hash: "a1", Subject: "main", Parents: []string{"root"}},
		{Hash: "b1", Subject: "side", Parents: []string{"root"}},
		{Hash: "root", Subject: "root"},
	})

	var spans []ranch.Span
	collectLineSpans(commits.Render(), &spans)
	texts := map[string]bool{}
	for _, span := range spans {
		texts[span.Text] = true
	}
	for _, want := range []string{"\uf5fc", "\uf5d0", "\uf5fb", "\uf5d1"} {
		if !texts[want] {
			t.Fatalf("branch drawing spans missing %q; got %v", want, texts)
		}
	}
}

func TestSetCommitGraphStyleShouldOverrideDetection(t *testing.T) {
	saved := branchDrawing
	defer func() { branchDrawing = saved }()
	SetCommitGraphStyle("branch")
	if !branchDrawing {
		t.Fatal("branch style should enable branch drawing")
	}
	SetCommitGraphStyle("box")
	if branchDrawing {
		t.Fatal("box style should disable branch drawing")
	}
}

func TestBuildGraphShouldConnectLinearHistory(t *testing.T) {
	items := []Commit{
		{Hash: "c3", Parents: []string{"c2"}},
		{Hash: "c2", Parents: []string{"c1"}},
		{Hash: "c1"},
	}
	rows, maxLanes := buildGraph(items)
	if maxLanes != 1 || len(rows) != 3 {
		t.Fatalf("lanes = %d rows = %d, want 1/3", maxLanes, len(rows))
	}
	if rows[0][0].edges != (graphEdges{down: true}) || !rows[0][0].node {
		t.Fatalf("top row edges = %+v, want down node", rows[0][0].edges)
	}
	if rows[1][0].edges != (graphEdges{up: true, down: true}) {
		t.Fatalf("middle row edges = %+v, want up/down", rows[1][0].edges)
	}
	if rows[2][0].edges != (graphEdges{up: true}) {
		t.Fatalf("bottom row edges = %+v, want up", rows[2][0].edges)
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
	if list.Style.HideAfter != scrollBarIdle || list.Style.ScrollBarCustom.Paint == nil {
		t.Fatalf("style = %+v, want thin auto-hide scrollbar", list.Style)
	}
}

func findPreviewList(e ranch.Element) (ranch.ListView, bool) {
	switch v := e.(type) {
	case pillTitle:
		return findPreviewList(v.box)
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

func TestSidebarPanelsShouldVirtualizeRowsWithListView(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	files := NewFiles(layout, nil)
	changes := make([]git.Change, 0, 200)
	for i := range 200 {
		changes = append(changes, git.Change{Path: fmt.Sprintf("file%03d.go", i), Code: 'M'})
	}
	files.SetChanges(changes)
	if list, ok := findFirstScroll(files.Render()); !ok || list.Count != 200 || list.RowHeight != 1 {
		t.Fatalf("files list = count %d rowHeight %d ok %v, want 200 rows of height 1", list.Count, list.RowHeight, ok)
	}
	branches := NewBranches(layout, nil)
	items := make([]Branch, 0, 50)
	for i := range 50 {
		items = append(items, Branch{Name: fmt.Sprintf("branch%02d", i)})
	}
	branches.SetItems(items)
	if list, ok := findFirstScroll(branches.Render()); !ok || list.Count != 50 || list.RowHeight != 1 {
		t.Fatalf("branches list = count %d rowHeight %d ok %v, want 50 rows of height 1", list.Count, list.RowHeight, ok)
	}
	commits := NewCommits(layout, nil)
	cs := make([]Commit, 0, 50)
	for i := range 50 {
		cs = append(cs, Commit{Hash: fmt.Sprintf("h%02d", i), Subject: "subject"})
	}
	commits.SetItems(cs)
	if list, ok := findFirstScroll(commits.Render()); !ok || list.Count != 50 || list.RowHeight != 1 {
		t.Fatalf("commits list = count %d rowHeight %d ok %v, want 50 rows of height 1", list.Count, list.RowHeight, ok)
	}
}

func TestFilesRowsShouldCacheBetweenRenders(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())
	first := files.rows()
	second := files.rows()
	if len(first) == 0 || &first[0] != &second[0] {
		t.Fatal("files rows should be cached while changes and collapse state are unchanged")
	}
	files.ToggleCollapsed("internal")
	third := files.rows()
	if len(third) > 0 && &third[0] == &first[0] {
		t.Fatal("files rows should rebuild after a collapse change")
	}
}

func TestPaletteShouldRenderItemsAndSelect(t *testing.T) {
	items := []PaletteItem{{ID: "a", Title: "alpha", Hint: "first"}, {ID: "b", Title: "beta", Key: "ctrl+p", Hint: "second"}}
	palette := NewPalette("Go to", "search", "", func(string) []PaletteItem { return items })
	got := rendered(palette.Render())
	for _, want := range []string{"alpha", "first", "beta", "ctrl+p", "second"} {
		if !strings.Contains(got, want) {
			t.Fatalf("palette missing %q:\n%s", want, got)
		}
	}
	palette.OnKey(ranch.Key{Code: ranch.KeyDown})
	if sel, ok := palette.Selected(); !ok || sel.ID != "b" {
		t.Fatalf("selected = %+v/%v, want b", sel, ok)
	}
	palette.OnKey(ranch.Key{Code: ranch.KeyUp})
	if sel, ok := palette.Selected(); !ok || sel.ID != "a" {
		t.Fatalf("selected = %+v/%v, want a", sel, ok)
	}
}

func TestCommandLineShouldMoveAndComplete(t *testing.T) {
	line := NewCommandLine(func(query string) []PaletteItem {
		if query == "" {
			return []PaletteItem{{ID: "push", Title: ":push", Hint: "push"}, {ID: "pull", Title: ":pull", Hint: "pull"}}
		}
		return []PaletteItem{{ID: query + "-opt", Title: ":" + query + "-opt"}}
	})
	line.Open("")
	line.Move(1)
	if sel, ok := line.Selected(); !ok || sel.ID != "pull" {
		t.Fatalf("selected = %+v/%v, want pull", sel, ok)
	}
	line.Complete()
	if got := line.QueryText(); got != "pull " {
		t.Fatalf("query = %q, want pull space", got)
	}
	line.Close()
	if line.Active.Get() {
		t.Fatal("line should be inactive after Close")
	}
}

func TestPaletteShouldShowEmptyState(t *testing.T) {
	palette := NewPalette("Go to", "search", "", func(string) []PaletteItem { return nil })
	if got := rendered(palette.Render()); !strings.Contains(got, "no matches") {
		t.Fatalf("empty palette missing no matches:\n%s", got)
	}
}

func TestUntrackedDiffShouldExposeCommentableLines(t *testing.T) {
	diff := "diff --git a/new.txt b/new.txt\nnew file mode 100644\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1,2 @@\n+one\n+two\n"
	lines := HighlightDiff(diff, "new.txt")
	found := false
	for _, line := range lines {
		if line.Kind == LineAdd && line.Path == "new.txt" && line.New == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("untracked diff lines = %+v, want add line with path and number", lines)
	}
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	preview := NewPreview(layout)
	preview.SetRangeAll(true)
	preview.Set("Diff · new.txt", lines, true)
	preview.EnterLineMode()
	if got := preview.CursorLine(); got < 0 || lines[got].Kind != LineAdd {
		t.Fatalf("cursor = %d, want an added line", got)
	}
}

func TestPreviewRowsShouldCacheRefs(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	preview := NewPreview(layout)
	lines := HighlightDiff("+a\n+b\n", "a.go")
	preview.Set("Diff · a.go", lines, true)

	_, refs1, _ := preview.rows(lines, nil)
	_, refs2, _ := preview.rows(lines, nil)
	if len(refs1) == 0 || &refs1[0] != &refs2[0] {
		t.Fatal("preview refs should be cached between frames")
	}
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

	if got := len(preview.wrapped(lines, preview.previewWidth()-2, nil)); got != 1 {
		t.Fatalf("wide wrapped rows = %d, want 1", got)
	}

	layout.Width.Set(30)
	if got := len(preview.wrapped(lines, preview.previewWidth()-2, nil)); got < 2 {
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
	footer.SetHints([]string{"enter checkout", "b branches"})
	if got := rendered(footer.Render()); !strings.Contains(got, "enter checkout") || !strings.Contains(got, "BRANCHES") {
		t.Fatalf("branches hint missing:\n%s", got)
	}

	footer.SetLeader("ctrl+s", "c r review · c c commit")
	if got := rendered(footer.Render()); !strings.Contains(got, "LEADER ctrl+s") || !strings.Contains(got, "c r review") {
		t.Fatalf("leader chip missing:\n%s", got)
	}
	footer.SetLeader("", "")

	footer.SetMode("REVIEW")
	if got := rendered(footer.Render()); !strings.Contains(got, "REVIEW") {
		t.Fatalf("mode chip missing:\n%s", got)
	}

	footer.SetNotice("staged", false)
	if got := rendered(footer.Render()); !strings.Contains(got, "✓ staged") {
		t.Fatalf("success symbol missing:\n%s", got)
	}
}

func TestFooterNoticeShouldAutoHide(t *testing.T) {
	saved := noticeTimeout
	noticeTimeout = 20 * time.Millisecond
	defer func() { noticeTimeout = saved }()
	footer := NewFooter(state.NewLayout(), nil, nil)

	footer.SetNotice("unstaged internal/app/app.go", false)
	if footer.Notice().Text == "" {
		t.Fatal("notice should be set immediately")
	}
	time.Sleep(60 * time.Millisecond)
	if footer.Notice().Text != "" {
		t.Fatalf("notice = %q, want auto-hidden", footer.Notice().Text)
	}

	footer.SetNotice("first", false)
	footer.SetNotice("second", false)
	time.Sleep(60 * time.Millisecond)
	if footer.Notice().Text != "" {
		t.Fatalf("replacement notice should also auto-hide, got %q", footer.Notice().Text)
	}
}

func TestCommentEditorShouldRenderAndRequireBody(t *testing.T) {
	editor := NewCommentEditor("Comment · a.go:1")
	got := rendered(editor.Render())
	if editor.Title != "Comment · a.go:1" || !strings.Contains(got, "enter newline") {
		t.Fatalf("comment editor missing field or hint:\n%s", got)
	}
	editor.OnKey(ranch.Key{Code: ranch.KeyEnter, Mods: ranch.ModCtrl})
	if got := editor.Error.Get(); got != "comment body is required" {
		t.Fatalf("error = %q, want comment body is required", got)
	}
}

func TestHeaderRenderShouldReserveTabBarHeight(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	header := NewHeader(layout)
	header.Set(HeaderInfo{RepoName: "demo", Branch: "main", Head: "abc1234", Upstream: "origin/main", Ahead: 2})

	box, ok := header.Render().(ranch.Box)

	if !ok {
		t.Fatalf("header render = %T, want ranch.Box", header.Render())
	}
	if box.Style.Height != 2 {
		t.Fatalf("header height = %d, want 2", box.Style.Height)
	}
	if got := rendered(header.Render()); !strings.Contains(got, "demo") || !strings.Contains(got, "◖") || !strings.Contains(got, "◗") {
		t.Fatalf("header tab pill missing:\n%s", got)
	}
}

func TestFooterRenderShouldShowStatusInfoBeforeShortcuts(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(160)
	footer := NewFooter(layout, nil, nil)
	footer.SetInfo(HeaderInfo{RepoName: "demo", Branch: "main", Head: "abc1234", Upstream: "origin/main", Ahead: 2, Unstaged: 3})

	got := rendered(footer.Render())

	for _, want := range []string{"main", "abc12…", "↑2", "○3"} {
		if !strings.Contains(got, want) {
			t.Fatalf("footer missing %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "○3") > strings.Index(got, "? shortcuts") {
		t.Fatalf("status info should come before shortcuts:\n%s", got)
	}
}

func TestFooterStatusInfoShouldTruncateLongText(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(160)
	footer := NewFooter(layout, nil, nil)
	footer.SetInfo(HeaderInfo{Branch: "feature/very-long-branch", Head: "abcdef1234", Upstream: "origin/main"})

	got := rendered(footer.Render())

	for _, want := range []string{"featu…", "abcde…", "✓"} {
		if !strings.Contains(got, want) {
			t.Fatalf("footer missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "feature/") || strings.Contains(got, "abcdef1") {
		t.Fatalf("footer should truncate long text:\n%s", got)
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
	if titled, ok := e.(pillTitle); ok {
		return titled.box, true
	}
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
	for _, want := range []string{"▸ M", " a.go", "  M", " b.go", "  ??", " new.txt"} {
		if !strings.Contains(got, want) {
			t.Fatalf("merged list missing %q:\n%s", want, got)
		}
	}
}

func fileRowStyles(e ranch.Element, name string) (code, text ranch.TextStyle, bg ranch.Color, ok bool) {
	switch v := e.(type) {
	case pillTitle:
		return fileRowStyles(v.box, name)
	case ranch.ScrollView:
		return fileRowStyles(v.Child, name)
	case ranch.ListView:
		for i := 0; i < v.Count; i++ {
			if row := v.Row(i); row != nil {
				if a, b, c, found := fileRowStyles(row, name); found {
					return a, b, c, true
				}
			}
		}
	case ranch.Box:
		for _, child := range v.Children {
			t, isText := child.(ranch.Text)
			if !isText || t.Child != " "+name || len(v.Children) < 2 {
				continue
			}
			codeText, isCode := v.Children[0].(ranch.Text)
			if !isCode {
				continue
			}
			return codeText.Style, t.Style, v.Style.Background, true
		}
		for _, child := range v.Children {
			if a, b, c, found := fileRowStyles(child, name); found {
				return a, b, c, true
			}
		}
	}
	return ranch.TextStyle{}, ranch.TextStyle{}, ranch.ColorDefault, false
}

func TestFilesRenderShouldDimUntrackedRows(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())

	tree := files.Render()
	code, name, _, ok := fileRowStyles(tree, "new.txt")
	if !ok || !code.Dim {
		t.Fatalf("untracked code style = %+v/%v, want dim", code, ok)
	}
	if name.Color != ranch.ColorHex(defaultFg) {
		t.Fatalf("untracked name style = %+v, want default foreground", name)
	}
	code, name, _, ok = fileRowStyles(tree, "b.go")
	if !ok || code.Dim || code.Color != ranch.ColorYellow {
		t.Fatalf("tracked code style = %+v/%v, want yellow non-dim", code, ok)
	}
	if name.Color != ranch.ColorHex(defaultFg) || name.Bold {
		t.Fatalf("tracked name style = %+v, want plain default", name)
	}

	files.SelectVisible(2)
	tree = files.Render()
	code, name, _, ok = fileRowStyles(tree, "new.txt")
	if !ok || code.Dim || !code.Bold || code.Color != ranch.ColorDefault || !name.Bold {
		t.Fatalf("selected untracked style = code %+v name %+v/%v, want bold default non-dim", code, name, ok)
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
	code, name, bg, ok := fileRowStyles(files.Render(), "a.go")
	if !ok || code.Color != ranch.ColorDefault || name.Color != ranch.ColorDefault {
		t.Fatalf("marked row styles = code %+v name %+v/%v, want terminal default color", code, name, ok)
	}
	if bg != ranch.ColorHex(markedBackground) {
		t.Fatalf("marked row background = %v, want %q", bg, markedBackground)
	}
	code, _, _, ok = fileRowStyles(files.Render(), "b.go")
	if !ok || code.Color != ranch.ColorYellow {
		t.Fatalf("unmarked code style = %+v/%v, want yellow", code, ok)
	}
	marked := files.MarkedChanges()
	if len(marked) != 1 || marked[0].Path != "a.go" {
		t.Fatalf("marked = %+v, want a.go", marked)
	}
}

func rowBackgroundOf(e ranch.Element, text string) ranch.Color {
	switch v := e.(type) {
	case pillTitle:
		return rowBackgroundOf(v.box, text)
	case ranch.ScrollView:
		return rowBackgroundOf(v.Child, text)
	case ranch.ListView:
		for i := 0; i < v.Count; i++ {
			if row := v.Row(i); row != nil {
				if bg := rowBackgroundOf(row, text); bg != ranch.ColorDefault {
					return bg
				}
			}
		}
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
	for _, name := range []string{"a.go", "b.go", "new.txt"} {
		code, text, bg, ok := fileRowStyles(tree, name)
		if !ok || bg != ranch.ColorHex(markedBackground) {
			t.Fatalf("%q background = %v/%v, want %q", name, bg, ok, markedBackground)
		}
		if code.Color != ranch.ColorDefault || text.Color != ranch.ColorDefault {
			t.Fatalf("%q styles = code %+v name %+v, want terminal default color", name, code, text)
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

func findFirstScroll(e ranch.Element) (ranch.ListView, bool) {
	switch v := e.(type) {
	case pillTitle:
		return findFirstScroll(v.box)
	case ranch.Box:
		for _, child := range v.Children {
			if s, ok := findFirstScroll(child); ok {
				return s, true
			}
		}
	case ranch.ListView:
		return v, true
	}
	return ranch.ListView{}, false
}

func TestSidebarShouldCollapseBelowCompactBreakpoint(t *testing.T) {
	if got := SidebarWidth(79, state.DefaultSidebarWidth); got != 0 {
		t.Fatalf("sidebar at 79 cols = %d, want 0", got)
	}
	if got := SidebarWidth(100, state.DefaultSidebarWidth); got != 30 {
		t.Fatalf("sidebar at 100 cols = %d, want 30", got)
	}
	if got := SidebarWidth(160, state.DefaultSidebarWidth); got != state.DefaultSidebarWidth {
		t.Fatalf("sidebar at 160 cols = %d, want default", got)
	}
}

func TestPreviewRenderShouldUseFullWidthWhenCompact(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(70)
	layout.Height.Set(24)
	preview := NewPreview(layout)
	lines := HighlightDiff("+x\n", "a.go")
	preview.Set("Diff · a.go", lines, true)

	if got := preview.contentWidth(lines); got != 70-2-gutterCols(gutterDigits(lines)) {
		t.Fatalf("compact content width = %d, want full preview width", got)
	}
	if got := rendered(preview.Render()); !strings.Contains(got, "+x") {
		t.Fatalf("compact preview missing content:\n%s", got)
	}
}

func TestDiffRowShouldRenderLineNumberGutter(t *testing.T) {
	lines := HighlightDiff("@@ -1,2 +1,2 @@\n-old\n+new\n keep\n", "a.go")
	rows := diffRows(lines, 40, -1, nil)

	add := rows[2].(ranch.Spans)
	if got := add.Lines[0][0].Text; got != "      1 " {
		t.Fatalf("add gutter = %q, want %q", got, "      1 ")
	}
	del := rows[1].(ranch.Spans)
	if got := del.Lines[0][0].Text; got != "  1     " {
		t.Fatalf("del gutter = %q, want %q", got, "  1     ")
	}
	ctx := rows[3].(ranch.Spans)
	if got := ctx.Lines[0][0].Text; got != "  2   2 " {
		t.Fatalf("ctx gutter = %q, want %q", got, "  2   2 ")
	}
}

func TestPreviewRenderShouldDrawBoxedReviewRegion(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	preview := NewPreview(layout)
	lines := HighlightDiff("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n+new\n", "a.go")
	preview.Set("Diff · a.go", lines, true)
	preview.SetComments([]PreviewComment{
		{ID: 1, Path: "a.go", Side: 'R', Line: 1, End: 1, Severity: "blocker", Status: "open", Body: "first line of body\nsecond line"},
		{ID: 2, Parent: 1, Path: "a.go", Side: 'R', Line: 1, End: 1, Severity: "nit", Status: "resolved", Body: "reply body"},
	})

	got := rendered(preview.Render())
	for _, want := range []string{
		"┌", "├", "└", "│ ",
		"✗ #1 blocker · open",
		"first line of body",
		"second line",
		"↳ ✓ #2 nit · resolved · reply body",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("review region missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "●") {
		t.Fatalf("review region should not draw bullet markers:\n%s", got)
	}
}

func TestPreviewRenderShouldBoxRangeAnchor(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	preview := NewPreview(layout)
	lines := HighlightDiff("diff --git a/a.go b/a.go\n@@ -1,3 +1,3 @@\n+one\n+two\n+three\n", "a.go")
	preview.Set("Diff · a.go", lines, true)
	preview.SetComments([]PreviewComment{
		{ID: 1, Path: "a.go", Side: 'R', Line: 1, End: 3, Severity: "major", Status: "open", Body: "range note"},
	})

	got := rendered(preview.Render())
	for _, want := range []string{"┌", "├", "└", "▲ #1 major · open", "range note"} {
		if !strings.Contains(got, want) {
			t.Fatalf("boxed range missing %q:\n%s", want, got)
		}
	}
	for _, line := range []string{"+one", "+two", "+three"} {
		found := false
		for _, row := range strings.Split(got, "\n") {
			if strings.Contains(row, line) && strings.HasPrefix(strings.TrimLeft(row, " "), "│ ") {
				found = true
			}
		}
		if !found {
			t.Fatalf("boxed range missing boxed line %q:\n%s", line, got)
		}
	}
}

func TestPreviewShouldWrapBoxedLinesNarrower(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(60)
	layout.Height.Set(30)
	preview := NewPreview(layout)
	lines := HighlightDiff("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n+aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj\n", "a.go")
	preview.Set("Diff · a.go", lines, true)
	plain := len(preview.wrapped(lines, preview.previewWidth()-2, nil))

	preview.SetComments([]PreviewComment{{ID: 1, Path: "a.go", Side: 'R', Line: 1, End: 1, Severity: "minor", Status: "open", Body: "note"}})
	boxed := len(preview.wrapped(lines, preview.previewWidth()-2, preview.state.Comments.Get()))
	if boxed <= plain {
		t.Fatalf("boxed wrapped rows = %d, want more than %d", boxed, plain)
	}
}

func TestPreviewRenderShouldShowStatsInTitle(t *testing.T) {
	preview := NewPreview(state.NewLayout())
	preview.Set("Diff · a.go", HighlightDiff("@@ -1 +1 @@\n-old\n+new\n+more\n", "a.go"), true)
	if got := preview.state.Stats.Get(); got != "+2 −1" {
		t.Fatalf("stats = %q, want +2 −1", got)
	}
}

func TestFilesRenderShouldShowReviewBadges(t *testing.T) {
	files := NewFiles(state.NewLayout(), nil)
	files.SetChanges(sampleChanges())
	files.SetReviewBadges(map[string]ReviewBadge{
		"a.go":    {Total: 3, Open: 2, Blockers: 1},
		"b.go":    {Total: 1, Open: 1},
		"new.txt": {Total: 2},
	})
	got := rendered(files.Render())
	for _, want := range []string{"RM", "R?"} {
		if !strings.Contains(got, want) {
			t.Fatalf("row missing review code %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"●", "✓", "● 1", "✓ 2"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("file rows should not show %q badge:\n%s", unwanted, got)
		}
	}
	if code, _, _, ok := fileRowStyles(files.Render(), "a.go"); !ok || code.Color != ranch.ColorRed {
		t.Fatalf("blocker code style = %+v/%v, want red", code, ok)
	}
	if code, _, _, ok := fileRowStyles(files.Render(), "b.go"); !ok || code.Color != ranch.ColorYellow {
		t.Fatalf("open code style = %+v/%v, want yellow", code, ok)
	}
	if code, _, _, ok := fileRowStyles(files.Render(), "new.txt"); !ok || code.Color != ranch.ColorGreen {
		t.Fatalf("settled code style = %+v/%v, want green", code, ok)
	}
}

func TestBranchesRenderShouldShowAgeWorktreeAndAhead(t *testing.T) {
	layout := state.NewLayout()
	layout.Focus.Set(state.FocusBranches)
	branches := NewBranches(layout, nil)
	branches.SetItems([]Branch{
		{Name: "main", Current: true, Ahead: 5, Age: "3d"},
		{Name: "feat", Age: "21h", Worktree: ".worktree/feat"},
		{Name: "old", Age: "5d", Worktree: "."},
	})

	got := rendered(branches.Render())
	for _, want := range []string{"main", "↑5", "21h", "(worktree .worktree/feat)", "(worktree)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("branches view missing %q:\n%s", want, got)
		}
	}
	if color, ok := rowColorOf(branches.Render(), "*"); !ok || color != ranch.ColorGreen {
		t.Fatalf("current marker color = %v/%v, want green", color, ok)
	}
}

func TestBranchViewRenderShouldShowGraphSymbols(t *testing.T) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	view := NewBranchView(layout, nil)
	view.SetItems([]Branch{
		{Name: "main", Current: true, Ahead: 2},
		{Name: "feat", Age: "1d", Worktree: ".worktree/feat"},
		{Name: "old", Age: "5d", Worktree: "."},
	})

	got := rendered(view.Render())
	for _, want := range []string{"◉", "○", "├─ ", "╰─ ", "●", ".worktree/feat", "(main worktree)", "↑2", "1d"} {
		if !strings.Contains(got, want) {
			t.Fatalf("branch view missing %q:\n%s", want, got)
		}
	}
	titled, ok := view.Render().(pillTitle)
	if !ok || titled.label != "Branches · 3" {
		t.Fatalf("branch view title = %+v, want Branches · 3", view.Render())
	}
}

func TestCreateEditorShouldToggleKindAndDefaultPath(t *testing.T) {
	editor := NewCreateEditor(".worktree", false)
	got := rendered(editor.Render())
	for _, want := range []string{"▸ branch", "worktree", "tab switch"} {
		if !strings.Contains(got, want) {
			t.Fatalf("create editor missing %q:\n%s", want, got)
		}
	}
	editor.Name.Set("feat")
	editor.OnKey(ranch.Key{Code: ranch.KeyTab})
	editor.OnKey(ranch.Key{Code: ranch.KeyEnter})
	if editor.Kind.Get() != 1 {
		t.Fatalf("kind = %d, want worktree", editor.Kind.Get())
	}
	if path := editor.Path.Get(); path != ".worktree/feat" {
		t.Fatalf("path = %q, want .worktree/feat", path)
	}
	got = rendered(editor.Render())
	for _, want := range []string{"▸ worktree", "input:.worktree/feat"} {
		if !strings.Contains(got, want) {
			t.Fatalf("worktree editor missing %q:\n%s", want, got)
		}
	}
}

func TestCreateEditorShouldRequireName(t *testing.T) {
	editor := NewCreateEditor(".worktree", false)
	editor.OnKey(ranch.Key{Code: ranch.KeyEnter})
	if got := editor.Error.Get(); got != "name is required" {
		t.Fatalf("error = %q, want name is required", got)
	}
}

func TestHighlightBranchLogShouldShowGraphPillsAndColumns(t *testing.T) {
	entries := []git.LogEntry{{
		Hash:    "85f160d1234",
		Parents: []string{"p1"},
		Refs:    "HEAD -> main, tag: v0.7.0",
		Author:  "Grace Hopper",
		Date:    "2026-08-01 18:54",
		Subject: "Merge release/0.7",
	}}

	lines := HighlightBranchLog(entries, 120)

	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	text := lines[0].Text()
	for _, want := range []string{"◖", "main", "v0.7.0", "Merge release/0.7", "Grace Hopper", "2026-08-01 18:54", "85f160d"} {
		if !strings.Contains(text, want) {
			t.Fatalf("log line missing %q: %q", want, text)
		}
	}
}
