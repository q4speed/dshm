# 管理端 HTTPS API

正式客户端和管理控制台通过 HTTPS 调用管理端。管理端负责维护接口定义。当前仅预留目录，具体路径、字段和版本策略待开发评审。

| 目录 | 范围 | 调用方 |
| --- | --- | --- |
| [client/](client/) | 服务识别、员工登录、有效配置、市场、企业模型、事件上报 | [企业插件 Host](../../client/plugin/host/manager-api/) |
| [client/updates/](client/updates/README.md) | 客户端版本查询、安装和更新文件下载 | [下载首页](../web/src/download/) 与 [桌面更新程序](../../client/desktop/updater/) |
| [admin/](admin/) | 账号维护、资源发布、策略管理、统计查询、企业设置 | [管理控制台](../web/src/api/) |
| [schemas/](schemas/) | 共用数据结构、错误响应、[事件及回执](schemas/events/)、[资源清单](schemas/resources/) | 引用这些结构的接口 |

目录名区分使用者，不约束 URL 前缀。例子见[账号与认证](../../docs/需求调研/第一批需求/01-账号管理.md)中的 `POST /auth/login` 和 `GET /admin/accounts`。接口的执行逻辑在 [server/src/modules/](../server/src/modules/)。

## 接口变更如何协作

1. 管理端开发者在对应接口定义中写清请求、响应、认证要求、错误和示例。重复使用的数据结构在 `schemas/` 维护一份。
2. 调用方依据同一份定义编写请求封装或生成类型。客户端和 Web 不另存一份手写规范，运行时也不需要读取本目录。
3. 修改已有接口时说明对已部署桌面版本的影响。服务端验证响应和授权，调用方验证解析与异常处理。两端分别维护测试。

例如技能版本清单增加可选字段，格式在 `schemas/resources/` 更新，管理端验证发布与返回，客户端验证收到新字段和缺少该字段时的行为。
