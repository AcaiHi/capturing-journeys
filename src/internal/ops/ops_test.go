package ops

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AcaiHi/capturing-journeys/internal/manifest"
)

func setupProject(t *testing.T) (string, *manifest.Context) {
	t.Helper()
	root := t.TempDir()
	ui := filepath.Join(root, "docs/ui-inventory")
	for _, d := range []string{
		filepath.Join(ui, "screens"),
		filepath.Join(ui, "states"),
		filepath.Join(ui, "_parts"),
		filepath.Join(root, "src/pages"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(root, "src/pages/Login.tsx"), []byte("export const Login = () => 1;\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "src/pages/Result.tsx"), []byte("export const Result = () => 2;\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ui, "facts.json"), []byte(`{"persona.name":"林雅婷","date.today":"2026-03-02"}`), 0o644)
	_ = os.WriteFile(filepath.Join(ui, "playwright.config.ts"), []byte("export default {};\n"), 0o644)

	m := &manifest.Manifest{
		Version: 1,
		Title:   "排班示範系統",
		Checkpoints: map[string]manifest.Checkpoint{
			"C0": {Provides: []string{"已登入"}},
		},
		Screens: []manifest.Screen{
			{
				ID:           "010-login",
				Chapter:      1,
				ChapterTitle: "登入與首頁",
				Caption:      "登入畫面",
				Kind:         "main",
				Stability:    "stable",
				Checkpoint:   "C0",
				Entry:        "src/pages/Login.tsx",
				Chain:        "main-flow",
				Needs:        []string{"已登入", "persona.name"},
				Desc:         "顯示登入入口。",
			},
			{
				ID:          "020-result",
				Chapter:     1,
				Caption:     "求解結果",
				Kind:        "main",
				Stability:   "volatile",
				VolatileBy:  []string{"solver"},
				Checkpoint:  "C0",
				Entry:       "src/pages/Result.tsx",
				Chain:       "main-flow",
				DerivedFrom: []string{"010-login"},
				Needs:       []string{"已登入", "date.today"},
				Warn:        "違規格數需人工核對",
			},
			{
				ID:           "030-native-dialog",
				Chapter:      1,
				Caption:      "原生確認框",
				Kind:         "manual",
				ManualReason: "瀏覽器原生對話框",
				Checkpoint:   "C0",
			},
			{
				ID:         "040-extra",
				Chapter:    1,
				Caption:    "內部附圖",
				Kind:       "extra",
				Checkpoint: "C0",
			},
		},
	}
	if err := manifest.Save(filepath.Join(ui, "manifest.json"), m); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"010-login", "020-result", "040-extra"} {
		meta := manifest.MetaFile{
			ID:       id,
			TextHash: "hash-" + id,
			Viewport: &manifest.Viewport{Width: 1280, Height: 800},
			Boxes:    map[string]manifest.Box{"A": {X: 20, Y: 30, Width: 100, Height: 40}},
		}
		raw, _ := json.Marshal(meta)
		_ = os.WriteFile(filepath.Join(ui, "screens", id+".meta.json"), raw, 0o644)
		_ = os.WriteFile(filepath.Join(ui, "screens", id+".png"), []byte("png-"+id), 0o644)
	}
	ctx, err := manifest.NewContext(root, "docs/ui-inventory", nil)
	if err != nil {
		t.Fatal(err)
	}
	return root, ctx
}

