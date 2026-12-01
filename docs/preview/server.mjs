// Serves source components only; never proxies /api to a running Head.
import { fileURLToPath, pathToFileURL } from "node:url";
import path from "node:path";

const root = path.dirname(fileURLToPath(import.meta.url));
const web = path.resolve(root, "../../lite-plus-web");
const dependency = (name) => path.join(web, "node_modules", name);
const { createServer } = await import(pathToFileURL(dependency("vite/dist/node/index.js")));
const { default: react } = await import(pathToFileURL(dependency("@vitejs/plugin-react/dist/index.mjs")));
const server = await createServer({
  configFile: false,
  root,
  cacheDir: dependency(".vite-enb-docs"),
  plugins: [react()],
  resolve: {
    alias: {
      "@": path.join(web, "src"),
      react: dependency("react"),
      "react-dom": dependency("react-dom"),
      "@mui/material": dependency("@mui/material"),
    },
  },
  server: {
    host: "127.0.0.1",
    port: 43879,
    strictPort: true,
    fs: { allow: [web, root] },
  },
});
await server.listen();
console.log("ENB fictional source previews: http://127.0.0.1:43879/?view=network");
