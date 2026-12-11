package ops

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/AcaiHi/capturing-journeys/internal/manifest"
)

// CommonOptions holds shared flags for manifest/screen operations.
type CommonOptions struct {
	IDs        string
	Chapter    string
	RefreshEnv bool
	MaxReasons int
	Out        io.Writer
	ErrOut     io.Writer
}

func (o CommonOptions) out() io.Writer {
	if o.Out != nil {
		return o.Out
	}
	return os.Stdout
}

func (o CommonOptions) errOut() io.Writer {
	if o.ErrOut != nil {
		return o.ErrOut
	}
	return os.Stderr
}

func parseIDSet(ids string) map[string]bool {
	if strings.TrimSpace(ids) == "" {
		return nil
	}
	out := map[string]bool{}
	for _, p := range strings.Split(ids, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out[p] = true
		}
	}
	return out
}

type chapterGroup struct {
	Chapter string
	Screens []manifest.Screen
}

func byChapter(screens []manifest.Screen) []chapterGroup {
	order := []string{}
	groups := map[string][]manifest.Screen{}
	for _, s := range screens {
		ch := s.ChapterString()
		if _, exists := groups[ch]; !exists {
			order = append(order, ch)
		}
		groups[ch] = append(groups[ch], s)
	}
	out := make([]chapterGroup, 0, len(order))
	for _, ch := range order {
		out = append(out, chapterGroup{Chapter: ch, Screens: groups[ch]})
	}
	return out
}

// Validate checks manifest schema, source entries, and prerequisites.
func Validate(c *manifest.Context, opts CommonOptions) error {
	m, err := c.LoadManifest()
	if err != nil {
		return err
	}
	facts, err := manifest.LoadFacts(c.FactsPath)
	if err != nil {
		return err
	}
	issues := manifest.Validate(c.Root, m, facts)
	if len(issues) == 0 {
		fmt.Fprintf(opts.out(), "manifest 驗證通過（共 %d 張圖）。\n", len(m.Screens))
		return nil
	}
	fmt.Fprintf(opts.errOut(), "manifest 驗證失敗，發現 %d 個問題：\n", len(issues))
	for _, is := range issues {
		fmt.Fprintf(opts.errOut(), "  %s: %s\n", is.ScreenID, is.Message)
	}
	return fmt.Errorf("manifest 驗證未通過（%d 個問題）", len(issues))
}

