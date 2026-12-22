"""Regenerate the offline review and CSV. Requires Markdown and beautifulsoup4."""
from pathlib import Path
from html import escape
from collections import Counter
import csv
import re

import markdown
from bs4 import BeautifulSoup

root = Path(__file__).resolve().parents[1] / "需求调研"
folder = root / "第一批需求"
# Preserve existing filenames and anchors while presenting delivery before the final test plan.
sections = [
    (0, "overview", "范围与约定"),
    (1, "A", "账号与认证"),
    (2, "T", "工具管理"),
    (3, "S", "安全策略"),
    (4, "D", "数据统计"),
    (5, "M", "模型管理"),
    (6, "E", "企业设置"),
    (8, "U", "安装与更新"),
    (7, "plan", "联调与决策"),
]
style = {"WB": "wb", "DSH": "dsh", "补充": "more", "已定": "fixed", "待定": "wait", "对标": "wb"}
heads = ["编号", "模块", "需求来源", "功能", "牵头", "验收场景与预期"]
cases, chapters, navigation = [], [], []
sources = set()


def tag(label):
    return '<span class="tag ' + style[label] + '">' + label + '</span>'


for n, key, label in sections:
    path, = folder.glob(f"{n:02d}-*.md")
    src = path.read_text(encoding="utf-8")
    markup = markdown.markdown(src, extensions=["tables", "fenced_code", "sane_lists"])
    dom = BeautifulSoup(markup, "html.parser")
    title = dom.h1
    title.extract()
    for link in dom.select("a"):
        assert link["href"].startswith("https://"), link
        sources.add(link["href"])
        link["target"], link["rel"] = "_blank", "noreferrer noopener"
    toc = []
    for i, node in enumerate(dom.select("h2,h3"), 1):
        node["id"] = key + "-" + str(i)
        labeltext = re.sub(r"【[^】]*】", "", node.get_text()).strip()
        toc.append(f'<a href="#{node["id"]}">{escape(labeltext)}</a>')
    count = 0
    for table in dom.select("table"):
        header = [t.get_text(strip=True) for t in table.select("thead th")]
        num = len(header)
        table["class"] = "cols" + str(num)
        for row in table.select("tbody tr"):
            arr = [t.get_text(strip=True) for t in row.select("td")]
            assert len(arr) == num and all(arr), (path, arr)
            if header[0] != "编号" or header[1] != "需求来源":
                continue
            count += 1
            ident, basis, feature, lead, expected = arr
            assert ident == f"{key}{count:02d}" and basis in ("对标", "补充", "已定"), arr
            cases.append([ident, label, basis, feature, lead, expected])
            row["id"] = ident
            table["class"] = "items"
            row.select("td")[1].string.wrap(dom.new_tag("span", attrs={"class": "tag " + style[basis]}))
        table.wrap(dom.new_tag("div", attrs={"class": "wide", "tabindex": "0"}))
    navmark = key if count else f"{n:02d}"
    extra = f"<small>{count}</small>" if count else ""
    navigation.append(f'<a href="#{key}"><b>{navmark}</b>{label}{extra}</a>')
    article = re.sub(r"【(WB|已定|补充|DSH|待定)】", lambda m: tag(m[1]), str(dom))
    link = f'<a class="jump" href="#cases-{key}">筛选本章 {count} 项验收 →</a>' if count else ""
    chapters.append(f'<article id="{key}"><header>{title}{link}</header><div class="index">{"".join(toc)}</div>{article}</article>')

assert {(c[0][0], c[1]) for c in cases} == {
    (key, label) for _, key, label in sections if key not in ("overview", "plan")
}
assert len(set(c[0] for c in cases)) == len(cases)
for row in cases:
    assert not any(c.lstrip().startswith(("=", "+", "-", "@")) for c in row)
with (folder / "开发与验收清单.csv").open("w", encoding="utf-8-sig", newline="") as out:
    w = csv.writer(out, quoting=csv.QUOTE_ALL)
    w.writerow(heads)
    w.writerows(cases)
rows = []
for row in cases:
    ident, module, origin, feature, lead, expected = map(escape, row)
    rows.append(f'<tr><td><a href="#{ident}">{ident}</a></td><td>{module}</td><td>{tag(origin)}</td><td>{feature}</td><td>{lead}</td><td>{expected}</td></tr>')
values = {
    "nav": "".join(navigation), "articles": "\n".join(chapters), "count": str(len(rows)),
    "rows": "\n".join(rows), "refs": str(len(sources)), "headers": "".join(f"<th>{h}</th>" for h in heads),
}
template = Path(__file__).with_name("first-batch.html.in").read_text(encoding="utf-8")
html = re.sub(r"@@([a-z]+)@@", lambda m: values[m[1]], template)
assert "@@" not in html and "《" not in html and "§" not in html
(root / "第一批需求-六模块开发评审.html").write_text(html, encoding="utf-8")
print(len(rows), "cases", dict(Counter(c[2] for c in cases)), len(sources), "source URLs")
