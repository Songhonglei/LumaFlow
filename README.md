# Luma Flow

[![Platform CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/platform.yml/badge.svg?branch=main)](https://github.com/Songhonglei/LumaFlow/actions/workflows/platform.yml) [![End-to-end CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/e2e.yml/badge.svg?branch=main)](https://github.com/Songhonglei/LumaFlow/actions/workflows/e2e.yml) [![Python SDK CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/lumaflow-python.yml/badge.svg?branch=main)](https://github.com/Songhonglei/LumaFlow/actions/workflows/lumaflow-python.yml) · [PyPI 0.1.0a1](https://pypi.org/project/lumaflow-sdk/0.1.0a1/) · [MIT License](LICENSE)

[简体中文](README.zh-CN.md) · [Project site](https://songhonglei.github.io/LumaFlow/) · [Self-hosting](docs/lumaflow-self-host.md#english-quick-start) · [Business API](docs/lumaflow-openapi.yaml) · [Downloads](#release)

Luma Flow is an open-source, self-hosted workflow platform for finance and operations teams. Design a process, publish a version, and let team members submit or review work in the built-in workbench. Existing business systems can start the same process through a Webhook, or build their own workbench on the business API.

![A seven-node supplier document review with parallel steps, conditional routing, and human approval](site/assets/approval-detail.webp)

## What you can do

- **Design workflows** with forms, scripts, conditions, parallel steps, and human approval. Start with the month-end exception check or document review template.
- **Review work** with a run graph, readable results, application details, and approval history. Return a request when information is missing and track the next attempt on the same run.
- **Connect your systems** with version-bound, idempotent Webhooks, or connect workflow nodes to a business API, external Agent, MCP tool, or compatible model API.
- **Manage resources** at platform or workspace level. Share a resource across all or selected workspaces, set defaults, and allow workspace overrides.

| Workflow designer | Business workbench |
| --- | --- |
| [![Seven-node supplier workflow designer with parallel steps, two branches, and workflow administrator controls](site/assets/workflow-collaboration.webp)](site/assets/workflow-collaboration.webp) | [![Supplier workbench showing its launch entry and a completed task](site/assets/workbench.webp)](site/assets/workbench.webp) |

Screenshots follow a seven-node supplier document review in the Chinese workbench, using synthetic data. Open an image to see it full-size.

### Roles and workflow collaboration

Platform administrators manage users, workspaces, and shared resources. Workspace administrators manage their own space. Multiple workflow administrators can edit and publish one workflow together, while participants see requests according to their task access. The new access model is available on `main`. [Users and permissions](docs/lumaflow-governance.md) · [Super administrator setup](docs/lumaflow-self-host.md#配置超级管理员)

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

Open [the workbench](http://127.0.0.1:8090/work/). Create the first administrator and a separate reviewer account. Follow the [month-end walkthrough](docs/lumaflow-self-host.md#english-quick-start) to publish a template, submit the sample CSV, and approve its results. The two built-in templates run without model credentials. The commands above install `v0.2.0-alpha.3`. To try the new access model on `main`, follow the source build steps. [Build from source](docs/lumaflow-alpha.md#开发环境启动)

## Python SDK

Use Python 3.11+ to connect to an existing Luma Flow server. List spaces and workflows, start tasks, read results, or submit through a Webhook. [PyPI release](https://pypi.org/project/lumaflow-sdk/0.1.0a1/) · [Python SDK guide](docs/lumaflow-python.md)

```bash
python3 -m pip install lumaflow-sdk==0.1.0a1
```

## Build and release verification

| Public record | What it covers |
| --- | --- |
| [Platform CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/platform.yml?query=branch%3Amain) · [End-to-end CI](https://github.com/Songhonglei/LumaFlow/actions/workflows/e2e.yml?query=branch%3Amain) | Automated tests, browser checks, and self-hosted workbench tests on `main`. |
| [SDK build and tests](https://github.com/Songhonglei/LumaFlow/actions/workflows/lumaflow-python.yml) · [PyPI publishing attestations](https://pypi.org/project/lumaflow-sdk/0.1.0a1/#security) | The SDK uses PyPI Trusted Publishing. The wheel and source distribution have attestations for the publishing repository, commit, workflow, and file hash. |
| [Installer checksums](https://github.com/Songhonglei/LumaFlow/releases/download/v0.2.0-alpha.3/SHA256SUMS) · [Release notes](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.2.0-alpha.3) | SHA-256 checksums for the installer and a pinned Linux amd64 and arm64 image digest. |
| [Tencent LoopForge v0.4.3 upstream release](https://github.com/Tencent/LoopForge/releases/tag/v0.4.3) · [MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md) | The upstream execution engine and the licenses and attribution for included code. |

## Documentation

| Guide | What it covers |
| --- | --- |
| [Self-hosting](docs/lumaflow-self-host.md) | Setup, demo, backup, restore, and upgrade |
| [Integrations](docs/lumaflow-alpha.md) | Workflow resources, shared defaults, and a custom frontend |
| [Webhook](docs/lumaflow-webhooks.md) | Version binding, input schema, key lifecycle, and delivery |
| [Users and permissions](docs/lumaflow-governance.md) · [Super administrator setup](docs/lumaflow-self-host.md#配置超级管理员) | Roles and account setup for source builds with the new access model |
| [Dependencies](docs/lumaflow-dependencies.md) | Required services, optional integrations, vendored code, and licenses |
| [Roadmap](docs/lumaflow-progress.md) · [Python SDK](docs/lumaflow-python.md) | Roadmap and the Python integration guide |

[Contributing](CONTRIBUTING.md)

## Release

`v0.2.0-alpha.3` is a self-hosted prerelease for trusted environments. The platform image supports Linux amd64 and arm64. [Deployment and access model](docs/lumaflow-self-host.md#部署边界)

**[Download the installer (.tar.gz)](https://github.com/Songhonglei/LumaFlow/releases/download/v0.2.0-alpha.3/lumaflow-v0.2.0-alpha.3.tar.gz)** · [SHA-256 checksums](https://github.com/Songhonglei/LumaFlow/releases/download/v0.2.0-alpha.3/SHA256SUMS) · [Release notes](https://github.com/Songhonglei/LumaFlow/releases/tag/v0.2.0-alpha.3) · [All releases](https://github.com/Songhonglei/LumaFlow/releases)
