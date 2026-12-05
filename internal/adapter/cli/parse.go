// Package cli is the command-line adapter: it turns arguments into a request
// and a settings layer, and a report into text or JSON. It decides nothing.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime"
	"strings"

	batchdomain "github.com/prastuvwxyz/compress/internal/batch/domain"
	imagedomain "github.com/prastuvwxyz/compress/internal/image/domain"
	"github.com/prastuvwxyz/compress/internal/kernel"
)

// Exit codes.
const (
	ExitOK     = 0 // every file written
	ExitFailed = 1 // at least one file failed
	ExitUsage  = 2 // bad arguments or settings; nothing was written
)

// ErrUsage marks invalid arguments; the message was already printed.
var ErrUsage = errors.New("usage")

// Command is what the invocation asks for.
type Command int

const (
	CommandRun Command = iota
	CommandPresets
	CommandVersion
	CommandHelp
)

// Invocation is a parsed command line.
type Invocation struct {
	Command    Command
	Request    batchdomain.Request
	ImageLayer imagedomain.Layer // settings typed on the command line
	ConfigPath string
	JSON       bool
}

const usageHead = `compress — local, deterministic file compression. No network, no AI.

Usage:
  compress [flags] <file|dir>...   compress files (directories are walked recursively)
  compress presets                 list the image presets
  compress version                 print the version
  compress help                    show this help

Output goes beside each input as NAME.min.EXT, or under --out mirroring the tree.

Flags:
`

// Parse reads args (without the program name). Help and errors go to stderr.
func Parse(args []string, stderr io.Writer) (Invocation, error) {
	if len(args) == 1 {
		switch args[0] {
		case "presets":
			return Invocation{Command: CommandPresets}, nil
		case "version", "--version", "-version":
			return Invocation{Command: CommandVersion}, nil
		case "help":
			args = []string{"-h"}
		}
	}

	fl := flag.NewFlagSet("compress", flag.ContinueOnError)
	fl.SetOutput(stderr)
	var inv Invocation
	fl.StringVar(&inv.Request.OutDir, "out", "", "output `directory`; the input tree is mirrored under it")
	fl.StringVar(&inv.Request.OutDir, "o", "", "shorthand for --out")
	fl.BoolVar(&inv.Request.Overwrite, "force", false, "replace existing output files (never through a symlink)")
	fl.IntVar(&inv.Request.Workers, "workers", runtime.NumCPU(), "files compressed in parallel")
	fl.BoolVar(&inv.JSON, "json", false, "print a machine-readable JSON report (for scripts and AI agents)")
	fl.StringVar(&inv.ConfigPath, "config", "", "TOML settings `file` (see compress.example.toml)")

	preset := fl.String("preset", "", "image preset: "+strings.Join(imagedomain.PresetNames(), " | ")+" (default "+imagedomain.DefaultPreset+")")
	format := fl.String("format", "", "image output format: jpeg | png")
	maxEdge := fl.Int("max-long-edge", 0, "image: longest side in `px`; downscale only")
	minEdge := fl.Int("min-long-edge", 0, "image: never shrink below this `px` to meet the target")
	quality := fl.Int("quality", 0, "image: JPEG quality to start from (1-100)")
	minQ := fl.Int("min-quality", 0, "image: lowest JPEG quality allowed to meet the target")
	targetKB := fl.Int("target-kb", 0, "image: size target in `KB` (1 KB = 1000 bytes); 0 = only never larger than the input")
	gray := fl.Bool("grayscale", false, "image: drop colour")

	fl.Usage = func() {
		_, _ = io.WriteString(stderr, usageHead)
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return Invocation{Command: CommandHelp}, nil
		}
		return Invocation{}, ErrUsage
	}
	if fl.NArg() == 0 {
		fl.Usage()
		return Invocation{}, ErrUsage
	}
	inv.Request.Inputs = fl.Args()

	// Only flags the user typed become overrides; the rest keep the layer below.
	set := map[string]bool{}
	fl.Visit(func(f *flag.Flag) { set[f.Name] = true })
	l := &inv.ImageLayer
	l.Preset = *preset
	if set["format"] {
		f, err := imagedomain.ParseFormat(*format)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return Invocation{}, ErrUsage
		}
		l.Overrides.Format = &f
	}
	if set["max-long-edge"] {
		l.Overrides.MaxLongEdge = maxEdge
	}
	if set["min-long-edge"] {
		l.Overrides.MinLongEdge = minEdge
	}
	if set["quality"] {
		l.Overrides.Quality = quality
	}
	if set["min-quality"] {
		l.Overrides.MinQuality = minQ
	}
	if set["target-kb"] {
		b := kernel.KBToBytes(*targetKB)
		l.Overrides.TargetBytes = &b
	}
	if set["grayscale"] {
		l.Overrides.Grayscale = gray
	}
	return inv, nil
}
