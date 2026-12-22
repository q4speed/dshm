# 客户端

[工程目录](../docs/工程目录.md) · [管理端 HTTPS API](../manager/openapi/README.md) · [演示版参考](../poc/README.md)

本工程构建 macOS DMG、Windows 安装程序和各平台在线更新所需文件。一次安装包含桌面应用、DSH 和预装企业插件。发布团队将这些产物与服务端包组装成[整体安装包](../bundle/README.md)，员工从内网首页获取客户端。以下为开发分工，尚未接入构建工具。

| 要做的事 | 放在哪里 |
| --- | --- |
| 客户端自身版本，供安装包、关于页和启动检查使用 | [VERSION](VERSION) |
| 窗口、系统菜单、启动与退出、系统集成 | [desktop/](desktop/) |
| 每次启动检查、更新提示、下载校验、退出替换、重启与修复 | [desktop/updater/](desktop/updater/) |
| DSH 版本、启动配置、预装插件清单 | [runtime/](runtime/) |
| 员工可见的登录、市场、模型、品牌与设置 | [plugin/ui/](plugin/ui/) 下的 `account`、`market`、`models`、`settings` |
| 管理端地址、HTTPS 请求、认证信息传递、错误转换 | [plugin/host/manager-api/](plugin/host/manager-api/) |
| 登录状态与凭据、安装与运行、安全判定 | [plugin/host/](plugin/host/) 下的 `identity`、`tools`、`security` |
| 事件上报、模型路由、配置同步 | [plugin/host/](plugin/host/) 下的 `telemetry`、`models`、`config` |
| 开发、构建、测试和打包的可执行命令 | [scripts/](scripts/) |
| 安装器模板、打包配置、应用图标等输入 | [packaging/](packaging/) 下的 `common`、`macos`、`windows` |
| 客户端测试与模拟数据 | [tests/](tests/) 下的 `unit`、`integration`、`e2e`、`offline`、`fixtures` |

## 桌面端更新

客户端构建按 `dist/<客户端版本>/<平台>-<架构>/` 输出。供首页下载的完整安装包与应用内更新文件采用同一版本，供整体包选取。每次正常启动从当前可信服务端[检查更新](../manager/openapi/client/updates/README.md)。首次尚未选择服务端时，选择后补查。更新程序位于桌面层，保留登录前和插件故障时的修复能力。

内网在线更新和从首页下载的手动覆盖安装都应保留用户数据。企业市场的技能、连接器和可选插件继续由 `plugin/host/tools/` 管理。DSH 运行时和预装企业插件随桌面客户端一起更新。

## 一次改动如何分工

例如增加“安装技能”操作，按钮与进度放在 `plugin/ui/market/`，安装、版本检查和恢复放在 `plugin/host/tools/`，调用管理端目录及制品接口经过 `plugin/host/manager-api/`。测试用的技能包放在 `tests/fixtures/skills/`，从员工登录到安装成功的流程放在 `tests/e2e/`。

UI 和 Host 属于同一个企业插件。管理端 API 定义由管理端维护，客户端不引用管理端服务的源码。用户可选插件与预装企业插件的职责分开。
