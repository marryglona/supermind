# 在宝塔面板中从源码部署 SuperMind

在面板的 **Docker** 页面安装 Docker 服务，在终端运行 `docker compose version` 确认已安装 Compose v2。请使用本项目的源码和 `docker-compose.yml`；宝塔应用商店中的 New-API 是另一个项目，不能用来安装或更新 SuperMind。

## 新安装

1. 准备完整的干净源码目录，确认根目录中有 Dockerfile 所需的 `LICENSE`、`NOTICE` 和 `THIRD-PARTY-LICENSES.md`。若缺少文件，请停止构建。
2. 在网站公开目录之外建立部署目录，将仓库中的 `docker-compose.yml` 复制到这里。`./data` 和 `./logs` 相对于部署目录挂载；不要把运行数据或密码放入 Docker 构建上下文。
3. 在部署目录打开终端，按照 [README 的 Docker Compose 步骤](../../README.md#docker-compose) 设置 `SUPERMIND_BUILD_CONTEXT`（源码绝对路径），在受保护的文件中分别生成 `POSTGRES_PASSWORD` 和 `REDIS_PASSWORD`。建议使用 `openssl rand -hex 32` 分别生成，两者均直接用于连接 URL。不要将含有密码的配置输出粘贴到面板日志。
4. 使用 README 中的 `dc` 命令依次执行 `dc config --quiet`、`dc build supermind` 和 `dc up -d`。执行 `dc ps` 查看状态。默认发布端口为 `3000`；若使用面板的 HTTPS 反向代理，可将映射限制为 `127.0.0.1:3000:3000`，并按 Compose 注释设置安全 Cookie 和受信任的 HTTPS 来源。

## 更新已有部署

先备份数据库、挂载的数据以及现有配置。保留原部署目录、Compose 项目名、卷名和会话/加密密钥，在独立源码目录中准备所需版本并重新构建，不要拉取 `supermind:latest`。

已有 PostgreSQL 卷不会因为修改 `POSTGRES_PASSWORD` 而更新角色密码。若不轮换密码，先将数据库角色和 Redis **当前使用的密码**填入受保护的配置文件；不要为已有数据库重新运行首次安装的生成命令。若使用了旧默认密码或需要轮换，请按 [已有部署迁移步骤](../../README.md#existing-compose-installation) 修改角色密码、重建 Redis 容器并验证，再启动应用。全程保留 `pg_data`，不要执行 `down -v` 或清理卷。更新后通过面板打开应用并确认原有记录仍可访问。
