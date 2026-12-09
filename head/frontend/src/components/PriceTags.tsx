import { Badge, Flex } from "@/components/admin/ui";
import { useTranslation } from "react-i18next";
import { currencyForDisplay } from "@/lib/currency";
import { remainingExpiryDays } from "@/utils/billing";
import { formatExpiryLocalDisplay } from "@/lib/expiryDateTime";

const PriceTags = ({
  price = 0,
  billing_cycle = 30,
  currency = "￥",
  expired_at,
  expiry_timezone,
  tags = "",
  ip4 = "",
  ip6 = "",
  className,
  ...props
}: {
  expired_at?: string | number | null;
  expiry_timezone?: string | null;
  price?: number;
  billing_cycle?: number;
  currency?: string;
  tags?: string;
  ip4?: any;
  ip6?: any;
} & React.ComponentProps<typeof Flex>) => {
  const [t] = useTranslation();

  if (price == 0) {
    return (
      <Flex gap="1" {...props} wrap="wrap" className={className}>
        <CustomTags tags={tags} />
      </Flex>
    );
  }

  const expirationDays = remainingExpiryDays(expired_at);
  const isFree = price == -1;
  const displayPrice = Number.isInteger(price)
    ? String(price)
    : price.toFixed(2).replace(/0+$/, "").replace(/\.$/, "");
  const cycleLabel = (() => {
    if (billing_cycle >= 27 && billing_cycle <= 32) {
      return t("common.monthly");
    } else if (billing_cycle >= 87 && billing_cycle <= 95) {
      return t("common.quarterly");
    } else if (billing_cycle >= 175 && billing_cycle <= 185) {
      return t("common.semi_annual");
    } else if (billing_cycle >= 360 && billing_cycle <= 370) {
      return t("common.annual");
    } else if (billing_cycle >= 720 && billing_cycle <= 750) {
      return t("common.biennial");
    } else if (billing_cycle >= 1080 && billing_cycle <= 1150) {
      return t("common.triennial");
    } else if (billing_cycle >= 1800 && billing_cycle <= 1850) {
      return t("common.quinquennial");
    } else if (billing_cycle == -1) {
      return t("common.once");
    }
    return `${billing_cycle} ${t("nodeCard.time_day")}`;
  })();
  const priceLabel = isFree
    ? t("common.free")
    : `${currencyForDisplay(currency)}${displayPrice}/${cycleLabel}`;

  return (
    <Flex gap="1" wrap="wrap" {...props} className={className}>
      {ip4 && (
        <Badge size="1" variant="soft" className="text-sm" color="green">
          <label className="flex justify-center items-center gap-1 text-xs">
            <div className="border-2 rounded-4xl border-[var(--ops-color-healthy)]"></div>
            V4
          </label>
        </Badge>
      )}

      {ip6 && (
        <Badge size="1" variant="soft" className="text-sm" color="green">
          <label className="flex justify-center items-center gap-1 text-xs">
            <div className="border-2 rounded-4xl border-[var(--ops-color-healthy)]"></div>
            V6
          </label>
        </Badge>
      )}

      <Badge color="blue" size="1" variant="soft" className="text-sm">
        <label className="text-xs">{priceLabel}</label>
      </Badge>
      <Badge
        color={(() => {
          if (expirationDays === null) {
            return "green";
          } else if (expirationDays <= 7) {
            return "red";
          } else if (expirationDays <= 15) {
            return "orange";
          } else {
            return "green";
          }
        })()}
        size="1"
        variant="soft"
        className="text-sm"
      >
        <label
          className="text-xs"
          title={
            expirationDays === null
              ? undefined
              : formatExpiryLocalDisplay(expired_at, expiry_timezone) || undefined
          }
        >
          {(() => {
            if (expirationDays === null) {
              return t("common.long_term");
            } else if (expirationDays <= 0) {
              return t("common.expired");
            } else {
              return t("common.expired_in", {
                days: expirationDays,
              });
            }
          })()}
        </label>
      </Badge>
      <CustomTags tags={tags} />
    </Flex>
  );
};

export const CustomTags = ({ tags }: { tags?: string }) => {
  if (!tags || tags.trim() === "") {
    return <></>;
  }
  const tagList = tags.split(";").filter((tag) => tag.trim() !== "");
  const colors: Array<
    | "ruby"
    | "gray"
    | "gold"
    | "bronze"
    | "brown"
    | "yellow"
    | "amber"
    | "orange"
    | "tomato"
    | "red"
    | "crimson"
    | "pink"
    | "plum"
    | "purple"
    | "violet"
    | "indigo"
    | "blue"
    | "cyan"
    | "teal"
    | "jade"
    | "green"
    | "grass"
    | "lime"
    | "mint"
    | "sky"
  > = [
    "ruby",
    "gray",
    "gold",
    "bronze",
    "brown",
    "yellow",
    "amber",
    "orange",
    "tomato",
    "red",
    "crimson",
    "pink",
    "plum",
    "purple",
    "violet",
    "indigo",
    "blue",
    "cyan",
    "teal",
    "jade",
    "green",
    "grass",
    "lime",
    "mint",
    "sky",
  ];

  // 解析带颜色的标签
  const parseTagWithColor = (tag: string) => {
    const colorMatch = tag.match(/<(\w+)>$/);
    if (colorMatch) {
      const color = colorMatch[1].toLowerCase();
      const text = tag.replace(/<\w+>$/, "");
      const resolved = color === "iris" ? "blue" : color;
      if (colors.includes(resolved as any)) {
        return { text, color: resolved as (typeof colors)[number] };
      }
    }
    return { text: tag, color: null };
  };

  return (
    <>
      {tagList.map((tag, index) => {
        const { text, color } = parseTagWithColor(tag);
        const badgeColor = color || colors[index % colors.length];

        return (
          <Badge
            key={index}
            color={badgeColor}
            variant="soft"
            className="text-sm"
          >
            <label className="text-xs">{text}</label>
          </Badge>
        );
      })}
    </>
  );
};

export default PriceTags;
