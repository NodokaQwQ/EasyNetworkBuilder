export const telegramSections = ["inbounds", "outbounds", "routes", "users"] as const;

// Presentation only. AdminGuard and the normal ENB session authorize every page.
export function isTelegramMiniApp({ pathname, search }: Pick<Location, "pathname" | "search">) {
  return new URLSearchParams(search).get("mini") === "telegram" &&
    telegramSections.some((section) => pathname === `/admin/nodemgt/${section}`);
}

export function prepareTelegramMiniApp() {
  if (!isTelegramMiniApp(window.location)) return;
  const { pathname, search, hash } = window.location;
  if (hash.startsWith("#tgWebApp")) {
    window.history.replaceState(window.history.state, "", pathname + search);
  }

  // Use the native bridge without loading third-party JavaScript into the admin page.
  const host = window as Window & {
    TelegramWebviewProxy?: { postEvent: (event: string, data: string) => void };
    external: { notify?: (message: string) => void };
  };
  for (const eventType of ["web_app_ready", "web_app_expand"]) {
    try {
      if (host.TelegramWebviewProxy) host.TelegramWebviewProxy.postEvent(eventType, "{}");
      else host.external?.notify?.(JSON.stringify({ eventType, eventData: {} }));
    } catch {
      // A WebView without a working bridge can still render the normal forms.
    }
  }
}
