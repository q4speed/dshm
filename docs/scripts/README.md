# 文档脚本

此目录只维护需求评审和报告分享工具。客户端、服务端、整体安装包的脚本分别放在 [client/scripts/](../../client/scripts/)、[manager/scripts/](../../manager/scripts/) 和 [bundle/scripts/](../../bundle/scripts/)。

从工程根目录执行。

| 命令或文件 | 用途 |
| --- | --- |
| `python3 docs/scripts/build-first-batch.py` | 读取 [第一批需求](../需求调研/第一批需求/) 的九个 Markdown 章节，重新生成[评审 HTML](../需求调研/第一批需求-六模块开发评审.html) 和 [验收 CSV](../需求调研/第一批需求/开发与验收清单.csv)。依赖 Markdown 和 beautifulsoup4。 |
| [first-batch.html.in](first-batch.html.in) | 上述评审页的模板。调整样式或筛选逻辑时改此文件再生成。 |
| `node docs/scripts/share-report.mjs` | 在局域网分享[WorkBuddy 早期对标报告](../需求调研/分享版/WorkBuddy企业版对标与实施清单-分享版.html)。每次启动生成新链接，默认使用 en0 和端口 17837。按 Ctrl+C 停止。 |

分享脚本只加载指定的早期报告。更新第一批评审页不会改变已分享的内容。
