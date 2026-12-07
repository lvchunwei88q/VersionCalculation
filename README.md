# vcalc

A Git-driven version computation tool that runs locally and never modifies the
repository it inspects.

Given any repository, `vcalc` derives a version string from the nearest release
tag, the commit distance and the short SHA — no commit message parsing, no
boilerplate files, no changes to the project being measured.

## Why

Most version-derivation tools depend on commit messages (Conventional Commits).
That works only as long as every message is well formed; once the convention
breaks, the numbers stop meaning anything.

`vcalc` treats the commit message as the **weakest** signal. The version of a
commit is a pure function of `nearest tag + commit distance + sha`, so the same
commit yields the same version on any machine, in any clone, at any time.

## Design

| Signal | Rebuildable? | Where it lives |
| --- | --- | --- |
| Base version (`VERSION`) | yes, human-declared | committed |
| Change type (breaking / api / bug) | **no** — human judgement | committed (trailer or notes) |
| Per-commit version string | yes, computed | never stored |
| Current computed result | yes | generated, git-ignored |

A tag marks a release point. Every other commit is positional, expressed as
`1.4.2+build.7.gabc1234`.

## Planned CLI

```text
vcalc show                 # print the full version of HEAD
vcalc --write              # same, and write ./VERSION
vcalc bump --type api      # 0.3.5.20 -> 0.4.0.0
vcalc check                # report unannotated / malformed / contradictory records
vcalc export | import      # dump or restore the local cache
```

## Status

Design stage. No code yet.

## License

MIT

---

# vcalc（中文）

一个由 Git 驱动的版本号计算工具，完全本地运行，不修改它所检查的仓库。

给定任意仓库，`vcalc` 从最近的发布 tag、提交距离和短 SHA 推导出版本串——
不解析提交信息，不要求额外文件，不改动被测项目。

## 为什么

现有的版本推导工具大多依赖提交信息（Conventional Commits）。这套约定只在
每条消息都规范时有效，一旦格式被破坏，算出来的数字就不再有意义。

`vcalc` 把提交信息视为**最弱**的信号。一个提交的版本号是
`最近 tag + 提交距离 + sha` 的纯函数，因此同一个提交在任何机器、任何克隆、
任何时间都会得到同一个结果。

## 设计

| 数据 | 能否重建 | 存放位置 |
| --- | --- | --- |
| 基线版本（`VERSION`） | 能，人工声明 | 提交 |
| 变更类型（breaking / api / bug） | **不能**，人工判断 | 必须提交（trailer 或 notes） |
| 各提交的版本串 | 能，可计算 | 不存 |
| 当前计算结果 | 能 | 生成物，git 忽略 |

tag 标记发布点。其余提交是位置性的，表示为 `1.4.2+build.7.gabc1234`。

## 计划中的命令

```text
vcalc show                 # 打印 HEAD 的完整版本串
vcalc --write              # 同上，并写入 ./VERSION
vcalc bump --type api      # 0.3.5.20 -> 0.4.0.0
vcalc check                # 报告未标注 / 格式非法 / 与 diff 矛盾的记录
vcalc export | import      # 导出或恢复本地缓存
```

## 状态

设计阶段，尚无代码。

## 许可证

MIT