func sameKeySet(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

// Record merges screens/*.meta.json and updates dependency hashes in manifest.json.
func Record(c *manifest.Context, opts CommonOptions) error {
	m, err := c.LoadManifest()
	if err != nil {
		return err
	}
	facts, err := manifest.LoadFacts(c.FactsPath)
	if err != nil {
		return err
	}
	schemaErrs := manifest.SchemaErrors(manifest.Validate(c.Root, m, facts))
	if len(schemaErrs) > 0 {
		fmt.Fprintln(opts.errOut(), "錯誤：manifest 結構或 entry 路徑有誤，已中止登錄：")
		for _, is := range schemaErrs {
			fmt.Fprintf(opts.errOut(), "  %s: %s\n", is.ScreenID, is.Message)
		}
		return fmt.Errorf("manifest 驗證失敗")
	}

	idxByID := make(map[string]int, len(m.Screens))
	for i, s := range m.Screens {
		idxByID[s.ID] = i
	}
	wanted := parseIDSet(opts.IDs)
	metaFiles, _ := filepath.Glob(filepath.Join(c.ScreensDir, "*.meta.json"))
	sort.Strings(metaFiles)

	n := 0
	for _, metaPath := range metaFiles {
		base := filepath.Base(metaPath)
		sid := strings.TrimSuffix(base, ".meta.json")
		if wanted != nil && !wanted[sid] {
			continue
		}
		idx, ok := idxByID[sid]
		if !ok {
			fmt.Fprintf(opts.out(), "警告：%s 有 meta 但不在 manifest，先把它加進 manifest 再 record\n", sid)
			continue
		}
		s := &m.Screens[idx]
		if opts.Chapter != "" && s.ChapterString() != opts.Chapter {
			continue
		}
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			return err
		}
		var meta manifest.MetaFile
		if err := json.Unmarshal(raw, &meta); err != nil {
			return fmt.Errorf("%s 不是合法的 JSON：%w", base, err)
		}
		info, err := os.Stat(metaPath)
		if err != nil {
			return err
		}

		freshMeta := s.RecordedAt == ""
		if !freshMeta {
			if recTime, err := time.ParseInLocation("2006-01-02T15:04:05", s.RecordedAt, time.Local); err == nil {
				freshMeta = info.ModTime().After(recTime)
			} else if recTime, err := time.Parse(time.RFC3339, s.RecordedAt); err == nil {
				freshMeta = info.ModTime().After(recTime)
			} else {
				freshMeta = true
			}
		}

		newInputs := c.ComputeInputs(*s, facts)
		prevInputs := s.Inputs
		manifestChanged := prevInputs == nil ||
			!sameKeySet(prevInputs.Files, newInputs.Files) ||
			!sameKeySet(prevInputs.Facts, newInputs.Facts) ||
			(opts.RefreshEnv && prevInputs.Env != newInputs.Env)

		if wanted == nil && opts.Chapter == "" && !freshMeta && !manifestChanged {
			continue
		}

		s.TextHash = meta.TextHash
		if meta.Viewport != nil {
			s.Viewport = meta.Viewport
		}
		if len(meta.Boxes) > 0 {
			s.Boxes = meta.Boxes
		} else {
			s.Boxes = nil
		}
		s.Inputs = newInputs
		s.RecordedAt = time.Now().Format("2006-01-02T15:04:05")
		if s.Entry == "" {
			fmt.Fprintf(opts.out(), "提醒：%s 沒有 entry，程式碼變更偵測不到\n", sid)
		}
		n++
	}

	if err := manifest.Save(c.ManifestPath, m); err != nil {
		return err
	}
	fmt.Fprintf(opts.out(), "已登錄 %d 張圖\n", n)
	if n == 0 {
		fmt.Fprintln(opts.out(), "沒有需要登錄的圖：重拍時要帶 --update-snapshots 才會更新 meta；或用 --ids / --chapter / --refresh-env 指定")
	}
	return nil
}

// StaleReasons compares current code, facts, and env hashes against recorded inputs for one screen.
func StaleReasons(c *manifest.Context, s manifest.Screen, facts map[string]any) []string {
	if s.Inputs == nil {
		return []string{"尚未登錄（拍完要執行 record）"}
	}
	var reasons []string
	if s.Entry != "" {
		ep := filepath.Join(c.Root, filepath.FromSlash(s.Entry))
		if info, err := os.Stat(ep); err != nil || info.IsDir() {
			reasons = append(reasons, fmt.Sprintf("entry 原始檔不存在: %s（請填真實程式碼路徑，不要填 URL）", s.Entry))
		}
	}
	curFiles := c.ScreenFiles(s)
	for _, p := range manifest.SortedKeys(s.Inputs.Files) {
		h := s.Inputs.Files[p]
		curH, exists := curFiles[p]
		if !exists {
			fp := filepath.Join(c.Root, filepath.FromSlash(p))
			if abs, err := filepath.Abs(fp); err == nil {
				if resolved, rerr := filepath.EvalSymlinks(abs); rerr == nil {
					abs = resolved
				}
				if c.EntriesAll[abs] {
					if fh, herr := manifest.FileHash(abs); herr == nil && fh == h {
						continue
					}
				}
			}
			reasons = append(reasons, fmt.Sprintf("檔案已移除或不再被引用: %s", p))
		} else if curH != h {
			reasons = append(reasons, fmt.Sprintf("檔案變更: %s", p))
		}
	}
	for _, p := range manifest.SortedKeys(curFiles) {
		if _, ok := s.Inputs.Files[p]; !ok {
			reasons = append(reasons, fmt.Sprintf("新增相依檔案: %s", p))
		}
	}
	for _, k := range manifest.SortedKeys(s.Inputs.Facts) {
		h := s.Inputs.Facts[k]
		val, exists := facts[k]
		if !exists {
			reasons = append(reasons, fmt.Sprintf("事實已移除: %s", k))
		} else if manifest.ValueHash(val) != h {
			reasons = append(reasons, fmt.Sprintf("事實變更: %s", k))
		}
	}
	for _, k := range s.Needs {
		if _, inFacts := facts[k]; inFacts {
			if _, inRec := s.Inputs.Facts[k]; !inRec {
				reasons = append(reasons, fmt.Sprintf("新增事實依賴: %s", k))
			}
		}
	}
	if s.Inputs.Env != c.EnvHash() {
		reasons = append(reasons, "環境變更（config、Playwright 版本，或共用的 _backend/_story/_shoot）")
	}
	return reasons
}

