package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	batchdomain "github.com/prastuvwxyz/compress/internal/batch/domain"
	imagedomain "github.com/prastuvwxyz/compress/internal/image/domain"
	"github.com/prastuvwxyz/compress/internal/kernel"
)

// ExitCode maps a report to the process exit code.
func ExitCode(r batchdomain.Report) int {
	if r.Failed() > 0 {
		return ExitFailed
	}
	return ExitOK
}

// Note explains an item in one line.
func Note(it batchdomain.Item) string {
	r := it.Result
	switch {
	case it.Err != nil:
		return "error: " + it.Err.Error()
	case !r.TargetMet && r.Cap.FromInput():
		return "not smaller than the input: already compressed below what these settings reach"
	case !r.TargetMet:
		return "target not met: stopped at the quality floors to keep the content readable"
	case r.Cap.FromInput():
		return "ok (kept below the input's size)"
	default:
		return "ok"
	}
}

// WriteReport prints the report as a table or as JSON.
func WriteReport(w io.Writer, s imagedomain.Settings, r batchdomain.Report, asJSON bool) error {
	if asJSON {
		return writeJSON(w, s, r)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "image settings: %s\n\n", settingsLine(s))
	var t strings.Builder
	fmt.Fprintln(&t, "FILE\tOUTPUT\tBEFORE\tAFTER\tSAVED\tDETAIL\tNOTE")
	for _, it := range r.Items {
		if it.Err != nil {
			fmt.Fprintf(&t, "%s\t%s\t\t\t\t\t%s\n", it.Input, it.Output, Note(it))
			continue
		}
		detail := ""
		if it.Result.Detail != nil {
			detail = it.Result.Detail.Summary()
		}
		fmt.Fprintf(&t, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", it.Input, it.Output,
			kb(it.Result.InputBytes), kb(len(it.Result.Data)), saved(it.Result.InputBytes, len(it.Result.Data)), detail, Note(it))
	}
	b.WriteString(columns(t.String()))
	fmt.Fprintf(&b, "\n%d ok, %d failed · %s → %s\n", r.Succeeded(), r.Failed(), kb(r.InputBytes()), kb(r.OutputBytes()))
	_, err := io.WriteString(w, b.String())
	return err
}

type jsonReport struct {
	Settings jsonSettings `json:"image_settings"`
	Items    []jsonItem   `json:"items"`
	Summary  jsonSummary  `json:"summary"`
}

type jsonSettings struct {
	Format      string `json:"format"`
	MaxLongEdge int    `json:"max_long_edge"`
	MinLongEdge int    `json:"min_long_edge"`
	Quality     int    `json:"quality"`
	MinQuality  int    `json:"min_quality"`
	TargetBytes int    `json:"target_bytes"`
	Grayscale   bool   `json:"grayscale"`
}

type jsonItem struct {
	Input        string        `json:"input"`
	Output       string        `json:"output"`
	Kind         kernel.Kind   `json:"kind"`
	OK           bool          `json:"ok"`
	Error        string        `json:"error,omitempty"`
	InputBytes   int           `json:"input_bytes,omitempty"`
	OutputBytes  int           `json:"output_bytes,omitempty"`
	CapBytes     int           `json:"cap_bytes,omitempty"`
	CapFromInput bool          `json:"cap_from_input,omitempty"`
	TargetMet    bool          `json:"target_met"`
	Detail       kernel.Detail `json:"detail,omitempty"`
	Note         string        `json:"note"`
}

type jsonSummary struct {
	OK          int `json:"ok"`
	Failed      int `json:"failed"`
	InputBytes  int `json:"input_bytes"`
	OutputBytes int `json:"output_bytes"`
}

func writeJSON(w io.Writer, s imagedomain.Settings, r batchdomain.Report) error {
	out := jsonReport{
		Settings: jsonSettings{string(s.Format()), s.MaxLongEdge(), s.MinLongEdge(), s.Quality(), s.MinQuality(), s.TargetBytes(), s.Grayscale()},
		Items:    make([]jsonItem, 0, len(r.Items)),
		Summary:  jsonSummary{r.Succeeded(), r.Failed(), r.InputBytes(), r.OutputBytes()},
	}
	for _, it := range r.Items {
		j := jsonItem{Input: it.Input, Output: it.Output, Kind: it.Kind, OK: it.OK(), Note: Note(it)}
		if it.Err != nil {
			j.Error = it.Err.Error()
		} else {
			j.InputBytes, j.OutputBytes = it.Result.InputBytes, len(it.Result.Data)
			j.CapBytes, j.CapFromInput = it.Result.Cap.Bytes(), it.Result.Cap.FromInput()
			j.TargetMet, j.Detail = it.Result.TargetMet, it.Result.Detail
		}
		out.Items = append(out.Items, j)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// WritePresets lists the image presets.
func WritePresets(w io.Writer) error {
	var t strings.Builder
	fmt.Fprintln(&t, "PRESET\tFORMAT\tMAX_LONG_EDGE\tMIN_LONG_EDGE\tQUALITY\tMIN_QUALITY\tTARGET")
	for _, n := range imagedomain.PresetNames() {
		s, err := imagedomain.Preset(n)
		if err != nil {
			return err
		}
		if n == imagedomain.DefaultPreset {
			n += " (default)"
		}
		fmt.Fprintf(&t, "%s\t%s\t%d px\t%d px\t%d\t%d\t%s\n", n, s.Format(), s.MaxLongEdge(), s.MinLongEdge(), s.Quality(), s.MinQuality(), target(s))
	}
	_, err := io.WriteString(w, columns(t.String()))
	return err
}

// WriteVersion prints the version line.
func WriteVersion(w io.Writer, version string) error {
	_, err := fmt.Fprintf(w, "compress %s\n", version)
	return err
}

// WriteError prints a fatal error.
func WriteError(w io.Writer, err error) {
	_, _ = fmt.Fprintf(w, "compress: %v\n", err) // nothing left to report to if this fails
}

func settingsLine(s imagedomain.Settings) string {
	return fmt.Sprintf("format=%s max_long_edge=%d min_long_edge=%d quality=%d min_quality=%d target=%s grayscale=%t",
		s.Format(), s.MaxLongEdge(), s.MinLongEdge(), s.Quality(), s.MinQuality(), target(s), s.Grayscale())
}

func target(s imagedomain.Settings) string {
	if s.TargetBytes() == 0 {
		return "none"
	}
	return kb(s.TargetBytes())
}

func kb(n int) string { return fmt.Sprintf("%.0f KB", float64(n)/kernel.BytesPerKB) }

func saved(in, out int) string {
	if in == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", 100-100*float64(out)/float64(in))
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
