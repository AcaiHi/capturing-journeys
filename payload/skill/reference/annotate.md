# 標註

標註圖另存為 `screens/<id>.annotated.png`，**原圖不改**。框的位置來自拍攝時記錄的元素位置，版面移動後重拍，框會自動跟著元素走。

## 流程

1. spec 在 `shoot` 傳入要標註的元素，key 為標籤字母或編號：

   ```ts
   await shoot(page, '030-solver-result', {
     marks: { A: page.getByRole('button', { name: '開始求解' }), B: page.getByText('違規格數') },
   });
   ```

   - 若要拍 hover / focus 浮層（提示框、展開選單），加 `keepHover: true`，避免 `settle()` 清掉浮層。
   - 若因拖曳中途等情境無法走 `shoot()`，拍完後直接呼叫 `await writeMarks(page, '<id>', { ... })` 補寫 `<id>.meta.json`。
   - `shoot()` 與 `writeMarks()` 會自動檢查每個標註元素是否落在視窗可視範圍內，超出邊界會直接報錯，避免拍完才發現框跑出畫面。

2. 執行 `record` 把 `screens/<id>.meta.json` 的元素位置與 `viewport` 合併進 manifest。
3. 執行 `annotate` 依 `boxes` 產生標註圖。只重做部分圖時加 `--ids a,b`。

## 樣式預設與智慧避讓

- 預設樣式（以 2560 寬的 2x 圖為基準）：框線寬 `width: 9`、標籤字級 `font: 36`、外擴邊距 `margin: 4`（CSS 像素，避免框線壓到元素裡的字）。
- 不用紅色。預設色序：藍紫 `#4C3BCF`、橘 `#E8801A`、藍 `#2A7DE1`、深紫 `#5B2A86`、洋紅 `#C2185B`、暗金 `#B8860B`。
- 同一個字母在整份文件裡固定一種顏色。
- 專案要改樣式，在 `docs/ui-inventory/annotate.style.json` 覆寫：`{"width": 9, "font": 40, "margin": 4, "colors": ["#4C3BCF", ...]}`。
  `width` 與 `font` 的單位是**圖片像素**，`margin` 為 CSS 像素（自動乘倍率）。
- **智慧標籤避讓**：每個框會從 7 個候選方位（左上外、右上外、左側、右側、左下外、右下外、左上內）中，避開超出邊界與已擺放的其他標籤，並計算該區域原圖灰階標準差，自動挑底下畫面最空白的位置落點。

## 注意

- 元素位置是 CSS 像素；`annotate` 會優先依 `meta.json` / manifest 記錄的 `viewport.width` 推算縮放倍率（次選才解析 `playwright.config.ts`，支援單行與多行格式）。
- 產出後打開幾張檢查框有沒有對到元素、有沒有遮住重要內容。
