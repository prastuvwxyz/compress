// Package archtest enforces, as tests, two promises the README makes:
//
//  1. compress works offline: the binary links no networking and cannot start
//     other programs.
//  2. the hexagonal boundaries hold (domain → nothing outward, usecase → no
//     adapter, adapter → no usecase and no other adapter).
package archtest

import (
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/prastuvwxyz/compress"

type pkg struct {
	ImportPath string
	Imports    []string
	Deps       []string
	Standard   bool
}

func goList(t *testing.T, args ...string) []pkg {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list", "-json"}, args...)...) // #nosec G204 -- fixed arguments, test only
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	var pkgs []pkg
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs
}

// forbidden in the shipped binary: networking, running programs, loading code.
var forbidden = []string{"net", "net/http", "net/rpc", "net/smtp", "crypto/tls", "os/exec", "plugin"}

func TestBinaryIsOffline(t *testing.T) {
	t.Parallel()
	for _, p := range goList(t, "-deps", module+"/cmd/compress") {
		if slices.Contains(forbidden, p.ImportPath) {
			t.Errorf("the compress binary depends on %s; it must not open connections or run programs", p.ImportPath)
		}
	}
}

func TestHexagonalBoundaries(t *testing.T) {
	t.Parallel()
	pure := []string{"github.com/samber/lo", "golang.org/x/text", "golang.org/x/exp"} // pure libraries a domain may use
	for _, p := range goList(t, module+"/internal/...") {
		if strings.HasSuffix(p.ImportPath, "/archtest") {
			continue
		}
		layer := layerOf(p.ImportPath)
		for _, imp := range p.Imports {
			if !strings.Contains(imp, ".") { // standard library
				continue
			}
			if msg := violation(p.ImportPath, layer, imp, pure); msg != "" {
				t.Errorf("%s imports %s: %s", p.ImportPath, imp, msg)
			}
		}
	}
}

func layerOf(path string) string {
	rel := strings.TrimPrefix(path, module+"/internal/")
	switch {
	case rel == "kernel":
		return "kernel"
	case strings.HasPrefix(rel, "adapter/"), strings.Contains(rel, "/adapter/"):
		return "adapter"
	case strings.HasSuffix(rel, "/domain"):
		return "domain"
	case strings.HasSuffix(rel, "/port"):
		return "port"
	case strings.HasSuffix(rel, "/usecase"):
		return "usecase"
	}
	return "unknown"
}

func violation(from, layer, imp string, pure []string) string {
	internal := strings.HasPrefix(imp, module+"/internal/")
	isPure := slices.ContainsFunc(pure, func(p string) bool { return imp == p || strings.HasPrefix(imp, p+"/") })
	switch layer {
	case "unknown":
		return "package is in no known layer (kernel, domain, port, usecase, adapter)"
	case "kernel":
		return "the shared kernel imports only the standard library"
	case "domain":
		if isPure || (internal && slices.Contains([]string{"kernel", "domain"}, layerOf(imp))) {
			return ""
		}
		return "a domain imports only the standard library, the kernel, other domains and pure libraries"
	case "port":
		if internal && slices.Contains([]string{"kernel", "domain"}, layerOf(imp)) {
			return ""
		}
		return "a port imports only domains and the kernel"
	case "usecase":
		if internal && layerOf(imp) == "adapter" || internal && layerOf(imp) == "usecase" {
			return "a usecase never imports an adapter or another usecase"
		}
	case "adapter":
		if internal && layerOf(imp) == "usecase" {
			return "an adapter never imports a usecase (depend on its port)"
		}
		if internal && layerOf(imp) == "adapter" && !sameAdapter(from, imp) {
			return "an adapter never imports another adapter"
		}
	}
	return ""
}

func sameAdapter(a, b string) bool { return strings.HasPrefix(b, a) || strings.HasPrefix(a, b) }
