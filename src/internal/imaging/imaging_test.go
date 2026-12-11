package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AcaiHi/capturing-journeys/internal/manifest"
)

func savePNG(t testing.TB, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	return img
}

func TestParseViewportWidthMultiline(t *testing.T) {
	cases := []struct {
		cfg  string
		want int
	}{
		{"const VIEWPORT = { width: 1280, height: 800 };", 1280},
		{"const VIEWPORT = {\n  height: 900,\n  width: 1440,\n};", 1440},
		{"export default {};", 0},
	}
	for _, tc := range cases {
		if got := ParseViewportWidth(tc.cfg); got != tc.want {
			t.Errorf("ParseViewportWidth(%q) = %d, want %d", tc.cfg, got, tc.want)
		}
	}
}

func TestComparePNGs(t *testing.T) {
	root := t.TempDir()
	ui := filepath.Join(root, "docs/ui-inventory")
	_ = os.MkdirAll(filepath.Join(ui, "screens"), 0o755)
	_ = os.MkdirAll(filepath.Join(ui, ".before"), 0o755)

	m := &manifest.Manifest{
		Version: 1,
		Screens: []manifest.Screen{
			{ID: "same", Stability: "stable"},
			{ID: "changed", Stability: "volatile"},
			{ID: "resized", Stability: "stable"},
			{ID: "added", Stability: "stable"},
		},
	}
	_ = manifest.Save(filepath.Join(ui, "manifest.json"), m)

	base := solidRGBA(100, 100, color.RGBA{255, 255, 255, 255})
	savePNG(t, filepath.Join(ui, ".before/same.png"), base)
	savePNG(t, filepath.Join(ui, "screens/same.png"), base)

	mod := solidRGBA(100, 100, color.RGBA{255, 255, 255, 255})
	draw.Draw(mod, image.Rect(0, 0, 50, 50), &image.Uniform{C: color.RGBA{0, 0, 0, 255}}, image.Point{}, draw.Src)
	savePNG(t, filepath.Join(ui, ".before/changed.png"), base)
	savePNG(t, filepath.Join(ui, "screens/changed.png"), mod)

	savePNG(t, filepath.Join(ui, ".before/resized.png"), base)
	savePNG(t, filepath.Join(ui, "screens/resized.png"), solidRGBA(80, 80, color.RGBA{255, 255, 255, 255}))
	savePNG(t, filepath.Join(ui, "screens/added.png"), base)

	ctx, err := manifest.NewContext(root, "docs/ui-inventory", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	rows, err := Compare(ctx, &out)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected 4 diff rows, got %d", len(rows))
	}
	s := out.String()
	for _, want := range []string{"25.000%  changed", "[volatile，須人工過目]", "尺寸不同", "新增", "0.000%  same"} {
		if !strings.Contains(s, want) {
			t.Errorf("expected %q in compare output:\n%s", want, s)
		}
	}
}

func TestSmartBadgeAvoidanceAndNoOverlap(t *testing.T) {
	// 1280x800 white canvas at 2x = 2560x1600.
	img := solidRGBA(2560, 1600, color.RGBA{255, 255, 255, 255})
	// Paint dense high-contrast checkerboard directly above box A's top-left candidate
	// so smart placement must reject top-left and pick a clean white candidate.
	for y := 200; y < 400; y++ {
		for x := 380; x < 700; x++ {
			if (x/4+y/4)%2 == 0 {
				img.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			}
		}
	}

	boxes := map[string]manifest.Box{
		"A": {X: 200, Y: 200, Width: 300, Height: 80},
		"B": {X: 205, Y: 205, Width: 300, Height: 80},
		"C": {X: 210, Y: 210, Width: 300, Height: 80},
		"D": {X: 215, Y: 215, Width: 300, Height: 80},
	}

	_, placed, err := RenderAnnotated(img, boxes, 2.0, DefaultStyle())
	if err != nil {
		t.Fatal(err)
	}

	// Verify A did NOT land on the noisy top-left region (x=392..500, y<400).
	rA := placed["A"]
	if rA.Min.X >= 380 && rA.Max.X <= 700 && rA.Max.Y <= 400 {
		t.Errorf("badge A should have avoided noisy top-left area, placed at %v", rA)
	}

	// Verify all 4 badges are pairwise non-overlapping.
	keys := []string{"A", "B", "C", "D"}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if rectsOverlap(placed[keys[i]], placed[keys[j]]) {
				t.Errorf("badges %s (%v) and %s (%v) overlap", keys[i], placed[keys[i]], keys[j], placed[keys[j]])
			}
		}
	}
}

func TestAnnotateEndToEndWithViewportAndCustomStyle(t *testing.T) {
	root := t.TempDir()
	ui := filepath.Join(root, "docs/ui-inventory")
	_ = os.MkdirAll(filepath.Join(ui, "screens"), 0o755)
	_ = os.WriteFile(filepath.Join(ui, "annotate.style.json"), []byte(`{"width":10,"font":40,"margin":5}`), 0o644)
	_ = os.WriteFile(filepath.Join(ui, "playwright.config.ts"), []byte("const VIEWPORT = {\n  height: 800,\n  width: 1280,\n};\n"), 0o644)

	m := &manifest.Manifest{
		Version: 1,
		Screens: []manifest.Screen{
			{
				ID:       "01-home",
				Viewport: &manifest.Viewport{Width: 1280, Height: 800},
				Boxes: map[string]manifest.Box{
					"1": {X: 100, Y: 100, Width: 200, Height: 60},
					"2": {X: 400, Y: 100, Width: 200, Height: 60},
				},
			},
		},
	}
	_ = manifest.Save(filepath.Join(ui, "manifest.json"), m)
	savePNG(t, filepath.Join(ui, "screens/01-home.png"), solidRGBA(2560, 1600, color.RGBA{245, 247, 250, 255}))

	ctx, err := manifest.NewContext(root, "docs/ui-inventory", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	n, err := Annotate(ctx, "01-home", &out)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected 1 annotated image, got %d", n)
	}
	annImg, err := readPNG(filepath.Join(ui, "screens/01-home.annotated.png"))
	if err != nil {
		t.Fatal(err)
	}
	if annImg.Bounds().Dx() != 2560 || annImg.Bounds().Dy() != 1600 {
		t.Errorf("unexpected annotated size: %v", annImg.Bounds())
	}
}

func BenchmarkComparePNG1280(b *testing.B) {
	a := solidRGBA(1280, 800, color.RGBA{255, 255, 255, 255})
	c := solidRGBA(1280, 800, color.RGBA{255, 255, 255, 255})
	draw.Draw(c, image.Rect(100, 100, 300, 140), &image.Uniform{C: color.RGBA{30, 30, 30, 255}}, image.Point{}, draw.Src)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = DiffPixelRatio(a, c)
	}
}

func BenchmarkAnnotatePNG2560(b *testing.B) {
	src := solidRGBA(2560, 1600, color.RGBA{250, 250, 252, 255})
	boxes := map[string]manifest.Box{
		"A": {X: 80, Y: 120, Width: 260, Height: 60},
		"B": {X: 400, Y: 120, Width: 300, Height: 60},
		"C": {X: 80, Y: 300, Width: 500, Height: 180},
		"D": {X: 640, Y: 300, Width: 400, Height: 180},
	}
	style := DefaultStyle()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := RenderAnnotated(src, boxes, 2.0, style); err != nil {
			b.Fatal(err)
		}
	}
}
