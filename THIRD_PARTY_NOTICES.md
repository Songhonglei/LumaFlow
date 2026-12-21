# Third-Party Notices

Luma Flow extends Tencent LoopForge v0.4.3 and retains the copyright and MIT terms in the [root license](LICENSE). See the [dependency guide](docs/lumaflow-dependencies.md) for the supported deployment paths and the components each one uses. [Upstream source](https://github.com/Tencent/LoopForge/tree/v0.4.3)

## Superpowers

Portions of the following paths are derived from the Superpowers project:

- `local/.codebuddy/skills/brainstorming/`
- `local/.codebuddy/skills/writing-plans/`
- `local/.codex/skills/superpowers/brainstorming/`
- `local/.cursor/skills/brainstorming/`
- `local/.cursor/skills/writing-plans/`
- `local/.claude/skills/brainstorming/`
- `local/.claude/skills/writing-plans/`

Reviewed upstream version: `v5.1.0`

Upstream project: <https://github.com/obra/superpowers>

The local copies are vendored and may contain compatibility adaptations for this workflow.

MIT License

Copyright (c) 2025 Jesse Vincent

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## Platform editor distributions

- `web/monaco/`: Historical standalone Monaco Editor, MIT, Microsoft. The redundant standalone runtime was removed. The original `LICENSE` and `ThirdPartyNotices.txt` are included.
- `web/vscode-web/`: Code-OSS web distribution from `vscode-web@1.91.1`, based on Microsoft Visual Studio Code. The development build retrieves the unmodified distribution via `scripts/prepare-workspace-ide.mjs` and verifies its SHA-512 digest. The Code-OSS MIT license and upstream third-party notices are included in that directory. This is not the proprietary Microsoft-branded Visual Studio Code distribution.
- `web/vendor/echarts/`: Apache ECharts 6.1.0. The directory retains the Apache-2.0 license, NOTICE, D3 license, checksum and source references.
- `web/app/` and `chatbot/src/`: Harness UI, Grasp and Lobe Icons source and license information is linked from [design.md](design.md#设计参考) and the [provider logos README](chatbot/src/assets/provider-logos/README.md).
- `web/workbench/` and `site/assets/`: Luma Skill Hub mark and favicon, MIT. See the [workbench license](web/workbench/lumaskill-brand-license.txt) and [site license](site/assets/lumaskill-brand-license.txt).
- `go.mod` / `go.sum`: Go dependencies; complete original module licenses and notices are bundled in `third_party/go/THIRD_PARTY_NOTICES.txt`. Refresh with `python3 scripts/collect-go-notices.py --write` after reviewing dependency changes. Binary distributions must retain this bundle.

## Executor CLI packages

The Docker build downloads pinned Codex, CodeBuddy and DeepSeek Harness (`@deepseek-ai/dsh`, MIT) CLI packages from their provider registries. DeepSeek Harness depends on `@img/sharp-libvips-linux-x64` / `@img/sharp-libvips-linux-arm64`, unmodified prebuilt libvips shared libraries under LGPL-3.0-or-later; the library versions are listed in the package's `versions.json`, and their sources are available from https://github.com/libvips/libvips and https://github.com/lovell/sharp-libvips. Claude Code is proprietary and is not included in published images. When a conversation asks to install a missing CLI, the platform downloads the pinned `@anthropic-ai/claude-code` or `@deepseek-ai/dsh` package, or the public npm package for OpenCode, Kimi Code or Pi, into the installation's data directory. Cursor CLI and Antigravity are installed with their providers' installers. A LOOP sandbox that selects Claude Code, OpenCode, Kimi Code or Pi installs the same package on first use. These packages and their bundled dependencies retain the licenses/notices shipped by their providers and are subject to those providers' terms; they are not relicensed under LoopForge's MIT license. Provider accounts, credentials and service terms apply separately. The installed packages retain their original license/readme files.

The platform image also includes the official WeCom CLI `@wecom/cli@1.3.4` and its matching platform binary package, distributed under the MIT License, Copyright (c) 2026 WeCom. Their original license and readme files are retained in the image's npm package directories. Source: <https://github.com/WecomTeam/wecom-cli>.
