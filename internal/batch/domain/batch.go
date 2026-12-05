// Package domain holds the batch rules and values: a run's request, its jobs,
// its report, and the errors a run can end a file with.
package domain

import (
	"errors"

	"github.com/samber/lo"

	"github.com/prastuvwxyz/compress/internal/kernel"
)

var (
	// ErrNoInputs: nothing to compress was found.
	ErrNoInputs = errors.New("no supported files found")
	// ErrOutputIsInput: the output path would replace its own input.
	ErrOutputIsInput = errors.New("output would overwrite its input")
	// ErrDuplicateOutput: two inputs map to the same output path.
	ErrDuplicateOutput = errors.New("two inputs map to the same output")
	// ErrOutputExists: the output exists and overwriting was not requested.
	ErrOutputExists = errors.New("output exists (use --force to replace it)")
	// ErrUnsafeOutput: the output path is a symlink or not a regular file.
	ErrUnsafeOutput = errors.New("output path is a symlink or not a regular file")
	// ErrUnsupportedKind: the file's content is not a kind any compressor handles.
	ErrUnsupportedKind = errors.New("unsupported file type")
	// ErrCompressorPanic: compressing this file panicked (a bug, possibly in a
	// third-party decoder, triggered by this file). Only this file fails.
	ErrCompressorPanic = errors.New("compressor crashed on this file")
)

// Request is one run.
type Request struct {
	Inputs    []string // files and directories (expanded recursively)
	OutDir    string   // "" = beside each input as NAME.min.EXT
	Overwrite bool
	Workers   int // files compressed in parallel; < 1 means 1
}

// Job is one file to compress.
type Job struct {
	Input  string
	Output string
	Kind   kernel.Kind
}

// Item is the outcome of one job.
type Item struct {
	Job
	Result kernel.Result
	Err    error
}

// OK reports whether the file was compressed and written.
func (i Item) OK() bool { return i.Err == nil }

// Report is the outcome of a run, in job order.
type Report struct {
	Items []Item
}

// Succeeded is the number of files written.
func (r Report) Succeeded() int { return lo.CountBy(r.Items, Item.OK) }

// Failed is the number of files not written.
func (r Report) Failed() int { return len(r.Items) - r.Succeeded() }

// InputBytes is the total size of the inputs that were written.
func (r Report) InputBytes() int {
	return lo.SumBy(lo.Filter(r.Items, func(i Item, _ int) bool { return i.OK() }), func(i Item) int { return i.Result.InputBytes })
}

// OutputBytes is the total size of the outputs written.
func (r Report) OutputBytes() int {
	return lo.SumBy(lo.Filter(r.Items, func(i Item, _ int) bool { return i.OK() }), func(i Item) int { return len(i.Result.Data) })
}
