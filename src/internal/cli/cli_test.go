package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AcaiHi/capturing-journeys/internal/manifest"
)

func TestCLIEndToEndSubcommands(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := Run([]string{"--version"}, "v2.0.0", &out, &errOut); code != 0 || !strings.Contains(out.String(), "journey-ctl v2.0.0") {
		t.Fatalf("version failed: code=%d out=%q", code, out.String())
	}
	if code := Run([]string{"--help"}, "v2.0.0", &out, &errOut); code != 0 {
		t.Fatalf("help failed: code=%d", code)
	}
	if code := Run(nil, "v2.0.0", &out, &errOut); code != 2 {
		t.Fatalf("empty args should return 2, got %d", code)
	}
	if code := Run([]string{"unknown-cmd"}, "v2.0.0", &out, &errOut); code != 2 {
		t.Fatalf("unknown cmd should return 2, got %d", code)
	}

	// Build a minimal workspace and run sync -> validate -> record -> check -> backup -> compare -> annotate -> inventory -> dups.
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	payload := filepath.Join(repoRoot, "payload", "skill")
	ws := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, "package.json"), []byte(`{"name":"demo-app","devDependencies":{"vite":"^6","@playwright/test":"^1.52"}}`), 0o644)
	_ = os.MkdirAll(filepath.Join(ws, "src/pages"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "src/pages/Home.tsx"), []byte("export const Home = () => 1;\n"), 0o644)

	runOK := func(args ...string) string {
		t.Helper()
		out.Reset()
		errOut.Reset()
		if code := Run(args, "v2.0.0", &out, &errOut); code != 0 {
			t.Fatalf("cmd %v failed (code=%d):\nstdout=%s\nstderr=%s", args, code, out.String(), errOut.String())
		}
		return out.String()
	}

	runOK("sync", "--workspace", ws, "--payload", payload)

	ui := filepath.Join(ws, "docs/ui-inventory")
	m := &manifest.Manifest{
		Version:     1,
		Title:       "demo-app",
		Checkpoints: map[string]manifest.Checkpoint{"C0": {Provides: []string{"登入"}}},
		Screens: []manifest.Screen{
			{ID: "010-home", Chapter: 1, Caption: "首頁", Kind: "main", Stability: "stable", Checkpoint: "C0", Entry: "src/pages/Home.tsx", Needs: []string{"登入"}},
		},
	}
	_ = manifest.Save(filepath.Join(ui, "manifest.json"), m)

	img := image.NewRGBA(image.Rect(0, 0, 2560, 1600))
	for y := 0; y < 1600; y++ {
		for x := 0; x < 2560; x++ {
			img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	f, _ := os.Create(filepath.Join(ui, "screens/010-home.png"))
	_ = png.Encode(f, img)
	_ = f.Close()

	metaRaw, _ := json.Marshal(manifest.MetaFile{
		ID:       "010-home",
		TextHash: "abc",
		Viewport: &manifest.Viewport{Width: 1280, Height: 800},
		Boxes:    map[string]manifest.Box{"A": {X: 50, Y: 50, Width: 120, Height: 40}},
	})
	_ = os.WriteFile(filepath.Join(ui, "screens/010-home.meta.json"), metaRaw, 0o644)

	runOK("validate", "--root", ws)
	runOK("record", "--root", ws)
	runOK("check", "--root", ws)
	runOK("backup", "--root", ws)
	runOK("compare", "--root", ws)
	runOK("annotate", "--root", ws)
	runOK("inventory", "--root", ws)
	runOK("dups", "--root", ws)
	runOK("merge", "--root", ws)

	// Verify flag parsing errors and missing-manifest error exit codes.
	out.Reset()
	errOut.Reset()
	if code := Run([]string{"check", "--bad-flag"}, "v2.0.0", &out, &errOut); code != 2 {
		t.Fatalf("expected exit 2 for bad flag, got %d", code)
	}
	if code := Run([]string{"check", "--help"}, "v2.0.0", &out, &errOut); code != 0 {
		t.Fatalf("expected exit 0 for subcommand --help, got %d", code)
	}
	if code := Run([]string{"sync", "--help"}, "v2.0.0", &out, &errOut); code != 0 {
		t.Fatalf("expected exit 0 for sync --help, got %d", code)
	}
	if code := Run([]string{"validate", "--root", t.TempDir()}, "v2.0.0", &out, &errOut); code != 1 {
		t.Fatalf("expected exit 1 for missing manifest, got %d", code)
	}
	if code := Run([]string{"sync", "--workspace", t.TempDir(), "--payload", filepath.Join(t.TempDir(), "missing")}, "v2.0.0", &out, &errOut); code != 1 {
		t.Fatalf("expected exit 1 for missing payload, got %d", code)
	}
}
