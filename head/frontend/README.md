# ENB Head 管理前端

管理前端使用 React、TypeScript、MUI 和 Vite，Go 后端位于 [`../backend/`](../backend/)。正式 Head 镜像内嵌本目录的构建产物。

## 开发与检查

使用根 README 推荐的 Node.js 工具链，在本目录执行：

```sh
npm ci
npm test
npm run build
```

构建输出为 `dist/`。本地连接后端和资源复制方式见 [Web 资源说明](../backend/web/public/readme.md)。

## 来源与许可

管理前端使用 [MIT 许可证](LICENSE)。保留上游版权声明，第三方依赖与素材遵循各自许可，详情见 [LICENSING.md](LICENSING.md)。