// Check reports stale screens by chapter, chain/derivedFrom propagation, schema issues, and volatile notices.
func Check(c *manifest.Context, opts CommonOptions) error {
	m, err := c.LoadManifest()
	if err != nil {
		return err
	}
	facts, err := manifest.LoadFacts(c.FactsPath)
	if err != nil {
		return err
	}
	maxReasons := opts.MaxReasons
	if maxReasons <= 0 {
		maxReasons = 6
	}

	var shown []manifest.Screen
	shownIDs := map[string]bool{}
	for _, s := range m.Screens {
		if opts.Chapter == "" || s.ChapterString() == opts.Chapter {
			shown = append(shown, s)
			shownIDs[s.ID] = true
		}
	}

	stale := map[string][]string{}
	for _, s := range shown {
		if s.EffectiveKind() == "manual" {
			continue
		}
		if r := StaleReasons(c, s, facts); len(r) > 0 {
			stale[s.ID] = r
		}
	}

	direct := map[string]bool{}
	for sid := range stale {
		direct[sid] = true
	}
	for _, s := range m.Screens {
		if s.EffectiveKind() == "manual" {
			continue
		}
		if s.Chain != "" {
			var mates []string
			for _, t := range m.Screens {
				if t.Chain == s.Chain && direct[t.ID] && t.ID != s.ID {
					mates = append(mates, t.ID)
				}
			}
			if len(mates) > 0 {
				stale[s.ID] = append(stale[s.ID], fmt.Sprintf("同一 chain（%s）的圖過時: %s，這條只能整條重拍", s.Chain, strings.Join(mates, ", ")))
			}
		}
		var src []string
		for _, d := range s.DerivedFrom {
			if direct[d] {
				src = append(src, d)
			}
		}
		if len(src) > 0 {
			stale[s.ID] = append(stale[s.ID], fmt.Sprintf("引用的圖過時，說明裡的數字或文字要重新核對: %s", strings.Join(src, ", ")))
		}
	}

	if len(stale) == 0 {
		fmt.Fprintln(opts.out(), "沒有偵測到過時的圖。")
	} else {
		for _, g := range byChapter(shown) {
			var hit []manifest.Screen
			for _, s := range g.Screens {
				if _, ok := stale[s.ID]; ok {
					hit = append(hit, s)
				}
			}
			if len(hit) == 0 {
				continue
			}
			fmt.Fprintf(opts.out(), "第 %s 章：%d/%d 張可能過時\n", g.Chapter, len(hit), len(g.Screens))
			for _, s := range hit {
				tag := ""
				if s.EffectiveStability() == "volatile" {
					tag = "  [volatile，重拍後須人工過目]"
				}
				fmt.Fprintf(opts.out(), "  %s%s\n", s.ID, tag)
				rs := stale[s.ID]
				limit := len(rs)
				if limit > maxReasons {
					limit = maxReasons
				}
				for i := 0; i < limit; i++ {
					fmt.Fprintf(opts.out(), "    - %s\n", rs[i])
				}
				if s.Entry == "" {
					fmt.Fprintln(opts.out(), "    - 沒有 entry，程式碼變更偵測不到")
				}
			}
		}
		fmt.Fprintf(opts.out(), "\n共 %d 張可能過時。check 是預測，沒列出的圖仍可偶爾整套跑一次把關。\n", len(stale))
	}

	var problems []manifest.Issue
	for _, p := range manifest.Validate(c.Root, m, facts) {
		if opts.Chapter == "" || shownIDs[p.ScreenID] {
			problems = append(problems, p)
		}
	}
	if len(problems) > 0 {
		fmt.Fprintln(opts.out(), "\nSchema 與前提檢查：")
		for _, p := range problems {
			fmt.Fprintf(opts.out(), "  %s: %s\n", p.ScreenID, p.Message)
		}
	}

	var vol []string
	for _, s := range shown {
		if s.EffectiveStability() == "volatile" {
			vol = append(vol, s.ID)
		}
	}
	if len(vol) > 0 {
		fmt.Fprintf(opts.out(), "\nvolatile 的圖（%d 張）：重拍後請使用者人工確認，並核對引用其數字或文字的說明：\n", len(vol))
		fmt.Fprintf(opts.out(), "  %s\n", strings.Join(vol, ", "))
	}
	return nil
}

