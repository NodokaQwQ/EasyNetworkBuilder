import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { ENB_ADMIN_TITLE, LITE_ADMIN_TITLE } from "../src/theme/brand.ts";

const source = readFileSync("src/components/DocumentTitle.tsx", "utf8");
const mainSource = readFileSync("src/main.tsx", "utf8");

test("admin and public pages use the expected browser titles", () => {
  const brandSource = readFileSync("src/theme/brand.ts", "utf8");
  assert.match(brandSource, /export const LITE_NAME = "EasyNetworkBuilder"/);
  assert.equal(ENB_ADMIN_TITLE, "ENB");
  assert.equal(LITE_ADMIN_TITLE, ENB_ADMIN_TITLE);
  assert.match(source, /const ADMIN_TITLE = LITE_ADMIN_TITLE/);
  assert.match(source, /const PUBLIC_TITLE = LITE_NAME/);
  assert.match(source, /publicInfo\?\.sitename\?\.trim\(\) \|\| PUBLIC_TITLE/);
  assert.match(source, /pathname\.startsWith\("\/admin\/"\)/);
});

test("initial document, backend rendering and installed app agree with the runtime admin title", () => {
  const index = readFileSync("index.html", "utf8");
  const backend = readFileSync("../backend/web/public/public.go", "utf8");
  assert.equal(index.match(/<title>(.*?)<\/title>/)?.[1], ENB_ADMIN_TITLE);
  assert.equal(index.match(/name="apple-mobile-web-app-title" content="([^"]+)"/)?.[1], ENB_ADMIN_TITLE);
  assert.equal(backend.match(/const adminApplicationTitle = "([^"]+)"/)?.[1], ENB_ADMIN_TITLE);
  const manifest = JSON.parse(readFileSync("public/manifest.json", "utf8"));
  assert.equal(manifest.name, ENB_ADMIN_TITLE);
  assert.equal(manifest.short_name, ENB_ADMIN_TITLE);
});

test("document title handling is mounted for every application route", () => {
  assert.equal(mainSource.match(/<DocumentTitle \/>/g)?.length, 2);
});
