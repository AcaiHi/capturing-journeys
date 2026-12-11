package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsBrokenManifestAndCatchesBounds(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "src/pages/Login.tsx"), "export const Login = () => null;\n")

	m := &Manifest{
		Version: 1,
		Checkpoints: map[string]Checkpoint{
			"C0": {Provides: []string{"登入"}},
		},
		Screens: []Screen{
			{
				ID:         "01-login",
				Chapter:    1,
				Kind:       "static",
				Stability:  "maybe",
				Entry:      "/login（未登入）",
				Checkpoint: "C0",
			},
			{
				ID:         "01-login",
				Chapter:    1,
				Kind:       "main",
				Stability:  "stable",
				Entry:      "src/pages/Login.tsx",
				Checkpoint: "C99",
				Needs:      []string{"未定義前提"},
				Viewport:   &Viewport{Width: 1280, Height: 800},
				Boxes: map[string]Box{
					"A": {X: 10, Y: 780, Width: 100, Height: 50},
				},
			},
			{
				ID:         "",
				Chapter:    2,
				Kind:       "manual",
				Stability:  "stable",
				Entry:      "not-checked-for-manual",
				Checkpoint: "C0",
			},
		},
	}

	issues := Validate(root, m, map[string]any{"persona.name": "林雅婷"})
	joined := make([]string, 0, len(issues))
	for _, is := range issues {
		joined = append(joined, is.ScreenID+": "+is.Message)
	}
	all := strings.Join(joined, "\n")

	for _, want := range []string{
		"非法 kind",
		"非法 stability",
		"entry 不是存在的前端原始檔",
		"重複的畫面 id",
		"檢查點未宣告: C99",
		"前提無來源: 未定義前提",
		"標註框 A 超出視窗可視範圍",
		"缺少必填欄位 id",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("expected validation issue %q in:\n%s", want, all)
		}
	}
	if len(SchemaErrors(issues)) < 5 {
		t.Errorf("expected at least 5 blocking schema errors, got %d", len(SchemaErrors(issues)))
	}
}

func TestValidatePrerequisiteFlowWithinChapter(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "src/pages/Form.tsx"), "export default 1;\n")
	m := &Manifest{
		Version: 1,
		Checkpoints: map[string]Checkpoint{
			"C1": {Provides: []string{"已登入"}},
		},
		Screens: []Screen{
			{ID: "s1", Chapter: 1, Kind: "main", Stability: "stable", Entry: "src/pages/Form.tsx", Checkpoint: "C1", Needs: []string{"已登入", "persona.name"}, Makes: []string{"已送出"}},
			{ID: "s2", Chapter: 1, Kind: "main", Stability: "stable", Entry: "src/pages/Form.tsx", Checkpoint: "C1", Needs: []string{"已送出"}},
			// Chapter 2 resets made set, so "已送出" should fail here.
			{ID: "s3", Chapter: 2, Kind: "main", Stability: "stable", Entry: "src/pages/Form.tsx", Checkpoint: "C1", Needs: []string{"已送出"}},
		},
	}
	issues := Validate(root, m, map[string]any{"persona.name": "林雅婷"})
	if len(issues) != 1 || issues[0].ScreenID != "s3" {
		t.Fatalf("expected exactly 1 issue on s3, got %+v", issues)
	}
}

