# capturing-journeys：系統做完之後，沿著使用故事把每一步拍成可長期維護的截圖

[![CI](https://github.com/AcaiHi/capturing-journeys/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/capturing-journeys/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/capturing-journeys)](https://github.com/AcaiHi/capturing-journeys/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

**繁體中文** | [English](README.en.md)

前端系統好不容易做完了，真正磨人的往往是**截圖**：想拍「求解結果」那張，得先登入、建資料、填完表單才看得到；好不容易拍完，回頭補一張才發現前面登入的是林雅婷、後面重拍換成了王小明，日期也對不上；過兩週改了側邊欄，完全不記得哪幾張圖已經過期；想在圖上標 A、B、C 框，介面一改版座標就全跑掉。

這個專案同時是一個**零依賴原生 Go 單檔 CLI（`journey-ctl`）**與 **Agent Skill**，做法很單純：**沿著你的使用故事（`USER_STORY.md`）從頭走到尾，用 Playwright 最小橋接層把每一步拍成尺寸一致、資料連貫的截圖，再由 `journey-ctl` 驗證 manifest、追蹤雙向程式碼依賴、比對差異並繪製智慧避讓標註框**。改版時不用盲目重拍整套，也完全不需要在專案裡裝 Python 或 Pillow。

**目錄**：[它能幫你做什麼](#它能幫你做什麼) · [它怎麼運作](#它怎麼運作雙層架構與零依賴核心) · [實戰演化與實測數據](#實戰演化與實測數據) · [最常用的時機](#最常用的時機) · [下提示的小技巧](#下提示的小技巧) · [進階：自己跑 CLI](#進階自己跑-cli) · [常見問題](#常見問題) · [檔案結構](#檔案結構) · [安裝](#安裝) · [版本演進](CHANGELOG.md)

---

## 它能幫你做什麼

| 你想做的事 | 直接這樣跟 Agent 說 |
|---|---|
| 系統做完了，一次全拍 | 「系統都做完了，幫我依使用故事從頭走到尾把每一步拍下來」 |
| 剛加了一個新功能，快速補拍 | 「幫剛做好的搜尋篩選功能補拍正常、空資料跟錯誤狀態」 |
| 改了共用元件，查哪些圖過期 | 「我改了側邊欄跟系統名稱，幫我查哪些截圖需要重拍」 |
| 局部重拍並看新舊圖差異 | 「把第 3 章重拍，備份舊圖並依差異比例排序給我看」 |
| 幫截圖加上不會跑偏的重點標註 | 「幫求解結果那張標出開始求解按鈕跟違規格數，自動避開文字」 |
| 處理演算法或 AI 等會變的畫面 | 「這幾張求解結果每次重拍都會變，幫我標成 volatile 並說明處理規則」 |
| 拍攝動態過程 | 「AI 逐步回覆看不出過程，改用 Playwright 錄影並轉成全關鍵影格」 |
| 畫面很多，平行加速拍攝 | 「這套系統有 80 幾張圖，幫我拆成幾組子代理平行拍完再合併 manifest」 |

不用背任何參數，用平常講話的方式說就好。Agent 會自動列出待確認的圖清單，等你點頭才開拍，並用 todo 清單逐項勾選回報進度。

---

## 它怎麼運作（雙層架構與零依賴核心）

我們刻意把職責切得一清二楚：**瀏覽器互動與截圖留給前端既有的 Playwright 最小 TypeScript 橋接層（`_shoot.ts`、`_story.ts`、`_backend.ts`）；所有安裝、驗證、依賴分析、像素比對與標註渲染，全部交給原生 Go 單檔 CLI（`journey-ctl`，約 3.77 MB，零 Python / 零 Pillow 依賴）**。

下面這張架構圖由姊妹工具 [AcaiHi/drawing-activity-flows](https://github.com/AcaiHi/drawing-activity-flows)（`actflow`）依宣告式 YAML 直接編譯產生：

![capturing-journeys 雙層架構與拍攝維護管線](docs/diagrams/architecture-zh.png)

> 查看純向量圖檔：[architecture-zh.svg](docs/diagrams/architecture-zh.svg) · [architecture-zh.yaml](docs/diagrams/architecture-zh.yaml)

### 核心替你把關的細節

- **雙向 import 圖過時偵測**：從每張圖的原始碼入口（`entry`）往下展開相依元件與樣式（自動略過 `import type` 與 `node_modules`），同時往上找出渲染它的外殼（`App`、版型、側邊欄）並排除其他頁面入口。改共用外殼時受影響的圖一次列齊，改別頁不會誤報。
- **嚴格 Manifest Schema 把關（`validate`）**：強制檢查 `entry` 必須是真實存在的前端原始碼檔案（攔截誤填 `/login` 路由或中文步驟導致過時偵測靜默失效）、`kind` 與 `stability` 合法枚舉、檢查點前提連通性，以及標註框是否超出視窗範圍。
- **原生 Go 零依賴智慧標註（`annotate`）**：內嵌 Go Bold 字型，跨 Windows / macOS / Linux 渲染一致；每個框自動外擴 `margin` 避免壓到文字，並從 7 個候選方位計算原圖灰階標準差，挑最空白且不與其他標籤重疊的位置落點。
- **明確區分穩定與非確定性畫面（`volatile`）**：演算法結果、LLM 回覆等重拍必然變動的畫面，在清單階段就標記 `volatile`；連跑穩定性檢查時只跑守門斷言，重拍後一定點名請你親眼確認並核對引用其數字的說明。
- **跨平台工作區連結與單功能快拍**：`journey-ctl sync` 在 Windows 使用免管理員權限的 Directory Junction（透過 `os.Lstat` 精準修復斷裂連結），macOS/Linux 使用 symlink，支援 `--target` 安裝至不同 Agent 目錄，並完整吸納第一代 `capturing-screens` 的單功能快拍工作流。

---

## 實戰演化與實測數據

這套工具並非紙上設計，而是從第一代功能導向截圖工具（`capturing-screens`，2026-09-24）起步，歷經多個真實大型前端系統（包含多角色排班系統、媒合管理平台與近 90 張截圖的教學說明書實戰）逐步演化至 `v2.0.0`（完整脈絡見 [CHANGELOG.md](CHANGELOG.md) 與 [evals/eval-record.json](evals/eval-record.json)）：

| 實戰痛點與演進項目 | 舊版（v1.0.0 Python） | 現況（v2.0.0 Go `journey-ctl`） | 對應驗證 |
|---|---|---|---|
| `entry` 誤填路由導致過時偵測靜默失效 | 實戰中 89/89 張圖誤填 URL 或 `kind: static`，腳本靜默回 `{}` 且零警告 | 新增 `validate` 並於 `record`/`check` 自動攔截，非真實檔案或非法枚舉直接報錯 | Issue #1 / PR #2 |
| Hover 浮層拍不到、標註框超界與標籤遮字 | `settle()` 無條件清 hover、未檢視窗邊界、標籤固定左上角常壓字 | `_shoot.ts` 回流 `keepHover`、`writeMarks()` 與視窗越界防呆；7 候選點灰階避讓＋`margin` | Issue #1 / PR #2 |
| 雙腳本＋Python / Pillow＋系統字型依賴 | 拆成 `build.py` 與 `stale.py`，需裝 Python 3.9+ 與 Pillow，Windows 斷裂 Junction 與 POSIX symlink `git check-ignore` 有邊界 bug | 單一 Go 執行檔整合全 10 子命令，零 Python / Pillow 依賴，內嵌字型，修復跨平台連結檢查 | Issue #3 / PR #4 |
| 自動化測試與像素比對效能 | 0 單元測試，逐像素介面 boxing 比對 1280x800 需 17.75 ms / 204 萬次配置 | 全 5 核心套件 **78.7%** 覆蓋率（`-race` 綠燈）；RGBA 零配置比對壓至 **1.17 ms / 0 allocs** | Issue #5 / PR #6 |

### 效能基準測試（Go Micro-Benchmarks）

實測環境：Intel Core i7-14700F, Windows amd64, Go 1.24（可於 `src/` 執行 `go test -run '^$' -bench . -benchmem ./internal/manifest ./internal/imaging` 重現）：

| Benchmark 項目 | 測試負載 | 單次耗時 | 記憶體與配置 |
|---|---|---|---|
| `BenchmarkComparePNG1280` | 兩張 1280x800 PNG 逐像素 RGB 差異比對（零配置 RGBA 快速路徑） | **1.17 ms/op** | **0 B/op**（0 allocs/op） |
| `BenchmarkAnnotatePNG2560` | 2560x1600（2x）截圖繪製 4 個標註框＋灰階標準差智慧避讓＋內嵌字型渲染 | **22.16 ms/op** | 20.49 MB/op（64 allocs/op） |
| `BenchmarkComputeInputsGraph` | 20 頁面＋20 元件＋共用外殼之完整雙向 import 圖解析與 SHA-1 雜湊 | **43.10 ms/op** | 1.72 MB/op（16,542 allocs/op） |
| 編譯後二進位大小（`-ldflags "-s -w"`） | Windows amd64 零依賴單一執行檔（含內嵌字型） | **3.77 MB** | — |

---

## 最常用的時機

### 1. 系統完成後建立完整畫面資產

> 「系統都做完了，幫我依使用故事把登入、建立資料到求解結果完整走一遍拍照，需要標註按鈕的地方一起加上標註」

Agent 會先陪你定好 `USER_STORY.md`、`facts.json` 與圖清單，確認後才開拍，並透過 `journey-ctl validate` 與三連跑確保每張圖都穩定可重現。

### 2. 改版或重構後的精準局部重拍

> 「我剛改了共用導覽列跟幾個表單文案，幫我查哪些截圖過期，只重拍受影響的章節並比較差異」

`journey-ctl check` 會依章節列出過時原因（哪個檔案、哪個事實或環境變了），先 `backup` 備份舊圖、重拍後再由 `compare` 依像素差異排序，舊圖不會被悄悄蓋掉。

### 3. 單一新功能快速補拍（涵蓋原 `capturing-screens` 場景）

> 「我剛加好匯出報表對話框，幫我走單功能快拍模式補拍正常、權限不足跟匯出失敗三個狀態」

不需要重走整套長故事，直接在故事補寫簡短段落、補拍該功能狀態並登錄進同一份 `manifest.json` 與 `inventory.md`。

---

## 下提示的小技巧

- **明確交代主角、單位與日期**：這些事實會集中放進 `facts.json`，全套截圖前後一致，未來改名只改一處。
- **提早說哪些畫面會變**：像演算法排班結果、AI 回覆或即時排行榜，先請 Agent 標成 `volatile`，重拍就不會卡在像素比對。
- **拍 tooltip 或拖曳畫面直接說明**：Agent 會在 `shoot()` 啟用 `keepHover: true` 或搭配 `writeMarks()`，不讓滑鼠歸位把浮層吹掉。
- **不下載 Playwright 瀏覽器也能拍**：直接講「用本機 Chrome 拍」，config 啟用 `channel: 'chrome'` 即可。

---

## 進階：自己跑 CLI

不透過 Agent 也能直接在終端機獨立操作 `journey-ctl`（假設已安裝於 `PATH`）：

```bash
# 1. 安裝到前端專案根目錄（支援 --target .gemini/skills）
journey-ctl sync --workspace .

# 2. 驗證 manifest.json 結構、entry 真實檔案與前提來源
journey-ctl validate

# 3. 拍完後登錄依賴雜湊與標註框（加 --refresh-env 同步刷新全體 env）
journey-ctl record

# 4. 改版後偵測哪些圖過時、備份、比較與智慧標註
journey-ctl check
journey-ctl backup
journey-ctl compare
journey-ctl annotate
journey-ctl inventory
journey-ctl dups
journey-ctl merge      # 合併子代理 _parts/*.manifest.json
journey-ctl --version
```

---

## 常見問題

**Q：一定要先有使用故事嗎？**
完整系統截圖以 `USER_STORY.md` 為起點，沒有的話 Agent 會先和你一起寫。如果只是補拍單一新功能，可以直接走「單功能快拍模式」補寫簡短段落即可。

**Q：還需要裝 Python 或 Pillow 嗎？**
不需要。從 `v2.0.0` 起，安裝、驗證、過時偵測、像素比較與智慧標註全部由原生 Go 單檔 `journey-ctl` 完成，前端專案只需要 Node.js 與 `@playwright/test`。

**Q：假資料會不會很假？**
畫面上的人名、金額、日期集中放在 `facts.json`，一律使用寫實的繁中範例資料（不出現 `test`、`foo`、`123`），真實個資會先去識別化。

**Q：跟第一代 `capturing-screens` 有什麼關係？**
`capturing-journeys` 是從實戰反思第一代 `capturing-screens` 後演化出的第二代主力工具，已完整涵蓋「系統全拍」與「單功能快拍」兩種情境，詳見 [CHANGELOG.md](CHANGELOG.md)。

**Q：在不同作業系統拍的圖會一樣嗎？**
不會完全一樣，Windows 與 Linux 的字型渲染不同。正式手冊的一套圖建議在同一台機器上拍完。

---

## 檔案結構

```text
capturing-journeys/
├── README.md / README.en.md          雙語說明文件
├── CHANGELOG.md                      完整演進史（v0.x screens -> v2.0.0 Go）
├── LICENSE                           MIT 授權條款
├── SKILL.md                          安裝器 Skill 入口（journey-ctl sync）
├── docs/diagrams/                    actflow 編譯之中英文雙版架構圖（YAML/SVG/PNG）
├── evals/                            觸發與回歸評估案例與實測紀錄
├── src/                              純 Go 單檔 CLI 原始碼（journey-ctl）
│   ├── cmd/journey-ctl/main.go       CLI 主程式
│   └── internal/
│       ├── cli/                      子命令路由與旗標解析
│       ├── syncer/                   跨平台 Junction/Symlink 連結與工作區骨架同步
│       ├── manifest/                 Schema 驗證與雙向 import 圖雜湊引擎
│       ├── ops/                      record / check / merge / inventory / dups / backup
│       └── imaging/                  零配置 PNG 差異比對與灰階避讓智慧標註渲染
└── payload/skill/                    連結進前端專案的 capturing-journeys 本體
    ├── SKILL.md                      拍攝與重拍核心工作流
    ├── reference/                    7 份漸進式主題參考文件
    └── templates/                    最小 TypeScript / Playwright 橋接範本
```

---

## 安裝

只需要 **Node.js**（前端專案用 Playwright）與預編譯好的 **`journey-ctl`**（或安裝 Go 1.24 自行安裝至 `PATH`）。

1. **取得本套件**（下載至你的 Agent skills 目錄）：

   ```bash
   git clone https://github.com/AcaiHi/capturing-journeys.git ~/.claude/skills/capturing-journeys-build
   ```

2. **將 `journey-ctl` 放進 `PATH`**：從 [GitHub Releases](https://github.com/AcaiHi/capturing-journeys/releases) 下載對應作業系統的執行檔，重新命名為 `journey-ctl`（Windows 為 `journey-ctl.exe`）並放入系統 `PATH` 目錄（如 `~/.local/bin`、`/usr/local/bin`）；或從原始碼直接安裝至 `$GOPATH/bin`：

   ```bash
   cd ~/.claude/skills/capturing-journeys-build/src
   go install -ldflags "-s -w" ./cmd/journey-ctl
   ```

3. **裝進你的前端專案**（於專案根目錄執行，或直接跟 Agent 說「把 capturing-journeys 裝進這個專案」）：

   ```bash
   journey-ctl sync --workspace . --payload ~/.claude/skills/capturing-journeys-build/payload/skill
   ```

   （若將 `journey-ctl` 放於本套件的 `bin/` 並加入 `PATH`，`--payload` 會自動偵測而無須手動指定。）

4. 確認 `docs/ui-inventory/playwright.config.ts` 的 `baseURL`、`locale` 與 `timezoneId`，若缺 Playwright 則執行 `npm i -D @playwright/test`，然後**開一個新的 session** 即可開始使用。
