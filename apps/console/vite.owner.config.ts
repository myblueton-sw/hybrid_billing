import { loginTracker } from "./owner-session";
import { defineConfig, type ProxyOptions } from "vite";
import consoleConfig from "./vite.config.ts";

const track = loginTracker();
const demo: ProxyOptions = {
  target: "http://127.0.0.1:8850",
  changeOrigin: true,
  configure(proxy) {
    proxy.on("proxyRes", (res, req) => track("demo", res, req));
    proxy.on("proxyReq", (out, req) => {
      const cookies = (req.headers.cookie ?? "").split(";").filter(item => !/^\s*hb_owner\s*=/.test(item));
      if (cookies.length && cookies.join(";").trim()) out.setHeader("cookie", cookies.join(";"));
      else out.removeHeader("cookie");
    });
  },
};

export default defineConfig(async env => {
  if (env.command !== "serve" || env.isPreview) throw new Error("Local console only");
  const base = await (typeof consoleConfig === "function" ? consoleConfig(env) : consoleConfig);
  return {
    ...base,
    define: { ...base.define, __OWNER_CONSOLE__: "true" },
    server: {
      ...base.server, host: "127.0.0.1", port: 5200, strictPort: true,
      proxy: {
        "^/api/owner/(connection|months)$": { target: "http://127.0.0.1:5281", changeOrigin: true },
        "^/api/owner/work(?:/view)?$": { target: "http://127.0.0.1:5282", changeOrigin: true },
        "/api/owner": {
          target: "http://127.0.0.1:8863", changeOrigin: true,
          configure(proxy) {
            proxy.on("proxyRes", (res,req) => track("private",res,req));
          },
        } satisfies ProxyOptions,
        "/api/": demo,
      },
    },
  };
});
