package components

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/ranch"
)

const conflictContent = "keep\n" +
	"<<<<<<< HEAD\n" +
	"ours one\n" +
	"=======\n" +
	"theirs one\n" +
	">>>>>>> feature\n" +
	"middle\n" +
	"<<<<<<< HEAD\n" +
	"ours two\n" +
	"=======\n" +
	"theirs two\n" +
	">>>>>>> feature\n"

func TestParseConflictBlocksShouldCollectBothSides(t *testing.T) {
	blocks, err := ParseConflictBlocks(conflictContent)

	if err != nil {
		t.Fatalf("ParseConflictBlocks: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(blocks))
	}
	if strings.Join(blocks[0].Ours, ",") != "ours one" || strings.Join(blocks[0].Theirs, ",") != "theirs one" {
		t.Fatalf("first block = %+v", blocks[0])
	}
	if strings.Join(blocks[1].Ours, ",") != "ours two" || strings.Join(blocks[1].Theirs, ",") != "theirs two" {
		t.Fatalf("second block = %+v", blocks[1])
	}
}

func TestParseConflictBlocksShouldRejectUnterminatedBlock(t *testing.T) {
	_, err := ParseConflictBlocks("<<<<<<< HEAD\nours\n")

	if !errors.Is(err, ErrConflictFormat) {
		t.Fatalf("err = %v, want ErrConflictFormat", err)
	}
}

func TestResolveSelectionsShouldPickPerBlock(t *testing.T) {
	got, err := ResolveSelections(conflictContent, []byte{'t', 'o'})

	if err != nil {
		t.Fatalf("ResolveSelections: %v", err)
	}
	want := "keep\n" +
		"theirs one\n" +
		"middle\n" +
		"ours two\n"
	if got != want {
		t.Fatalf("resolved =\n%q\nwant:\n%q", got, want)
	}
}

func TestResolveSelectionsShouldRejectWrongChoiceCount(t *testing.T) {
	_, err := ResolveSelections(conflictContent, []byte{'o'})

	if !errors.Is(err, ErrConflictFormat) {
		t.Fatalf("err = %v, want ErrConflictFormat", err)
	}
}

func TestResolveSelectionsShouldRejectUnknownChoice(t *testing.T) {
	_, err := ResolveSelections(conflictContent, []byte{'x', 'o'})

	if !errors.Is(err, ErrConflictFormat) {
		t.Fatalf("err = %v, want ErrConflictFormat", err)
	}
}

func TestResolverRenderShouldShowCurrentBlockSides(t *testing.T) {
	blocks, err := ParseConflictBlocks(conflictContent)
	if err != nil {
		t.Fatalf("ParseConflictBlocks: %v", err)
	}
	resolver := NewResolver("a.go", blocks)

	got := rendered(resolver.Render())

	for _, want := range []string{"ours one", "theirs one", "o ours"} {
		if !strings.Contains(got, want) {
			t.Fatalf("resolver missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "ours two") {
		t.Fatalf("resolver should only show the current block:\n%s", got)
	}
}

func TestResolverOnKeyShouldAdvanceBlocks(t *testing.T) {
	blocks, err := ParseConflictBlocks(conflictContent)
	if err != nil {
		t.Fatalf("ParseConflictBlocks: %v", err)
	}
	resolver := NewResolver("a.go", blocks)

	resolver.OnKey(ranch.Key{Code: 'o'})

	if got := resolver.Index.Get(); got != 1 {
		t.Fatalf("index = %d, want 1", got)
	}
	if got := string(resolver.Choices.Get()); got != "o" {
		t.Fatalf("choices = %q, want o", got)
	}
}
