# Luma Flow 自托管

[English quick start](#english-quick-start)

## 快速开始

准备 Linux、Git、运行中的 Docker Engine、Docker Compose v2 和 Python 3。首次构建需要访问镜像仓库、Go 模块源及 npm。 [完整依赖](lumaflow-dependencies.md)

从仓库根目录运行以下命令。

```sh
git clone https://github.com/Songhonglei/LumaFlow.git
cd LumaFlow
bash scripts/lumaflow.sh up
```

1. 打开 [业务工作台](http://127.0.0.1:8090/work/)，在空数据库上创建首个管理员。使用独立浏览器会话创建复核账号。
2. 创建空间，在「配置 → 成员」添加复核账号。进入「配置 → 流程」，选择「从模板创建 → 月结异常检查」。
3. 在「财务复核」节点选择复核账号。试跑时填写账期和主体，并上传 [合成 CSV](../e2e/lumaflow/sample-balances.csv)。预期发现一条异常，科目 `1001`、余额 `-2.50`、原始第 2 行。
4. 返回流程设计后发布。在「配置 → 工作台」新建工作台并加入流程，回到「日常 → 工作台」提交。复核账号在「待办」查看异常并批准，经办人可在「任务」查看结果。

「材料审核」模板可按「补件」和「已补齐」运行不同分支。演示也可以用独立前台发起，再在默认工作台复核。 [独立前台和业务 API](lumaflow-alpha.md#自定义前台)

脚本为新安装生成独立 `.env`，启动 MySQL 和按当前源码构建的工作台，并显式安装执行所需的数据库扩展和预设。默认绑定 `127.0.0.1`。需要配置端口时，可在首次运行前设置 `AGENTFLOW_HTTP_PORT`，已有安装修改 `.env` 后再次启动。使用公网入口时配置 HTTPS，并在账号准备完成后用 `AGENTFLOW_ALLOW_SIGNUP=false` 关闭公开注册。

```sh
bash scripts/lumaflow.sh ps
bash scripts/lumaflow.sh logs --tail=100 platform
bash scripts/lumaflow.sh stop
```

## 部署边界

默认绑定本机。将工作台用于可信团队试用，公开入口使用 HTTPS，并配置访问控制。首次创建管理员和复核账号后，在 `.env` 设置 `AGENTFLOW_ALLOW_SIGNUP=false`，再运行 `bash scripts/lumaflow.sh up` 应用配置。业务工作台按空间和角色限制访问，底座 Studio、Runner、Docker socket 另有管理权限。运行环境需要信任部署者和执行机。

对外系统可使用 [Webhook](lumaflow-webhooks.md) 或 [业务 API](lumaflow-openapi.yaml)。真实财务规则、备份恢复、账号与连接权限应在试点环境验证。

## 备份、恢复和升级

升级前先暂停业务写入及正在运行的任务，保留旧源码和镜像。备份 MySQL、`.env`、Compose 的 `platform-data` 卷以及 `LOOPFORGE_DATA_DIR` 中的工作区和执行文件。`.env` 含账号凭证加密密钥，随数据库保密保存。以下命令备份数据库。

```sh
umask 077
bash scripts/lumaflow.sh stop platform
bash scripts/lumaflow.sh exec -T mysql sh -c '
  MYSQL_PWD="$MYSQL_PASSWORD" exec mysqldump --single-transaction --quick \
    --no-tablespaces --set-gtid-purged=OFF --hex-blob -u loopforge loopforge
' > lumaflow-backup.sql
```

先在独立环境恢复并演练。在 Compose 环境准备空 MySQL 卷和目标数据库，恢复工作区、平台数据卷和部署配置，再导入数据库备份并启动平台。

```sh
bash scripts/lumaflow.sh up -d --wait mysql
bash scripts/lumaflow.sh exec -T mysql sh -c '
  MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u loopforge loopforge
' < lumaflow-backup.sql
bash scripts/lumaflow.sh up
```

源码启动的 `V0.1` 可沿用原 MySQL 数据及执行目录。保留原沙箱配置和运行方式，先验证已发布流程中的执行资源仍可用。手工管理数据库结构时，按 [Webhook 迁移说明](lumaflow-webhooks.md) 应用新增迁移。升级后分别检查历史运行和产物、原待办以及新发起。需要回退时，使用升级前的备份和旧版本在独立数据卷恢复，核对待办和历史后再切换入口。

## English quick start

Install Git, Docker Engine, Docker Compose v2, and Python 3 on Linux. From this checkout run `bash scripts/lumaflow.sh up`. The first build needs access to container registries, Go modules, and npm. [Dependencies](lumaflow-dependencies.md)

1. Open [the workbench](http://127.0.0.1:8090/work/) and create the administrator account on a fresh database. Create a second account for review in a separate browser session.
2. Create a workspace and add the reviewer under **配置 → 成员**. Under **配置 → 流程**, choose **从模板创建 → 月结异常检查** and assign the reviewer in **财务复核**.
3. Use **试跑** with a reporting date, an entity, and the [sample CSV](../e2e/lumaflow/sample-balances.csv). Expect account `1001`, balance `-2.50`, and source row 2.
4. Publish, add the flow under **配置 → 工作台**, and submit from **日常 → 工作台**. The reviewer approves from **待办**. Both templates run without model credentials. The workbench labels in this version are in Chinese.

Use `bash scripts/lumaflow.sh ps`, `logs platform`, and `stop` to operate the stack. Back up the database, `.env`, the `platform-data` volume, and the configured workspace directory before upgrading. Restore to a separate environment and verify pending approvals, historical results, and a new submission. [Backup and restore commands](#备份恢复和升级)
