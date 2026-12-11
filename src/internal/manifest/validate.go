package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Issue represents a validation or prerequisite error on a screen entry.
type Issue struct {
	ScreenID string
	Message  string
	IsSchema bool
}

// Validate checks manifest schema rules, source entry file existence, box bounds, and prerequisite flow.
func Validate(root string, m *Manifest, facts map[string]any) []Issue {
	var issues []Issue
	seenIDs := make(map[string]bool, len(m.Screens))

	validKindsList := make([]string, 0, len(ValidKinds))
	for k := range ValidKinds {
		validKindsList = append(validKindsList, k)
	}
	sort.Strings(validKindsList)

	for idx, s := range m.Screens {
		sid := s.ID
		if sid == "" {
			sid = fmt.Sprintf("screens[%d]", idx)
			issues = append(issues, Issue{ScreenID: sid, Message: "缺少必填欄位 id", IsSchema: true})
		} else if seenIDs[sid] {
			issues = append(issues, Issue{ScreenID: sid, Message: "重複的畫面 id", IsSchema: true})
		} else {
			seenIDs[sid] = true
		}

		kind := s.EffectiveKind()
		if !ValidKinds[kind] {
			issues = append(issues, Issue{
				ScreenID: sid,
				Message:  fmt.Sprintf("非法 kind: %q（必須為 %s）", kind, strings.Join(validKindsList, ", ")),
				IsSchema: true,
			})
		}

		stab := s.EffectiveStability()
		if !ValidStabilities[stab] {
			issues = append(issues, Issue{
				ScreenID: sid,
				Message:  fmt.Sprintf("非法 stability: %q（必須為 stable 或 volatile）", stab),
				IsSchema: true,
			})
		}

		if kind != "manual" && s.Entry != "" {
			ep := filepath.Join(root, filepath.FromSlash(s.Entry))
			info, err := os.Stat(ep)
			if err != nil || info.IsDir() {
				issues = append(issues, Issue{
					ScreenID: sid,
					Message:  fmt.Sprintf("entry 不是存在的前端原始檔: %q（請填原始碼路徑如 src/pages/Login.tsx，不要填 URL 或中文步驟）", s.Entry),
					IsSchema: true,
				})
			}
		}

		if s.Viewport != nil && s.Viewport.Width > 0 && s.Viewport.Height > 0 && len(s.Boxes) > 0 {
			keys := make([]string, 0, len(s.Boxes))
			for k := range s.Boxes {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				b := s.Boxes[k]
				if b.X < -1 || b.Y < -1 || b.X+b.Width > float64(s.Viewport.Width)+1 || b.Y+b.Height > float64(s.Viewport.Height)+1 {
					issues = append(issues, Issue{
						ScreenID: sid,
						Message:  fmt.Sprintf("標註框 %s 超出視窗可視範圍（viewport=%dx%d）", k, s.Viewport.Width, s.Viewport.Height),
						IsSchema: false,
					})
				}
			}
		}
	}

	issues = append(issues, LintNeeds(m, facts)...)
	return issues
}

// LintNeeds verifies that every screen's checkpoint is declared and every need has a source
// in facts.json, the chapter checkpoint's provides, or an earlier screen's makes in the same chapter.
func LintNeeds(m *Manifest, facts map[string]any) []Issue {
	var issues []Issue
	var curChapter string
	made := map[string]bool{}

	for _, s := range m.Screens {
		ch := s.ChapterString()
		if ch != curChapter {
			curChapter = ch
			made = map[string]bool{}
		}
		if s.Checkpoint != "" {
			if _, ok := m.Checkpoints[s.Checkpoint]; !ok {
				issues = append(issues, Issue{
					ScreenID: s.ID,
					Message:  fmt.Sprintf("檢查點未宣告: %s", s.Checkpoint),
				})
			}
		}
		avail := map[string]bool{}
		for k := range facts {
			avail[k] = true
		}
		if cp, ok := m.Checkpoints[s.Checkpoint]; ok {
			for _, p := range cp.Provides {
				avail[p] = true
			}
		}
		for k := range made {
			avail[k] = true
		}
		for _, need := range s.Needs {
			if !avail[need] {
				issues = append(issues, Issue{
					ScreenID: s.ID,
					Message:  fmt.Sprintf("前提無來源: %s", need),
				})
			}
		}
		for _, mk := range s.Makes {
			made[mk] = true
		}
	}
	return issues
}

// SchemaErrors filters Validate results down to blocking schema/path errors.
func SchemaErrors(issues []Issue) []Issue {
	var out []Issue
	for _, is := range issues {
		if is.IsSchema {
			out = append(out, is)
		}
	}
	return out
}
