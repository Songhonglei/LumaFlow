# Luma Flow 自托管

[English quick start](#english-quick-start)

## 快速开始

在 Linux 上准备 Docker Engine 29（containerd 镜像存储）、Docker Compose v2 和 Python 3。下面的命令按架构安装 [v0.4.0 推荐版](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.4.0)。[完整依赖](lumaflow-dependencies.md)

```bash
(
  set -eu
  case "$(uname -m)" in
    x86_64) arch=x86_64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo '不支持此 Linux 架构' >&2; exit 1 ;;
  esac
  release=https://github.com/Songhonglei/LumaFlow/releases/download/v0.4.0
  bundle="lumaflow-v0.4.0-standard-linux-$arch"
  curl -fLO "$release/$bundle.tar.gz"
  curl -fLO "$release/SHA256SUMS"
  sha256sum --ignore-missing -c SHA256SUMS
  tar -xzf "$bundle.tar.gz"
  cd "$bundle"
  bash scripts/lumaflow.sh install
)
```

需要从源码构建时，检出发布标签后运行 `bash scripts/lumaflow.sh up`，并准备 Git 及构建依赖。

1. 打开 [业务工作台](http://127.0.0.1:8090/work/)，在空数据库上创建首个管理员。使用独立浏览器会话创建复核账号。
2. 创建空间，在「配置 → 成员」添加复核账号。进入「配置 → 流程」，选择「从模板创建 → 月结异常检查」。
3. 在「财务复核」节点选择复核账号。试跑时填写账期和主体，并上传 [合成 CSV](../e2e/lumaflow/sample-balances.csv)。预期发现一条异常，科目 `1001`、余额 `-2.50`、原始第 2 行。
4. 返回流程设计后发布。在「配置 → 工作台配置」新建工作台并加入流程，回到「工作台」提交。复核账号在「待我处理」查看异常并批准，经办人可在「我发起的」查看结果。

「材料审核」模板可按「补件」和「已补齐」运行不同分支。演示也可以用独立前台发起，再在默认工作台复核。 [独立前台和业务 API](lumaflow-alpha.md#自定义前台)

脚本为新安装生成独立 `.env`，启动 MySQL 和安装包指定的工作台镜像，并显式安装执行所需的数据库扩展和预设。默认绑定 `127.0.0.1`。需要配置端口时，可在首次运行前设置 `AGENTFLOW_HTTP_PORT`，已有安装修改 `.env` 后运行 `bash scripts/lumaflow.sh reload`。使用公网入口时配置 HTTPS，并在账号准备完成后用 `AGENTFLOW_ALLOW_SIGNUP=false` 关闭公开注册。

安装包通过 `bash scripts/lumaflow.sh install` 同时加载两份 Compose 配置并初始化数据库。只加载基础 `compose.yaml` 时，`/work/` 和通知中的单据链接会返回 404。

安装、恢复或重启时都使用 `scripts/lumaflow.sh`。例如，单独重启平台运行 `bash scripts/lumaflow.sh restart platform`，数据库和工作区继续沿用当前部署。

工作区和运行文件会占用 `LOOPFORGE_DATA_DIR`。如果把安装包解压在 `/tmp`，请在首次安装前将该变量设为持久磁盘上的绝对路径。

安装和升级默认只加载平台预设，保留已有体验项目和业务数据。需要创建「LoopForge 体验项目」及其演示流程时，执行 `LUMAFLOW_INSTALL_DEMO=1 bash scripts/lumaflow.sh install`。源码部署可在 `up` 命令前设置同一环境变量。

```sh
bash scripts/lumaflow.sh ps
bash scripts/lumaflow.sh logs --tail=100 platform
bash scripts/lumaflow.sh stop
```

从源码升级时运行 `bash scripts/lumaflow.sh up`。镜像使用临时源码目录构建，原 `LOOPFORGE_DATA_DIR` 和数据卷沿用已有配置。构建使用 Git 跟踪文件的当前内容，本地新增源码先执行 `git add`。

## 按版本和架构下载

[v0.4.0 发布页](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.4.0)提供三个档位，每档有两个架构的安装包。安装包文件名为 `lumaflow-<版本>-<档位>-linux-<架构>.tar.gz`。在目标服务器运行 `uname -m`。Intel 或 AMD 的 `x86_64` 选 `linux-x86_64`，`aarch64` 或 `arm64` 选 `linux-arm64`。

| 档位 | 包含内容 | 首次安装 |
| --- | --- | --- |
| 纯净版 `minimal` | 业务工作台、流程和审批、Python 脚本沙箱 | 已含本架构的平台镜像。按需拉取 MySQL 8.4 |
| **普通推荐版** `standard` | 纯净版功能及 Node.js、npm、Buildx 和自定义沙箱所需的工具 | 已含本架构的平台镜像。按需拉取 MySQL 8.4。Studio 的 AI CLI 通过相应的按需安装入口启用 |
| 完整版 `full` | 推荐版功能，预装 Codex、DeepSeek Harness、企微 CLI，并附同架构 MySQL 8.4 镜像 | 可执行 `bash scripts/lumaflow.sh install --offline` |

这套安装包需要 Docker Engine 29（启用 containerd 镜像存储）、Docker Compose v2 和 Python 3。下载目标文件和同页的 `SHA256SUMS` 后，用 `sha256sum --ignore-missing -c SHA256SUMS` 校验。解压后进入安装目录，运行 `bash scripts/lumaflow.sh install`。三个档位使用同一套数据库结构。切换档位前按升级流程备份并保留原部署配置、项目名和数据目录。

源代码构建默认使用推荐版目标。需要纯净运行环境或预装工具时，使用 `LUMAFLOW_BUILD_TARGET=minimal` 或 `LUMAFLOW_BUILD_TARGET=full` 执行 `bash scripts/lumaflow.sh up`。

新版 Compose 默认让新发布的业务流程复用随包的平台镜像执行脚本。既有流程版本沿用发布时的沙箱。部署时可通过 `LUMAFLOW_SANDBOX_ID` 指定业务流程的沙箱。

## 配置超级管理员

首次打开工作台时，「创建管理员账号」只会创建平台管理员。超级管理员由部署方在 `.env` 中指定，每个实例只有一名。已有实例可直接指定一个能正常登录的账号。

全新实例如果还没有该账号，先启动服务，再在部署目录执行以下命令。请把 `flow-superadmin` 换成实际登录名。密码通过标准输入传入账号工具。

```bash
(
  read -rs -p '请输入超级管理员账号的密码：' lumaflow_password
  printf '\n' >&2
  printf '%s\n' "$lumaflow_password" |
    bash scripts/lumaflow.sh exec -T platform /app/bin/loopforge-account -user flow-superadmin
)
```

在同一目录的 `.env` 添加或修改以下配置，并应用到平台容器。

```dotenv
LUMAFLOW_SUPER_ADMIN=flow-superadmin
```

```sh
bash scripts/lumaflow.sh reload
```

登录后在「账户设置」确认平台角色为「超级管理员」。在「平台管理 → 平台成员」授予或撤销平台管理员角色。日后更换超管需先确认新账号可登录，再更新 `.env` 并执行相同的重载步骤。原账号按其现有的平台角色获得权限。[角色与权限](lumaflow-governance.md)

## 镜像拉取失败时

按架构提供的安装包已附工作台镜像。完整版也附 MySQL，直接运行 `bash scripts/lumaflow.sh install --offline`。纯净版和推荐版可先准备同版本的 MySQL 8.4 镜像，再在目标机离线安装。可以使用 `LUMAFLOW_MYSQL_IMAGE` 指定已预载的镜像。

`v0.2.0-alpha.3` 的通用安装包依赖 GitHub Container Registry 的平台镜像和 Docker Hub 的 MySQL 镜像。可先拉取，再离线安装。

```sh
platform_image="$(cat .lumaflow-image)"
docker pull "$platform_image"
docker pull mysql:8.4
bash scripts/lumaflow.sh install --offline
```

如果目标机走代理，请为 **Docker 守护进程**配置代理并重新执行两条 `docker pull`。如果使用已有的镜像仓库，先确认平台镜像的索引摘要与 `.lumaflow-image` 一致。将仓库和同一摘要以 `LUMAFLOW_IMAGE=仓库/镜像@sha256:…` 导出后再拉取。MySQL 可用 `LUMAFLOW_MYSQL_IMAGE` 指向同版 MySQL 8.4 的镜像引用，数据库和迁移服务会共用它。目标机必须能按安装时所用的完整名称或摘要在本地找到两份镜像。然后运行 `install --offline`，复用本地镜像并继续初始化。故障发生在拉取阶段时，可保留生成的 `.env`，镜像准备好后在原目录重试。

## 部署边界

默认绑定本机。将工作台用于可信团队试用，公开入口使用 HTTPS，并配置访问控制。首次创建管理员和复核账号后，在 `.env` 设置 `AGENTFLOW_ALLOW_SIGNUP=false`，再运行 `bash scripts/lumaflow.sh reload` 应用配置。业务工作台按空间和角色限制访问，底座 Studio、Runner、Docker socket 另有管理权限。运行环境需要信任部署者和执行机。

对外系统可使用 [Webhook](lumaflow-webhooks.md) 或 [业务 API](lumaflow-openapi.yaml)。真实财务规则、备份恢复、账号与连接权限应在试点环境验证。

## 备份、恢复和升级

**升级到 v0.4.0**。备份后停止全部旧实例，避免新旧调度器同时启动任务。手工管理数据库时，完成 [052 和 053](lumaflow-operations.md#升级和验收) 后再执行 [054 启动占用期限](../migrations/054_lumaflow_dispatch.sql) 和 [055 审批代理与会签](../migrations/055_lumaflow_approvals.sql)。官方 Compose 已按序配置。启动期间进程意外退出，后台会在两分钟占用期满后重新尝试。升级前确认[发起人自动通过规则](lumaflow-governance.md)，需要独立复核的流程应事先调整审批人。

升级前先暂停业务写入及正在运行的任务，保留旧源码和镜像。备份 MySQL、`.env`、Compose 的 `platform-data` 卷以及 `LOOPFORGE_DATA_DIR` 中的工作区和执行文件。`.env` 含账号凭证加密密钥，随数据库保密保存。以下命令备份数据库。

```sh
umask 077
bash scripts/lumaflow.sh stop platform
bash scripts/lumaflow.sh exec -T mysql sh -c '
  MYSQL_PWD="$MYSQL_PASSWORD" exec mysqldump --single-transaction --quick \
    --no-tablespaces --set-gtid-purged=OFF --hex-blob -u loopforge loopforge
' < /dev/null > lumaflow-backup.sql
```

用默认部署账号备份时，请保留 `--no-tablespaces`，避免因缺少 MySQL 的 `PROCESS` 权限而失败。

先在独立环境恢复并演练。在目标 `.env` 中使用独立的 `COMPOSE_PROJECT_NAME` 和端口，确认连接的是新建的空 MySQL 卷。按备份时的绝对路径还原 `LOOPFORGE_DATA_DIR`，并恢复平台数据卷和部署配置，再导入数据库备份并启动平台。已有待办依赖原工作区路径。同机演练时先停止原实例，避免两个实例同时访问同一工作区。

```sh
bash scripts/lumaflow.sh up -d --no-build --wait mysql
bash scripts/lumaflow.sh exec -T mysql sh -c '
  MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u loopforge loopforge
' < lumaflow-backup.sql
```

导入后，安装包目录运行 `bash scripts/lumaflow.sh install`。已预载镜像时，新安装包支持 `bash scripts/lumaflow.sh install --offline`。源码目录运行 `bash scripts/lumaflow.sh up`。只用已缓存的 MySQL 镜像启动恢复目标时，可在上面的 MySQL 命令中加 `--pull never`。

使用已发布的 `v0.2.0-alpha.2` 安装包恢复时，MySQL 命令也必须带 `--no-build`。镜像拉取受阻时，使用 sudo 运行 Docker 时，把 `.lumaflow-image` 中的完整镜像引用写入该安装目录的 `.env`，键名为 `LUMAFLOW_IMAGE`。预载镜像后可运行 `bash scripts/lumaflow.sh up -d --no-build --pull never --wait`，再运行 `bash scripts/install-schema-extensions.sh`。

使用安装包升级时，校验并将新包的文件解压到原部署目录，保留原 `.env`、Compose 项目名、数据卷和绝对数据路径，然后运行 `bash scripts/lumaflow.sh install`。

如果 MySQL 报 `1045 Access denied`，先核对 `.env` 中的 Compose 项目名和数据库凭据，恢复与该数据卷匹配的配置，再重试安装。MySQL 只在初始化空卷时使用环境变量设置密码。保留已有卷，避免用 `down -v` 清库排障。

源码启动的 `V0.1` 可沿用原 MySQL 数据及执行目录。保留原沙箱配置和运行方式，先验证已发布流程中的执行资源仍可用。手工管理 MySQL 时，在启动新版平台前执行 [运行输入迁移](../migrations/049_lumaflow_run_input_mediumtext.sql)，并参照 [Webhook 迁移说明](lumaflow-webhooks.md)。标准 Compose 在平台启动前执行运行输入迁移。含定时触发、通知和原件功能的部署会同时执行 [业务数据表迁移](../migrations/050_lumaflow_business_work.sql)。原件随 MySQL 一起备份。经反向代理接入原件提交时，请允许 8 MiB 的业务请求体。升级后分别检查历史运行和产物、原待办以及新发起。需要回退时，使用升级前的备份和旧版本在独立数据卷恢复，核对待办和历史后再切换入口。

## English quick start

Install Docker Engine 29 (containerd image store), Docker Compose v2, and Python 3 on Linux. Download the [v0.4.0 bundle](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.4.0) for your architecture with `SHA256SUMS`. Run `sha256sum --ignore-missing -c SHA256SUMS`, extract the bundle, and run `bash scripts/lumaflow.sh install` from that directory. [Dependencies](lumaflow-dependencies.md)

1. Open [the workbench](http://127.0.0.1:8090/work/) and create the administrator account on a fresh database. Create a second account for review in a separate browser session.
2. Create a workspace and add the reviewer under **配置 → 成员**. Under **配置 → 流程**, choose **从模板创建 → 月结异常检查** and assign the reviewer in **财务复核**.
3. Use **试跑** with a reporting date, an entity, and the [sample CSV](../e2e/lumaflow/sample-balances.csv). Expect account `1001`, balance `-2.50`, and source row 2.
4. Publish, add the flow under **配置 → 工作台配置**, and submit from **工作台**. The reviewer approves from **待我处理**. Both templates run without model credentials. The workbench labels in this version are in Chinese.

To designate a super administrator, set `LUMAFLOW_SUPER_ADMIN` to one existing login in the deployment’s `.env`, then run `bash scripts/lumaflow.sh reload`. The first account created in the browser receives the platform administrator role. See [super administrator setup](#配置超级管理员) for provisioning a new account from standard input.

Use `bash scripts/lumaflow.sh ps`, `logs platform`, and `stop` to operate the stack. Back up the database, `.env`, the `platform-data` volume, and the configured workspace directory before upgrading. Restore to a separate environment and verify pending approvals, historical results, and a new submission. [Backup and restore commands](#备份恢复和升级)
