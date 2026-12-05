// Command idcompress compresses ID card photos (KTP, SIM, passport) with classic,
// deterministic image processing: EXIF-aware rotation, Catmull-Rom downscaling and a
// JPEG quality search under a size cap. No AI, no upscaling, metadata (GPS etc.) dropped.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"

	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"

	"github.com/prastuvwxyz/idcompress/internal/adapter/config"
	"github.com/prastuvwxyz/idcompress/internal/adapter/imagecodec"
	"github.com/prastuvwxyz/idcompress/internal/domain"
	"github.com/prastuvwxyz/idcompress/internal/usecase"
)

var inputExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".bmp": true, ".tif": true, ".tiff": true}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

type job struct{ in, out string }

type outcome struct {
	job
	res usecase.Result
	err error
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("idcompress", flag.ContinueOnError)
	fl.SetOutput(stderr)
	var (
		presetName = fl.String("preset", domain.DefaultPreset, "preset: "+strings.Join(domain.PresetNames(), " | "))
		cfgPath    = fl.String("config", "", "TOML settings file (see config.example.toml)")
		outDir     = fl.String("o", "", "output directory (default: beside the input, as NAME.min.jpg)")
		workers    = fl.Int("workers", runtime.NumCPU(), "files compressed in parallel")
		force      = fl.Bool("force", false, "overwrite existing output files")
		listOnly   = fl.Bool("presets", false, "print the presets and exit")

		format   = fl.String("format", "", "jpeg | png")
		maxEdge  = fl.Int("max-long-edge", 0, "longest side in px; downscale only")
		minEdge  = fl.Int("min-long-edge", 0, "never shrink below this px to meet the size cap")
		quality  = fl.Int("quality", 0, "JPEG quality to start from (1-100)")
		minQ     = fl.Int("min-quality", 0, "lowest JPEG quality allowed to meet the size cap")
		targetKB = fl.Int("target-kb", 0, "size cap in KB (1 KB = 1000 bytes, as Finder counts); 0 = no cap")
		gray     = fl.Bool("grayscale", false, "drop colour")
	)
	fl.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "usage: idcompress [flags] <file|dir>...\n\n")
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *listOnly {
		if err := printPresets(stdout); err != nil {
			return 1
		}
		return 0
	}
	if fl.NArg() == 0 {
		fl.Usage()
		return 2
	}

	// Layering: preset ← config file ← flags the user actually typed.
	set := map[string]bool{}
	fl.Visit(func(f *flag.Flag) { set[f.Name] = true })
	var fileO domain.Overrides
	if *cfgPath != "" {
		p, o, err := config.Load(*cfgPath)
		if err != nil {
			return fail(stderr, err)
		}
		fileO = o
		if p != "" && !set["preset"] {
			*presetName = p
		}
	}
	var flagO domain.Overrides
	if set["format"] {
		f, err := domain.ParseFormat(*format)
		if err != nil {
			return fail(stderr, err)
		}
		flagO.Format = &f
	}
	if set["max-long-edge"] {
		flagO.MaxLongEdge = maxEdge
	}
	if set["min-long-edge"] {
		flagO.MinLongEdge = minEdge
	}
	if set["quality"] {
		flagO.Quality = quality
	}
	if set["min-quality"] {
		flagO.MinQuality = minQ
	}
	if set["target-kb"] {
		b := domain.KBToBytes(*targetKB)
		flagO.TargetBytes = &b
	}
	if set["grayscale"] {
		flagO.Grayscale = gray
	}
	base, err := domain.Preset(*presetName)
	if err != nil {
		return fail(stderr, err)
	}
	settings, err := base.With(fileO.Merge(flagO))
	if err != nil {
		return fail(stderr, err)
	}

	jobs, err := collectJobs(fl.Args(), *outDir, settings.Format())
	if err != nil {
		return fail(stderr, err)
	}
	if len(jobs) == 0 {
		return fail(stderr, errors.New("no images found (accepted: jpg jpeg png webp bmp tif tiff)"))
	}

	comp := usecase.NewCompressor(imagecodec.Codec{}, imagecodec.Transformer{})
	outcomes := make([]outcome, len(jobs))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(max(1, *workers))
	for i, j := range jobs {
		g.Go(func() error {
			outcomes[i] = processOne(gctx, comp, settings, j, *force)
			return nil // per-file errors are reported, not fatal to the batch
		})
	}
	_ = g.Wait()

	if err := report(stdout, settings, outcomes); err != nil {
		return 1
	}
	if lo.SomeBy(outcomes, func(o outcome) bool { return o.err != nil }) {
		return 1
	}
	return 0
}

