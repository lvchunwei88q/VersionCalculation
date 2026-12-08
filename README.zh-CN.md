# vcalc

从 Git 历史推导软件版本号——纯本地运行，单一可执行文件，零第三方依赖，不需要
任何配置文件，也不修改它所检查的仓库。

[English](README.md)

**状态：开发早期。** `init` 和 `list` 可用，其余尚不存在，见[路线图](#路线图)。

## 为什么

现有的版本推导工具大多读提交信息（Conventional Commits）来猜一个提交属于什么级别。
这套做法只在每条消息都规范时成立——一旦格式开始漂移，算出来的数字就没有意义了。

`vcalc` 从不猜。一个提交的变更类型是人做的决定，做一次，工具记住它。剩下的都是
算术：某个提交的版本号，是它在历史中的位置加上它之前所有提交的变更类型折叠出来的
纯函数。

历史从 **0.0.0.0** 开始。没有基线文件、没有配置、也不需要 tag——同一个提交在任何
机器、任何克隆、任何时间都会得到同一个结果。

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

`-trimpath` 把本地路径从二进制里抹掉，`-s -w` 去掉符号表和调试信息。产物是一个
静态文件，没有运行时依赖——拷到任何地方都能直接跑（windows/amd64 上约 2.0 MB）。

`VERSION` 文件是被嵌入进二进制的（见[给 vcalc 自己算版本](#给-vcalc-自己算版本)），
改了它要重新构建才生效。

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

### `vcalc init`

在 `.git` 下建缓存目录，别的什么都不碰。每个仓库跑一次。

```console
$ vcalc init
initialised E:/work/myproject
  cache  E:\work\myproject\.git\vcalc\types

oldest commit is 0.0.0.0, every later commit bumps it by its change type
next: vcalc list
```

不创建任何文件，也不读任何文件。那个目录 `list` 首次运行时也会自动建出来；`init`
的存在只是为了让准备步骤显式化，并让你看见答案存在哪里。

如果缓存里已经有答案，`init` 会先问一句再删：

```console
$ vcalc init
initialised E:/work/myproject
  cache  E:\work\myproject\.git\vcalc\types

the cache already holds 3 answer(s)
delete them and start over? [y/N] y
deleted 3 answer(s)

oldest commit is 0.0.0.0, every later commit bumps it by its change type
next: vcalc list
```

只有明确输入 `y`（或 `yes`）才删除。空行、`n`、输入结束都按「不删」处理——这些
答案是本工具里唯一无法重算的东西，所以默认必须落在安全的一边。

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
30fea81   0.0.0.0       base       initial commit
22c00b2   0.0.1.0       fix        add parser for version strings
259bc47   0.1.0.0       api        fix crash on empty tag
685d20e   0.1.0.1       chore      update README

4 commits, latest version 0.1.0.1
saved E:\work\myproject\.git\vcalc\list.log
      E:\work\myproject\.git\vcalc\v
```

同样的报表会写进 `.git/vcalc/list.log`，结束时得到的版本号写进 `.git/vcalc/v`——
里面只有数字，别的什么都没有，构建脚本可以直接读。这两个文件每次运行都会覆盖。

`[2/4]` 是这个提交在历史里的位置，从 1 起算，因此与下面表格的行号一一对应。最老的
提交永远是 `0.0.0.0`，不会询问。

提问接受数字 `1`–`5`、类型名，或任意别名。直接回车等于 `chore`。输错会重新问而不是
退出。每答一个就立刻写盘，所以中途中断后重跑会从断点继续——同一个提交永远不会问
第二遍。

### `vcalc write [--file NAME]`

把上一次 `list` 算出的版本号写进项目根目录的一个文件里。默认文件名是 `VERSION`，
也可以自己指定。

```console
$ vcalc write
wrote E:\work\myproject\VERSION (0.1.0.1)

$ vcalc write --file version.txt
wrote E:\work\myproject\version.txt (0.1.0.1)
```

- 它读的是 `.git/vcalc/v`，所以 `list` 至少得跑过一次；否则报错“no version
  computed yet”。
- `--file` 是相对仓库根目录的路径，绝对路径会被拒绝，避免手滑把文件写到项目外面。
- 只有你调用时才写。这个文件要不要提交由你决定——发布构建通常值得提交，这样只看
  目录内容的人也能知道版本号。
- 它是单向导出。vcalc 不会把这个文件读回来，版本号始终是历史的函数。

### `vcalc version` — `-v`、`--version`

打印工具自身的版本，不是当前目录所在项目的版本：

```console
$ vcalc version
vcalc 1.6.1.0 (go1.27.4 windows/amd64)
```

这个数字没有写死在源码里。`VERSION` 通过 `go:embed` 被编译进二进制（见模块根目录
的 `version.go`），所以无论你在哪个目录运行，程序报的都是构建那一刻文件里的值。
改了 `VERSION` 要在下一次构建时才生效。

### `vcalc help` — `-h`、`--help`

打印用法。不带任何参数运行 `vcalc` 效果相同。

## 版本规则

版本号是四段：`MAJOR.MINOR.PATCH.BUILD`。之所以不用 SemVer 的三段，是因为日常改动
（调试构建、改个文档）也需要让数字往前走，而它不能长得像一个正式发布。

最老的提交是 `0.0.0.0`。之后每个提交把下面的规则作用在它前一个提交的版本号上：

| 变更类型 | 规则 | 例子 |
| --- | --- | --- |
| `breaking` | `MAJOR + 1`，后面清零 | `0.1.0.1` → `1.0.0.0` |
| `api` | `MINOR + 1`，后面清零 | `0.1.0.1` → `0.2.0.0` |
| `fix` | `PATCH + 1`，第四段清零 | `0.1.0.1` → `0.1.1.0` |
| `debug` | `BUILD + 1` | `0.1.0.1` → `0.1.0.2` |
| `chore` | `BUILD + 1` | `0.1.0.1` → `0.1.0.2` |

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
| 每个提交的变更类型 | `.git/vcalc/types/<完整 sha>` | **否**，在 `.git` 里 |
| 上一次运行的报表 | `.git/vcalc/list.log` | **否**，每次覆盖 |
| 上一次运行的版本号 | `.git/vcalc/v` | **否**，每次覆盖 |
| 导出的版本文件 | `vcalc write` 生成的那个文件，默认 `VERSION` | 由你决定 |
| 每个提交的版本号 | 不存 | 每次运行重算 |
| 基线、配置、tag | 不存 | 都不需要 |

那一个目录就是全部状态。缓存是「一个提交一个文件」，文件名就是完整 sha，内容只有
一个单词——这样以后要把缓存同步到别的机器，合并时不会冲突。它随时可以删：丢的只是
答案，版本号本身永远能从历史重算出来。

## 给 vcalc 自己算版本

这个仓库是自己的第一个用户。这里的 `VERSION` 由 `vcalc write` 生成，同一个文件又
通过 `go:embed` 被编进二进制，所以 `vcalc version` 报出来的，就是 vcalc 给自己算出
来的版本号。

循环是这样：

```bash
vcalc list      # 计算，顺便回答新提交的类型
vcalc write     # VERSION 现在是当前版本
go build ...    # 新数字已经进了二进制
```

这也是 `VERSION` 需要提交的原因：它是这个工具的发布号，不是缓存。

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
| `1` | 运行失败（不是 git 仓库、仓库没有提交等） |
| `2` | 用法错误（未知命令、多余参数、非法选项） |

## 路线图

- `show` —— 只算 `HEAD` 一个版本，一行输出，供构建脚本消费
- tag 支持 —— 把 `v1.2.3` 这类 tag 当作额外的锚点，配 `--tag-pattern`
- 区间与分支过滤，取代现在的全 `HEAD` 扫描
- `export` / `import` —— 在机器之间搬运本地缓存
- `--json` 输出

## 许可证

MIT，见 [LICENSE](LICENSE)。