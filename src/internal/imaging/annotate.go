package imaging

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/AcaiHi/capturing-journeys/internal/manifest"
)

var (
	DefaultColors = []string{"#4C3BCF", "#E8801A", "#2A7DE1", "#5B2A86", "#C2185B", "#B8860B"}
	reViewport    = regexp.MustCompile(`(?s)VIEWPORT\s*=\s*\{([^}]*)\}`)
	reWidth       = regexp.MustCompile(`\bwidth\s*:\s*(\d+)`)
)

// Style configures annotation box width, font size, margin (CSS px), and color palette.
type Style struct {
	Width  int      `json:"width"`
	Font   int      `json:"font"`
	Margin float64  `json:"margin"`
	Colors []string `json:"colors"`
}

// DefaultStyle returns field-proven defaults calibrated for 2560px (2x) screenshots.
func DefaultStyle() Style {
	cp := make([]string, len(DefaultColors))
	copy(cp, DefaultColors)
	return Style{
		Width:  9,
		Font:   36,
		Margin: 4,
		Colors: cp,
	}
}

// ParseViewportWidth extracts VIEWPORT.width from single-line or multiline playwright.config.ts.
func ParseViewportWidth(cfgText string) int {
	m := reViewport.FindStringSubmatch(cfgText)
	if len(m) < 2 {
		return 0
	}
	wm := reWidth.FindStringSubmatch(m[1])
	if len(wm) < 2 {
		return 0
	}
	v, err := strconv.Atoi(wm[1])
	if err != nil {
		return 0
	}
	return v
}

func parseHexColor(s string) color.RGBA {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return color.RGBA{R: 0x4C, G: 0x3B, B: 0xCF, A: 255}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.RGBA{R: 0x4C, G: 0x3B, B: 0xCF, A: 255}
	}
	return color.RGBA{
		R: uint8((v >> 16) & 0xFF),
		G: uint8((v >> 8) & 0xFF),
		B: uint8(v & 0xFF),
		A: 255,
	}
}

func colorIndex(key string) int {
	if len(key) == 1 && unicode.IsLetter(rune(key[0])) {
		return int(unicode.ToUpper(rune(key[0]))) - 'A'
	}
	if n, err := strconv.Atoi(key); err == nil && n > 0 {
		return n - 1
	}
	h := manifest.SHA16([]byte(key))
	v, _ := strconv.ParseUint(h[:8], 16, 64)
	return int(v)
}

func loadFontFace(sizePx int) (font.Face, error) {
	parsed, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(parsed, &opentype.FaceOptions{
		Size:    float64(sizePx),
		DPI:     72,
		Hinting: font.HintingFull,
	})
}

func toGray(src image.Image) *image.Gray {
	b := src.Bounds()
	g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(g, g.Bounds(), src, b.Min, draw.Src)
	return g
}

func grayStddev(g *image.Gray, r image.Rectangle) float64 {
	r = r.Intersect(g.Bounds())
	n := r.Dx() * r.Dy()
	if n <= 0 {
		return 0
	}
	var sum, sumSq float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		off := g.PixOffset(r.Min.X, y)
		for x := 0; x < r.Dx(); x++ {
			v := float64(g.Pix[off+x])
			sum += v
			sumSq += v * v
		}
	}
	mean := sum / float64(n)
	variance := sumSq/float64(n) - mean*mean
	if variance < 0 {
		variance = 0
	}
	return math.Sqrt(variance)
}

func drawRectOutline(dst *image.RGBA, x0, y0, x1, y1, width int, col color.RGBA) {
	b := dst.Bounds()
	fill := func(rx0, ry0, rx1, ry1 int) {
		r := image.Rect(rx0, ry0, rx1, ry1).Intersect(b)
		if !r.Empty() {
			draw.Draw(dst, r, &image.Uniform{C: col}, image.Point{}, draw.Src)
		}
	}
	// Top, bottom, left, right strokes inside/along box bounds.
	fill(x0, y0, x1, y0+width)
	fill(x0, y1-width, x1, y1)
	fill(x0, y0, x0+width, y1)
	fill(x1-width, y0, x1, y1)
}

func rectsOverlap(a, b image.Rectangle) bool {
	return a.Min.X < b.Max.X && b.Min.X < a.Max.X && a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y
}