func TestRecordCheckAndPropagation(t *testing.T) {
	root, ctx := setupProject(t)
	var out, errOut bytes.Buffer
	opts := CommonOptions{Out: &out, ErrOut: &errOut}

	if err := Validate(ctx, opts); err != nil {
		t.Fatalf("Validate failed: %v (%s)", err, errOut.String())
	}
	if err := Record(ctx, opts); err != nil {
		t.Fatalf("Record failed: %v (%s)", err, errOut.String())
	}
	if !strings.Contains(out.String(), "已登錄 3 張圖") {
		t.Fatalf("unexpected record output: %s", out.String())
	}

	// Clean check right after record.
	out.Reset()
	if err := Check(ctx, opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "沒有偵測到過時的圖") {
		t.Fatalf("expected clean check, got:\n%s", out.String())
	}

	// Modify Login.tsx -> triggers 010-login directly, and 020-result via chain + derivedFrom.
	_ = os.WriteFile(filepath.Join(root, "src/pages/Login.tsx"), []byte("export const Login = () => 999;\n"), 0o644)
	ctx2, _ := manifest.NewContext(root, "docs/ui-inventory", nil)
	out.Reset()
	if err := Check(ctx2, opts); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"檔案變更: src/pages/Login.tsx",
		"同一 chain（main-flow）的圖過時: 010-login",
		"引用的圖過時，說明裡的數字或文字要重新核對: 010-login",
		"volatile 的圖（1 張）",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in check output:\n%s", want, got)
		}
	}

	// Change playwright.config.ts -> env hash changes; --refresh-env re-records without touching meta mtime.
	_ = os.WriteFile(filepath.Join(root, "docs/ui-inventory/playwright.config.ts"), []byte("export default { retries: 0 };\n"), 0o644)
	ctx3, _ := manifest.NewContext(root, "docs/ui-inventory", nil)
	out.Reset()
	if err := Record(ctx3, CommonOptions{RefreshEnv: true, Out: &out, ErrOut: &errOut}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "已登錄 3 張圖") {
		t.Fatalf("expected --refresh-env to re-record 3 screens, got: %s", out.String())
	}
}

func TestMergeInventoryDupsBackup(t *testing.T) {
	root, ctx := setupProject(t)
	ui := filepath.Join(root, "docs/ui-inventory")
	var out, errOut bytes.Buffer
	opts := CommonOptions{Out: &out, ErrOut: &errOut}

	// Draft part 1 (array) and part 2 (object wrapper with duplicate id).
	_ = os.WriteFile(filepath.Join(ui, "_parts/ch2.manifest.json"), []byte(`[{"id":"210-report","chapter":2,"caption":"報表頁","kind":"main"}]`), 0o644)
	_ = os.WriteFile(filepath.Join(ui, "_parts/ch1.manifest.json"), []byte(`{"screens":[{"id":"010-login","chapter":1},{"id":"050-sub","chapter":1,"caption":"子畫面"}]}`), 0o644)

	if err := Merge(ctx, opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "已合併 2 張圖") || !strings.Contains(out.String(), "略過 1 張") {
		t.Fatalf("unexpected merge output: %s", out.String())
	}

	// Create annotated png for 010-login so inventory picks it up.
	_ = os.WriteFile(filepath.Join(ui, "screens/010-login.annotated.png"), []byte("ann"), 0o644)
	out.Reset()
	if err := Inventory(ctx, opts); err != nil {
		t.Fatal(err)
	}
	invRaw, err := os.ReadFile(filepath.Join(ui, "inventory.md"))
	if err != nil {
		t.Fatal(err)
	}
	inv := string(invRaw)
	for _, want := range []string{
		"# 畫面清單 — 排班示範系統",
		"## 第 1 章 登入與首頁",
		"![登入畫面](screens/010-login.annotated.png)",
		"（需手動截圖：瀏覽器原生對話框）",
		"警告：違規格數需人工核對",
		"註：此圖重拍時內容不固定（solver）。",
		"另有 1 張「只拍不放」的圖",
	} {
		if !strings.Contains(inv, want) {
			t.Errorf("expected %q in inventory.md:\n%s", want, inv)
		}
	}

	// Dups test: make two identical PNGs.
	_ = os.WriteFile(filepath.Join(ui, "screens/dup-a.png"), []byte("identical-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(ui, "screens/dup-b.png"), []byte("identical-bytes"), 0o644)
	out.Reset()
	if err := Dups(ctx, opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "完全相同: dup-a.png, dup-b.png") {
		t.Fatalf("expected dup detection, got: %s", out.String())
	}

	// Backup test: excludes annotated PNG.
	out.Reset()
	if err := Backup(ctx, opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "已備份 5 張圖") {
		t.Fatalf("expected 5 backed up plain pngs, got: %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(ui, ".before/010-login.annotated.png")); !os.IsNotExist(err) {
		t.Errorf("annotated png should not be copied into .before/")
	}
}
