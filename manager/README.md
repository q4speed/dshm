# 管理端

[工程目录](../docs/工程目录.md) · [HTTPS API 约定](openapi/README.md) · [第一批需求](../docs/需求调研/第一批需求/00-首批范围与联调约定.md)

本工程构建服务端包，包含 Web 控制台、客户端下载首页、服务程序和离线依赖。发布团队将服务端包和各平台客户端包组装为[整体安装包](../bundle/README.md)交给管理员。以下为目录分工，尚未选定具体框架。

| 要做的事 | 放在哪里 |
| --- | --- |
| 服务端自身版本，供服务端构建与部署核对 | [VERSION](VERSION) |
| 员工下载首页、平台选择、版本和覆盖安装说明 | [web/src/download/](web/src/download/) |
| 读取生效清单、匹配平台、检查版本、受控文件下载 | [server/src/distribution/](server/src/distribution/) |
| 管理员页面、表单、列表与操作反馈 | [web/src/modules/](web/src/modules/) |
| 控制台调用管理端的请求封装 | [web/src/api/](web/src/api/) |
| 服务端接口实现、校验、授权与业务逻辑 | [server/src/modules/](server/src/modules/) |
| 数据库初始化、版本升级与迁移 | [server/migrations/](server/migrations/) |
| HTTPS 接口定义和两端共用的数据格式 | [openapi/](openapi/README.md) |
| 开发、构建、测试、运维和打包的可执行命令 | [scripts/](scripts/) |
| 离线安装器模板、配置和依赖清单 | [packaging/](packaging/) |
| 管理端测试与模拟数据 | [tests/](tests/) 下的 `unit`、`integration`、`e2e`、`offline`、`fixtures` |

## 安装包与下载首页

服务端包输出到 `dist/<服务端版本>/`。客户端文件由整体包部署在独立的分发目录。服务端无需把客户端二进制编入 Web 源码。下载首页与[启动检查接口](openapi/client/updates/README.md)都按同一生效清单查找版本及文件。

首页 `/` 提供客户端下载与管理入口，控制台 `/admin/` 需要管理员身份。建议在管理端系统信息中显示整体、服务端及已发布客户端版本。客户端下载属于交付功能，独立于六个业务模块和企业工具市场。

## 页面与服务端共用模块名

| 模块 | 页面 | 服务端 |
| --- | --- | --- |
| 账号与认证 | [identity](web/src/modules/identity/) | [identity](server/src/modules/identity/) 中的 `accounts/` 负责账号与会话，`providers/local/` 负责本地认证，[企业微信](server/src/modules/identity/providers/wecom/README.md)仅预留 |
| 工具管理 | [tools](web/src/modules/tools/) | [tools](server/src/modules/tools/) 按 `skills`、`connectors`、`plugins` 管理三类制品和授权 |
| 安全策略 | [security](web/src/modules/security/) | [security](server/src/modules/security/) 负责策略、下发和风险事件 |
| 数据统计 | [statistics](web/src/modules/statistics/) | [statistics](server/src/modules/statistics/) 负责事件接收、统计和查询 |
| 模型管理 | [models](web/src/modules/models/) | [models](server/src/modules/models/) 负责企业模型、使用范围与推理代理 |
| 企业设置 | [settings](web/src/modules/settings/) | [settings](server/src/modules/settings/) 负责品牌、页面、功能权限和配置版本 |

例如管理员禁用账号，页面改动归 `web/src/modules/identity/`，禁用、会话失效和授权检查归 `server/src/modules/identity/accounts/`。管理接口的测试归 `tests/integration/`，管理员点击禁用的流程归 `tests/e2e/`。员工桌面端如何处理失效会话由[客户端](../client/README.md)验证。
