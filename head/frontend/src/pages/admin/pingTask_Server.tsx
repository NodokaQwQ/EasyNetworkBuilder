import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useIsMobile } from "@/hooks/use-mobile";
import { AdminMobileCardStack, AdminMobileListCard } from "@/components/admin/AdminMobileListCard";
import { useNodeDetails } from "@/contexts/NodeDetailsContext";
import { usePingTask, type PingTask } from "@/contexts/PingTaskContext";
import {
  AppDialogContent, Button, Dialog, Flex, IconButton } from "@/components/admin/ui";
import { MoreHorizontal } from "@/components/admin/muiIcons";
import { Server } from "@/components/admin/muiIcons";
import Flag from "@/components/Flag";
import React from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Selector } from "@/components/Selector";
import {
  AdminPagination,
  useAdminPagination,
} from "@/components/admin/AdminPagination";

// 服务器视图：按服务器聚合展示其绑定的任务，并可快速增删绑定
export const ServerView = ({
  pingTasks,
  search,
}: {
  pingTasks: PingTask[];
  search: string;
}) => {
  const { t } = useTranslation();
  const { nodeDetail } = useNodeDetails();
  const filteredNodes = React.useMemo(() => {
    const keyword = search.trim().toLowerCase();
    if (!keyword) return nodeDetail;

    return nodeDetail.filter((node) => {
      if (String(node.name || "").toLowerCase().includes(keyword)) return true;

      return pingTasks.some(
        (task) =>
          task.clients?.includes(node.uuid) &&
          [task.name, task.target].some((value) =>
            String(value || "")
              .toLowerCase()
              .includes(keyword),
          ),
      );
    });
  }, [nodeDetail, pingTasks, search]);
  const isMobile = useIsMobile();
  const { page, setPage, pageItems, pageSize, setPageSize } =
    useAdminPagination(filteredNodes);

  React.useEffect(() => setPage(1), [search, setPage]);

  return (
    <>
      {isMobile ? (
        <AdminMobileCardStack>
          {pageItems.map((n) => (
            <ServerRow
              key={n.uuid}
              nodeUuid={n.uuid}
              nodeName={n.name}
              nodeRegion={n.region}
              pingTasks={pingTasks}
              asCard
            />
          ))}
        </AdminMobileCardStack>
      ) : (
      <div className="admin-responsive-table-wrap min-w-0 overflow-hidden">
      <Table container={false} className="admin-responsive-table table-fixed w-full min-w-0">
        <TableHeader>
          <TableRow>
            <TableHead className="w-[22%]">{t("common.server")}</TableHead>
            <TableHead className="max-w-0">{t("ping.task")}</TableHead>
            <TableHead className="w-[56px]">{t("common.action")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {pageItems.map((n) => (
            <ServerRow
              key={n.uuid}
              nodeUuid={n.uuid}
              nodeName={n.name}
              nodeRegion={n.region}
              pingTasks={pingTasks}
            />
          ))}
        </TableBody>
      </Table>
      </div>
      )}
      <AdminPagination
        page={page}
        total={filteredNodes.length}
        pageSize={pageSize}
        onPageChange={setPage}
        onPageSizeChange={setPageSize}
        summary={false}
      />
    </>
  );
};

const ServerRow: React.FC<{
  nodeUuid: string;
  nodeName: string;
  nodeRegion?: string;
  pingTasks: PingTask[];
  asCard?: boolean;
}> = ({ nodeUuid, nodeName, nodeRegion, pingTasks, asCard = false }) => {
  const { t } = useTranslation();
  const { refresh } = usePingTask();
  const [open, setOpen] = React.useState(false);
  const [saving, setSaving] = React.useState(false);

  // 当前服务器拥有的任务集合
  const ownedTasks = React.useMemo(
    () => pingTasks.filter((t) => t.clients?.includes(nodeUuid)),
    [pingTasks, nodeUuid]
  );

  // 编辑状态（所选任务 id 集合）
  const [selectedIds, setSelectedIds] = React.useState<string[]>(
    () => ownedTasks.filter((t) => t.id !== undefined).map((t) => String(t.id))
  );

  // 若任务或服务器改变，重置选择
  React.useEffect(() => {
    setSelectedIds(
      ownedTasks.filter((t) => t.id !== undefined).map((t) => String(t.id))
    );
  }, [ownedTasks]);

  const handleSave = () => {
    setSaving(true);
    // 收集需要更新的任务（ membership 发生变化 ）
    const toUpdate = pingTasks
      .filter((task) => task.id !== undefined && !task.return_route_task_id)
      .filter((task) => {
        const hasBefore = !!task.clients?.includes(nodeUuid);
        const hasAfter = selectedIds.includes(String(task.id));
        return hasBefore !== hasAfter; // 仅当变化才提交
      })
      .map((task) => {
        const hasAfter = selectedIds.includes(String(task.id));
        const current = new Set(task.clients || []);
        if (hasAfter) current.add(nodeUuid);
        else current.delete(nodeUuid);
        return {
          id: task.id,
          name: task.name,
          type: task.type,
          target: task.target!,
          default_on: task.default_on || false,
          clients: Array.from(current),
          interval: task.interval,
        };
      });

    if (toUpdate.length === 0) {
      setOpen(false);
      setSaving(false);
      return;
    }

    fetch("/api/admin/ping/edit", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ tasks: toUpdate }),
    })
      .then((res) => {
        if (!res.ok)
          return res.json().then((d) => {
            throw new Error(d?.message || t("common.error"));
          });
        return res.json();
      })
      .then(() => {
        toast.success(t("common.updated_successfully"));
        setOpen(false);
        refresh();
      })
      .catch((e) => toast.error(e.message))
      .finally(() => setSaving(false));
  };

  const taskNames =
    ownedTasks.length > 0
      ? ownedTasks.map((task) => task.name).join("、")
      : "";
  const taskValue = (
    <div className="min-w-0 overflow-hidden">
      <div
        className="truncate whitespace-nowrap leading-5"
        title={taskNames || undefined}
      >
        {taskNames || (
          <span className="text-muted-foreground">{t("common.none")}</span>
        )}
      </div>
    </div>
  );
  const taskBindDialog = (
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <Dialog.Trigger>
        <IconButton variant="ghost" className="shrink-0">
          <MoreHorizontal size={16} />
        </IconButton>
      </Dialog.Trigger>
      <AppDialogContent maxWidth="450px">
        <Dialog.Title>
          {t("common.server")} - {nodeName}
        </Dialog.Title>
        <div className="mt-2">
          <Selector
            value={selectedIds}
            onChange={setSelectedIds}
            items={[...pingTasks.filter((task) => task.id !== undefined && !task.return_route_task_id)]}
            getId={(task) => String(task.id)}
            getLabel={(task) => (
              <span className="text-sm">
                {task.name}
                {task.default_on && (
                  <span className="ml-2 text-xs text-accent-11">
                    {t("ping.default_on_short")}
                  </span>
                )}
                <span className="ml-2 text-xs text-[var(--md-sys-color-on-surface-variant)]">
                  {task.type}/{task.interval}s
                </span>
              </span>
            )}
            headerLabel={t("ping.task")}
            searchPlaceholder={t("common.search", { defaultValue: "Search" })}
            filterItem={(item, keyword) =>
              String(item.name).toLowerCase().includes(keyword.toLowerCase())
            }
          />
        </div>
        <Flex gap="2" justify="end" className="mt-4">
          <Dialog.Close>
            <Button
              variant="soft"
              color="gray"
              type="button"
              onClick={() => setOpen(false)}
            >
              {t("common.cancel")}
            </Button>
          </Dialog.Close>
          <Button onClick={handleSave} disabled={saving}>
            {t("common.save")}
          </Button>
        </Flex>
      </AppDialogContent>
    </Dialog.Root>
  );
  const serverIdentity = (
    <div className="flex min-w-0 items-center gap-2">
      <span className="inline-flex size-7 shrink-0 items-center justify-center text-muted-foreground">
        {nodeRegion ? <Flag flag={nodeRegion} compact /> : <Server size={17} />}
      </span>
      <span className="min-w-0 truncate font-medium">{nodeName}</span>
    </div>
  );

  if (asCard) {
    return (
      <AdminMobileListCard
        title={serverIdentity}
        cells={[[t("ping.task"), taskValue]]}
        actions={<div className="admin-card-actions">{taskBindDialog}</div>}
      />
    );
  }

  return (
    <TableRow>
      <TableCell className="max-w-0" data-label={t("common.server")}>{serverIdentity}</TableCell>
      <TableCell className="max-w-0 overflow-hidden" data-label={t("ping.task")}>
        {taskValue}
      </TableCell>
      <TableCell className="w-[56px] overflow-hidden" data-label={t("common.action")}>
        {taskBindDialog}
      </TableCell>
    </TableRow>
  );
};
