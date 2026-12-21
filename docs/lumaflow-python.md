# Luma Flow Python SDK

`lumaflow-sdk 0.4.0` 面向 Luma Flow v0.4.0，提供 Python 客户端与 `lumaflow` CLI。导入名是 `lumaflow`。需要 Python 3.11 或更新版本，运行时仅使用 Python 标准库。先按[自托管指南](lumaflow-self-host.md)启动 Luma Flow。SDK 调用 [`/api/work/v1`](lumaflow-openapi.yaml) 及 Webhook。

## 安装与调用

从 PyPI 安装 SDK 和 CLI。 [PyPI 发行包](https://pypi.org/project/lumaflow-sdk/0.4.0/)

```sh
python3 -m pip install --upgrade lumaflow-sdk==0.4.0
lumaflow --version
```

开发 SDK 时，可以在仓库根目录运行 `python3 -m pip install ./sdk/python`。

在平台的「访问密钥」创建个人 Token。将服务根地址和 Token 分别通过 `LUMAFLOW_URL`、`LUMAFLOW_TOKEN` 配置。远程服务使用 HTTPS。完整示例见 [SDK README](../sdk/python/README.md)。

| 方法 | 用途 |
| --- | --- |
| `list_spaces()` | 列出 Token 持有者可访问的空间。 |
| `list_apps(space_id)` | 查空间下的工作台。 |
| `list_workflows(app_id)` | 查工作台的已发布流程版本。使用返回的 `id` 发起任务，按 `fields` 传入表单值。 |
| `start_run(app_id, release_id, inputs, idempotency_key=...)` | 发起任务并拿到任务编号。 |
| `get_run(run_id)` | 查任务状态、节点、审批记录和产物索引。 |
| `get_evidence(run_id, artifact_id, attempt=...)` | 按产物编号和运行次数读取 JSON 结果。 |
| `trigger_webhook(url, token, inputs, idempotency_key=...)` | 用触发器的完整地址和专用密钥发起任务，返回任务编号。 |

v0.4.0中的 SDK 可用 `trigger_webhook(..., documents=True)` 发送 PDF 或 DOCX 原件，自动带上 `X-LumaFlow-Documents: 1`。原件合计最多 5 MiB，整个请求最多 8 MiB。

收到任务编号即表示服务已受理。流程可能还在排队、运行或等待人工审批。Webhook 固定使用创建时选定的流程版本。发起后用拥有任务访问权限的个人 Token 查结果。 [Webhook 配置指南](lumaflow-webhooks.md)

同一事件的重试沿用相同的输入和提交编号。编号用 1–100 个可打印 ASCII 字符，去掉首尾空格。输入变更后复用编号会返回 409。SDK 由调用方决定何时重试，默认网络超时为 30 秒。遇到 `TransportError` 时，服务端可能已受理。先用「我发起的」或 `lumaflow run list` 核对最近的单据。若仍无法确认，用原编号、输入和附件重试一次。可用 `APIError.status_code` 判断服务端拒绝原因。响应结构异常会抛出 `ProtocolError`。

## v0.4 审批接口

安装 `lumaflow-sdk 0.4.0` 后，可使用个人 Token 调用 `batch_decide` 和 `remind`。从待办响应的 `reviewItems` 取节点和轮次，每批同一空间最多 50 项。确认返回的每一项，`voted` 只表示本人的会签意见已记录。CLI 会识别已记录的代理票与会签意见。代理授权只能由成员在工作台设置，Agent Token 仍按原范围使用单笔审批。

```python
items = client.batch_decide(space_id, selected_review_items, action="approve", note="已核对")
for item in items:
    print(item["runId"], item["status"], item.get("error", ""))
client.remind(run_id, node_id="review", attempt=1, node_attempt=1)
```

## 发布

确认公共索引的项目名及版本状态。在 TestPyPI 和 PyPI 各自的账户中，将项目 `lumaflow-sdk` 的 GitHub Trusted Publisher 指向 `Songhonglei/LumaFlow` 和 `lumaflow-python.yml`，环境分别填写 `testpypi` 和 `pypi`。两处索引分别配置。 [PyPI 首次发布配置](https://docs.pypi.org/trusted-publishers/creating-a-project-through-oidc/)

在 GitHub Actions 的 **Luma Flow Python SDK** 手动运行 `main` 上的工作流。使用默认选项试发到 TestPyPI，验证安装后，从同一个 `main` 提交选择 `publish_to_pypi` 运行正式发布。工作流会重新核对 TestPyPI 文件的 SHA-256，再将通过核对的产物上传到 PyPI。 [发布工作流](../.github/workflows/lumaflow-python.yml)

## CLI 与 Agent

Luma Flow v0.4.0 的 `lumaflow-sdk 0.4.0` 提供 `lumaflow` 命令。操作端需要 Python 3.11 或更新版本。准备 [Agent 授权](lumaflow-operations.md#agent-授权)，将部署地址配置为 `LUMAFLOW_URL`，将使用的 Token 注入 `LUMAFLOW_TOKEN`。

```bash
python3 -m pip install ./sdk/python
lumaflow --version
lumaflow whoami --json
lumaflow apps
lumaflow flows list --app APP_ID
lumaflow flows describe --app APP_ID RELEASE_ID
lumaflow run start --app APP_ID --release RELEASE_ID --input form.json --idempotency-key REQUEST_ID
lumaflow inbox list --status waiting
lumaflow approval show RUN_ID
lumaflow approval approve RUN_ID --node NODE_ID --attempt 1 --node-attempt 1 --wait 20
lumaflow run get RUN_ID
```

`--input` 接收 JSON 文件路径，传 `-` 时从标准输入读取 JSON。文本附件和原件都可用 `--file FIELD=PATH`。CLI 按已发布表单类型编码。补件用 `run resubmit RUN_ID --attempt N`，保留现有附件用 `--keep FIELD`。审批退回使用 `approval return`，同时传入退回原因 `--note`。任务及待办列表用 `--before` 继续读取上一页返回的 `next`。查看产物时，从 `run get` 的 `evidence[]` 读取目标产物的 `id` 和 `attempt`，传给 `run evidence RUN_ID ARTIFACT_ID --attempt N`。

命令默认在标准输出返回 JSON。错误在标准错误返回 JSON。退出码 `0` 表示查询成功、提单已受理或审批已生效，`2` 表示输入错误，`3` 表示授权失败，`4` 表示冲突，`5` 表示连接或协议异常，`6` 表示审批决定已保存、仍待生效，其他 API 错误返回 `1`。中断后可沿用原提单编号和输入，审批需用同一节点和尝试号先读回状态。
