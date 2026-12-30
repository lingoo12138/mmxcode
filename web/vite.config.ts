import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

// 前端的构建配置。
//
// 产物落到 internal/webui/dist/：Go 那边用 go:embed 把它打进二进制，
// 还是单文件单容器。
//
// 开发的时候（npm run dev）：/api 和 /signin 代理到假数据服务
// （cmd/previewtmp，8793 管理页 / 8794 登录页），改完刷新就看到，
// 不用每次 npm run build 再重编 Go。
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  build: {
    outDir: path.resolve(import.meta.dirname, "../internal/webui/dist"),
    emptyOutDir: true,
    // 产物进的是 Go 的 embed 目录，路径要相对着那个目录算。
    assetsDir: "assets",
  },
  server: {
    port: 8795,
    proxy: {
      "/api": "http://127.0.0.1:8793",
      "/signin": "http://127.0.0.1:8794",
      "/v1": "http://127.0.0.1:8794",
    },
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    css: false,
  },
});
