// Keep protocol codes intact; translate only their presentation.
export function taskStatusLabel(status: string): string {
  return ({ running: "执行中", succeeded: "已完成", failed: "执行失败", interrupted: "已中断", rolled_back: "已恢复旧版本", rollback_failed: "恢复失败，请检查宿主机" } as Record<string, string>)[status] || "状态待确认";
}

export function taskStageLabel(stage: string): string {
  const labels: Record<string, string> = {
    preflight: "检查操作条件", inspect: "检查目标状态", deploy: "部署 Node", complete: "已完成",
    queued: "等待执行", pulling: "拉取镜像", downloading: "下载并校验", stopping: "停止服务", backing_up: "备份数据", starting: "启动服务",
    rolling_back: "恢复旧版本与数据", interrupted: "任务已中断", health_check: "检查服务状态", switching: "切换版本",
    ssh: "连接 SSH", compose: "更新 Compose", pull: "拉取镜像", verify: "验证部署结果",
    release_check: "检查兼容版本", image_acquisition: "获取 Node 镜像", registration: "登记 Node",
    awaiting_agent: "等待 Node 上线", online: "Node 已上线", pause: "停止 Node", paused: "Node 已停止", resume: "恢复 Node",
    node_update_preflight: "检查升级条件", node_update_awaiting_agent: "等待 Node 重新上线",
    node_update_state: "保存升级状态", node_update_complete: "升级完成",
    node_update_rollback: "恢复旧版本", node_update_manual_recovery: "等待人工恢复", node_update_rolled_back: "旧版本已恢复",
    easytier_preflight: "检查部署条件", easytier_install: "安装 EasyTier", easytier_verify: "验证网络连通",
    easytier_config: "更新网络配置", easytier_environment: "准备部署环境", easytier_identity: "更新网络身份",
    easytier_adopt: "登记受管实例", easytier_recover: "恢复网络配置",
    easytier_remove_node: "停止受管 Node", easytier_stop_node: "停止受管 Node", easytier_delete_node: "删除 Node 记录",
    easytier_delete_host: "删除 Head 服务器记录", easytier_clean_peers: "清理其他服务器 peer", easytier_stop_target: "停止目标 EasyTier", easytier_removed: "虚拟内网成员已移除",
  };
  return labels[stage] || "查看任务详情";
}

export function containerStateLabel(state: string): string {
  return ({ running: "运行中", exited: "已停止", paused: "已暂停", restarting: "重启中", created: "已创建", removing: "删除中", dead: "异常" } as Record<string, string>)[state] || "状态未知";
}

export function containerActionLabel(action: string): string {
  return ({
    "image-pull": "拉取镜像", "image-remove": "删除镜像", "network-create": "创建网络", "network-remove": "删除网络",
    "volume-create": "创建数据卷", "volume-remove": "删除数据卷", "compose-create": "创建 Compose 项目", "compose-apply": "应用 Compose 配置",
    "container-exec": "执行容器命令", "container-start": "启动容器", "container-stop": "停止容器", "container-restart": "重启容器",
    "container-pause": "暂停容器", "container-unpause": "恢复容器", "container-remove": "删除容器（保留卷）",
  } as Record<string, string>)[action] || "容器操作";
}
