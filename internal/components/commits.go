package components

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type CommitsState struct {
	Items     *ranch.Store[[]Commit]
	Cursor    *ranch.Store[int]
	ScrollPos *ranch.Store[int]
}

type Commit struct {
	Hash    string
	Subject string
	Graph   string
	Pushed  bool
	Merge   bool
	Parents []string
}

var graphLaneColors = []string{"#F5C2E7", "#89B4FA", "#F9E2AF", "#A6E3A1", "#F38BA8", "#CBA6F7"}

type graphEdges struct {
	up, down, left, right bool
}

type graphCell struct {
	edges graphEdges
	node  bool
	merge bool
}

var branchCommitGlyphs = map[graphEdges][2]string{
	{}:                                    {"\uf5ef", "\uf5ee"},
	{right: true}:                         {"\uf5f1", "\uf5f0"},
	{left: true}:                          {"\uf5f3", "\uf5f2"},
	{left: true, right: true}:             {"\uf5f5", "\uf5f4"},
	{down: true}:                          {"\uf5f7", "\uf5f6"},
	{up: true}:                            {"\uf5f9", "\uf5f8"},
	{up: true, down: true}:                {"\uf5fb", "\uf5fa"},
	{down: true, right: true}:             {"\uf5fd", "\uf5fc"},
	{down: true, left: true}:              {"\uf5ff", "\uf5fe"},
	{up: true, right: true}:               {"\uf601", "\uf600"},
	{up: true, left: true}:                {"\uf603", "\uf602"},
	{up: true, down: true, right: true}:   {"\uf605", "\uf604"},
	{up: true, down: true, left: true}:    {"\uf607", "\uf606"},
	{down: true, left: true, right: true}: {"\uf609", "\uf608"},
	{up: true, left: true, right: true}:   {"\uf60b", "\uf60a"},
	{up: true, down: true, left: true, right: true}: {"\uf60d", "\uf60c"},
}

var branchDrawing = branchDrawingSupported()

func branchDrawingSupported() bool {
	term := strings.ToLower(os.Getenv("TERM"))
	program := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	if strings.Contains(term, "kitty") || program == "kitty" || program == "ghostty" ||
		os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("GHOSTTY_RESOURCES_DIR") != "" {
		return true
	}
	return false
}

func SetCommitGraphStyle(style string) {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "branch", "detailed":
		branchDrawing = true
	case "box", "classic":
		branchDrawing = false
	case "auto", "":
		branchDrawing = branchDrawingSupported()
	}
}

type Commits struct {
	state    CommitsState
	layout   *state.Layout
	onSelect func(index int)

	mu         sync.Mutex
	graphRows  [][]graphCell
	graphLanes int
	graphVer   uint64
	graphReady bool
}

func (c *Commits) graph(items []Commit) ([][]graphCell, int) {
	version := c.state.Items.Version()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.graphReady && c.graphVer == version {
		return c.graphRows, c.graphLanes
	}
	rows, lanes := buildGraph(items)
	c.graphRows, c.graphLanes, c.graphVer, c.graphReady = rows, lanes, version, true
	return rows, lanes
}

func NewCommits(layout *state.Layout, onSelect func(int)) *Commits {
	return &Commits{
		layout:   layout,
		onSelect: onSelect,
		state: CommitsState{
			Items:     ranch.NewStore[[]Commit](nil),
			Cursor:    ranch.NewStore(0),
			ScrollPos: ranch.NewStore(0),
		},
	}
}

func (c *Commits) Items() []Commit { return c.state.Items.Get() }

func (c *Commits) ItemsStore() *ranch.Store[[]Commit] { return c.state.Items }

func (c *Commits) Cursor() int { return c.state.Cursor.Get() }

func (c *Commits) Selected() (Commit, bool) {
	items := c.Items()
	cursor := c.Cursor()
	if cursor < 0 || cursor >= len(items) {
		return Commit{}, false
	}
	return items[cursor], true
}

func (c *Commits) SetItems(items []Commit) {
	if slices.EqualFunc(c.state.Items.Get(), items, commitsEqual) {
		return
	}
	c.state.Items.Set(items)
	c.state.Cursor.Set(clamp(c.Cursor(), 0, max(len(items)-1, 0)))
}