// Merge appends subagent draft manifests under _parts/*.manifest.json into manifest.json.
func Merge(c *manifest.Context, opts CommonOptions) error {
	m, err := c.LoadManifest()
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, s := range m.Screens {
		known[s.ID] = true
	}
	parts, _ := filepath.Glob(filepath.Join(c.UI, "_parts", "*.manifest.json"))
	sort.Strings(parts)

	var added, skipped []string
	for _, f := range parts {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var screens []manifest.Screen
		if err := json.Unmarshal(raw, &screens); err != nil {
			var wrapper struct {
				Screens []manifest.Screen `json:"screens"`
			}
			if werr := json.Unmarshal(raw, &wrapper); werr != nil {
				return fmt.Errorf("%s 不是合法的 JSON：%w", filepath.Base(f), err)
			}
			screens = wrapper.Screens
		}
		for _, s := range screens {
			if known[s.ID] {
				skipped = append(skipped, s.ID)
				continue
			}
			m.Screens = append(m.Screens, s)
			known[s.ID] = true
			added = append(added, s.ID)
		}
	}

	sort.SliceStable(m.Screens, func(i, j int) bool {
		ci, cj := m.Screens[i].ChapterString(), m.Screens[j].ChapterString()
		ni, erri := strconv.Atoi(ci)
		nj, errj := strconv.Atoi(cj)
		if erri == nil && errj == nil {
			return ni < nj
		}
		if erri == nil {
			return true
		}
		if errj == nil {
			return false
		}
		return ci < cj
	})

	if err := manifest.Save(c.ManifestPath, m); err != nil {
		return err
	}
	addedStr := "無"
	if len(added) > 0 {
		addedStr = strings.Join(added, ", ")
	}
	fmt.Fprintf(opts.out(), "已合併 %d 張圖：%s\n", len(added), addedStr)
	if len(skipped) > 0 {
		fmt.Fprintf(opts.out(), "略過 %d 張（id 已在 manifest）：%s\n", len(skipped), strings.Join(skipped, ", "))
	}
	fmt.Fprintln(opts.out(), "合併後請執行 validate 與 record，並確認草稿沒有重複或衝突的 id。")
	return nil
}

