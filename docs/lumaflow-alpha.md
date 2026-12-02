# Luma Flow 资源与业务系统接入

Luma Flow 在 [Tencent LoopForge v0.4.3](https://github.com/Tencent/LoopForge/releases/tag/v0.4.3) 的执行引擎上增加业务流程设计和工作台。上游及第三方版权见 [LICENSE](../LICENSE) 和 [第三方声明](../THIRD_PARTY_NOTICES.md)。

当前主分支的容器安装及模板使用见 [自托管快速开始](lumaflow-self-host.md)。外部系统主动发起流程见 [Webhook 接入](lumaflow-webhooks.md)。

## 开发环境启动

```bash
git clone https://github.com/Songhonglei/LumaFlow.git
cd LumaFlow
```

1. 按上游要求准备 Go、Node.js、MySQL 和执行环境。第一次从源代码运行先执行 `make build-chatbot`，再执行 `go build -o bin/agentflow ./cmd/agentflow`。
2. 设置 `AGENTFLOW_MYSQL_DSN` 与独立随机的 `AGENTFLOW_SESSION_SECRET`，按 [部署文档](deployment.md) 准备原生部署所需的迁移、种子和沙箱。默认使用 `generic-docker`。本地原生验收使用预先登记的 native 沙箱标识。
3. 设置 `LUMAFLOW_ENABLED=1`。如需使用已配置的其他沙箱，设置 `LUMAFLOW_SANDBOX_ID`。启动服务后使用 `/work/`。平台管理员可以使用 `/studio` 配置底层资产。人员和任务权限见[用户与权限](lumaflow-governance.md)。
4. 使用两个独立账号验证。负责人创建工作空间并添加成员，配置发起表单及审批人，发布后创建可发起该流程的工作台。

需要复现旧版时，可检出 [V0.1 源码快照](https://github.com/Songhonglei/LumaFlow/releases/tag/V0.1)。升级按 [备份、恢复和升级](lumaflow-self-host.md#备份恢复和升级) 执行。

业务接口位于 `/api/work/v1`，见 [OpenAPI 契约](lumaflow-openapi.yaml)。支持平台签发的登录 Cookie 或现有个人 API Token。Cookie 请求的写操作校验来源。公开部署按实际需求配置统一登录、关闭开放注册并使用 HTTPS。审批人必须是当前工作空间中的具备写权限的成员。

## 接入业务系统

选择工作空间后，打开左侧「流程资源」。空间管理员在这里管理空间资源。流程管理员可从节点设置打开对应资源，并注册流程专用 Agent。平台管理员可注册带部署凭证的连接，空间或流程管理员可注册平台允许的无凭证 HTTPS 连接。注册成功后返回原草稿，新资源自动选入当前节点。

| 类型 | 登记与使用 |
| --- | --- |
| API | 登记请求地址和方法，节点用字段映射提交请求 |
| 外部 Agent | 登记返回 JSON 的调用端点，节点将返回结果作为产物 |
| MCP | 登记 Streamable HTTP 地址和工具名，运行时完成初始化与工具调用 |
| 模型 API | 登记 Chat Completions 兼容地址和模型名，节点配置任务说明与输入字段 |
| LoopForge Agent 角色 | 在「流程资源」填写执行器、模型和工作指令。仍可在 `/studio` 配置 Skills、角色所用的 MCP 等底层资产。业务流程可以选择本空间或共享角色 |

页面只保存 `LUMAFLOW_SECRET_*` 环境变量名，执行环境负责提供密钥。节点使用发布时的连接配置，修改连接后需要重新发布流程。生产使用 HTTPS。合成测试可设置 `LUMAFLOW_ALLOW_HTTP_CONNECTIONS=1` 使用本地协议夹具。

### 共享资源与空间专用资源

- 平台管理员在「平台管理 → 共享资源」注册五类资源。「所有空间」是默认值，覆盖现有及未来空间。也可选「指定空间」并勾选多个。平台授权后，空间负责人在相应标签页的「添加共享资源」中启用。
- 「流程资源」列表显示有效数量和资源来源。空间负责人可以覆盖平台已定义的文本、数字或开关参数，取消覆盖后继承平台值。空间可以注册专用 Agent。具有连接注册权限的平台管理员可以在此为该空间注册专用 MCP、业务 API、外部 Agent 或模型 API。
- 业务 API、外部 Agent、MCP 将有效默认参数作为调用输入，节点映射优先。Agent 角色接收默认参数作为任务上下文。模型 API 把 `temperature`、`top_p`、`max_tokens` 这些已声明的参数作为模型调用选项，其余参数随业务输入发送。服务地址、模型标识、凭证和 MCP 工具名由平台维护。
- 流程发布时保存资源配置和有效参数。一条已发布的流程在共享资源配置变更后可直接重新发布，即使草稿节点未变。空间停用、平台停用或撤销授权后，后端拦截使用该资源的新任务，已受理任务和历史结果保持可查。恢复权限后，已启用的空间按原流程版本继续使用。
- 已有的空间资源、部署预设和 Studio 共享角色继续按原规则使用。平台通过本页新增的资源采用新授权规则，资源密钥仍由部署环境提供。

也可以通过 `LUMAFLOW_CONNECTIONS_FILE` 配置部署预设。维护人员更新文件后重启 API，工作台可查看和选用预设。

```json
[
  {
    "id": "lookup",
    "name": "查询材料清单",
    "kind": "api",
    "method": "POST",
    "endpoint": "https://business.example.test/materials",
    "secretEnv": "LUMAFLOW_SECRET_MATERIALS",
    "projects": ["workspace-id"]
  }
]
```

「文本附件」接收 UTF-8 文本和 CSV，每个文件最多 64 KiB。「合同原件」接收 PDF 和 DOCX，同次提交原件合计最多 5 MiB。有权查看该事项的经办人、审批人及相应管理员可从「申请详情」下载每次提交的原始文件。退回补交时可以沿用原件。运行节点只收到名称、类型、大小和 SHA-256。原件在数据库中随任务保存，审批人下载后查看。

在「配置 → 触发器 → 定时触发」选择已发布流程、执行时间和时区，填入固定的表单参数。系统按触发器和应执行时间去重。停机后补发最早的一次未处理触发，再按当前时间继续调度。手动停用后重新启用，从下一次计划时间开始。需要每次读取不同的业务数据时，可在流程中调用业务系统，或由业务系统通过 Webhook 携带该次数据发起。

右上角「通知」展示经办人的完成和失败记录。查看任务后标记为已读。业务系统可用经办人的授权账号调用通知接口，按工作空间和游标读取、重放。通知从部署此功能后产生的运行结果开始记录。

外部 Agent 默认使用同步响应。配置「状态查询地址」后可以异步执行。发起地址必须是 POST，状态地址必须同源。每次外部 Agent 提交都会带平台生成的 `Idempotency-Key`，对端用 HTTP 202 和 `{"jobId":"外部任务号"}` 表示已受理。平台保存回执并向已配置的状态地址发起 `GET ?jobId=…`。状态地址返回 `{"status":"running"}`、`{"status":"succeeded","result":{…}}` 或 `{"status":"failed"}`。仅在读到明确成功和结果后，平台才生成节点产物并继续下游。

状态查询约每 5 秒一次，最长 15 分钟。重启后可用同一工作区内保存的回执继续查询。任务详情的节点信息会保留连接名称、外部请求编号和已取得的外部任务号，重启后仍可核对。断连时若未收到任务号，可用外部请求编号在对端查找。平台不会重复提交已经登记的请求。对端应按发起请求的幂等编号去重，并能按该编号查回执。未配置状态查询的外部 Agent，以及需要返回结果的 API 节点，遇到 HTTP 202 时会停止流程并提示核对。

## 站外通知

包含候选功能的构建中，空间管理员可在「空间设置 → 站外通知」新增订阅，按空间或某个流程接收待审批、退回补件、执行成功和执行失败事件。先由部署方配置接收地址和签名密钥编号。新增后用「试发」检查接收，在「投递记录」查看状态和重投失败事件。暂停期间不产生新投递，已入队的投递会在恢复后继续处理。

平台向接收方发送 HTTPS POST。接收方用原始请求体校验 `X-LumaFlow-Signature`。签名为 `sha256=` 加 HMAC-SHA256 的十六进制值，消息是 `X-LumaFlow-Timestamp`（Unix 秒）、一个英文句点和请求体字节依次拼接。签名比对使用常数时间比较，按接收系统策略校验签名时间。接收方处理成功后返回 2xx，并用 `X-LumaFlow-Event` 去重。超时、429 或 5xx 会退避重试，总计最多发起五次。手动重投沿用事件编号，每次发送生成新的签名时间。

事件包含类型、时间和相关任务标识。配置了平台公网地址时会带任务链接，打开后按账号权限查看。 [部署配置](lumaflow-self-host.md#配置站外通知) · [接口契约](lumaflow-openapi.yaml)

## 子流程和模板

- 在画布添加「子流程」，选择同空间内可管理的某个已发布版本，映射子流程必填字段，按需选择要供后续节点读取的结果。子流程审批进入同一事项的待办。上游更新版本后，已有父流程仍使用原子流程版本。主动调整版本时检查映射，再发布父流程。
- 在流程列表「导出模板」下载当前草稿结构。在目标空间点击「导入模板」，选择同类型的连接、Agent、审批人和子流程版本，预览后保存为新草稿。未完成的映射可回到编辑器补齐后发布。模板含流程结构、任务说明、表单和字段映射，导出前检查这些自由填写的内容是否适合分享。账号引用、连接配置、执行记录和附件不随模板导出。
- 父子流程共享本次运行的工作区。映射定义子流程收到的业务输入与父流程可读取的结果字段。需要隔离执行或凭证时，应使用独立的工作空间和部署策略。

## 自定义前台

`go run ./cmd/lumaflow-example -platform http://127.0.0.1:8090 -addr 127.0.0.1:18944` 启动独立示例，打开 [材料提交台](http://127.0.0.1:18944/)。用业务账号登录，选工作空间、工作台和已发布流程。从示例发起后可以在默认工作台审批，并回到示例查看决定和结果。样例列表也展示工作台所含流程的 Webhook 和定时任务，按当前用户权限显示。自定义前台可用 `GET /api/work/v1/runs?projectId=…&appId=…&includeTriggered=true` 获取同一列表。

| 接口 | 用途 |
| --- | --- |
| `GET /spaces`、`GET /apps?projectId=…` | 获取账号可以使用的空间及应用 |
| `GET /apps/{appId}/workflows` | 获取可发起版本和表单字段 |
| `POST /runs` | 传入 `appId`、`releaseId`、`input`，带 `Idempotency-Key` |
| `GET /runs?projectId=…&appId=…` | 查询当前账号可见的任务。待办使用 `canReview` |
| `GET /runs/{runId}` | 查看状态、节点、审批和产物链接。流程图使用节点的 `after`（前置节点 ID）与 `route`（命中为 `"true"`，默认为 `"false"`） |
| `POST /runs/{runId}/decision` | 传入 `nodeId`、`attempt`、`nodeAttempt`、`action` 和 `note`。动作支持 `approve` 和 `return` |
| `POST /runs/{runId}/resubmit` | 传入当前尝试号及新表单。可用 `keepAttachments` 沿用未替换的附件。继续按同一发布版本运行，并保留上次结果 |

## 开发验收

`e2e/lumaflow/connections.py` 提供本地合成 API、外部 Agent、MCP 和模型接口。以 `e2e/lumaflow/connections.json` 为部署预设，执行 `e2e/lumaflow/browser.py`。用 `e2e/lumaflow/runtime.py` 的 `prepare` 和 `resume` 验证重复发起、版本隔离和重启恢复。

在独立验收环境运行 `e2e/lumaflow/shared_resources.py` 可检查多空间开放范围、凭证配置权限、覆盖与继承、发布快照、停用和空间专用资源隔离。脚本从环境读取平台管理员测试账号。

月结脚本使用示例数据格式和示例规则。真实财务口径、企业连接和模型服务需要在授权环境分别验收。
