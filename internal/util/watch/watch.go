package watch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	debounce = 150 * time.Millisecond
	maxDirs  = 2048
)

type Watcher struct {
	fsw  *fsnotify.Watcher
	stop chan struct{}
	done chan struct{}
}

func New(root, gitDir string, onChange func()) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{fsw: fsw, stop: make(chan struct{}), done: make(chan struct{})}
	if err := addTree(fsw, gitDir); err != nil {
		fsw.Close()
		return nil, err
	}
	_ = addTree(fsw, root)
	go w.loop(onChange)
	return w, nil
}

func addTree(fsw *fsnotify.Watcher, root string) error {
	count := 0
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if path != root {
			switch d.Name() {
			case ".git", "node_modules", "vendor", ".cache":
				return filepath.SkipDir
			}
		}
		if count >= maxDirs {
			return filepath.SkipAll
		}
		count++
		_ = fsw.Add(path)
		return nil
	})
}

func ignoreEvent(name string) bool {
	return strings.HasSuffix(filepath.Base(name), ".lock")
}

func (w *Watcher) loop(onChange func()) {
	defer close(w.done)
	var timer *time.Timer
	var pending <-chan time.Time
	fire := func() {
		if timer == nil {
			timer = time.NewTimer(debounce)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)
		}
		pending = timer.C
	}
	for {
		select {
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if ignoreEvent(ev.Name) {
				continue
			}
			if ev.Has(fsnotify.Create) {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					_ = addTree(w.fsw, ev.Name)
				}
			}
			fire()
		case _, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
		case <-pending:
			pending = nil
			onChange()
		case <-w.stop:
			if timer != nil {
				timer.Stop()
			}
			return
		}
	}
}

func (w *Watcher) Close() error {
	close(w.stop)
	err := w.fsw.Close()
	<-w.done
	return err
}
