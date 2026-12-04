# Docker 镜像

本 fork 的 `main` 更新后，GitHub Actions 复用上游 release 流程，自动构建并发布支持 Linux `amd64` 和 `arm64` 的多架构镜像：

- `ghcr.io/6ccg/artex:latest`
- `ghcr.io/6ccg/artex-egress:latest`

上游任务沙箱使用主程序仓库的 `runner-`、`worker-` 和 `egress-proxy-` 标签，Compose 会自动选择对应架构镜像。

Compose 默认加载 `docker-compose.override.yml` 以启用强制代理网络（基于 Linux `nftables` TPROXY 与策略路由，容器启动即关闭内核转发，未配置或代理不可用时阻断外网且不回退直连）。

在项目目录更新并启动：

```sh
docker compose --profile build-only pull
docker compose up -d --no-build
```

`.env` 需配置 `POSTGRES_PASSWORD` 与 `ARTEX_RUNNER_TOKEN`（安装和更新脚本会自动生成）。任务、密钥和数据库保留在原有 Docker 数据卷中，全局代理地址在后台系统设置中填写。

每次发布均保留 `sha-<8 位提交号>` 标签。需要固定版本时，可在 `.env` 设置 `ARTEX_TAG=sha-xxxxxxxx`，主程序、出口网关和沙箱镜像将对齐同一版本。

需要从本地源码构建时：

```sh
docker compose --profile build-only build
docker compose up -d --no-build --pull never
```
