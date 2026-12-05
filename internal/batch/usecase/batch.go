// Package usecase runs a batch: it decides which files are compressed, where
// each output goes, and whether a file may be written.
package usecase

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"

	"github.com/prastuvwxyz/compress/internal/batch/domain"
	"github.com/prastuvwxyz/compress/internal/batch/port"
	"github.com/prastuvwxyz/compress/internal/kernel"
)

// headBytes is enough for every signature kernel.DetectKind checks.
const headBytes = 16

// Batch implements port.Runner.
type Batch struct {
	store       port.Store
	compressors map[kernel.Kind]port.Compressor
}

var _ port.Runner = (*Batch)(nil)

// NewBatch wires a Batch with one compressor per media kind.
func NewBatch(store port.Store, compressors ...port.Compressor) *Batch {
	return &Batch{store: store, compressors: lo.KeyBy(compressors, port.Compressor.Kind)}
}

// Run plans the jobs, then compresses them in parallel. The error is for a
// request that cannot run at all (no inputs, an output replacing its input);
// a failure of one file is recorded in its Item and the others go on.
func (b *Batch) Run(ctx context.Context, req domain.Request) (domain.Report, error) {
	jobs, err := b.plan(req)
	if err != nil {
		return domain.Report{}, err
	}
	items := make([]domain.Item, len(jobs))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(max(1, req.Workers))
	for i, j := range jobs {
		g.Go(func() error {
			items[i] = b.runOne(gctx, j, req.Overwrite)
			return nil // per-file errors are reported, not fatal to the batch
		})
	}
	_ = g.Wait() // every goroutine returns nil
	return domain.Report{Items: items}, nil
}

// runOne compresses one file. A panic anywhere in it (decoder, resampler, a
// future media kind) becomes ErrCompressorPanic for this file: a hostile input
// must not stop the other files running in parallel.
func (b *Batch) runOne(ctx context.Context, j domain.Job, overwrite bool) (item domain.Item) {
	item = domain.Item{Job: j}
	defer func() {
		if r := recover(); r != nil {
			item = domain.Item{Job: j, Err: fmt.Errorf("%w: %v", domain.ErrCompressorPanic, r)}
		}
	}()
	// Checked before the work so a refused file costs nothing; Write checks again atomically.
	if item.Err = b.store.CheckWritable(j.Output, overwrite); item.Err != nil {
		return item
	}
	src, err := b.store.Read(j.Input)
	if err != nil {
		item.Err = err
		return item
	}
	if k, ok := kernel.DetectKind(src); !ok || k != j.Kind {
		item.Err = domain.ErrUnsupportedKind // content changed since planning
		return item
	}
	if item.Result, item.Err = b.compressors[j.Kind].Compress(ctx, src); item.Err != nil {
		return item
	}
	item.Err = b.store.Write(j.Output, item.Result.Data, overwrite)
	return item
}

// source is a file to consider and the root its output path is mirrored from.
type source struct{ path, root string }

// plan expands the inputs and names every output.
func (b *Batch) plan(req domain.Request) ([]domain.Job, error) {
	var sources []source
	// Plain loop: each step can fail.
	for _, in := range req.Inputs {
		dir, err := b.store.IsDir(in)
		if err != nil {
			return nil, err
		}
		if !dir {
			sources = append(sources, source{path: in, root: filepath.Dir(in)})
			continue
		}
		files, err := b.store.List(in)
		if err != nil {
			return nil, err
		}
		// In a directory only known extensions are considered, and earlier outputs are skipped.
		wanted := lo.Filter(files, func(p string, _ int) bool {
			k, ok := kernel.KindByExtension(filepath.Ext(p))
			return ok && b.compressors[k] != nil && !kernel.IsOutputName(p)
		})
		sources = append(sources, lo.Map(wanted, func(p string, _ int) source { return source{path: p, root: in} })...)
	}

	jobs := make([]domain.Job, 0, len(sources))
	// Plain loop: each step can fail.
	for _, s := range sources {
		head, err := b.store.Head(s.path, headBytes)
		if err != nil {
			return nil, err
		}
		k, ok := kernel.DetectKind(head)
		c := b.compressors[k]
		if !ok || c == nil {
			return nil, fmt.Errorf("%s: %w", s.path, domain.ErrUnsupportedKind)
		}
		out := kernel.OutputPath(s.path, s.root, req.OutDir, c.Ext())
		if b.store.SameFile(s.path, out) {
			return nil, fmt.Errorf("%s: %w", out, domain.ErrOutputIsInput)
		}
		jobs = append(jobs, domain.Job{Input: s.path, Output: out, Kind: k})
	}
	if len(jobs) == 0 {
		return nil, domain.ErrNoInputs
	}
	if dups := lo.FindDuplicatesBy(jobs, func(j domain.Job) string { return filepath.Clean(j.Output) }); len(dups) > 0 {
		return nil, fmt.Errorf("%s: %w", dups[0].Output, domain.ErrDuplicateOutput)
	}
	return jobs, nil
}
