package imaging

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AcaiHi/capturing-journeys/internal/manifest"
)

// DiffRow represents the comparison result for one screenshot.
type DiffRow struct {
	Ratio    float64
	ID       string
	Note     string
	Volatile bool
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

func listPlainPNGs(dir string) map[string]string {
	out := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	for _, p := range files {
		name := filepath.Base(p)
		if strings.HasSuffix(name, ".annotated.png") {
			continue
		}
		out[name] = p
	}
	return out
}

// DiffPixelRatio computes the fraction of pixels whose RGB values differ between two images.
// Returns (1.0, false) if dimensions do not match.
func DiffPixelRatio(a, b image.Image) (float64, bool) {
	ba, bb := a.Bounds(), b.Bounds()
	w, h := ba.Dx(), ba.Dy()
	if w != bb.Dx() || h != bb.Dy() {
		return 1.0, false
	}
	if w == 0 || h == 0 {
		return 0, true
	}
	// Fast zero-allocation paths for common decoded PNG formats (*image.RGBA / *image.NRGBA).
	if ra, ok := a.(*image.RGBA); ok {
		if rb, ok := b.(*image.RGBA); ok {
			return diffPixRGBA(ra.Pix, ra.Stride, ba, rb.Pix, rb.Stride, bb, w, h), true
		}
	}
	if na, ok := a.(*image.NRGBA); ok {
		if nb, ok := b.(*image.NRGBA); ok {
			return diffPixRGBA(na.Pix, na.Stride, ba, nb.Pix, nb.Stride, bb, w, h), true
		}
	}
	changed := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r1, g1, b1, _ := a.At(ba.Min.X+x, ba.Min.Y+y).RGBA()
			r2, g2, b2, _ := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			if (r1>>8) != (r2>>8) || (g1>>8) != (g2>>8) || (b1>>8) != (b2>>8) {
				changed++
			}
		}
	}
	return float64(changed) / float64(w*h), true
}

func diffPixRGBA(pa []uint8, sa int, ba image.Rectangle, pb []uint8, sb int, bb image.Rectangle, w, h int) float64 {
	changed := 0
	for y := 0; y < h; y++ {
		oa := y*sa + (ba.Min.X-ba.Min.X)*4
		ob := y*sb + (bb.Min.X-bb.Min.X)*4
		for x := 0; x < w; x++ {
			ia, ib := oa+x*4, ob+x*4
			if pa[ia] != pb[ib] || pa[ia+1] != pb[ib+1] || pa[ia+2] != pb[ib+2] {
				changed++
			}
		}
	}
	return float64(changed) / float64(w*h)
}

// Compare compares PNGs in .before/ with current screens/ and prints rows sorted by diff ratio descending.
func Compare(c *manifest.Context, out io.Writer) ([]DiffRow, error) {
	if out == nil {
		out = os.Stdout
	}
	beforeDir := filepath.Join(c.UI, ".before")
	if info, err := os.Stat(beforeDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("找不到 .before/，重拍前先執行 backup")
	}
	m, err := c.LoadManifest()
	if err != nil {
		return nil, err
	}
	vol := map[string]bool{}
	for _, s := range m.Screens {
		if s.EffectiveStability() == "volatile" {
			vol[s.ID] = true
		}
	}
	before := listPlainPNGs(beforeDir)
	after := listPlainPNGs(c.ScreensDir)

	rows := make([]DiffRow, 0, len(after))
	for name, afterPath := range after {
		sid := strings.TrimSuffix(name, ".png")
		beforePath, existed := before[name]
		if !existed {
			rows = append(rows, DiffRow{Ratio: 1.0, ID: sid, Note: "新增", Volatile: vol[sid]})
			continue
		}
		imgA, err := readPNG(beforePath)
		if err != nil {
			return nil, fmt.Errorf("讀取舊圖 %s 失敗：%w", beforePath, err)
		}
		imgB, err := readPNG(afterPath)
		if err != nil {
			return nil, fmt.Errorf("讀取新圖 %s 失敗：%w", afterPath, err)
		}
		ratio, sameSize := DiffPixelRatio(imgA, imgB)
		if !sameSize {
			rows = append(rows, DiffRow{Ratio: 1.0, ID: sid, Note: "尺寸不同", Volatile: vol[sid]})
			continue
		}
		rows = append(rows, DiffRow{Ratio: ratio, ID: sid, Volatile: vol[sid]})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Ratio != rows[j].Ratio {
			return rows[i].Ratio > rows[j].Ratio
		}
		return rows[i].ID < rows[j].ID
	})

	fmt.Fprintf(out, "%8s  id\n", "差異比例")
	zero := 0
	for _, r := range rows {
		if r.Ratio == 0 {
			zero++
		}
		flag := ""
		if r.Volatile {
			flag = "  [volatile，須人工過目]"
		}
		note := ""
		if r.Note != "" {
			note = " " + r.Note
		}
		fmt.Fprintf(out, "%7.3f%%  %s%s%s\n", r.Ratio*100, r.ID, note, flag)
	}
	fmt.Fprintf(out, "\n共 %d 張，其中 %d 張完全沒變。差異大的與 volatile 的請使用者過目。\n", len(rows), zero)
	return rows, nil
}
