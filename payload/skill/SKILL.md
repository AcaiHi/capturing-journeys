---
name: capturing-journeys
description: >
  在前端系統完成後，依使用故事（USER_STORY）從頭走到尾（或單功能快拍模式補拍新功能），把每一步畫面拍成尺寸一致、資料寫實的截圖，並由單一 Go CLI（journey-ctl）驗證 manifest、記錄程式碼與資料依賴、偵測過時畫面與繪製智慧避讓標註框。每個畫面是一個可重跑的 Playwright 測試。當使用者說「幫我把整個系統完整截圖」「依使用故事走一遍拍照」「系統做完了要拍畫面」「幫這個功能補拍截圖」「重拍截圖」「截圖過期了嗎」「改了元件哪些圖要重拍」「標註截圖」時使用。不適用於驗證業務邏輯的功能性 E2E 測試（例如「驗證結帳會成功下單」）。
---

# capturing-journeys

目標：系統完成後，沿著使用故事走完整個系統，產出 **尺寸一致、資料連貫、可局部重拍** 的截圖，以及由原生 Go CLI（`journey-ctl`）維護的依賴 manifest。

```text
docs/ui-inventory/
├─ USER_STORY.md            使用故事（拍攝的起點，圖序由它決定）
├─ facts.json               畫面上出現的人名、日期、數量，單一來源
├─ manifest.json            每張圖的類型、穩定性、依賴、視窗與標註框
├─ inventory.md             由 manifest 產生的圖片清單（不手寫）
├─ playwright.config.ts     視窗大小 x 倍率 = 圖片尺寸
├─ states/
│  ├─ _shoot.ts             shoot() / writeMarks()：拍整頁、檢查越界、寫 meta
│  ├─ _story.ts             讀 facts.json，定義各檢查點的資料狀態
│  ├─ _backend.ts           共用的後端 mock（需要時）
│  └─ <chapter>.spec.ts     每章一個檔，每個畫面一個 test()
└─ screens/<id>.png         截圖（另有 <id>.meta.json、<id>.annotated.png）
```

## 工具路徑（零 Python / Pillow 依賴）

所有指令皆在前端工作區根目錄執行，Playwright 一律加 `-c docs/ui-inventory`：

- **PowerShell (Windows)**：`$JCTL = "$HOME\.agents-hub\skills\capturing-journeys-build\bin\journey-ctl.exe"`（未用 `.agents-hub` 則改用 `"$HOME\.claude\skills\capturing-journeys-build\bin\journey-ctl.exe"`）
- **Bash / macOS / Linux**：`JCTL="$HOME/.claude/skills/capturing-journeys-build/bin/journey-ctl"`

