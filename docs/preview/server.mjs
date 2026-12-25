// Serves source components only; never proxies /api to a running Head.
import { fileURLToPath, pathToFileURL } from "node:url";
import { existsSync, readFileSync } from "node:fs";
import path from "node:path";

const root = path.dirname(fileURLToPath(import.meta.url));
const web = path.resolve(root, "../../head/frontend");
const theme = path.resolve(root, "../../enb-theme");
const dependency = (name) => path.join(web, "node_modules", name);
const { createServer } = await import(pathToFileURL(dependency("vite/dist/node/index.js")));
const { default: react } = await import(pathToFileURL(dependency("@vitejs/plugin-react/dist/index.mjs")));
const { default: tailwind } = await import(pathToFileURL(dependency("@tailwindcss/vite/dist/index.mjs")));
const server = await createServer({
  configFile: false,
  root,
  publicDir: path.join(theme, "public"),
  cacheDir: dependency(".vite-enb-docs"),
  plugins: [
    {
      name: "preview-head-assets",
      configureServer(viteServer) {
        viteServer.middlewares.use("/assets/flags", (req, res, next) => {
          const name = path.basename((req.url || "").split("?")[0]);
          const file = path.join(web, "public/assets/flags", name);
          if (name.endsWith(".svg") && existsSync(file)) {
            res.setHeader("Content-Type", "image/svg+xml");
            res.end(readFileSync(file));
            return;
          }
          next();
        });
      },
    },
    { name: "preview-theme-alias", enforce: "pre", async resolveId(source, importer) {
    if (source.startsWith(web + "/src/") && importer?.startsWith(theme + "/")) {
      return this.resolve(path.join(theme, "src", source.slice((web + "/src/").length)), importer, { skipSelf: true });
    }
  } }, react(), tailwind()],
  resolve: {
    alias: {
      "@": path.join(web, "src"),
      "@public-theme": path.join(theme, "src"),
      react: dependency("react"),
      "react-dom": dependency("react-dom"),
      "react-router-dom": dependency("react-router-dom"),
      recharts: dependency("recharts"),
      "@mui/material": dependency("@mui/material"),
    },
  },
  server: {
    host: "127.0.0.1",
    port: 43879,
    strictPort: true,
    fs: { allow: [web, root, theme] },
  },
});
await server.listen();
console.log("ENB fictional source previews: http://127.0.0.1:43879/?view=network");
