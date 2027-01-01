import page from "./index.html";

const server = Bun.serve({
  hostname: "127.0.0.1",
  port: Number(Bun.env.PORT ?? 3000),
  routes: { "/": page },
  development: { hmr: true },
});

console.log("Oddward", server.url.href);