// RenderAnnotated draws labeled boxes with grayscale-stddev smart badge placement onto a copy of src.
// Returns the annotated image and the chosen badge rectangles (key -> pixel rectangle).
func RenderAnnotated(src image.Image, boxes map[string]manifest.Box, scale float64, style Style) (*image.RGBA, map[string]image.Rectangle, error) {
	b := src.Bounds()
	wImg, hImg := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, wImg, hImg))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	gray := toGray(src)

	if style.Width <= 0 {
		style.Width = 9
	}
	if style.Font <= 0 {
		style.Font = 36
	}
	if len(style.Colors) == 0 {
		style.Colors = DefaultColors
	}
	face, err := loadFontFace(style.Font)
	if err != nil {
		return nil, nil, err
	}
	defer face.Close()

	keys := make([]string, 0, len(boxes))
	for k := range boxes {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	gap := style.Margin * scale
	var placed []image.Rectangle
	chosen := make(map[string]image.Rectangle, len(keys))

	for _, key := range keys {
		box := boxes[key]
		col := parseHexColor(style.Colors[colorIndex(key)%len(style.Colors)])

		x0 := int(math.Round(math.Max(0, box.X*scale-gap)))
		y0 := int(math.Round(math.Max(0, box.Y*scale-gap)))
		x1 := int(math.Round(math.Min(float64(wImg-1), (box.X+box.Width)*scale+gap)))
		y1 := int(math.Round(math.Min(float64(hImg-1), (box.Y+box.Height)*scale+gap)))
		drawRectOutline(dst, x0, y0, x1, y1, style.Width, col)

		tb, _ := font.BoundString(face, key)
		tw := (tb.Max.X - tb.Min.X).Ceil()
		th := (tb.Max.Y - tb.Min.Y).Ceil()
		if tw < 1 {
			tw = style.Font / 2
		}
		if th < 1 {
			th = style.Font
		}
		pad := 8
		lw, lh := tw+pad*2, th+pad*2

		cands := [][2]int{
			{x0, y0 - lh},
			{x1 - lw, y0 - lh},
			{x0 - lw, y0},
			{x1, y0},
			{x0, y1},
			{x1 - lw, y1},
			{x0, y0},
		}

		bestSet := false
		var bestScore float64
		var bestRect image.Rectangle
		for i, pt := range cands {
			lx, ly := pt[0], pt[1]
			if lx < 0 || ly < 0 || lx+lw > wImg || ly+lh > hImg {
				continue
			}
			r := image.Rect(lx, ly, lx+lw, ly+lh)
			collides := false
			for _, q := range placed {
				if rectsOverlap(r, q) {
					collides = true
					break
				}
			}
			if collides {
				continue
			}
			score := grayStddev(gray, r) + float64(i)*2.0
			if !bestSet || score < bestScore {
				bestSet = true
				bestScore = score
				bestRect = r
			}
		}
		if !bestSet {
			bestRect = image.Rect(x0, y0, x0+lw, y0+lh).Intersect(dst.Bounds())
		}
		placed = append(placed, bestRect)
		chosen[key] = bestRect

		draw.Draw(dst, bestRect, &image.Uniform{C: col}, image.Point{}, draw.Src)
		drawer := &font.Drawer{
			Dst:  dst,
			Src:  image.White,
			Face: face,
			Dot: fixed.Point26_6{
				X: fixed.I(bestRect.Min.X+pad) - tb.Min.X,
				Y: fixed.I(bestRect.Min.Y+pad) - tb.Min.Y,
			},
		}
		drawer.DrawString(key)
	}
	return dst, chosen, nil
}

// Annotate renders screens/<id>.annotated.png for all matching manifest entries with boxes.
func Annotate(c *manifest.Context, idsCSV string, out io.Writer) (int, error) {
	if out == nil {
		out = os.Stdout
	}
	m, err := c.LoadManifest()
	if err != nil {
		return 0, err
	}
	style := DefaultStyle()
	if raw, err := os.ReadFile(filepath.Join(c.UI, "annotate.style.json")); err == nil {
		var custom map[string]json.RawMessage
		if json.Unmarshal(raw, &custom) == nil {
			if v, ok := custom["width"]; ok {
				_ = json.Unmarshal(v, &style.Width)
			}
			if v, ok := custom["font"]; ok {
				_ = json.Unmarshal(v, &style.Font)
			}
			if v, ok := custom["margin"]; ok {
				_ = json.Unmarshal(v, &style.Margin)
			}
			if v, ok := custom["colors"]; ok {
				_ = json.Unmarshal(v, &style.Colors)
			}
		}
	}

	cfgVW := 0
	if raw, err := os.ReadFile(filepath.Join(c.UI, "playwright.config.ts")); err == nil {
		cfgVW = ParseViewportWidth(string(raw))
	}

	var wanted map[string]bool
	if strings.TrimSpace(idsCSV) != "" {
		wanted = map[string]bool{}
		for _, id := range strings.Split(idsCSV, ",") {
			if id = strings.TrimSpace(id); id != "" {
				wanted[id] = true
			}
		}
	}

	n := 0
	for _, s := range m.Screens {
		if wanted != nil && !wanted[s.ID] {
			continue
		}
		if len(s.Boxes) == 0 {
			continue
		}
		srcPath := filepath.Join(c.ScreensDir, s.ID+".png")
		if _, err := os.Stat(srcPath); err != nil {
			continue
		}
		img, err := readPNG(srcPath)
		if err != nil {
			return n, fmt.Errorf("讀取 %s 失敗：%w", srcPath, err)
		}
		vw := cfgVW
		if s.Viewport != nil && s.Viewport.Width > 0 {
			vw = s.Viewport.Width
		}
		scale := 1.0
		if vw > 0 {
			scale = float64(img.Bounds().Dx()) / float64(vw)
		}
		annotated, _, err := RenderAnnotated(img, s.Boxes, scale, style)
		if err != nil {
			return n, err
		}
		dstPath := filepath.Join(c.ScreensDir, s.ID+".annotated.png")
		f, err := os.Create(dstPath)
		if err != nil {
			return n, err
		}
		encErr := png.Encode(f, annotated)
		closeErr := f.Close()
		if encErr != nil {
			return n, encErr
		}
		if closeErr != nil {
			return n, closeErr
		}
		n++
	}
	fmt.Fprintf(out, "已產生 %d 張標註圖\n", n)
	return n, nil
}
