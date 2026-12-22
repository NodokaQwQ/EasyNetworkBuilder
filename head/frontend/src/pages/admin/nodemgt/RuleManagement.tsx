import { useState, type ComponentProps } from "react";
import { Box, Stack, Tabs, Tab } from "@mui/material";
import SubscriptionTemplates from "./subscriptionTemplates";
import RuleSetLibrary from "./RuleSetLibrary";
import { useRuleMessages } from "./ruleMessages";
import { RULE_TEMPLATE_KINDS } from "./subscriptionClients";

export default function RuleManagement(props: ComponentProps<typeof SubscriptionTemplates>) {
  const tr = useRuleMessages();
  const [tab, setTab] = useState("templates");
  return <Stack spacing={2} sx={{ minWidth: 0 }}>
    <Box sx={{ borderBottom: "1px solid", borderColor: "divider" }}>
      <Tabs value={tab} onChange={(_, value: string) => setTab(value)} variant="scrollable" scrollButtons="auto">
        <Tab value="templates" label={tr.templates} />
        <Tab value="library" label={tr.library} />
      </Tabs>
    </Box>
    {tab === "templates" ? <SubscriptionTemplates {...props} allowedKinds={RULE_TEMPLATE_KINDS} /> : <RuleSetLibrary />}
  </Stack>;
}