func TestBidirectionalImportGraphExcludesPeerPagesAndTypeImports(t *testing.T) {
	root := t.TempDir()
	// JSONC tsconfig with comments and trailing commas.
	writeFile(t, filepath.Join(root, "tsconfig.json"), `{
  // comment
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@/*": ["src/*"],
    },
  },
}`)
	writeFile(t, filepath.Join(root, "package.json"), `{"devDependencies":{"@playwright/test":"^1.52.0"}}`)
	writeFile(t, filepath.Join(root, "src/types.ts"), "export interface Foo { id: string }\n")
	writeFile(t, filepath.Join(root, "src/styles/theme.css"), ":root { color: black; }\n")
	writeFile(t, filepath.Join(root, "src/components/Sidebar.tsx"), "import '../styles/theme.css';\nexport const Sidebar = () => null;\n")
	writeFile(t, filepath.Join(root, "src/components/Button/index.tsx"), "export const Button = () => null;\n")
	writeFile(t, filepath.Join(root, "src/pages/Login.tsx"), `
import type { Foo } from '@/types';
import { Button } from '@/components/Button';
export const Login = () => Button();
`)
	writeFile(t, filepath.Join(root, "src/pages/Other.tsx"), `
import { Helper } from './OtherHelper';
export const Other = () => Helper();
`)
	writeFile(t, filepath.Join(root, "src/pages/OtherHelper.ts"), "export const Helper = () => 1;\n")
	writeFile(t, filepath.Join(root, "src/App.tsx"), `
import { Sidebar } from '@/components/Sidebar';
import { Login } from './pages/Login';
import { Other } from './pages/Other';
export const App = () => [Sidebar, Login, Other];
`)

	uiDir := filepath.Join(root, "docs/ui-inventory")
	m := &Manifest{
		Version: 1,
		Screens: []Screen{
			{ID: "login", Chapter: 1, Kind: "main", Entry: "src/pages/Login.tsx"},
			{ID: "other", Chapter: 2, Kind: "main", Entry: "src/pages/Other.tsx"},
		},
	}
	if err := Save(filepath.Join(uiDir, "manifest.json"), m); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(uiDir, "facts.json"), `{"persona.name": "林雅婷"}`)
	writeFile(t, filepath.Join(uiDir, "playwright.config.ts"), "export default {};\n")

	ctx, err := NewContext(root, "docs/ui-inventory", nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := ctx.LoadManifest()
	if err != nil {
		t.Fatal(err)
	}

	files := ctx.ScreenFiles(loaded.Screens[0])
	// Must include entry, downward Button, upward App, and shared shell Sidebar + theme.css.
	for _, must := range []string{
		"src/pages/Login.tsx",
		"src/components/Button/index.tsx",
		"src/App.tsx",
		"src/components/Sidebar.tsx",
		"src/styles/theme.css",
	} {
		if _, ok := files[must]; !ok {
			t.Errorf("expected dependency %q in %v", must, SortedKeys(files))
		}
	}
	// Must NOT include type-only import or peer page entry/helper.
	for _, forbid := range []string{
		"src/types.ts",
		"src/pages/Other.tsx",
		"src/pages/OtherHelper.ts",
	} {
		if _, ok := files[forbid]; ok {
			t.Errorf("unexpected dependency %q in %v", forbid, SortedKeys(files))
		}
	}

	// Verify CRLF normalization produces identical file hash.
	lfPath := filepath.Join(root, "lf.txt")
	crlfPath := filepath.Join(root, "crlf.txt")
	writeFile(t, lfPath, "a\nb\n")
	writeFile(t, crlfPath, "a\r\nb\r\n")
	h1, _ := FileHash(lfPath)
	h2, _ := FileHash(crlfPath)
	if h1 != h2 {
		t.Errorf("expected normalized hashes to match, got %s vs %s", h1, h2)
	}
}

func BenchmarkComputeInputsGraph(b *testing.B) {
	root := b.TempDir()
	writeFile(b, filepath.Join(root, "package.json"), `{"devDependencies":{"@playwright/test":"^1.52.0"}}`)
	writeFile(b, filepath.Join(root, "src/shell/Layout.tsx"), "import './layout.css';\nexport const Layout = () => null;\n")
	writeFile(b, filepath.Join(root, "src/shell/layout.css"), "body { margin: 0; }\n")

	var appImports []string
	var screens []Screen
	for i := 0; i < 20; i++ {
		comp := fmt.Sprintf("src/components/Comp%02d.tsx", i)
		page := fmt.Sprintf("src/pages/Page%02d.tsx", i)
		writeFile(b, filepath.Join(root, comp), fmt.Sprintf("export const Comp%02d = () => %d;\n", i, i))
		writeFile(b, filepath.Join(root, page), fmt.Sprintf("import { Comp%02d } from '../components/Comp%02d';\nexport const Page%02d = () => Comp%02d();\n", i, i, i, i))
		appImports = append(appImports, fmt.Sprintf("import { Page%02d } from './pages/Page%02d';", i, i))
		screens = append(screens, Screen{
			ID:      fmt.Sprintf("%02d-page", i),
			Chapter: i/5 + 1,
			Kind:    "main",
			Entry:   page,
			Needs:   []string{"persona.name"},
		})
	}
	writeFile(b, filepath.Join(root, "src/App.tsx"), "import { Layout } from './shell/Layout';\n"+strings.Join(appImports, "\n")+"\nexport const App = () => Layout;\n")
	uiDir := filepath.Join(root, "docs/ui-inventory")
	m := &Manifest{Version: 1, Screens: screens}
	if err := Save(filepath.Join(uiDir, "manifest.json"), m); err != nil {
		b.Fatal(err)
	}
	facts := map[string]any{"persona.name": "林雅婷"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx, err := NewContext(root, "docs/ui-inventory", nil)
		if err != nil {
			b.Fatal(err)
		}
		loaded, err := ctx.LoadManifest()
		if err != nil {
			b.Fatal(err)
		}
		for _, s := range loaded.Screens {
			_ = ctx.ComputeInputs(s, facts)
		}
	}
}
