# 参与插件开发

[English](CONTRIBUTING.md)

遵循同步自 Core 的[编码规范](docs/agent/zh-CN/standards/README.md)和本仓流程。工具与检查见[开发指南](docs/agent/zh-CN/development/README.md)。较大的行为或数据改动先开 Issue 说明使用场景和预期结果。添加依赖前说明必要性和替代方案，取得维护者明确批准后再添加。

SDK 版本固定在 `go.mod`，由 Dependabot 每天检查并开 `build(deps): 升级 AlonaBot SDK` PR 升级。

## 分支与提交

从最新 `main` 创建用途明确的分支，例如 `feat/greeting`、`fix/config`、`docs/usage`。Git 写操作在独立 worktree 进行；一个 PR 解决一个连贯问题，并保留其他贡献者的工作。commit、push 和发布遵循维护者的明确授权。

每个 commit 应包含完整、可审阅的修改：同步受影响调用者、配置、翻译和文档，运行与修改相关的检查，排除个人记录、凭据、运行数据和临时测试。commit message 遵循下方提交 PR 规范，使用简体中文说明改动及必要原因。代码注释和内部维护说明同样使用简体中文。日志、错误、标识符、CLI 输出使用英文；公开指南和 changelog 提供对应的中英版本。

只提交通过真实入口的集成测试。现有 `integration/adapter_test.go` 经 `New()` 驱动真实 Core/SDK 与本地 QQ 模拟端。单元、边界与临时测试放已忽略的 `*_local_test.go`，一次性脚本放已忽略的 `tmp/test/`。每个 PR 默认新增一个主路径集成测试；需要多个时说明理由，并记录新增的提交测试行数。

## 提交 PR

提交消息、PR 标题与最终 squash 消息统一遵循 [Core 贡献规范](https://github.com/AlonaBot/AlonaBot/blob/main/CONTRIBUTING.zh-CN.md)。

1. 使用 `type(scope): 中文摘要`，例如 `fix(config): 修复配置读取`。类型采用 Core 支持的 Conventional Commits 类型；scope 为实际修改的模块名，使用小写英文字母或数字，可用连字符连接。摘要说明技术变化，省略任务编号、模型与执行工具署名。
2. 破坏性变更使用 `type(scope)!: 中文摘要`，并在提交正文、PR 的兼容性段落及最终 squash 正文中独立写一行 `BREAKING CHANGE: 具体影响及迁移方式`。
3. PR 指向 `main`，按 [PR 模板](.github/PULL_REQUEST_TEMPLATE.md)填写变更原因、实际验证、兼容性与风险，并完成清单。写明提交的测试新增行数与本地未提交测试结果，关联 Issue 使用 `Closes #编号`。
4. [PR metadata](.github/workflows/pr-metadata.yml) 校验标题、正文及相对 base 的全部新增提交；工作流读取受信 base，PR 内容与 head Git 对象仅作为数据校验。维护者核对确认项与实际改动。
5. 合并前用 `go run github.com/AlonaBot/AlonaBot/scripts/commitcheck <消息文件>` 校验最终 squash 消息。`main` 要求当前 head 的必需检查通过、同步主分支并解决讨论；仅开放 squash merge，规则同样约束管理员。

在仓库根执行 `git config --local core.hooksPath scripts/hooks` 启用提交消息校验；该设置对本仓库及关联 worktree 生效。Dependabot 保持每日 SDK 升级，生成的提交与 PR 同样遵循上述规范。

## 反馈与许可

Bug 报告附插件/SDK 版本、系统/架构、复现步骤、预期与实际行为及完整相关报错，并移除凭据和真实用户数据。漏洞通过[私密安全报告](https://github.com/AlonaBot/AlonaBot/security/advisories/new)提交；通用求助前往[讨论区](https://github.com/AlonaBot/AlonaBot/discussions)。派生仓库应按自身支持渠道更新联系链接。

统一编码规则先在 Core 修改，仓库专用依赖与已批准例外写入编码规范文末。维护者流程见[发布指南](docs/agent/zh-CN/releasing.md)。贡献采用 [MIT License](LICENSE)，按要求保留第三方版权声明。
