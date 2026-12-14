package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/AcaiHi/capturing-journeys/internal/imaging"
	"github.com/AcaiHi/capturing-journeys/internal/manifest"
	"github.com/AcaiHi/capturing-journeys/internal/ops"
	"github.com/AcaiHi/capturing-journeys/internal/syncer"
)

type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, ",") }
func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// Run executes the CLI command with given args, version string, and output streams.
func Run(args []string, version string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	cmd := args[0]
	if cmd == "-h" || cmd == "--help" || cmd == "help" {
		printUsage(stdout)
		return 0
	}
	if cmd == "-v" || cmd == "--version" || cmd == "-version" || cmd == "version" {
		fmt.Fprintf(stdout, "journey-ctl %s\n", version)
		return 0
	}

	if cmd == "sync" {
		return runSync(args[1:], stdout, stderr)
	}

	valid := map[string]bool{
		"validate": true, "record": true, "check": true, "merge": true,
		"inventory": true, "dups": true, "backup": true, "compare": true, "annotate": true,
	}
	if !valid[cmd] {
		fmt.Fprintf(stderr, "錯誤：未知子命令 %q\n\n", cmd)
		printUsage(stderr)
		return 2
	}

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	uiDir := fs.String("ui", "docs/ui-inventory", "ui-inventory 資料夾（相對於 --root）")
	rootDir := fs.String("root", ".", "原始碼根目錄（package.json 所在）")
	var aliases stringSlice
	fs.Var(&aliases, "alias", "路徑別名，例如 @=src（可重複）")
	ids := fs.String("ids", "", "只處理這些 id（逗號分隔）")
	chapter := fs.String("chapter", "", "只處理這一章")
	refreshEnv := fs.Bool("refresh-env", false, "record 時同步刷新全體 env 雜湊")
	maxReasons := fs.Int("max-reasons", 6, "check 每張圖最多列幾條原因")

	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	ctx, err := manifest.NewContext(*rootDir, *uiDir, aliases)
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	opts := ops.CommonOptions{
		IDs:        *ids,
		Chapter:    *chapter,
		RefreshEnv: *refreshEnv,
		MaxReasons: *maxReasons,
		Out:        stdout,
		ErrOut:     stderr,
	}

	switch cmd {
	case "validate":
		err = ops.Validate(ctx, opts)
	case "record":
		err = ops.Record(ctx, opts)
	case "check":
		err = ops.Check(ctx, opts)
	case "merge":
		err = ops.Merge(ctx, opts)
	case "inventory":
		err = ops.Inventory(ctx, opts)
	case "dups":
		err = ops.Dups(ctx, opts)
	case "backup":
		err = ops.Backup(ctx, opts)
	case "compare":
		_, err = imaging.Compare(ctx, stdout)
	case "annotate":
		_, err = imaging.Annotate(ctx, *ids, stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	return 0
}

func runSync(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	workspace := fs.String("workspace", ".", "目標前端工作區根目錄")
	payload := fs.String("payload", "", "capturing-journeys payload/skill 路徑（預設自動偵測）")
	target := fs.String("target", ".claude/skills", "工作區內的 skills 相對路徑（例如 .claude/skills 或 .gemini/skills）") // skill-lint:allow:no-hardcoded-engine-dir
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	payloadDir := *payload
	if payloadDir == "" {
		payloadDir = detectPayloadDir()
	}
	if err := syncer.Run(syncer.Options{
		Workspace: *workspace,
		Payload:   payloadDir,
		TargetDir: *target,
		Out:       stdout,
	}); err != nil {
		fmt.Fprintf(stderr, "錯誤：%v\n", err)
		return 1
	}
	return 0
}

func detectPayloadDir() string {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			exe = resolved
		}
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "..", "payload", "skill"),
			filepath.Join(exeDir, "payload", "skill"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "payload", "skill"),
			filepath.Join(cwd, "..", "payload", "skill"),
		)
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return filepath.Join("payload", "skill")
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "journey-ctl — capturing-journeys 跨平台單檔 CLI（零 Python / Pillow 依賴）\n\n用法：\n"+
		"  journey-ctl sync [--workspace DIR] [--target .claude/skills] [--payload DIR]\n"+ // skill-lint:allow:no-hardcoded-engine-dir
		`  journey-ctl <validate|record|check|merge|inventory|dups|backup|compare|annotate> [選項]
  journey-ctl --version

常用選項：
  --root DIR        前端專案根目錄（預設 .）
  --ui DIR          ui-inventory 目錄（預設 docs/ui-inventory）
  --alias K=V       路徑別名，例如 @=src（可重複指定）
  --ids A,B         只處理指定的畫面 id
  --chapter N       只處理指定章節
  --refresh-env     record 時同步刷新全體 env 雜湊
  --max-reasons N   check 每張圖最多列出幾條原因（預設 6）`)
}
