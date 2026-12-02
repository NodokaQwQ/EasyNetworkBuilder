import React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";
import { installFixtures } from "./fixtures";
import "@public-theme/styles/md3.css";
import "./preview.css";

// Install the deny-by-default transport before importing the public RPC client.
installFixtures();
localStorage.setItem("enb-locale", "zh-CN");
const { App } = await import("@public-theme/App");
const { I18nProvider } = await import("@public-theme/i18n/locales");
const { DataProvider } = await import("@public-theme/lib/DataContext");
createRoot(document.getElementById("root")!).render(<MemoryRouter initialEntries={["/"]}><I18nProvider><DataProvider><App /><div className="preview-badge">ENB SOURCE PREVIEW · 虚构演示数据</div></DataProvider></I18nProvider></MemoryRouter>);
