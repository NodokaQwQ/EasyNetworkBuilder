import { useEffect } from "react";
import { useLocation } from "react-router-dom";

import { usePublicInfo } from "@/contexts/PublicInfoContext";
import { LITE_ADMIN_TITLE, LITE_NAME } from "@/theme/brand";

const ADMIN_TITLE = LITE_ADMIN_TITLE;
const PUBLIC_TITLE = LITE_NAME;

export default function DocumentTitle() {
  const { pathname } = useLocation();
  const { publicInfo } = usePublicInfo();

  useEffect(() => {
    if (pathname === "/terminal") return;

    const admin = pathname === "/admin" || pathname.startsWith("/admin/") ||
      pathname === "/manage" || pathname.startsWith("/manage/");
    // The response already carries the configured public title. Keep it until
    // site metadata arrives instead of briefly replacing it with a fallback.
    if (!admin && !publicInfo) return;

    document.title =
      admin
        ? ADMIN_TITLE
        : publicInfo?.sitename?.trim() || PUBLIC_TITLE;
  }, [pathname, publicInfo]);

  return null;
}