目錄：[拍攝](#拍攝複製這份-todo-清單並逐項勾選) · [重拍](#重拍複製這份-todo-清單) · [何時問使用者](#要停下來問使用者的時機) · [發現 app 問題](#發現-app-問題) · [注意事項](#注意事項) · [更多](#更多)

## 拍攝：複製這份 todo 清單並逐項勾選

```text
拍攝進度：
- [ ] 1. 故事：讀或撰寫 USER_STORY.md（單功能補拍可走輕量模式）
- [ ] 2. 清單：導出圖清單、寫 manifest.json 並跑 journey-ctl validate，等使用者確認
- [ ] 3. 環境：選資料來源與檢查點，把事實放進 facts.json
- [ ] 4. 拍攝：寫 spec 並拍攝（靜態圖或錄影）
- [ ] 5. 驗收：逐張看圖、連跑 3 次、journey-ctl dups 查重複圖
- [ ] 6. 登錄：journey-ctl record、annotate、inventory
- [ ] 7. 回報：列出警告、volatile 的圖、略過的圖
```

**1. 故事** — 沒有 `USER_STORY.md` 就先和使用者一起寫；若只需補拍單一新功能，照 [reference/story.md](reference/story.md) 的「單功能快拍模式」執行。

**2. 清單** — 逐項列出 id、一句中文圖說、`kind`（必為 `main | sub | extra | manual | setup`）、`stability`（`stable | volatile`），等使用者確認後才拍；非互動或預先確認時視為已確認。
確認後寫入 `manifest.json`，其中 `entry` **必須填真實的前端原始碼檔案路徑**（例如 `src/pages/Schedule.tsx`，不可填 URL 或中文步驟），並立即跑 `journey-ctl validate` 驗證結構與前提來源。欄位定義見 [reference/stale.md](reference/stale.md)。

**3. 環境** — 決定資料來源（真實系統、有狀態 mock 或簡單 mock）。畫面上的人名、日期、數字一律從 `facts.json` 讀，並確認 `playwright.config.ts` 的 `baseURL`、`channel: 'chrome'` 與 `webServer`。細節見 [reference/environment.md](reference/environment.md)。

**4. 拍攝** — 直接 import `states/_shoot.ts`、`_story.ts`、`_backend.ts`；範本見 `.claude/skills/capturing-journeys/templates/state.spec.ts`。規則：
- 每個畫面一個 `test('<id>：<圖說>')`，`<id>` 為 kebab-case，全專案唯一。
- 一律用 `shoot(page, '<id>')` 拍整個視窗，不拍 `fullPage` 或單一元素；內容在下方先用 `scrollInto()` 捲過去。
- 拍 hover / focus 浮層加 `keepHover: true`；拖曳中途直接拍後補呼叫 `writeMarks(page, '<id>', marks)`。
- 拍之前先斷言這個畫面獨有的元素（防轉址拍錯頁）；文字若出現在頁首或側邊欄加 `exact: true`。
- 定位順序：`getByRole` / `getByText` / `getByLabel`，其次 `getByTestId`，不用 CSS class。
- `marks` 傳入 Locator 由拍攝當下實測座標並自動檢查是否超出視窗可視範圍。
- 拍不到的畫面（原生對話框、選檔視窗、跨網域 iframe）用 `test.skip` 並標 `kind: "manual"`。
- 動態過程改用錄影（[reference/recording.md](reference/recording.md)）；平行派子代理見 [reference/delegating.md](reference/delegating.md)。

指令：`npx playwright test -c docs/ui-inventory states/<chapter>.spec.ts --update-snapshots --retries=0`

**5. 驗收** — 逐張打開 PNG 確認畫面與寫實資料；不加 `--update-snapshots` 連跑 3 次確認零 flaky（volatile 圖此時只跑守門斷言，是否正確一律人工看圖）；跑 `journey-ctl dups` 抓重複圖。細節見 [reference/stability.md](reference/stability.md)。

**6. 登錄** — 依序執行 `journey-ctl record`、`journey-ctl annotate`（需要標註時，見 [reference/annotate.md](reference/annotate.md)）、`journey-ctl inventory`。

**7. 回報** — 列出新增、略過與警告，並**明確點出每一張 volatile 的圖**提醒人工確認。

## 重拍：複製這份 todo 清單

```text
重拍進度：
- [ ] 1. 偵測：journey-ctl check，依章節看過時原因與 schema 檢查
- [ ] 2. 備份：journey-ctl backup（存到 .before/）
- [ ] 3. 重拍：先刪要重拍的 PNG，再 --update-snapshots --retries=0 重拍受影響章節
- [ ] 4. 比較：journey-ctl compare，依像素差異比例排序
- [ ] 5. 看圖：打開差異大的圖與所有 volatile 的圖確認
- [ ] 6. 把關：不帶 --update-snapshots 整套跑一次，失敗者補進重拍範圍
- [ ] 7. 登錄：journey-ctl record、annotate、inventory
- [ ] 8. 回報：點名需要使用者過目的圖（volatile 與差異大的）
```

非互動執行不省略步驟（第 5、6 步照做，需確認的圖寫在第 8 步回報）：
- 順序固定：先 `backup`，再只刪要重拍的 `screens/<id>.png`（不動 `.meta.json` 與 `.annotated.png`），最後重拍（`--update-snapshots` 不會覆蓋差異低於容許值的舊圖）。
- 單張重拍：刪該 PNG，`-g <id> --update-snapshots --retries=0`，再 `record` 與 `annotate`。
- 範圍以 `check` 為起點；過時超過一半或改了全站外殼就直接整套重拍。
- `check` 是預測而非保證（看不到 spec 斷言、未匯入資源），因此第 6 步整套不帶 `--update-snapshots` 跑一次由 `textHash` 把關。

## 要停下來問使用者的時機

- 圖清單完成時（第 2 步，確認後才拍）。
- 故事缺資訊（主角、單位、日期、要完成什麼）、啟動指令或 port 不明、資料來源選擇。
- 想固定演算法亂數種子或修改 app 行為。
- 重拍完成後：volatile 的圖與差異大的圖請使用者過目。

## 發現 app 問題

- 畫面暴露 app 本身的 bug：照實拍，在 spec 加 `// BUG:` 註解，manifest 填 `warn`，回報並詢問要不要修，不擅自改 app 程式。
- 唯一可直接做的 app 改動是不影響行為的定位輔助（如 `aria-label`），做了就在回報逐條列出檔案與原因。

## 注意事項

- 看到 `A snapshot doesn't exist ... writing actual`：先刪 PNG 再重拍的正常現象。
- 看到 `[mock] 未處理: GET ...`：畫面不需要該請求可忽略，畫面有缺才補 mock。
- 字型渲染隨作業系統不同，同一套圖盡量在同一台機器拍完；Canvas / WebGL / 影片用 `mask` 遮蓋。
- 改 spec 用 Edit 工具或整檔重寫，不要用腳本切字串。
- 不要 `cd` 進 `.claude/skills/capturing-journeys` 連結再用 `../` 回去（會解析到本體實體路徑而跑偏）。

## 更多

- 故事、清單與單功能快拍：[reference/story.md](reference/story.md)
- 資料來源、檢查點、mock：[reference/environment.md](reference/environment.md)
- 穩定性與拍前整理：[reference/stability.md](reference/stability.md)
- manifest 與過時偵測：[reference/stale.md](reference/stale.md)
- 錄影：[reference/recording.md](reference/recording.md)
- 標註：[reference/annotate.md](reference/annotate.md)
- 派子代理：[reference/delegating.md](reference/delegating.md)
