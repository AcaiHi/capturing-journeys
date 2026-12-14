package syncer

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const SkillName = "capturing-journeys"

var (
	skeleton = []struct {
		src string
		rel string
	}{
		{"playwright.config.ts", "playwright.config.ts"},
		{"manifest.json", "manifest.json"},
		{"facts.json", "facts.json"},
		{"USER_STORY.md", "USER_STORY.md"},
		{"gitignore", ".gitignore"},
		{"_shoot.ts", filepath.Join("states", "_shoot.ts")},
		{"_story.ts", filepath.Join("states", "_story.ts")},
		{"_backend.ts", filepath.Join("states", "_backend.ts")},
	}

	frameworkPorts = []struct {
		dep  string
		port int
	}{
		{"vite", 5173},
		{"@angular/cli", 4200},
		{"next", 3000},
		{"nuxt", 3000},
		{"react-scripts", 3000},
		{"@vue/cli-service", 8080},
	}

	reVitePort = regexp.MustCompile(`port\s*:\s*(\d+)`)
)

// Options configures a workspace sync operation.
type Options struct {
	Workspace string
	Payload   string
	TargetDir string // relative skills dir inside workspace, default ".claude/skills" // skill-lint:allow:no-hardcoded-engine-dir
	Out       io.Writer
}

