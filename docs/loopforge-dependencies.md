# Luma Flow 对 LoopForge 的依赖与升级

Luma Flow 把 LoopForge 的执行引擎、存储、身份和 Runner 集成在同一个服务中。部署业务版无需再启动一套 LoopForge。升级时优先检查这些共享实现，单独评估研发平台的改动。

| 维护项 | 当前基线 |
| --- | --- |
| 上游源码 | [Tencent/LoopForge v0.4.3](https://github.com/Tencent/LoopForge/tree/be6918d7c0576e182d41daa808e140f1e529d7d9) · `be6918d7c0576e182d41daa808e140f1e529d7d9` |
| 本文范围 | Luma Flow v0.4.0 之后的源码，含第二阶段隔离（`cbc0ab9`、`3390251`）。已发布安装包的行为以[对应版本说明](releases/v0.4.0.md)为准。 |
| 版本识别 | 两个仓库的标签可能同名。用仓库名和完整提交号核对来源。本仓库的 [更新记录](../CHANGELOG.md) 分列 Luma Flow 和 LoopForge 历史。 |
| 其他依赖 | [安装组件与第三方许可](lumaflow-dependencies.md) · [安装、备份与恢复](lumaflow-self-host.md) |

## 先确认运行模式

| 构建与启动方式 | 服务入口 | 浏览器工作区 |
| --- | --- | --- |
| 业务版，构建脚本传 `LUMAFLOW_BUILD=1`，Go 使用 `-tags=lumaflow` | 启动时强制业务模式。首页转到 `/work/`，业务 API 使用 `/api/work/v1` | 不下载、不嵌入 Code-OSS |
| 通用构建，启动时设 `LUMAFLOW_ENABLED=1` | 同样走业务路由和后台任务 | 二进制包含编辑器资源，业务路由拒绝访问 |
| 通用构建，未开启业务模式 | 使用 LoopForge 研发平台路由和后台服务 | 使用 [准备脚本](../scripts/prepare-workspace-ide.mjs)校验并解包原版 Code-OSS |

核对 [Compose 参数](../compose.lumaflow.yaml)、[Docker 构建](../Dockerfile)、[二进制构建](../scripts/build-binaries.sh)、[进程入口](../cmd/agentflow/main.go) 和 [业务路由](../internal/httpapi/business_server.go)。环境变量控制启动行为，构建标签决定哪些代码和静态资源能从交付物中移除。

## 复用和改造的能力

| 上游能力 | Luma Flow 怎么用 | 升级时重点对照 |
| --- | --- | --- |
| 用户、会话、Token 和项目成员 | 工作空间复用项目和成员。业务层校验账号状态、空间角色、Agent 授权和可写权限。 | [会话与 Token](../internal/httpapi/auth_tokens.go)、[空间权限](../internal/access/space.go)、[Agent 授权](../internal/httpapi/business_agent.go)。验证禁用账号、只读成员和跨空间访问。 |
| 平台管理与资源目录 | 平台管理员可进 `/studio` 管理指定资源。业务版只开放必要的项目查询、公共地址及资源接口。 | [共享路由](../internal/httpapi/server.go) 与 [管理访问限制](../internal/httpapi/business_workflow.go) 要一起检查。管理员也不能通过原始运行接口读取业务任务。 |
| 工作流定义和执行图 | 业务设计器保存草稿。发布时编译表单、分支、子流程及资源快照，按发布版本启动。 | [编译](../internal/business/compile.go)、[子流程](../internal/business/subflow.go)、[启动](../internal/engine/run_start.go)、[执行图](../internal/engine/workflow_graph.go)。新版本不能改变历史任务的执行定义。 |
| 节点执行、沙箱和产物 | 脚本、业务 API、外部 Agent、MCP 工具和模型 API 通过执行引擎运行。业务层按输出契约提供证据。 | [执行节点](../internal/engine/node_execute.go)、[脚本与连接](../internal/business/script.go)、[运行详情](../internal/httpapi/business_runs.go)。核对凭证注入、外部回执、文件及重试。 |
| 人工审批与恢复 | 引擎挂起和恢复节点。业务层处理人选、会签、或签、代理、自审自动通过、批量结果和催办。 | [审批处理](../internal/httpapi/business_approvals.go)、[审批存储](../internal/repo/business_approvals.go)、[审批规则](lumaflow-approvals.md)。个人已审核时节点可能仍待审批。 |
| 排队、租约和重启接管 | API 和 Worker 共用运行表。业务模式仅提升和恢复 ID 以 `luma-` 开头且快照含 `business=true` 的运行。历史记录及配额统计仍保留。 | [运行查询](../internal/repo/runs.go)、[队列提升](../internal/repo/run_auto_admission.go)、[中断恢复](../internal/engine/run_recovery.go)。混合库中旧研发任务不得被业务 Worker 接管。 |
| Runner 和工作区传输 | 保留注册、任务领取、事件、续租、取消、文件、检查点及接管转发。配置知识库的角色可用带作用域凭证的只读代理。 | [Runner](../internal/httpapi/runners.go)、[WebSocket](../internal/httpapi/runner_ws.go)、[知识代理](../internal/httpapi/knowledge_proxy.go)。保留传输协议，不开放研发对话工具。 |
| MySQL、GORM 与共享表 | 复用连接、目录、用户、运行及产物表。业务发布、任务、审批和投递另有业务记录。 | [仓储装配](../internal/repo/repo.go)、[业务仓储](../internal/repo/business_workflow.go)、[SQL 脚本](../migrations/)。同时核对字段、索引、序列化和事务边界。 |

工作台的「Agent」节点使用 `external_agent` 连接，按[业务资源](../internal/httpapi/business_resources.go)和[共享配置](../internal/httpapi/business_shared_resources.go)授权。修改 Studio 角色目录时，还要区分旧版本保存的 `BusinessAgents` 快照与当前工作台的外部连接，避免升级时改写历史角色。

排查单个任务时，先在业务记录中找发布版本和执行次数，再用 [BusinessRun.EngineID](../internal/domain/business_workflow.go) 定位对应的引擎运行。引擎 ID 格式为 `luma-<业务任务 ID>-<执行次数>`。重试、审批记录和产物要按同一次执行核对。

## 业务版不启用的能力

以下范围描述业务版的运行行为。通用构建、共享表、安装脚本和测试仍可能引用这些模块，不能据此批量删除文件或数据。

| 不启用的上游能力 | 业务版保留的边界 |
| --- | --- |
| 研发工单、TAPD 同步、分支与合并请求同步、SOP 辅助选择 | 保留工作空间、任务和共享执行引擎。业务流程直接启动已发布的定义，无需先创建研发工单。 |
| 研发助手、对话任务、平台 Bot 和私有工具网关 | 业务 Agent 通过受限 Token 或已授权的连接接入。站内通知和[站外投递](../internal/httpapi/business_outbound.go)独立运行。 |
| 研发调度、资产进化、回放评估及研发预览 | 保留[业务定时任务](../internal/httpapi/business_schedules.go)、[Webhook](../internal/httpapi/business_webhooks.go) 和[运行监控](../internal/httpapi/business_monitor.go)。 |
| 研发平台的 `/mcp` 服务和原始运行管理 API | 流程中的 MCP 工具是出站调用。业务 API、[Python SDK](../sdk/python/) 和 CLI 仍可使用。 |
| Code-OSS 工作区和独立 Monaco 运行包 | 业务版保留[工作台与 Studio 静态入口](../web/embed_lumaflow.go)。通用版按需准备 Code-OSS，保留[版本与许可](../web/vscode-web/)，无需恢复旧 SCM 补丁。 |
| LoopForge Local | [local/](../local/README.md) 独立维护，不参与业务工作台启动。 |

## 升级 LoopForge 的操作顺序

1. **确定来源。** 在独立分支核对上游目标提交和发布说明。用下方命令比较上游变化与本地改造。两次差异都包含的文件优先逐项审查，尤其是入口、引擎、权限、存储和构建脚本。
2. **按功能引入。** 优先处理共享引擎修复、依赖更新和 Runner 协议变化。仅涉及研发平台的功能留在通用入口。避免包级初始化直接引用研发处理器，否则业务版即使没有注册路由也可能把整套助手链接进二进制。
3. **核对迁移。** 按完整文件名比较 SQL，两个项目的编号可能相撞。升级前备份 MySQL、配置、平台数据卷和工作区。在副本验证空库、旧库和重复执行。检查 [Compose 迁移](../compose.lumaflow.yaml)、[安装脚本](../scripts/lumaflow.sh)和[扩展与种子数据](../scripts/install-schema-extensions.sh)。例如 051 由安装脚本执行，054、055 由 Compose 迁移服务执行。不要把数据迁移或初始化写回服务启动代码。
4. **验证并记录。** 完成下方检查，再更新本文上游提交号、能力变动、迁移说明和第三方许可。若回退涉及旧版本无法识别的数据，在独立卷恢复升级前备份，核对升级期间新增任务和审批记录。

在本地已取得目标提交后运行以下命令。`LOOPFORGE_TARGET` 填经过核对的上游完整提交号。命令只读取本地 Git 对象。

```bash
base=be6918d7c0576e182d41daa808e140f1e529d7d9
target=${LOOPFORGE_TARGET:?请先指定上游目标提交}
git show -s --format='%H %s' "$target"
git diff --name-status "$base" "$target" -- cmd internal web migrations scripts Dockerfile go.mod go.sum
git diff --name-status "$base" HEAD -- cmd internal web migrations scripts Dockerfile go.mod go.sum
```

### 最小回归与发布检查

```bash
LUMAFLOW_BUILD=1 bash scripts/build-chatbot.sh
go test -tags=lumaflow -count=1 ./web ./internal/business ./internal/engine ./internal/repo ./internal/httpapi \
  -run '^(TestLumaFlowAssetBoundary|TestBusiness|TestWork(Query|Governance|Webhook|Shared|OpenSpace)|TestRunnerWebsocket)'
LUMAFLOW_BUILD=1 bash scripts/build-binaries.sh --platform
```

- **业务版**。检查首页跳转、未登录访问、管理员资源权限、工作台发起任务、并行分支汇合、审批与重启恢复。用 [业务版路由测试](../internal/httpapi/business_server_test.go) 和 [混合队列测试](../internal/repo/run_admission_test.go) 检查隔离。
- **通用版**。按[贡献指南](../CONTRIBUTING.zh-CN.md)准备前端并运行完整测试。确认研发工单、原生工作区和 Runner 仍可用。
- **发布前**。执行[平台 CI](../.github/workflows/platform.yml)，覆盖首次安装、升级、浏览器和重启验收。构建相关改动再核对[双架构镜像](../.github/workflows/image.yml)。记录相同平台、构建标签和裁剪参数下的体积变化。
