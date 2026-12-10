# 内嵌 Web 资源

Head 使用两组独立资源：

- `systemUI`：从 `head/frontend/` 构建的管理后台、终端、初始化、恢复和更新页面，静态资源路径为 `/system-assets/`。
- `bundledThemes`：内置公共监控主题，安装到 `data/theme`。主题选择与默认值由 Head 配置和对应构建版本决定。

公共主题负责监控页；管理页面始终使用系统 UI。自定义 Head、Body HTML 只注入公共页面。

## 正式构建

根目录的 `deploy/easytier/Dockerfile` 构建管理前端和 ENB 主题，将产物复制到内嵌目录后编译 Head。

## 本地构建

在仓库根目录执行：

```sh
npm --prefix head/frontend ci
npm --prefix head/frontend run build
mkdir -p head/backend/web/public/systemUI/dist
cp -a head/frontend/dist/. head/backend/web/public/systemUI/dist/
```

确认以下资源存在，再在 `head/backend/` 编译程序：

```text
web/public/systemUI/dist/index.html
web/public/bundledThemes/Lite-theme/dist/index.html
web/public/bundledThemes/enb-theme/dist/index.html
```

修改 ENB 公共主题后，在 `enb-theme/` 构建；需要同步内嵌主题和生成安装包时运行 `npm run package`。该命令会替换对应的内嵌主题产物，执行前先检查工作区。系统 UI 的编译目录作为本地构建产物保留。
