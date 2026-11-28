# Docker 镜像

本 fork 的 `main` 更新后，GitHub Actions 自动构建并发布两个同时支持 Linux amd64 和 arm64 的多架构镜像：

- `ghcr.io/6ccg/artex:latest`
- `ghcr.io/6ccg/artex-egress:latest`

Docker 会自动选择与电脑架构对应的版本，AMD64 和 ARM64 使用相同的镜像名及标签。

Compose 自动加载本仓库的 `docker-compose.override.yml`，使用上述镜像和强制代理网络。
在项目目录更新、启动：

```sh
docker compose pull artex egress
docker compose up -d --no-build
```

PostgreSQL 密码仍放在 `.env` 的 `POSTGRES_PASSWORD`；任务、密钥和数据库保留在原有 Docker 数据卷中。
代理地址在后台系统设置中填写；代理不可用时不会回退直连。

出口使用 Linux nftables TPROXY 将 TCP 和 UDP 交给透明代理，IPv4 和 IPv6
内核转发在容器创建时即关闭。应用使用 Compose 指定的固定出口 MAC 地址。
运行环境需要支持 nftables TPROXY 和策略路由，升级时请同时更新两个镜像及 Compose 配置。
出口健康检查表示本地控制服务已就绪，上游代理仍需在后台配置。
回归测试使用本地 Docker 测试网络，无需外部代理或公网目标：

```sh
docker compose build egress
docker pull python:3.12-alpine
python3 scripts/test-egress-recreate.py ghcr.io/6ccg/artex-egress:latest
```

每次发布也保留 `sha-<8 位提交号>` 标签。需要固定版本时，在 `.env` 设置
`ARTEX_TAG=sha-xxxxxxxx`，两个镜像会使用同一版本。使用默认最新版本时，删除旧的
`ARTEX_TAG=local` 或自定义 `ARTEX_IMAGE` 覆盖项。

需要从本地源码构建时：

```sh
docker compose build artex egress
docker compose up -d --no-build --pull never
```

发布流程只运行在 `6ccg/ARTEX`，使用 GitHub 自动提供的令牌，不需要额外配置发布密钥。
