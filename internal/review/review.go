package review

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrFormat = errors.New("review: malformed review.sit")

type Severity string

const (
	Blocker Severity = "blocker"
	Major   Severity = "major"
	Minor   Severity = "minor"
	Nit     Severity = "nit"
)

var severities = []Severity{Blocker, Major, Minor, Nit}

type Status string

const (
	Open     Status = "open"
	Resolved Status = "resolved"
	Wontfix  Status = "wontfix"
)

type Comment struct {
	ID       int
	Parent   int
	Path     string
	Side     byte
	Line     int
	Col      int
	End      int
	Severity Severity
	Status   Status
	Body     string
}

type Review struct {
	Repo     string
	Head     string
	Verdict  string
	Comments []Comment
}

type Summary struct {
	Total      int
	BySeverity map[Severity]int
	ByStatus   map[Status]int
}

const magic = "sit-review\t1"

var headerCols = []string{"id", "parent", "path", "side", "line", "col", "end", "sev", "status", "body"}

func Parse(data string) (*Review, error) {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != magic {
		return nil, ErrFormat
	}
	r := &Review{}
	i := 1
	for ; i < len(lines); i++ {
		if lines[i] == "" {
			i++
			break
		}
		key, value, ok := strings.Cut(lines[i], "\t")
		if !ok {
			return nil, ErrFormat
		}
		switch key {
		case "repo":
			r.Repo = value
		case "head":
			r.Head = value
		case "verdict":
			r.Verdict = value
		}
	}
	if i >= len(lines) || lines[i] != strings.Join(headerCols, "\t") {
		return nil, ErrFormat
	}
	i++
	for ; i < len(lines); i++ {
		if lines[i] == "" {
			continue
		}
		c, err := parseRow(lines[i])
		if err != nil {
			return nil, err
		}
		r.Comments = append(r.Comments, c)
	}
	return r, nil
}

func parseRow(line string) (Comment, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != len(headerCols) {
		return Comment{}, ErrFormat
	}
	c := Comment{Path: fields[2], Body: unescapeBody(fields[9])}
	var err error
	if c.ID, err = strconv.Atoi(fields[0]); err != nil {
		return Comment{}, ErrFormat
	}
	if fields[1] != "" {
		if c.Parent, err = strconv.Atoi(fields[1]); err != nil {
			return Comment{}, ErrFormat
		}
	}
	if len(fields[3]) != 1 || (fields[3][0] != 'R' && fields[3][0] != 'L') {
		return Comment{}, ErrFormat
	}
	c.Side = fields[3][0]
	if c.Line, err = strconv.Atoi(fields[4]); err != nil {
		return Comment{}, ErrFormat
	}
	if fields[5] != "" {
		if c.Col, err = strconv.Atoi(fields[5]); err != nil {
			return Comment{}, ErrFormat
		}
	}
	if fields[6] != "" {
		if c.End, err = strconv.Atoi(fields[6]); err != nil {
			return Comment{}, ErrFormat
		}
	}
	c.Severity = Severity(fields[7])
	if !validSeverity(c.Severity) {
		return Comment{}, ErrFormat
	}
	c.Status = Status(fields[8])
	if !validStatus(c.Status) {
		return Comment{}, ErrFormat
	}
	return c, nil
}

func validSeverity(s Severity) bool {
	for _, candidate := range severities {
		if candidate == s {
			return true
		}
	}
	return false
}

func validStatus(s Status) bool {
	return s == Open || s == Resolved || s == Wontfix
}

func (r *Review) Write() string {
	var b strings.Builder
	b.WriteString(magic)
	b.WriteByte('\n')
	if r.Repo != "" {
		fmt.Fprintf(&b, "repo\t%s\n", r.Repo)
	}
	if r.Head != "" {
		fmt.Fprintf(&b, "head\t%s\n", r.Head)
	}
	if r.Verdict != "" {
		fmt.Fprintf(&b, "verdict\t%s\n", r.Verdict)
	}
	b.WriteByte('\n')
	b.WriteString(strings.Join(headerCols, "\t"))
	b.WriteByte('\n')
	for _, c := range r.Comments {
		parent := ""
		if c.Parent > 0 {
			parent = strconv.Itoa(c.Parent)
		}
		col := ""
		if c.Col > 0 {
			col = strconv.Itoa(c.Col)
		}
		end := ""
		if c.End > c.Line {
			end = strconv.Itoa(c.End)
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\t%c\t%d\t%s\t%s\t%s\t%s\t%s\n",
			c.ID, parent, c.Path, c.Side, c.Line, col, end, c.Severity, c.Status, escapeBody(c.Body))
	}
	return b.String()
}