// Inventory renders docs/ui-inventory/inventory.md from manifest.json.
func Inventory(c *manifest.Context, opts CommonOptions) error {
	m, err := c.LoadManifest()
	if err != nil {
		return err
	}
	title := m.Title
	if title == "" {
		title = filepath.Base(c.Root)
	}
	lines := []string{
		fmt.Sprintf("# 畫面清單 — %s", title),
		"",
		"由 manifest.json 產生，請勿手動編輯；要改請改 manifest 後重新執行 `journey-ctl inventory`。",
		"",
	}
	extra := 0
	for _, g := range byChapter(m.Screens) {
		chTitle := ""
		for _, s := range g.Screens {
			if s.ChapterTitle != "" {
				chTitle = s.ChapterTitle
				break
			}
		}
		header := strings.TrimSpace(fmt.Sprintf("## 第 %s 章 %s", g.Chapter, chTitle))
		lines = append(lines, header, "")
		for _, s := range g.Screens {
			kind := s.EffectiveKind()
			if kind == "setup" || kind == "extra" {
				if kind == "extra" {
					extra++
				}
				continue
			}
			caption := s.Caption
			if caption == "" {
				caption = s.ID
			}
			lines = append(lines, fmt.Sprintf("### %s", caption))
			if kind == "manual" {
				reason := s.ManualReason
				if reason == "" {
					reason = "無法自動截圖"
				}
				lines = append(lines, fmt.Sprintf("（需手動截圖：%s）", reason))
			} else {
				annName := s.ID + ".annotated.png"
				imgName := s.ID + ".png"
				if _, err := os.Stat(filepath.Join(c.ScreensDir, annName)); err == nil {
					imgName = annName
				}
				lines = append(lines, fmt.Sprintf("![%s](screens/%s)", caption, imgName))
			}
			if s.Desc != "" {
				lines = append(lines, s.Desc)
			}
			if s.Warn != "" {
				lines = append(lines, fmt.Sprintf("警告：%s", s.Warn))
			}
			if s.EffectiveStability() == "volatile" {
				by := "volatile"
				if len(s.VolatileBy) > 0 {
					by = strings.Join(s.VolatileBy, ", ")
				}
				lines = append(lines, fmt.Sprintf("註：此圖重拍時內容不固定（%s）。", by))
			}
			lines = append(lines, "")
		}
	}
	if extra > 0 {
		lines = append(lines, fmt.Sprintf("另有 %d 張「只拍不放」的圖，見 manifest.json。", extra), "")
	}
	outPath := filepath.Join(c.UI, "inventory.md")
	if err := os.WriteFile(outPath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(opts.out(), "已產生 %s\n", outPath)
	return nil
}

// Dups finds PNG screenshots with identical byte hashes.
func Dups(c *manifest.Context, opts CommonOptions) error {
	pngs, _ := filepath.Glob(filepath.Join(c.ScreensDir, "*.png"))
	sort.Strings(pngs)
	groups := map[string][]string{}
	var order []string
	for _, p := range pngs {
		name := filepath.Base(p)
		if strings.HasSuffix(name, ".annotated.png") {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		h := manifest.SHA16(raw)
		if _, exists := groups[h]; !exists {
			order = append(order, h)
		}
		groups[h] = append(groups[h], name)
	}
	found := false
	for _, h := range order {
		if len(groups[h]) > 1 {
			found = true
			fmt.Fprintf(opts.out(), "完全相同: %s\n", strings.Join(groups[h], ", "))
		}
	}
	if !found {
		fmt.Fprintln(opts.out(), "沒有像素完全相同的圖。")
		return nil
	}
	fmt.Fprintln(opts.out(), "確認這些是否拍到了同一個畫面（原因有兩種：重複拍同一個畫面，或其中一張拍錯頁）。")
	return nil
}

// Backup copies existing screens/*.png (excluding annotated PNGs) to docs/ui-inventory/.before/.
func Backup(c *manifest.Context, opts CommonOptions) error {
	dst := filepath.Join(c.UI, ".before")
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	pngs, _ := filepath.Glob(filepath.Join(c.ScreensDir, "*.png"))
	sort.Strings(pngs)
	n := 0
	for _, p := range pngs {
		name := filepath.Base(p)
		if strings.HasSuffix(name, ".annotated.png") {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, name), raw, 0o644); err != nil {
			return err
		}
		n++
	}
	fmt.Fprintf(opts.out(), "已備份 %d 張圖到 %s\n", n, dst)
	return nil
}
