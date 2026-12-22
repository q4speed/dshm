# DSHM 桌面版演示与复测指南

[项目首页](../README.md) · [产品需求](../docs/需求调研/需求记录.md) · [技术调研与验证](../docs/需求调研/技术调研与验证.md)

演示版要求客户端和管理端在同一台 Apple 芯片 Mac 上运行。安装包内已包含所需运行时。请勿放入真实业务资料、账号或 API Key。

## 启动演示管理端

**如果管理端已经运行，直接使用本次启动时给出的临时密码登录。** 重复启动会导致端口冲突，重启会让旧密码和旧会话失效。

首次使用时解压 [DSHM-Manager-Lab-mac-arm64.tgz](../artifacts/DSHM-Manager-Lab-mac-arm64.tgz)，双击 `DSHM-Manager-Lab/Start.command`，保留终端窗口。也可以在项目根目录执行以下命令。

```sh
shasum -a 256 -c poc/evidence/SHA256SUMS
tar -xzf artifacts/DSHM-Manager-Lab-mac-arm64.tgz -C artifacts
./artifacts/DSHM-Manager-Lab/Start.command
```

终端会打印服务地址 `http://127.0.0.1:17836`、账号 `demo` 和随机临时密码。以后启动时只需再次运行 `Start.command`。若使用源码，运行 `node poc/manager.mjs` 即可，两个启动方式任选其一。

## 使用 macOS 桌面版 0.2.0

使用 [DSHM-Desktop-mac-arm64.dmg](../artifacts/DSHM-Desktop-mac-arm64.dmg)，适用于 Apple 芯片 Mac。旧版 `DSHM-Lab-mac-arm64.dmg` 会打开浏览器。两个版本名称不同，安装新版后请从“应用程序”中启动 **DSHM Desktop**，旧版 Dock 图标仍指向 DSHM Lab。

1. 双击新版 DMG，把 `DSHM Desktop.app` 拖入“应用程序”，再弹出磁盘镜像。
2. 打开 **DSHM Desktop**。应用会在独立的 macOS 窗口中展示登录页。DSH 运行时、Node、Electron 和企业插件已随包预装。没有启动管理端时也能打开登录页。
3. 确认管理端正在运行。在客户端输入 `demo` 和本次启动时生成的临时密码，点击“登录”。
4. 阅读预览说明后点击“继续”，在侧栏选择“企业市场”。可安装、升级和卸载样例扩展。参见[登录窗口](evidence/desktop-login.png)和[市场实测](evidence/desktop-market.png)。
5. 应用菜单提供“退出登录”。按 ⌘Q 退出应用并停止本机 DSH 服务，管理端独立运行。

产物位于项目根目录的 `artifacts/`，不纳入版本管理。[校验值](evidence/SHA256SUMS) 对应本次测试包。应用已做本地 ad-hoc 签名，尚未使用 Apple Developer ID 签名或公证。

## 检查服务和插件

演示管理端只提供 API，没有 Web 管理页面。要确认服务是否有响应，可在另一终端执行以下命令。

```sh
lsof -nP -iTCP:17836 -sTCP:LISTEN
curl --noproxy '*' --max-time 3 -sS -o /dev/null -w 'HTTP %{http_code}\n' http://127.0.0.1:17836/catalog
```

预期看到 `node` 监听 `127.0.0.1:17836`，匿名请求返回 `HTTP 401`。这两项只能证明端口在监听、请求被拒绝。要确认登录和目录可用，请在桌面客户端登录并检查“企业市场”。

| 操作 | 预期结果 |
| --- | --- |
| 登录后查看侧栏 | 出现“企业工作台”和“企业市场”，说明预装插件已加载 |
| 进入企业市场 | 显示“企业公告插件”“通讯录连接器”“会议纪要技能” |
| 选择一个样例，依次点击“安装”“升级”“卸载” | 版本从 1.0.0 变为 1.1.0，卸载后显示“未安装” |
| 在应用菜单选择“退出登录” | 同一窗口回到登录页，本次安装的样例被卸载。预装企业插件仍随应用保留 |

## 停止与重启

- **退出客户端**可按 ⌘Q。本次临时工作区随应用退出清理，独立管理端继续运行。
- **停止管理端**可在启动它的终端按 Ctrl+C。已登录的客户端会回到登录页。再次启动管理端后，用新临时密码登录。
- **运行桌面自动化验收前**先停止手动启动的演示管理端。`check-mac.sh` 会自行启动随包管理端并使用 17836 端口。

## 常见问题