func escapeBody(body string) string {
	body = strings.ReplaceAll(body, `\`, `\\`)
	body = strings.ReplaceAll(body, "\n", `\n`)
	body = strings.ReplaceAll(body, "\t", `\t`)
	return body
}

func unescapeBody(body string) string {
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' || i+1 >= len(body) {
			b.WriteByte(body[i])
			continue
		}
		i++
		switch body[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case ']':
			b.WriteByte(']')
		case '}':
			b.WriteByte('}')
		default:
			b.WriteByte(body[i])
		}
	}
	return b.String()
}

func (r *Review) NextID() int {
	maxID := 0
	for _, c := range r.Comments {
		if c.ID > maxID {
			maxID = c.ID
		}
	}
	return maxID + 1
}

func (r *Review) Add(c Comment) Comment {
	c.ID = r.NextID()
	if c.Severity == "" {
		c.Severity = Minor
	}
	if c.Status == "" {
		c.Status = Open
	}
	r.Comments = append(r.Comments, c)
	return c
}

func (r *Review) OpenBlockers() []Comment {
	var out []Comment
	for _, c := range r.Comments {
		if c.Severity == Blocker && c.Status == Open {
			out = append(out, c)
		}
	}
	return out
}

func (r *Review) BlockersFor(path string) []Comment {
	var out []Comment
	for _, c := range r.Comments {
		if c.Path == path && c.Severity == Blocker && c.Status == Open {
			out = append(out, c)
		}
	}
	return out
}

func (r *Review) Summary() Summary {
	s := Summary{Total: len(r.Comments), BySeverity: map[Severity]int{}, ByStatus: map[Status]int{}}
	for _, c := range r.Comments {
		s.BySeverity[c.Severity]++
		s.ByStatus[c.Status]++
	}
	return s
}

func NextSeverity(s Severity) Severity {
	for i, candidate := range severities {
		if candidate == s {
			return severities[(i+1)%len(severities)]
		}
	}
	return Minor
}

func NextStatus(s Status) Status {
	switch s {
	case Open:
		return Resolved
	case Resolved:
		return Wontfix
	default:
		return Open
	}
}

var verdicts = []string{"", "comment", "approve", "request-changes"}

func NextVerdict(v string) string {
	for i, candidate := range verdicts {
		if candidate == v {
			return verdicts[(i+1)%len(verdicts)]
		}
	}
	return "comment"
}

func Bracket(c Comment) string {
	loc := fmt.Sprintf("%s:%d", c.Path, c.Line)
	if c.Col > 0 {
		loc += fmt.Sprintf(":%d", c.Col)
	}
	if c.End > c.Line {
		loc += fmt.Sprintf("-%d", c.End)
		if c.Col > 0 {
			loc += fmt.Sprintf(":%d", c.Col)
		}
	}
	index := fmt.Sprintf("#%d", c.ID)
	if c.Parent > 0 {
		index += fmt.Sprintf(" -> %d", c.Parent)
	}
	return fmt.Sprintf("[%s %s %c] review{%s;%s;%s}", index, loc, c.Side, c.Severity, c.Status, escapeBracket(c.Body))
}

func escapeBracket(body string) string {
	body = escapeBody(body)
	body = strings.ReplaceAll(body, "]", `\]`)
	body = strings.ReplaceAll(body, "}", `\}`)
	return body
}

func (r *Review) Bracket() string {
	lines := make([]string, 0, len(r.Comments))
	for _, c := range r.Comments {
		lines = append(lines, Bracket(c))
	}
	return strings.Join(lines, "\n")
}