func commitsEqual(a, b Commit) bool {
	return a.Hash == b.Hash && a.Subject == b.Subject && a.Graph == b.Graph &&
		a.Pushed == b.Pushed && a.Merge == b.Merge && slices.Equal(a.Parents, b.Parents)
}

func (c *Commits) innerHeight() int { return max(c.layout.CommitsHeight.Get()-2, 1) }

func (c *Commits) Select(index int) {
	c.state.Cursor.Set(clamp(index, 0, max(len(c.Items())-1, 0)))
}

func (c *Commits) Move(delta int) {
	c.state.Cursor.Set(clamp(c.Cursor()+delta, 0, max(len(c.Items())-1, 0)))
	c.centerCursor()
}

func (c *Commits) Jump(top bool) {
	if top {
		c.state.Cursor.Set(0)
	} else {
		c.state.Cursor.Set(max(len(c.Items())-1, 0))
	}
	c.centerCursor()
}

func (c *Commits) centerCursor() {
	inner := c.innerHeight()
	scroll := clamp(c.Cursor()-inner/2, 0, max(len(c.Items())-inner, 0))
	c.state.ScrollPos.Set(scroll)
}

func commitParents(commit Commit) []string {
	if len(commit.Parents) == 0 && commit.Merge {
		return []string{"parent-1", "parent-2"}
	}
	return commit.Parents
}

func buildGraph(items []Commit) ([][]graphCell, int) {
	var active []string
	rows := make([][]graphCell, 0, len(items))
	maxLanes := 0
	for _, commit := range items {
		before := append([]string(nil), active...)
		lane := -1
		var joins []int
		for i, hash := range before {
			if hash != "" && hash == commit.Hash {
				if lane < 0 {
					lane = i
				} else {
					joins = append(joins, i)
				}
			}
		}
		if lane < 0 {
			for i, hash := range active {
				if hash == "" {
					lane = i
					break
				}
			}
			if lane < 0 {
				lane = len(active)
				active = append(active, "")
			}
		}
		parents := commitParents(commit)
		if len(parents) > 0 {
			active[lane] = parents[0]
		} else {
			active[lane] = ""
		}
		var extras []int
		for _, parent := range parents[min(1, len(parents)):] {
			idx := -1
			for j, hash := range active {
				if j != lane && hash == "" {
					idx = j
					break
				}
			}
			if idx < 0 {
				idx = len(active)
				active = append(active, "")
			}
			active[idx] = parent
			extras = append(extras, idx)
		}
		for _, j := range joins {
			active[j] = ""
		}
		for len(active) > 0 && active[len(active)-1] == "" {
			active = active[:len(active)-1]
		}
		count := max(len(before), len(active), lane+1)
		cells := make([]graphCell, count)
		for j := range cells {
			cells[j].edges.up = j < len(before) && before[j] != ""
			cells[j].edges.down = j < len(active) && active[j] != ""
		}
		cells[lane].node = true
		cells[lane].merge = len(parents) > 1
		link := func(other int) {
			if other > lane {
				cells[lane].edges.right = true
				for k := lane + 1; k < other; k++ {
					cells[k].edges.left = true
					cells[k].edges.right = true
				}
				cells[other].edges.left = true
			} else if other < lane {
				cells[lane].edges.left = true
				for k := other + 1; k < lane; k++ {
					cells[k].edges.left = true
					cells[k].edges.right = true
				}
				cells[other].edges.right = true
			}
		}
		for _, j := range joins {
			link(j)
		}
		for _, j := range extras {
			link(j)
		}
		rows = append(rows, cells)
		maxLanes = max(maxLanes, count)
	}
	return rows, maxLanes
}

func boxGlyphs(up, down, left, right bool) (string, string) {
	switch {
	case up && down && left && right:
		return "│", "─"
	case up && down && left:
		return "│", " "
	case up && down && right:
		return "│", "─"
	case up && down:
		return "│", " "
	case up && !down && left && right:
		return "┴", "─"
	case up && !down && left:
		return "╯", " "
	case up && !down && right:
		return "╰", "─"
	case up && !down:
		return "╵", " "
	case !up && down && left && right:
		return "┬", "─"
	case !up && down && left:
		return "╮", " "
	case !up && down && right:
		return "╭", "─"
	case !up && down:
		return "╷", " "
	case left && right:
		return "─", "─"
	case left:
		return "─", " "
	case right:
		return "╶", "─"
	}
	return " ", " "
}

