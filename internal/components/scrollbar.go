package components

import (
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

const scrollBarIdle = 800 * time.Millisecond

type scrollBar struct {
	visible state.Signal[bool]
	delay   time.Duration
	gen     atomic.Uint64
}

func newScrollBar() *scrollBar {
	sb := &scrollBar{delay: scrollBarIdle}
	sb.visible.Init(false)
	return sb
}

func (sb *scrollBar) bind(set *ranch.StateSet) { set.Use(&sb.visible) }

func (sb *scrollBar) touch() {
	sb.visible.Set(true)
	gen := sb.gen.Add(1)
	delay := sb.delay
	if delay <= 0 {
		delay = scrollBarIdle
	}
	time.AfterFunc(delay, func() {
		if sb.gen.Load() == gen {
			sb.visible.Set(false)
		}
	})
}
