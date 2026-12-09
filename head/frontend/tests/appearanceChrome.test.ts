import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  APPEARANCE_CHROME_DARK,
  APPEARANCE_CHROME_LIGHT,
  appearanceChromeColor,
} from "../src/theme/appearanceChrome.ts";

test("admin appearance chrome matches the header, not the brand accent", () => {
  assert.equal(APPEARANCE_CHROME_LIGHT, "#F9F8FC");
  assert.equal(APPEARANCE_CHROME_DARK, "#111118");
  assert.equal(appearanceChromeColor(false), APPEARANCE_CHROME_LIGHT);
  assert.equal(appearanceChromeColor(true), APPEARANCE_CHROME_DARK);

  const html = readFileSync("index.html", "utf8");
  const main = readFileSync("src/main.tsx", "utf8");
  const css = readFileSync("src/global.css", "utf8");
  const chrome = readFileSync("src/components/admin/shell/ChromeActions.tsx", "utf8");
  const cards = readFileSync("src/components/admin/DashboardPanels.tsx", "utf8");
  const theme = readFileSync("src/theme/createAppTheme.ts", "utf8");

  assert.match(html, /theme-color" content="#F9F8FC"/);
  assert.match(html, /isDark \? "#111118" : "#F9F8FC"/);
  assert.match(html, /:where\(html\)\s*\{\s*background: #F9F8FC/);
  assert.match(html, /:where\(html.dark\)\s*\{\s*background: #111118/);
  assert.doesNotMatch(html, /theme-color" content="#0E86DD"/);
  assert.match(main, /flushSync/);
  assert.match(main, /applyAppearanceChrome/);
  assert.doesNotMatch(css, /lite-appearance-instant/);
  assert.match(
    chrome,
    /<Sun[\s\S]*size-\[18px\] rotate-0 scale-100 dark:-rotate-90 dark:scale-0[\s\S]*reduceMotion \? "transition-none" : "transition-transform"/,
  );
  assert.match(
    chrome,
    /<Moon[\s\S]*absolute size-\[18px\] rotate-90 scale-0 dark:rotate-0 dark:scale-100[\s\S]*reduceMotion \? "transition-none" : "transition-transform"/,
  );
  assert.match(cards, /transition-\[border-color\]/);
  assert.doesNotMatch(cards, /km-admin-surface p-3 transition-colors/);
  assert.match(
    theme,
    /MuiOutlinedInput:[\s\S]*transition:\s*`border-color \$\{MD3_MOTION\.durationShort\} \$\{MD3_MOTION\.easingStandard\}, box-shadow \$\{MD3_MOTION\.durationShort\} \$\{MD3_MOTION\.easingStandard\}`/,
  );
  assert.match(theme, /&:-webkit-autofill, &:-webkit-autofill:hover/);
  assert.match(theme, /WebkitBoxShadow: `0 0 0 100px \$\{isLight \? INPUT_FILL : INPUT_FILL_DARK\} inset`/);
});
