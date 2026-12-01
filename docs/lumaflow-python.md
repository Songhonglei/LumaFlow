# Luma Flow 的 Python 发布计划

第一版计划提供 Python SDK，通过现有 `/api/work/v1` 接入自托管服务。Go 平台、工作台、Docker 沙箱和 MySQL 继续按 [自托管指南](lumaflow-self-host.md) 部署。当前可用的集成入口是 [业务 API](lumaflow-openapi.yaml) 和 [Webhook](lumaflow-webhooks.md)。

| 范围 | 首版计划 |
| --- | --- |
| 发行包 | 暂用 `lumaflow-sdk`，导入名计划为 `lumaflow`。发布前复核名称和所有权。 |
| 接口 | 按授权账号列出空间和工作台，发起和查询任务。支持用独立 Webhook 密钥发起指定流程。 |
| 认证 | 客户端接收服务地址和调用凭据。个人 API Token 与 Webhook 密钥使用不同的接口与权限。 |
| 行为 | 支持调用超时、明确的错误类型和幂等编号。重试沿用原编号，由调用方决定何时重试。 |
| 元数据 | 独立的 `pyproject.toml`，标注 Python 版本、许可、项目主页、文档和源码链接。 |

## 发布验收

1. 在独立包目录核对 [OpenAPI 契约](lumaflow-openapi.yaml)，测试认证失败、输入错误、重复发起和权限范围。
2. 构建 wheel 和 sdist，检查许可、包内容和项目链接。在干净虚拟环境安装两个产物各自验证。
3. 用 TestPyPI 做试装，再通过 GitHub Actions 的 PyPI Trusted Publishing 发布。用真实的合成流程检查 Python 调用和任务读回。
4. 发布成功后，在 README 和主页补充实际安装命令和已发布版本。

截至 2026 年 12 月 1 日，PyPI 公开索引未检索到 `lumaflow-sdk`。项目当前处于 SDK 规划阶段。仓库中的 [`local/pyproject.toml`](../local/pyproject.toml) 属于上游 LoopForge Local 的 `devflow-workflow`，另有独立发行和用途。

[PyPA 打包指南](https://packaging.python.org/en/latest/tutorials/packaging-projects/) · [PyPI Trusted Publishing](https://docs.pypi.org/trusted-publishers/)
