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

每次发布也保留 `sha-<8 位提交号>` 标签。需要固定版本时，在 `.env` 设置
`ARTEX_TAG=sha-xxxxxxxx`，两个镜像会使用同一版本。使用默认最新版本时，删除旧的
`ARTEX_TAG=local` 或自定义 `ARTEX_IMAGE` 覆盖项。

需要从本地源码构建时：

```sh
docker compose build artex egress
docker compose up -d --no-build --pull never
```

发布流程只运行在 `6ccg/ARTEX`，使用 GitHub 自动提供的令牌，不需要额外配置发布密钥。
