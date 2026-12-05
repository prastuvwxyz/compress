// Command compress compresses files locally with classic, deterministic
// algorithms. It opens no network connection and runs no AI model.
package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/prastuvwxyz/compress/internal/adapter/cli"
	"github.com/prastuvwxyz/compress/internal/adapter/config"
	"github.com/prastuvwxyz/compress/internal/adapter/fsstore"
	batchusecase "github.com/prastuvwxyz/compress/internal/batch/usecase"
	"github.com/prastuvwxyz/compress/internal/image/adapter/imagecodec"
	imagedomain "github.com/prastuvwxyz/compress/internal/image/domain"
	imageusecase "github.com/prastuvwxyz/compress/internal/image/usecase"
)

// version is set at release build time: -ldflags "-X main.version=v1.2.3".
var version = ""

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run wires the adapters and usecases; it holds no rules of its own.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	inv, err := cli.Parse(args, stderr)
	if err != nil {
		return cli.ExitUsage
	}
	switch inv.Command {
	case cli.CommandHelp:
		return cli.ExitOK
	case cli.CommandVersion:
		if cli.WriteVersion(stdout, buildVersion()) != nil {
			return cli.ExitFailed
		}
		return cli.ExitOK
	case cli.CommandPresets:
		if cli.WritePresets(stdout) != nil {
			return cli.ExitFailed
		}
		return cli.ExitOK
	}

	var fileLayer imagedomain.Layer
	if inv.ConfigPath != "" {
		if fileLayer, err = config.Load(inv.ConfigPath); err != nil {
			cli.WriteError(stderr, err)
			return cli.ExitUsage
		}
	}
	settings, err := imagedomain.Resolve(fileLayer, inv.ImageLayer)
	if err != nil {
		cli.WriteError(stderr, err)
		return cli.ExitUsage
	}

	images := imageusecase.NewCompressor(imagecodec.Codec{}, imagecodec.Transformer{}, settings)
	batch := batchusecase.NewBatch(fsstore.Store{}, images)
	report, err := batch.Run(ctx, inv.Request)
	if err != nil {
		cli.WriteError(stderr, err)
		if errors.Is(err, context.Canceled) {
			return cli.ExitFailed
		}
		return cli.ExitUsage
	}
	if cli.WriteReport(stdout, settings, report, inv.JSON) != nil {
		return cli.ExitFailed
	}
	return cli.ExitCode(report)
}

// buildVersion prefers the release stamp, then the module version that
// `go install …@vX.Y.Z` records, then the VCS revision.
func buildVersion() string {
	if version != "" {
		return version
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	for _, s := range bi.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 12 {
			return "dev-" + s.Value[:12]
		}
	}
	return "dev"
}
