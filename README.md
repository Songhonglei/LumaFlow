# Luma Flow

[简体中文](README.zh-CN.md) · [Project site](https://songhonglei.github.io/LumaFlow/) · [Self-hosting](docs/lumaflow-self-host.md#english-quick-start) · [Business API](docs/lumaflow-openapi.yaml) · [Downloads](#release)

Luma Flow is an open-source, self-hosted workflow platform for finance and operations teams. Design a process, publish a version, and let team members submit or review work in the built-in workbench. Existing business systems can start the same process through a Webhook, or build their own workbench on the business API.

![A seven-node supplier document review with parallel steps, conditional routing, and human approval](site/assets/approval-detail.webp)

## What you can do

- **Design workflows** with forms, scripts, conditions, parallel steps, and human approval. Start with the month-end exception check or document review template.
- **Work from one inbox** in current source builds. Open the workbench for your pending and submitted tasks, find a process by name to start it, and search across workspaces you can access.
- **Review work** with a run graph, readable results, application details, and approval history. Return a request when information is missing and track the next attempt on the same run.
- **Connect your systems** with version-bound, idempotent Webhooks, or connect workflow nodes to an Agent, business API, MCP tool, or compatible model API.
- **Manage resources** at platform or workspace level. Share a resource across all or selected workspaces, set defaults, and allow workspace overrides.

| Workflow designer | Business workbench |
| --- | --- |
| [![Designer with both routes of the supplier document workflow](site/assets/workflow-designer.webp)](site/assets/workflow-designer.webp) | [![Supplier workbench showing its launch entry and a completed task](site/assets/workbench.webp)](site/assets/workbench.webp) |

Screenshots follow a seven-node supplier document review in the Chinese workbench, using synthetic data. Open an image to see it full-size.

## Quick start

On Linux with Docker Engine, Docker Compose v2, and Python 3, run the commands below to download, verify, and install the current [release](#release).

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

Open [the workbench](http://127.0.0.1:8090/work/). Create the first administrator and a separate reviewer account. Follow the [month-end walkthrough](docs/lumaflow-self-host.md#english-quick-start) to publish a template, submit the sample CSV, and approve its results. The two built-in templates run without model credentials.

## Python SDK

Connect Python 3.11+ applications to an existing Luma Flow server. [PyPI release](https://pypi.org/project/lumaflow-sdk/0.1.0a1/) · [Usage guide](docs/lumaflow-python.md)

```bash
python3 -m pip install lumaflow-sdk==0.1.0a1
```

## Documentation

| Guide | What it covers |
| --- | --- |
| [Self-hosting](docs/lumaflow-self-host.md) | Setup, demo, backup, restore, and upgrade |
| [Workbench guide](docs/lumaflow-workbench.md) | Personal tasks, cross-workspace search, shortcuts, and full- or half-width form fields in current source builds |
| [Integrations](docs/lumaflow-alpha.md) | Workflow resources, shared defaults, and a custom frontend |
| [Webhook](docs/lumaflow-webhooks.md) | Version binding, input schema, key lifecycle, and delivery |
| [Users and permissions](docs/lumaflow-governance.md) · [Super administrator setup](docs/lumaflow-self-host.md#配置超级管理员) | Roles and account setup for source builds with the new access model |
| [Dependencies](docs/lumaflow-dependencies.md) | Required services, optional integrations, vendored code, and licenses |
| [Roadmap](docs/lumaflow-progress.md) · [Python SDK](docs/lumaflow-python.md) | Roadmap and the Python integration guide |

Luma Flow is based on the [Tencent LoopForge v0.4.3](https://github.com/Tencent/LoopForge/tree/v0.4.3) execution platform. [MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Contributing](CONTRIBUTING.md) · [CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/platform.yml)

## Release

**[Linux candidate downloads](https://github.com/Songhonglei/LumaFlow/releases/tag/candidate-f20c8fa)** · Choose Minimal, Standard, or Full for x86_64 or arm64. [Compare sizes and installation options](https://songhonglei.github.io/LumaFlow/#start).

`v0.2.0-alpha.3` is a self-hosted prerelease for trusted environments. The platform image supports Linux amd64 and arm64. [Deployment and access model](docs/lumaflow-self-host.md#部署边界)

**[Download the installer (.tar.gz)](https://github.com/Songhonglei/LumaFlow/releases/download/v0.2.0-alpha.3/lumaflow-v0.2.0-alpha.3.tar.gz)** · [SHA-256 checksums](https://github.com/Songhonglei/LumaFlow/releases/download/v0.2.0-alpha.3/SHA256SUMS) · [Release notes](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.2.0-alpha.3) · [All releases](https://github.com/Songhonglei/LumaFlow/releases)
