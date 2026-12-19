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

const usageText = `usage: sit [-C dir] [--inline] [--fps n]

A lazygit-style terminal UI for reviewing, staging, and committing changes.

flags:
  -C dir    run in the repository containing dir (default ".")
  -inline   draw below the prompt instead of the default alternate screen
  -fps n    cap frame draws per second (default 60)
`

func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usageText) }
	dir := fs.String("C", ".", "run in the repository containing dir")
	inline := fs.Bool("inline", false, "draw below the prompt instead of the alternate screen")
	fps := fs.Int("fps", 60, "cap frame draws per second")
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

	if err := git.CheckAvailable(); err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	runner, err := git.Open(*dir)
	if err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	application, err := app.New(runner, filepath.Base(runner.Root()))
	if err != nil {
		fmt.Fprintln(stderr, "sit:", err)
		return 1
	}
	application.EnableAsync()

	mode := ranch.AltRenderer
	if *inline {
		mode = ranch.InlineRenderer
	}
	runtime, err := ranch.New(ranch.Options{
		ScreenMode:  mode,
		MaxFPS:      *fps,
		CtrlCExit:   true,
		Mouse:       true,
		Hover:       true,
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
