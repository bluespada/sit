package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/app"
	"github.com/bluespada/sit/internal/util/git"
)

const usageText = `usage: sit [-C dir] [--inline] [--fps n] [--debug-pprof]

A terminal UI for reviewing, staging, and committing changes.

flags:
  -C dir         run in the repository containing dir (default ".")
  -inline        draw below the prompt instead of the default alternate screen
  -fps n         cap frame draws per second (default 60)
  -debug-pprof   serve Go pprof over HTTP on 127.0.0.1:6060
`

func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usageText) }
	dir := fs.String("C", ".", "run in the repository containing dir")
	inline := fs.Bool("inline", false, "draw below the prompt instead of the alternate screen")
	fps := fs.Int("fps", 60, "cap frame draws per second")
	debugPprof := fs.Bool("debug-pprof", false, "serve Go pprof over HTTP on 127.0.0.1:6060")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "sit: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if *debugPprof {
		stop, err := servePprof(pprofAddr, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "sit: pprof:", err)
			return 1
		}
		defer stop()
		fmt.Fprintln(stderr, "sit: pprof listening on http://"+pprofAddr)
	}

	if err := git.CheckAvailable(); err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	runner, err := git.Open(*dir)
	if err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	application, err := app.NewAsync(runner, filepath.Base(runner.Root()))
	if err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	application.EnableAsync()
	application.Start()

	mode := ranch.AltRenderer
	if *inline {
		mode = ranch.InlineRenderer
	}
	runtime, err := ranch.New(ranch.Options{
		ScreenMode:  mode,
		MaxFPS:      *fps,
		ClearOnExit: true,
	})
	if err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	defer runtime.Close()

	if err := runtime.Render(application); err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	return 0
}