func processOne(ctx context.Context, comp *usecase.Compressor, s domain.Settings, j job, force bool) outcome {
	o := outcome{job: j}
	if o.err = checkTarget(j.out, force); o.err != nil { // early, so no work is wasted
		return o
	}
	src, err := os.ReadFile(j.in)
	if err != nil {
		o.err = err
		return o
	}
	o.res, o.err = comp.Compress(ctx, src, s)
	if o.err != nil {
		return o
	}
	o.err = writeOutput(j.out, o.res.Data, force)
	return o
}

// checkTarget refuses an output path that is a symlink (it could point anywhere)
// or a directory, and an existing file unless force is set.
func checkTarget(path string, force bool) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%s is a symlink; refusing to write through it", path)
	case !fi.Mode().IsRegular():
		return fmt.Errorf("%s is not a regular file", path)
	case !force:
		return fmt.Errorf("%s exists (use -force)", path)
	}
	return nil
}

// writeOutput writes to a fresh temp file beside path (0600: ID card images are
// personal data), then moves it into place. Without force it hard-links, which
// fails if anything appeared at path meanwhile; with force it renames, which
// replaces a directory entry and never follows a symlink.
func writeOutput(path string, data []byte, force bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := checkTarget(path, force); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".idcompress-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }() // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if force {
		return os.Rename(tmpName, path)
	}
	if err := os.Link(tmpName, path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s exists (use -force)", path)
		}
		return err
	}
	return nil
}

// collectJobs expands files and directories (recursively) into input→output pairs.
func collectJobs(args []string, outDir string, f domain.Format) ([]job, error) {
	var jobs []job
	for _, a := range args {
		info, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			jobs = append(jobs, job{in: a, out: outPath(a, filepath.Dir(a), outDir, f)})
			continue
		}
		var files []string
		// Plain walk: the callback must be able to return an error.
		err = filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		images := lo.Filter(files, func(p string, _ int) bool {
			return inputExts[strings.ToLower(filepath.Ext(p))] && !strings.Contains(filepath.Base(p), ".min.")
		})
		jobs = append(jobs, lo.Map(images, func(p string, _ int) job {
			return job{in: p, out: outPath(p, a, outDir, f)}
		})...)
	}
	for _, j := range jobs {
		if sameFile(j.in, j.out) {
			return nil, fmt.Errorf("output %s would overwrite its input", j.out)
		}
	}
	return jobs, nil
}

// outPath: with -o, mirror the path under root into outDir; without, write NAME.min.EXT beside the input.
func outPath(in, root, outDir string, f domain.Format) string {
	stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	if outDir == "" {
		return filepath.Join(filepath.Dir(in), stem+".min"+f.Ext())
	}
	rel, err := filepath.Rel(root, filepath.Dir(in))
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = "."
	}
	return filepath.Join(outDir, rel, stem+f.Ext())
}

// sameFile reports whether writing b would replace a, following symlinks and hard links.
func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	if bi, err := os.Stat(b); err == nil {
		return os.SameFile(ai, bi)
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rd, err2 := filepath.EvalSymlinks(filepath.Dir(b))
	if err1 != nil || err2 != nil {
		ab, _ := filepath.Abs(b)
		aa, _ := filepath.Abs(a)
		return aa == ab
	}
	return ra == filepath.Join(rd, filepath.Base(b))
}

