package syncer

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func makePayload(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "payload", "skill")
	tpl := filepath.Join(p, "templates")
	if err := os.MkdirAll(tpl, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(p, "SKILL.md"), []byte("---\nname: capturing-journeys\n---\n"), 0o644)
	files := map[string]string{
		"playwright.config.ts": "const NAME = '{name}'; const URL = '{baseURL}';\n",
		"manifest.json":        "{\"version\":1,\"title\":\"{name}\",\"screens\":[]}\n",
		"facts.json":           "{\"persona.name\":\"林雅婷\"}\n",
		"USER_STORY.md":        "# 使用故事 — {name}\n",
		"gitignore":            "report/\ntest-results/\n.before/\n",
		"_shoot.ts":            "export const shoot = () => {};\n",
		"_story.ts":            "export const F = {};\n",
		"_backend.ts":          "export const installBackend = () => {};\n",
		"agent-block.md":       "## 畫面截圖（capturing-journeys）\n規則正文。\n",
	}
	for k, v := range files {
		if err := os.WriteFile(filepath.Join(tpl, k), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestSyncIdempotentBrokenLinkMonorepoAndPortDetection(t *testing.T) {
	payload := makePayload(t)
	repoRoot := t.TempDir()
	// Create a real git repo to exercise git check-ignore and monorepo root pointer.
	if err := exec.Command("git", "init", repoRoot).Run(); err != nil {
		t.Skipf("git not available: %v", err)
	}
	ws := filepath.Join(repoRoot, "frontend")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(ws, "package.json"), []byte(`{"name":"@demo/clinic-ui","devDependencies":{"vite":"^6.0.0","@playwright/test":"^1.52.0"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "vite.config.ts"), []byte("export default { server: { port: 4177 } };\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("# Existing Agents Doc\n"), 0o644)

	var out bytes.Buffer
	if err := Run(Options{Workspace: ws, Payload: payload, Out: &out}); err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	s := out.String()
	for _, want := range []string{
		"已建立 連結",
		"專案名稱取為「clinic-ui」",
		"baseURL 偵測為 http://localhost:4177",
		"警告  連結尚未被 git 忽略",
		"ok    @playwright/test ^1.52.0",
		"已加入 根目錄指標",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("expected %q in sync output:\n%s", want, s)
		}
	}

	// Verify root pointer was written in monorepo root CLAUDE.md.
	rootClaude, err := os.ReadFile(filepath.Join(repoRoot, "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rootClaude), "frontend/CLAUDE.md") {
		t.Errorf("expected root pointer to frontend/CLAUDE.md, got:\n%s", string(rootClaude))
	}

	// Verify AGENTS.md preserved existing text outside markers.
	agentsRaw, _ := os.ReadFile(filepath.Join(ws, "AGENTS.md"))
	if !strings.Contains(string(agentsRaw), "# Existing Agents Doc") || !strings.Contains(string(agentsRaw), "<!-- capturing-journeys:begin -->") {
		t.Errorf("unexpected AGENTS.md contents:\n%s", string(agentsRaw))
	}

	// Add .gitignore rule and re-run -> idempotent + ignore ok.
	_ = os.WriteFile(filepath.Join(repoRoot, ".gitignore"), []byte("frontend/.claude/skills/capturing-journeys/\n"), 0o644)
	out.Reset()
	if err := Run(Options{Workspace: ws, Payload: payload, Out: &out}); err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	if !strings.Contains(out.String(), "ok    連結") || !strings.Contains(out.String(), "ok    連結已被 .gitignore 排除") {
		t.Fatalf("expected idempotent ok output, got:\n%s", out.String())
	}

	// Simulate broken link (dangling Windows junction / Unix symlink):
	// link to a temporary directory, then remove that target directory.
	staleTarget := filepath.Join(t.TempDir(), "vanished")
	_ = os.MkdirAll(staleTarget, 0o755)
	link := filepath.Join(ws, ".claude", "skills", SkillName)
	if err := RemoveLink(link); err != nil {
		t.Fatal(err)
	}
	if err := MakeLink(link, staleTarget); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(staleTarget); err != nil {
		t.Fatal(err)
	}
	if !IsLink(link) {
		t.Fatalf("IsLink must detect broken junction/symlink at %s", link)
	}
	out.Reset()
	if err := Run(Options{Workspace: ws, Payload: payload, Out: &out}); err != nil {
		t.Fatalf("repair broken link failed: %v", err)
	}
	if !strings.Contains(out.String(), "已修復 連結") {
		t.Fatalf("expected broken link repair message, got:\n%s", out.String())
	}
}

func TestSyncMovesRealDirAndCustomTarget(t *testing.T) {
	payload := makePayload(t)
	ws := t.TempDir()
	realDir := filepath.Join(ws, ".gemini", "skills", SkillName)
	_ = os.MkdirAll(realDir, 0o755)
	_ = os.WriteFile(filepath.Join(realDir, "old.txt"), []byte("keep"), 0o644)

	var out bytes.Buffer
	if err := Run(Options{Workspace: ws, Payload: payload, TargetDir: ".gemini/skills", Out: &out}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "已把原本的實體資料夾移到") {
		t.Fatalf("expected real dir backup message, got:\n%s", out.String())
	}
	if !IsLink(realDir) {
		t.Fatalf("expected link at %s", realDir)
	}
}

func TestDetectBaseURLFallbacks(t *testing.T) {
	ws := t.TempDir()
	if got := DetectBaseURL(ws, &pkgJSON{DevDependencies: map[string]string{"vite": "^6"}}); got != "http://localhost:5173" {
		t.Errorf("vite port mismatch: %s", got)
	}
	if got := DetectBaseURL(ws, &pkgJSON{Dependencies: map[string]string{"@angular/cli": "^18"}}); got != "http://localhost:4200" {
		t.Errorf("angular port mismatch: %s", got)
	}
	if got := DetectBaseURL(ws, nil); got != "http://localhost:3000" {
		t.Errorf("default port mismatch: %s", got)
	}
}
