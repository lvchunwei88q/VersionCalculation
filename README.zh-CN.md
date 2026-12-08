# vcalc

从 Git 历史推导软件版本号——纯本地运行，单一可执行文件，零第三方依赖，不修改它
所检查的仓库。

[English](README.md)

**状态：开发早期。** `init` 和 `list` 可用，其余尚不存在，见[路线图](#路线图)。

## 为什么

现有的版本推导工具大多读提交信息（Conventional Commits）来猜一个提交属于什么级别。
这套做法只在每条消息都规范时成立——一旦格式开始漂移，算出来的数字就没有意义了。

`vcalc` 从不猜。一个提交的变更类型是人做的决定，做一次，工具记住它。剩下的都是
算术：某个提交的版本号，是 `VERSION` 基线加上它之前所有提交的变更类型折叠出来的
纯函数。任何机器、任何克隆、任何时间，结果都一样。

## 环境要求

- Go 1.21 或更新（开发用 1.27）
- `PATH` 里有 `git`
- 运行目录必须位于某个 git 仓库内

## 构建

```bash
git clone <本仓库地址> VersionCalculation
cd VersionCalculation

# Windows
go build -trimpath -ldflags "-s -w" -o vcalc.exe ./cmd/vcalc

# Linux / macOS
go build -trimpath -ldflags "-s -w" -o vcalc ./cmd/vcalc
```

`-trimpath` 把本地路径从二进制里抹掉，`-s -w` 去掉符号表和调试信息。产物是
一个静态文件，没有运行时依赖——拷到任何地方都能直接跑（windows/amd64 上约 2.0 MB）。

也可以装进 `$GOBIN`：

```bash
go install ./cmd/vcalc
```

交叉编译（在任意平台上产出其他平台的二进制）：

```bash
# bash
GOOS=linux   GOARCH=amd64 go build -o vcalc-linux   ./cmd/vcalc
GOOS=darwin  GOARCH=arm64 go build -o vcalc-macos   ./cmd/vcalc

# PowerShell
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o vcalc-linux ./cmd/vcalc
```

## 使用

`cd` 到要计算版本号的仓库，然后：

### `vcalc init [--force]`

建立基线和缓存目录。每个仓库只需跑一次。

```console
$ vcalc init
initialised E:/work/myproject
  VERSION  E:\work\myproject\VERSION  (0.1.0.0)
  cache    E:\work\myproject\.git\vcalc\types

next: vcalc list
```

`VERSION` 是一个纯文本文件，里面只有一个版本号 `0.1.0.0`。**请把它提交进仓库**——
它是后面所有版本号的基线。文件已存在时 `init` 会拒绝，加 `--force` 才覆盖。

### `vcalc list`

从 `HEAD` 可达的最老提交开始逐个遍历，打印每个提交应有的版本号。还没分类的提交
会当场询问。

```console
$ vcalc list
[2/4]  22c00b2  add parser for version strings
  change type  [1]breaking [2]api [3]fix [4]debug [5]chore (default 5): 3

[3/4]  259bc47  fix crash on empty tag
  change type  [1]breaking [2]api [3]fix [4]debug [5]chore (default 5): 2

[4/4]  685d20e  update README
  change type  [1]breaking [2]api [3]fix [4]debug [5]chore (default 5):

COMMIT    VERSION       TYPE       SUBJECT
30fea81   0.1.0.0       base       initial commit
22c00b2   0.1.1.0       fix        add parser for version strings
259bc47   0.2.0.0       api        fix crash on empty tag
685d20e   0.2.0.1       chore      update README

4 commits, latest version 0.2.0.1
```

`[2/4]` 是这个提交在历史里的位置，从 1 起算，因此与下面表格的行号一一对应。最老的
提交是基线，不会询问。

提问接受数字 `1`–`5`、类型名，或任意别名。直接回车等于 `chore`。输错会重新问而不是
退出。每答一个就立刻写盘，所以中途中断后重跑会从断点继续——同一个提交永远不会问
第二遍。

### `vcalc version` — `-v`、`--version`

打印工具自身的版本，不是被测项目的版本：

```console
$ vcalc version
vcalc 1.0.0 (go1.27.4 windows/amd64)
```

### `vcalc help` — `-h`、`--help`

打印用法。不带任何参数运行 `vcalc` 效果相同。

## 版本规则

版本号是四段：`MAJOR.MINOR.PATCH.BUILD`。之所以不用 SemVer 的三段，是因为日常改动
（调试构建、改个文档）也需要让数字往前走，而它不能长得像一个正式发布。

| 变更类型 | 规则 | 例子 |
| --- | --- | --- |
| `breaking` | `MAJOR + 1`，后面清零 | `0.2.0.1` → `1.0.0.0` |
| `api` | `MINOR + 1`，后面清零 | `0.2.0.1` → `0.3.0.0` |
| `fix` | `PATCH + 1`，第四段清零 | `0.2.0.1` → `0.2.1.0` |
| `debug` | `BUILD + 1` | `0.2.0.1` → `0.2.0.2` |
| `chore` | `BUILD + 1` | `0.2.0.1` → `0.2.0.2` |

别名可以让输入更顺手：

| 类型 | 也接受 |
| --- | --- |
| `breaking` | `major`、`break` |
| `api` | `feat`、`feature`、`minor` |
| `fix` | `bug`、`bugfix`、`hotfix`、`patch` |
| `debug` | — |
| `chore` | `docs`、`doc`、`refactor`、`test`、`ci`、`build`、`style` |

## 什么东西存在哪里

| 数据 | 位置 | 进版本控制吗 |
| --- | --- | --- |
| 基线版本 | `VERSION` | 是，请提交 |
| 每个提交的变更类型 | `.git/vcalc/types/<完整 sha>` | **否**，在 `.git` 里 |
| 每个提交的版本号 | 不存 | 每次运行重算 |

缓存是「一个提交一个文件」，文件名就是完整 sha，内容只有一个单词。这样以后要把缓存
同步到别的机器，合并时不会冲突；也意味着缓存目录随时可以删——丢的只是答案，版本号
本身永远能重算。

## 需要注意

- **改写历史会丢答案。** `rebase`、`commit --amend`、`cherry-pick` 都会产生新 sha，
  这些提交会被当成新提交重新询问。
- **往中间插提交会让后面全部上移。** 版本是对历史做折叠，中间多一个提交，之后每个
  版本号都会往上挪一格。已经发布过的区间就不要再改写历史了。
- 报表只覆盖 `HEAD` 可达的提交。不同分支各按自己的历史单独计算。
- 除最老的那个提交之外，每个提交都必须分类。这里故意不提供「跳过」——一个被悄悄
  猜出来的类型，比多花几秒钟更糟。

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 成功 |
| `1` | 运行失败（不是 git 仓库、缺 `VERSION` 等） |
| `2` | 用法错误（未知命令、多余参数、非法选项） |

## 路线图

- `show` —— 只算 `HEAD` 一个版本，一行输出，供构建脚本消费
- `write` —— 把算出的版本写回 `VERSION` 或生成头文件
- `bump` —— 按变更类型推进 `VERSION` 基线
- tag 支持 —— 把 `v1.2.3` 这类 tag 当基线，配 `--tag-pattern`
- 区间与分支过滤，取代现在的全 `HEAD` 扫描
- `export` / `import` —— 在机器之间搬运本地缓存
- `--json` 输出

## 许可证

MIT，见 [LICENSE](LICENSE)。