| 现象 | 原因与处理 |
| --- | --- |
| 浏览器打开 `http://127.0.0.1:17836/` 显示 401 | 根地址需要鉴权。请在 **DSHM Desktop** 的登录窗口输入账号和临时密码 |
| 浏览器打开桌面程序的随机端口显示 403 | 该端口属于应用内部 DSH 服务，只有本次桌面窗口带有启动凭据 |
| 启动应用后打开系统浏览器 | 检查是否启动了旧版 DSHM Lab。请从“应用程序”打开 DSHM Desktop |
| 启动管理端时出现 `EADDRINUSE` | 先执行上面的 `lsof` 命令确认端口占用者。若已启动演示管理端，复用现有实例即可 |
| 客户端提示无法连接管理端 | 确认两端都在同一台 Mac 上，管理端终端仍在运行，登录页地址为 `http://127.0.0.1:17836` |
| 客户端提示账号或密码错误 | 使用账号 `demo`，检查是否误用了上次启动的临时密码。当前密码以最近一次成功启动时的输出为准 |

## 从源码复测

在项目根目录运行。本次测试使用 Node 24.24.0、全局安装的 `@deepseek-ai/dsh@0.3.0-rc.4` 和 pnpm 11.1.1。复测不需要真实账号、模型服务或外部 npm 源。

| 命令 | 说明 |
| --- | --- |
| `./poc/check.sh` | 临时管理端、DSH Web、登录与账号禁用、三类扩展运行时测试 |
| `./poc/check-registry.sh` | 启动独立的私有 npm 测试仓库，检查标准 DSH bundle 配置持久化，需 pnpm |
| `./poc/packaging/build-mac.sh` | Apple 芯片 Mac 上制作桌面版。需要 Xcode 命令行工具、hdiutil、带 LICENSE 的独立 Node 分发目录。首次构建从 Electron 官方发行页下载 v44.11.5 并核对 SHA-256。也可事先放入 `artifacts/.cache/electron-v44.11.5-darwin-arm64.zip`。 |
| `./poc/packaging/check-mac.sh` | 校验 DMG，复制应用到临时目录，弹出镜像。用 macOS 启动服务检查独立窗口，再用 Playwright 驱动真实 Electron 进程。此项需要 Playwright。 |
| `node poc/manager.mjs` | 手动启动本机模拟管理端 |
| `DSHM_CLI="$(npm root -g)/@deepseek-ai/dsh/lib/bin.js" node poc/client.mjs --no-open` | 手动启动开发机上的 DSH 和企业插件 |

桌面测试依赖 Playwright，使用包内的 Electron。独立 Web 测试 `check.sh` 的可选浏览器部分使用 Chrome。下面的命令适用于当前目录可以解析 `playwright` 的环境，也可将 `DSHM_PLAYWRIGHT` 指定为现有 Playwright 包的绝对路径。

```sh
export DSHM_PLAYWRIGHT="$(node -p "require.resolve('playwright')")"
export DSHM_SCREENSHOT="$PWD/poc/market.png"
./poc/check.sh
./poc/packaging/check-mac.sh
```

[桌面版验收结果](evidence/mac-desktop-test.log)、[早期浏览器验证](evidence/mac-test.log) 和 [私有仓库验收结果](evidence/registry-test.log) 分别保存。脚本检查当前 DSH Node 进程的普通 TCP 连接，桌面会话限制页面请求目的地。整机网络隔离、DNS、子进程网络和内网证书验收仍需单独测试。

## Windows x64 候选构建步骤

本轮没有 Windows 执行环境。构建机需使用 Windows x64 原生 Node、npm、同版 DSH 和 Inno Setup 6.3 或更高版本，将 `ISCC.exe` 放入 PATH。使用干净的构建环境，保留 Node 同目录下的 LICENSE。参考 [Inno Setup 编译器说明](https://jrsoftware.org/ishelp/topic_compilercmdline.htm)。

```powershell
./poc/packaging/build-windows.ps1
```

目标输出为 `artifacts/DSHM-Lab-win-x64.exe`。在 Windows 测试机上启动 `node poc/manager.mjs` 作为单独的模拟服务，再安装测试包，从开始菜单启动客户端。应验证空白用户首次运行、没有全局 Node 与 npm 的客户端环境、含空格或中文路径、版本升级和卸载。这个模板沿用 Web 方案，未包含官方 Electron 桌面应用。

## 代码入口和限制

- [desktop/main.mjs](desktop/main.mjs) 创建 Electron 窗口、菜单和隔离会话，启动 DSH 并在退出时回收子进程。[check-desktop.mjs](packaging/check-desktop.mjs) 验证已打包窗口内的插件和认证。
- [client.mjs](client.mjs) 初始化隔离 profile。[plugin/host.mjs](plugin/host.mjs) 实现认证、管理端交互和受管扩展加载。[plugin/client.js](plugin/client.js) 注册 DSH 页面。
- [manager.mjs](manager.mjs) 只提供模拟登录、账号状态、目录、制品和 MCP。禁用账号通过自动化测试内部接口模拟，没有管理员网页。
- [check.mjs](check.mjs) 校验接口响应和实际运行行为。[check-registry.mjs](check-registry.mjs) 独立验证标准包的安装命令，测试结束清理临时 profile。
- [pins.json](plugin/pins.json) 只允许这六个样例制品。修改演示制品后会触发完整性拒绝。现有试验没有完整部署签名、持久存储、模型调用、故障回滚或正式授权策略。