func branchConnectionGlyph(edges graphEdges) string {
	switch {
	case edges.up && edges.down:
		return "\uf5d1"
	case edges.up && edges.left:
		return "\uf5d9"
	case edges.up && edges.right:
		return "\uf5d8"
	case edges.down && edges.left:
		return "\uf5d7"
	case edges.down && edges.right:
		return "\uf5d6"
	case edges.up || edges.down:
		return "\uf5d1"
	case edges.left || edges.right:
		return "\uf5d0"
	}
	return " "
}

func (c graphCell) chars() (string, string) {
	second := " "
	if c.edges.right {
		if branchDrawing {
			second = "\uf5d0"
		} else {
			second = "─"
		}
	}
	if branchDrawing {
		if c.node {
			if pair, ok := branchCommitGlyphs[c.edges]; ok {
				if c.merge {
					return pair[1], second
				}
				return pair[0], second
			}
		} else {
			return branchConnectionGlyph(c.edges), second
		}
	}
	first, boxSecond := boxGlyphs(c.edges.up, c.edges.down, c.edges.left, c.edges.right)
	if c.node {
		if c.merge {
			return "◎", boxSecond
		}
		return "○", boxSecond
	}
	return first, boxSecond
}

func graphLanes(marker string, cells []graphCell, maxLanes int, selected bool) ranch.Element {
	spans := make([]ranch.Span, 0, 1+maxLanes*3)
	spans = append(spans, ranch.Span{
		Text:  marker,
		Style: ranch.TextStyle{Color: ranch.ColorHex(defaultFg), Bold: selected},
	})
	for j := 0; j < maxLanes; j++ {
		if j >= len(cells) {
			spans = append(spans, ranch.Span{Text: "  "})
			continue
		}
		cell := cells[j]
		var hex string
		if cell.edges == (graphEdges{}) && !cell.node {
			spans = append(spans, ranch.Span{Text: "  "})
			continue
		}
		hex = graphLaneColors[j%len(graphLaneColors)]
		glyphStyle := ranch.TextStyle{Color: ranch.ColorHex(hex), Bold: selected || cell.node}
		first, second := cell.chars()
		spans = append(spans, ranch.Span{Text: first, Style: glyphStyle})
		secondStyle := ranch.TextStyle{Color: ranch.ColorHex(hex), Bold: selected}
		if second == " " {
			secondStyle = ranch.TextStyle{Bold: selected}
		}
		spans = append(spans, ranch.Span{Text: second, Style: secondStyle})
	}
	return ranch.Spans{Lines: [][]ranch.Span{spans}}
}

func (c *Commits) Render() ranch.Element {
	items := c.state.Items.Use()
	cursor := c.state.Cursor.Use()
	focus := c.layout.Focus.Use()
	height := c.layout.CommitsHeight.Use()
	graphRows, maxLanes := c.graph(items)
	focused := focus == state.FocusCommits
	count := len(items)
	if count == 0 {
		count = 1
	}
	row := func(i int) ranch.Element {
		if len(items) == 0 {
			return ranch.Text{Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}, Child: "No commits match"}
		}
		commit := items[i]
		marker := "  "
		selected := focused && cursor == i
		if selected {
			marker = "▸ "
		}
		color := ranch.ColorYellow
		if commit.Pushed {
			color = ranch.ColorGreen
		}
		indicatorStyle := ranch.TextStyle{Color: color}
		subjectStyle := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
		boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
		if selected {
			boxStyle.Background = ranch.ColorHex(selectedBackground)
			indicatorStyle.Bold = true
			subjectStyle.Bold = true
		}
		index := i
		return ranch.Box{
			Style: boxStyle,
			Draw:  paintRowFill,
			OnClick: func() {
				if c.onSelect != nil {
					c.onSelect(index)
				}
			},
			Children: []ranch.Element{
				graphLanes(marker, graphRows[i], maxLanes, selected),
				ranch.Text{
					Style: clipped(indicatorStyle),
					Child: " " + commit.Hash,
				},
				ranch.Text{
					Style: clipped(subjectStyle),
					Child: " " + commit.Subject,
				},
			},
		}
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{panel(state.FocusCommits, focused, fmt.Sprintf("Commits · %d", len(items)), count, row, height, c.state.ScrollPos)},
	}
}
