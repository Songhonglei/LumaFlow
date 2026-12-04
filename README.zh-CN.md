# Luma Flow

[English](README.md) · [项目主页](https://songhonglei.github.io/LumaFlow/) · [自托管](docs/lumaflow-self-host.md) · [业务 API](docs/lumaflow-openapi.yaml) · [下载](#release)

Luma Flow 是面向财务、审核和共享服务团队的开源业务流程平台。流程负责人设计并发布流程，业务用户在工作台提交、复核和查看结果。已有业务系统可以通过 Webhook 发起同一条流程，也可以通过业务 API 使用自己的前台。

![七节点供应商材料审核，展示并行、条件分支、跳过节点与人工复核](site/assets/approval-detail.webp)

## 可以做什么

- **设计流程**。配置表单、脚本、条件、并行节点和人工审批，可从月结异常检查或材料审核模板开始。
- **从工作台开始**。当前源码支持在同一页处理待办、跟进已发起任务、按名称搜索可发起的流程，也可在综合查询中跨空间查找有权查看的任务。
- **处理任务**。从流程图查看运行状态，查阅结果、申请详情和审批记录。缺资料时可退回补交，保留历次结果。
- **接入系统**。Webhook 绑定已发布版本，支持幂等发起。流程节点可以调用业务 API、Agent、MCP 工具或模型 API。
- **管理资源**。平台可将资源开放给所有或指定空间，配置默认参数。空间可覆盖参数，也可使用专用资源。

| 流程设计 | 业务工作台 |
| --- | --- |
| [![流程设计页，展示材料审核流程的两条分支](site/assets/workflow-designer.webp)](site/assets/workflow-designer.webp) | [![供应商审核台，展示发起入口和已完成的任务](site/assets/workbench.webp)](site/assets/workbench.webp) |

截图来自一次使用合成数据的七节点供应商材料审核，包含并行、条件、汇合与人工复核。点击可查看大图。

## 快速开始

在 Linux 上准备 Docker Engine、Docker Compose v2 和 Python 3，执行以下命令下载、校验并安装[当前版本](#release)。

```bash
version=v0.2.0-alpha.3
release="https://github.com/Songhonglei/LumaFlow/releases/download/$version"
curl -fLO "$release/lumaflow-$version.tar.gz"
curl -fLO "$release/SHA256SUMS"
sha256sum -c SHA256SUMS
tar -xzf "lumaflow-$version.tar.gz"
cd "lumaflow-$version"
bash scripts/lumaflow.sh install
```

打开 [业务工作台](http://127.0.0.1:8090/work/)，创建首个管理员和一个独立的复核账号。按[月结演示步骤](docs/lumaflow-self-host.md#快速开始)发布模板、提交合成 CSV、复核异常。两套内置模板均可在没有模型凭据的情况下运行。

## Python SDK

在 Python 3.11 或更新版本中安装 SDK，连接已有的 Luma Flow 服务。 [PyPI 发行包](https://pypi.org/project/lumaflow-sdk/0.1.0a1/) · [接入指南](docs/lumaflow-python.md)

```bash
python3 -m pip install lumaflow-sdk==0.1.0a1
```

## 文档

| 文档 | 内容 |
| --- | --- |
| [自托管](docs/lumaflow-self-host.md) | 安装、演示、备份、恢复和升级 |
| [工作台使用说明](docs/lumaflow-workbench.md) | 当前源码中的个人任务、综合查询、快捷入口和表单布局 |
| [资源和业务 API](docs/lumaflow-alpha.md) | 流程资源、共享默认参数、自定义前台 |
| [Webhook](docs/lumaflow-webhooks.md) | 版本绑定、入参、密钥和幂等投递 |
| [用户与权限](docs/lumaflow-governance.md) · [配置超级管理员](docs/lumaflow-self-host.md#配置超级管理员) | 新版源码中的角色权限与账号配置 |
| [依赖说明](docs/lumaflow-dependencies.md) | 必需组件、可选集成、内嵌代码和许可 |
| [路线图](docs/lumaflow-progress.md) · [Python SDK](docs/lumaflow-python.md) | 当前进度和 Python 接入指南 |

执行底座来自 [Tencent LoopForge v0.4.3](https://github.com/Tencent/LoopForge/tree/v0.4.3)。[MIT 许可](LICENSE) · [第三方声明](THIRD_PARTY_NOTICES.md) · [参与贡献](CONTRIBUTING.zh-CN.md) · [CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/platform.yml)

## Release

**[下载 Linux 候选版](https://github.com/Songhonglei/LumaFlow/releases/tag/candidate-f20c8fa)** · 纯净版、推荐版和完整版均提供 x86_64 与 arm64 安装包。[查看体积与安装方式](https://songhonglei.github.io/LumaFlow/#start)。

`v0.2.0-alpha.3` 是面向可信团队的自托管预发行版。平台镜像支持 Linux amd64 和 arm64。[部署边界](docs/lumaflow-self-host.md#部署边界)

**[下载安装包（.tar.gz）](https://github.com/Songhonglei/LumaFlow/releases/download/v0.2.0-alpha.3/lumaflow-v0.2.0-alpha.3.tar.gz)** · [SHA-256 校验文件](https://github.com/Songhonglei/LumaFlow/releases/download/v0.2.0-alpha.3/SHA256SUMS) · [发布说明](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.2.0-alpha.3) · [历史版本](https://github.com/Songhonglei/LumaFlow/releases)
