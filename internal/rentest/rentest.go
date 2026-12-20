package rentest

import (
	"testing"
	"time"

	"github.com/bluespada/ranch"
	ranchtest "github.com/bluespada/ranch/pkg/rentest"
)

type Point = ranchtest.Point

type Size = ranchtest.Size

type Handle struct {
	*ranchtest.Handle
}

func Render(tb testing.TB, app any, size Size) *Handle {
	tb.Helper()
	return &Handle{Handle: ranchtest.Render(tb, app, size)}
}

func (h *Handle) Key(key ranch.KeyCode) {
	h.Handle.Key(key)
	h.Handle.Tick(time.Millisecond)
	h.Handle.Tick(time.Millisecond)
}

func (h *Handle) Type(text string) {
	h.Handle.Type(text)
	h.Handle.Tick(time.Millisecond)
}