type pkgJSON struct {
	Name            string            `json:"name"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func readPkg(ws string) *pkgJSON {
	raw, err := os.ReadFile(filepath.Join(ws, "package.json"))
	if err != nil {
		return nil
	}
	var p pkgJSON
	if json.Unmarshal(raw, &p) != nil {
		return nil
	}
	return &p
}

// GitRoot locates the nearest parent directory containing .git, or returns "".
func GitRoot(ws string) string {
	cur := ws
	for {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

// ProjectName picks package.json name (unscoped) > git root name > workspace dir name.
func ProjectName(ws string, pkg *pkgJSON) string {
	if pkg != nil && strings.TrimSpace(pkg.Name) != "" {
		parts := strings.Split(strings.TrimSpace(pkg.Name), "/")
		return parts[len(parts)-1]
	}
	if root := GitRoot(ws); root != "" {
		return filepath.Base(root)
	}
	return filepath.Base(ws)
}

// DetectBaseURL infers the local dev server URL from vite.config.* or package.json dependencies.
func DetectBaseURL(ws string, pkg *pkgJSON) string {
	matches, _ := filepath.Glob(filepath.Join(ws, "vite.config.*"))
	for _, cfg := range matches {
		if raw, err := os.ReadFile(cfg); err == nil {
			if m := reVitePort.FindSubmatch(raw); len(m) == 2 {
				return fmt.Sprintf("http://localhost:%s", string(m[1]))
			}
		}
	}
	if pkg != nil {
		for _, fp := range frameworkPorts {
			if _, ok := pkg.Dependencies[fp.dep]; ok {
				return fmt.Sprintf("http://localhost:%d", fp.port)
			}
			if _, ok := pkg.DevDependencies[fp.dep]; ok {
				return fmt.Sprintf("http://localhost:%d", fp.port)
			}
		}
	}
	return "http://localhost:3000"
}

// Run executes an idempotent workspace sync.
func Run(opts Options) error {
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}
	logf := func(format string, args ...any) {
		fmt.Fprintf(out, format+"\n", args...)
	}

	ws, err := filepath.Abs(opts.Workspace)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(ws); err == nil {
		ws = resolved
	}
	payload, err := filepath.Abs(opts.Payload)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(payload); err == nil {
		payload = resolved
	}
	if info, err := os.Stat(payload); err != nil || !info.IsDir() {
		return fmt.Errorf("找不到 payload：%s", payload)
	}
	targetRel := opts.TargetDir
	if targetRel == "" {
		targetRel = filepath.Join(".claude", "skills") // skill-lint:allow:no-hardcoded-engine-dir
	}

	pkg := readPkg(ws)
	name := ProjectName(ws, pkg)
	baseURL := DetectBaseURL(ws, pkg)

	link, err := syncLink(ws, payload, targetRel, logf)
	if err != nil {
		return fmt.Errorf("建立連結失敗：%w；請確認 %s 可寫入", err, filepath.Join(ws, targetRel))
	}
	if err := syncDocs(ws, filepath.Join(payload, "templates"), name, baseURL, logf); err != nil {
		return err
	}
	if err := syncAgentDocs(ws, filepath.Join(payload, "templates"), logf); err != nil {
		return err
	}
	checkGitignore(ws, link, logf)
	checkPlaywright(ws, pkg, targetRel, logf)
	logf("\n專案名稱取為「%s」，baseURL 偵測為 %s。請確認 docs/ui-inventory/playwright.config.ts 的 baseURL、locale、timezoneId。", name, baseURL)
	return nil
}

func syncLink(ws, payload, targetRel string, logf func(string, ...any)) (string, error) {
	link := filepath.Join(ws, filepath.FromSlash(targetRel), SkillName)
	if IsLink(link) {
		resolved, err := filepath.EvalSymlinks(link)
		if err == nil && samePath(resolved, payload) {
			if _, statErr := os.Stat(filepath.Join(link, "SKILL.md")); statErr == nil {
				logf("ok    連結  %s", link)
				return link, nil
			}
		}
		if err := RemoveLink(link); err != nil {
			return "", err
		}
		logf("已修復 連結  %s（原本指向過期或斷裂的位置）", link)
	} else if _, err := os.Lstat(link); err == nil {
		bak := filepath.Join(filepath.Dir(link), fmt.Sprintf("%s.bak-%s", SkillName, time.Now().Format("2006-01-02")))
		if err := os.Rename(link, bak); err != nil {
			return "", err
		}
		logf("已把原本的實體資料夾移到 %s", bak)
	}
	if err := MakeLink(link, payload); err != nil {
		return "", err
	}
	logf("已建立 連結  %s -> %s", link, payload)
	return link, nil
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func syncDocs(ws, templatesDir, name, baseURL string, logf func(string, ...any)) error {
	docs := filepath.Join(ws, "docs", "ui-inventory")
	for _, sub := range []string{"states", "screens"} {
		if err := os.MkdirAll(filepath.Join(docs, sub), 0o755); err != nil {
			return err
		}
	}
	for _, item := range skeleton {
		dst := filepath.Join(docs, item.rel)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(templatesDir, item.src))
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(raw), "{name}", name)
		text = strings.ReplaceAll(text, "{baseURL}", baseURL)
		if err := os.WriteFile(dst, []byte(text), 0o644); err != nil {
			return err
		}
		logf("已建立 %s", dst)
	}
	logf("ok    資料夾  %s", docs)
	return nil
}

func upsertBlock(file, block, begin, end, label string, logf func(string, ...any)) error {
	var text string
	if raw, err := os.ReadFile(file); err == nil {
		text = string(raw)
	}
	wrapped := fmt.Sprintf("%s\n%s\n%s", begin, strings.TrimSpace(block), end)
	var updated, action string
	if strings.Contains(text, begin) && strings.Contains(text, end) {
		head, rest, _ := strings.Cut(text, begin)
		_, tail, _ := strings.Cut(rest, end)
		updated = head + wrapped + tail
		action = "已更新"
	} else {
		if strings.TrimSpace(text) != "" {
			updated = strings.TrimRight(text, " \t\r\n") + "\n\n" + wrapped + "\n"
		} else {
			updated = wrapped + "\n"
		}
		action = "已加入"
	}
	if updated == text {
		logf("ok    %s  %s", label, file)
		return nil
	}
	if err := os.WriteFile(file, []byte(updated), 0o644); err != nil {
		return err
	}
	logf("%s %s  %s", action, label, file)
	return nil
}

func agentFiles(folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return []string{filepath.Join(folder, "CLAUDE.md")}
	}
	byUpper := map[string]string{}
	for _, e := range entries {
		if !e.IsDir() {
			byUpper[strings.ToUpper(e.Name())] = filepath.Join(folder, e.Name())
		}
	}
	var found []string
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		if p, ok := byUpper[strings.ToUpper(name)]; ok {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		return []string{filepath.Join(folder, "CLAUDE.md")}
	}
	return found
}

func syncAgentDocs(ws, templatesDir string, logf func(string, ...any)) error {
	raw, err := os.ReadFile(filepath.Join(templatesDir, "agent-block.md"))
	if err != nil {
		return err
	}
	begin := fmt.Sprintf("<!-- %s:begin -->", SkillName)
	end := fmt.Sprintf("<!-- %s:end -->", SkillName)
	for _, f := range agentFiles(ws) {
		if err := upsertBlock(f, string(raw), begin, end, "規則", logf); err != nil {
			return err
		}
	}
	root := GitRoot(ws)
	if root != "" && !samePath(root, ws) {
		rel, err := filepath.Rel(root, ws)
		if err == nil {
			relPosix := filepath.ToSlash(rel)
			pBegin := fmt.Sprintf("<!-- %s:pointer:begin -->", SkillName)
			pEnd := fmt.Sprintf("<!-- %s:pointer:end -->", SkillName)
			pointer := fmt.Sprintf("## 畫面截圖（capturing-journeys）\n\n畫面截圖相關工作在 `%s/` 進行；開始前先讀 `%s/CLAUDE.md` 的 capturing-journeys 規則。", relPosix, relPosix)
			for _, f := range agentFiles(root) {
				if err := upsertBlock(f, pointer, pBegin, pEnd, "根目錄指標", logf); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func checkGitignore(ws, link string, logf func(string, ...any)) {
	root := GitRoot(ws)
	if root == "" {
		return
	}
	relPath, err := filepath.Rel(root, link)
	if err != nil {
		logf("提醒  無法用 git 確認連結是否被忽略，請自行檢查 .gitignore")
		return
	}
	relPosix := filepath.ToSlash(relPath)

	runCheck := func(target string) (int, error) {
		cmd := exec.Command("git", "check-ignore", "-q", target)
		cmd.Dir = root
		err := cmd.Run()
		if err == nil {
			return 0, nil
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return -1, err
	}

	// First probe the link path itself (safe for POSIX symlinks and Windows junctions).
	code, runErr := runCheck(relPosix)
	if runErr == nil && code == 0 {
		logf("ok    連結已被 .gitignore 排除")
		return
	}
	// On Windows junctions (or real dirs), a trailing-slash .gitignore entry ("dir/")
	// matches children inside the junction even when the bare path returns 1.
	if runErr == nil && code == 1 && os.PathSeparator == '\\' {
		if c2, e2 := runCheck(relPosix + "/SKILL.md"); e2 == nil && c2 == 0 {
			logf("ok    連結已被 .gitignore 排除")
			return
		}
	}
	if runErr == nil && code == 1 {
		logf("警告  連結尚未被 git 忽略；Windows 上 git 會把連結指向的內容一起 commit。請在 .gitignore 加入：%s", relPosix)
		return
	}
	logf("提醒  無法用 git 確認連結是否被忽略，請自行檢查 .gitignore")
}

func checkPlaywright(ws string, pkg *pkgJSON, targetRel string, logf func(string, ...any)) {
	if pkg == nil {
		logf("警告  這裡沒有可讀的 package.json；請在前端專案根目錄（package.json 所在）執行 sync")
		return
	}
	ver := pkg.DevDependencies["@playwright/test"]
	if ver == "" {
		ver = pkg.Dependencies["@playwright/test"]
	}
	if ver != "" {
		logf("ok    @playwright/test %s", ver)
	} else {
		logf("警告  缺少 @playwright/test：npm i -D @playwright/test")
		logf("      不想下載瀏覽器的話，不用 npx playwright install；改在 config 的 use 加 channel: 'chrome' 使用本機 Chrome")
	}
	oldLink := filepath.Join(ws, filepath.FromSlash(targetRel), "capturing-screens")
	if _, err := os.Lstat(oldLink); err == nil {
		logf("提醒  偵測到舊的 capturing-screens 連結，與本 skill 互相獨立；確定不再使用時再手動移除")
	}
}
