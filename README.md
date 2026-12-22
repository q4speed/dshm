# DSHM 企业内网 AI 助手

## 开发入口

正式工程目录已建立，业务功能和打包流程尚待开发。**客户端包、服务端包、整体安装包各自维护版本。** 按交付设计，管理员只安装整体包，员工从内网首页下载客户端。客户端每次启动检查更新，支持内网在线更新和手动覆盖安装。详见[安装与更新需求](docs/需求调研/第一批需求/08-安装与更新.md)和[工程目录与分工](docs/工程目录.md)。

| 工作内容 | 入口 | 本端配套目录 |
| --- | --- | --- |
| 桌面应用、DSH 企业插件 | [客户端说明](client/README.md) | [测试](client/tests/) · [脚本](client/scripts/) · [安装包](client/packaging/) |
| 管理控制台、服务端、接口定义 | [管理端说明](manager/README.md) · [HTTPS API 约定](manager/openapi/README.md) | [测试](manager/tests/) · [脚本](manager/scripts/) · [安装包](manager/packaging/) |
| 整体包组装、安装、升级与重装 | [整体包说明](bundle/README.md) · [组件版本组合示例](bundle/manifests/selection.example.json) | [测试](bundle/tests/) · [脚本](bundle/scripts/) · [安装包](bundle/packaging/) |
| 需求评审和报告分享 | [需求调研文档索引](docs/需求调研/README.md) · [文档脚本](docs/scripts/README.md) | [第一批需求](docs/需求调研/第一批需求/) · [分享版](docs/需求调研/分享版/) |

## 现有演示版

**当前可体验 DSHM Desktop 0.2.0，适用于 Apple 芯片 Mac。** 客户端在独立窗口中运行 DeepSeek Harness，企业插件已预装。演示管理端只提供本机 API，两个程序需运行在同一台 Mac 上。下文分开安装两个演示包的步骤仅适用于旧演示版。整体安装包、下载首页和客户端自更新仍待实现。

## 首次体验

1. **启动管理端。** 解压 [管理端演示包](artifacts/DSHM-Manager-Lab-mac-arm64.tgz)，双击 `Start.command`，保留终端窗口。若服务已经运行，直接使用最近一次启动时给出的临时密码。
2. **安装桌面客户端。** 打开 [新版 DMG](artifacts/DSHM-Desktop-mac-arm64.dmg)，将 `DSHM Desktop.app` 拖进“应用程序”，弹出镜像后启动 **DSHM Desktop**。无需另装 Node、DSH 或企业插件。
3. **登录并验证。** 在客户端窗口输入账号 `demo` 和本次临时密码。进入侧栏“企业市场”，应能看到企业公告插件、通讯录连接器和会议纪要技能。

管理端地址为 `http://127.0.0.1:17836`。直接在浏览器打开该地址会返回 **401**，请在桌面客户端登录。若启动时打开了浏览器，请检查是否点到了旧版 **DSHM Lab**。

## 当前范围

演示版使用临时工作区。登出会卸载本次从市场安装的扩展，退出应用会清理工作区。请勿使用真实业务资料。正式 Web 管理页面、跨设备局域网部署、账号和服务地址管理、扩展持久化及 Windows 桌面安装包仍待完成。

| 想了解的内容 | 文档 |
| --- | --- |
| 安装、启停、检查服务和排查登录问题 | [演示与复测指南](poc/README.md) |
| 产品目标、交付范围和验收条件 | [需求记录](docs/需求调研/需求记录.md) |
| 第一批六模块、安装与更新、WorkBuddy 对标及 86 项验收 | [开发评审版](docs/需求调研/第一批需求-六模块开发评审.html) · [分章文档](docs/需求调研/第一批需求/00-首批范围与联调约定.md) · [验收 CSV](docs/需求调研/第一批需求/开发与验收清单.csv) |
| 早期全量对标与 58 项初步建议，范围和模型来源以第一批需求为准 | [原对标报告](docs/需求调研/WorkBuddy企业版对标与实施清单.md) · [原离线版](docs/需求调研/WorkBuddy企业版对标与实施清单.html) |
| 桌面架构、认证、私有市场和验证边界 | [技术调研与验证](docs/需求调研/技术调研与验证.md) |
| 实际界面与测试结果 | [登录窗口](poc/evidence/desktop-login.png) · [企业市场](poc/evidence/desktop-market.png) · [桌面测试日志](poc/evidence/mac-desktop-test.log) |

安装包位于本地 `artifacts/`，未纳入版本管理。只有源码时可按[构建说明](poc/README.md#从源码复测)生成。当前 Mac 应用仅做本地签名，尚未完成 Apple Developer ID 签名和公证。