func report(out io.Writer, s domain.Settings, outs []outcome) error {
	var w strings.Builder
	target := "none"
	if s.TargetBytes() > 0 {
		target = kb(s.TargetBytes())
	}
	fmt.Fprintf(&w, "settings: format=%s max_long_edge=%d min_long_edge=%d quality=%d min_quality=%d target=%s grayscale=%t\n\n",
		s.Format(), s.MaxLongEdge(), s.MinLongEdge(), s.Quality(), s.MinQuality(), target, s.Grayscale())
	var tw strings.Builder
	fmt.Fprintln(&tw, "FILE\tBEFORE\tAFTER\tSAVED\tSIZE\tQ\tNOTE")
	for _, o := range outs {
		if o.err != nil {
			fmt.Fprintf(&tw, "%s\t\t\t\t\t\tERROR: %v\n", o.in, o.err)
			continue
		}
		r := o.res
		note := "ok"
		switch {
		case !r.TargetMet && r.CapIsInput:
			note = "NOT smaller than input: already compressed below what these settings reach (try -preset small or lower -min-quality / -min-long-edge)"
		case !r.TargetMet:
			note = "target not met (stopped at min_quality/min_long_edge to keep text readable)"
		case r.CapIsInput && r.Width == r.OriginalWidth && r.Height == r.OriginalHeight:
			note = "ok (quality lowered to stay smaller than the input)"
		}
		saved := 100 - 100*float64(len(r.Data))/float64(r.InputBytes)
		fmt.Fprintf(&tw, "%s → %s\t%s\t%s\t%.0f%%\t%dx%d → %dx%d\t%d\t%s\n",
			o.in, o.out, kb(r.InputBytes), kb(len(r.Data)), saved,
			r.OriginalWidth, r.OriginalHeight, r.Width, r.Height, r.Quality, note)
	}
	w.WriteString(columns(tw.String()))
	done := lo.Filter(outs, func(o outcome, _ int) bool { return o.err == nil })
	before := lo.SumBy(done, func(o outcome) int { return o.res.InputBytes })
	after := lo.SumBy(done, func(o outcome) int { return len(o.res.Data) })
	fmt.Fprintf(&w, "\n%d ok, %d failed · %s → %s\n", len(done), len(outs)-len(done), kb(before), kb(after))
	_, err := io.WriteString(out, w.String())
	return err
}

func kb(n int) string { return fmt.Sprintf("%.0f KB", float64(n)/domain.BytesPerKB) }

func printPresets(out io.Writer) error {
	var tw strings.Builder
	fmt.Fprintln(&tw, "PRESET\tFORMAT\tMAX_LONG_EDGE\tMIN_LONG_EDGE\tQUALITY\tMIN_QUALITY\tTARGET")
	for _, n := range domain.PresetNames() {
		s, err := domain.Preset(n)
		if err != nil {
			continue
		}
		t := "none"
		if s.TargetBytes() > 0 {
			t = kb(s.TargetBytes())
		}
		def := ""
		if n == domain.DefaultPreset {
			def = " (default)"
		}
		fmt.Fprintf(&tw, "%s%s\t%s\t%d\t%d\t%d\t%d\t%s\n", n, def, s.Format(), s.MaxLongEdge(), s.MinLongEdge(), s.Quality(), s.MinQuality(), t)
	}
	_, err := io.WriteString(out, columns(tw.String()))
	return err
}

func fail(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintln(stderr, err) // nothing left to report to if stderr fails
	return 2
}

// columns aligns tab-separated rows; on a formatting error it returns them unaligned.
func columns(rows string) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	if _, err := io.WriteString(tw, rows); err != nil {
		return rows
	}
	if err := tw.Flush(); err != nil {
		return rows
	}
	return b.String()
}
