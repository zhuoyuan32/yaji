# vendor/：对 MyGo 的十四处补丁

`vendor/` 是 `go mod vendor` 生成的（MyGo `v1.0.0-beta.4.0.20261207075705-f58646a03f2a` 与它的依赖），
目的是让这个仓库能带上**必须改在框架里的十处修复**。Go 在主模块存在 `vendor/modules.txt`
时会自动用 `vendor/` 里的源码构建，所以这里的改动会生效，无需 `-mod=vendor`。

## 改了什么：十八处

`vendor/github.com/egoist/mygo/ui/richtext/paint.go`，`paintRow` 里画 run 底色的那段：

- 原实现直接用选区矩形 `pv.t.selection(...)` 画底色，而选区矩形是**整行行框**
  （`internal/text` 的 `AppendSelection`：`Rect{…, line.Y, …, line.Height}`）。
- 于是行内代码的胶囊比字高一整行、上缘悬在字上方，苍耳今楷这类 CJK 字体下尤其明显，
  与原版 `.md-inline-code` 的 `padding: .12em .38em` 胶囊差得远。
- 补丁只在 `rl.code`（行内代码）时把矩形竖向收进行高以内的**字号高度**并居中；
  高亮（`mark`）与选区仍按整行画，代码块的面板走 `CodeBlockBackground`，不受影响。

改完的矩形高度 = 编辑器字号，水平仍是原来的 ±2pt 内边距 + 圆角，观感与
「底色贴着字形、略带内边距」一致。

### 第二处：`spans.go`，`<sub>`/`<sup>` 只缩小不下移/上抬

`ui/markdown/spans.go` 里 `<sub>`、`<sup>`、`<small>` 都只做 `s.sub = true`（缩小到 0.75），
没有动基线；`text.Span` 本来就有 `BaselineShift`（注释写着「as superscripts and subscripts are」），
只是 markdown 层没用它。补丁：

- `spanStyle` 增加 `sup`；`<sup>` 走 `sup`，`<sub>`/`<small>` 仍走 `sub`；
- 两者都按 0.75 缩小，再给 `style.BaselineShift(shift)`：下标 `-size*0.25`、上标 `+size*0.45`；
- 脚注引用 `[^1]` 从「缩小的普通字」改成**上标**（原版是 `<sup>[1]</sup>`）。

配合这一侧：`htmlSubsetForView` 只在每个字符都有 Unicode 上下标时才转换
（`H<sub>2</sub>O` → `H₂O`、`x<sup>2</sup>` → `x²`），CJK 这类没有字形的（`16<sup>世纪</sup>`）
保留标签交给视图排版；演示（走 `displayMarkdown`）仍按原来的规则拍平成文字。

### 第三处：`text.go`/`markdown_parse.go`/`markdown.go`，围栏语言与序号

`richtext` 的文档模型原来不存围栏语言：解析一个 ```` ```mermaid ```` 块只留 `CodeBlock` 段落，
序列化写回裸 ```` ``` ````。于是 ① 在所见即所得里编辑含 ```go 的笔记，存盘后语言丢失（真实的数据损坏）；
② 应用侧「Markdown 往返一致才进所见即所得」的判据永远不成立，含图示围栏的笔记一律退成源码。
补丁：`ParagraphStyle` 增 `CodeInfo`（语言）与 `CodeFence`（来自第几个围栏，从 1）；解析时填上；
序列化按 `CodeFence` 分组并写回 ```` ```语言 ````，相邻两个围栏不再并成一个。


### 第四处：`markdown.go`，序号列表的判断要带空格

`escapeBlockStart` 把「段落第一个 run 以 `数字.` 开头」一律转义，可它不管这个 run 是不是真在行首。
表格单元格本身就不是行首，《语法指南》里 `| 婴宁 | 狐仙 | 9.5分 |` 于是被写成 `9\.5分`——
在源码模式里就是一串多余的反斜杠（真实文本被改坏，不只是观感）。CommonMark 的有序列表要
`1.` 后面跟空格或行尾才算，`9.5分` 什么都不算。补丁：点号/括号后面必须是空格、制表符或行尾才转义。

已知同类隐患（未改，等真笔记里出现再说）：`#`、`-`、`+`、`=` 也只在后面跟空格时才是标题/列表/分隔线，
现在仍是「见到就转义」，所以段落开头正好写 `#标签` 会被写成 `\#标签`。

### 第五处：`block_fence.go`/`markdown_parse.go`/`markdown.go`，围栏可以是一个块

所见即所得里要「把 ```mermaid 画成图」，框架其实已经有这个位置：一个段落里**只有一个**
对象替换字符、且它的 `Attachment.Element` 不为 nil 时，`blockAttachment` 就把这一行当成块，
用元素自己的高度排版（`layout.go` 的 `pv.block`）。缺的只是两件事：

1. **解析时把围栏收成一个块**：`CodeBlock` 原本按行展开成 N 个段落，画不了也删不干净。
   补丁加了包级钩子 `richtext.FenceBlock func(info, text string) *Attachment` 与
   `FenceText{Info, Text}`，应用在自己 init 里注册；解析到围栏时先问它，答了非 nil 就写
   **一个**段落：`ObjectReplacement` + 该附件，且不带动 `CodeBlock` 样式（不然会被当代码画）。
2. **写回时还原围栏**：序列化遇到 `Data` 是 `*FenceText` 的附件，写 ` ```info\ntext\n``` `，
   而不是 `![名称](URL)`。这样笔记的字节不变，编辑器「往返一致才进所见即所得」的判据仍成立。

应用侧只做绘制（`editor_diagram.go`）：mermaid 流程图、PlantUML 类图、markmap 导图各返回一个
`ui.Box().Draw(chart.paint).Children(节点盒与标签)`，与阅读视图同一套布局和绘制代码。
块是一个字符：光标一步跨过、Backspace 整块删掉，改源码走 ⌘3。公式与图片仍是原文/图片块，没有走这条路。
### 第六处：`text.go`/`markdown.go`/`markdown_parse.go`/`html.go`，笔记保留自己的写法

《语法指南》是一篇真人手写的笔记，往返之后有六处被「规范化」或写坏。这一处补丁让模型记住源文件的写法，
写回时照写，而不是照本包的习惯写：

- **列表缩进宽度**：`ParagraphStyle.IndentWidth`（解析时从块的源偏移取行首空格数），写出按原文每级宽度；
  两空格的笔记不再被写成四空格。
- **`<img width="500">`**：`Attachment.HTML` 记下标签原文，Markdown 写回该标签而不是 `![](url)`（那个丢宽度）。
- **表格分隔行与单元格**：`ParagraphStyle.TableRule` 记下表自己的分隔行（`|:-----|:----:|`），写回原样；`TableTight` 记下单元格是紧凑写的 `|名|分|` 还是带空格的 `| 名 | 分 |`，各自写回。
- **TeX 原样**：解析开 `parser.ExtMath | parser.ExtDollarMath`；`Attributes.Math`/`MathDisplay` 标记数学 run，
  写回时**不转义**、按 `$`/`$$` 原样输出。之前 `\lim_` 被写成 `\lim\_`、`inner\_beauty` 的转义被吞掉——
  一个下标、一个字面下划线，语义是真的会变。
- **软换行**：`Attributes.SoftBreak` 记住「这里原来是一行的结尾」，显示仍是空格，写回是换行。
- **引用**：嵌套引用写成 `>>` 而不是 `> > `；引用内两段之间的空行写成 `>`；引用里的换行续行也带 `>`。
- **脚注**：`Attributes.Note` 与 `ParagraphStyle.Footnote`，`[^1]` 与 `[^1]: 正文` 写回原文；
  之前会被写成 `\[1\]`，那是真的写坏。
- **强制换行**：段内换行写成行尾两个空格（Markdown 的硬换行写法）；解析把它标成 `Tight`，写回是
  「两空格 + 换行」而不是空行；`ParagraphStyle.Trailing` 记段尾多余空格，写回原数。
- **软换行与强调**：软换行前先闭合 `**`，否则闭合标记被推到下一行开头、`canFlank` 判它不能闭合，
  整段就退化成 `<strong>` 兜底（CJK 段落最容易撞上）。
- **脚注相邻**：两个脚注定义之间不插空行（源文件就是接着写的）。

至此《语法指南》7918 字节逐字节往返一致；本目录其余差异都只在这篇笔记之外（见 VALIDATION 0.8.99）。

### 第七处：`textsize.go`/`block_fence.go` 等，文本测量与数学附件

要让编辑器把公式画出来，缺的是两件事：**量出文本有多宽**，以及**让一段数学成为一个附件**。

- `ui/textsize.go`（新文件）：`ui.MeasureText(font, size, weight, italic, s)` 返回「画这个字符串的函数 + 宽 + 高」，
  `ui.TextSize` 只要宽高，`ui.TextBaseline(size, h)` 给行内盒子里该画在哪条基线上。底层是
  `internal/text.Shared().Layout(...)` 的 `Layout.Width/Height`，与 `ui.Text` 排版同一套引擎，所以量出来的宽度
  与画出来的字形一致——不是估算。
- `richtext.MathInline`（`block_fence.go`）：应用注册的钩子，解析到行内 `$…$` 或独立 `$$…$$` 时问它要不要做成附件。
  `MathText{TeX, Display}` 放进附件的 `Data`，Markdown 写回 `$tex$` / `$$tex$$`，笔记字节不变。
- 行内公式给 `Width/Height`（量出来的盒子），独立公式给 `Element`（一个居中的块）。

应用侧 `editor_math.go`：把 TeX 用 `texToUnicode` 变成字形，按量出的宽高放进盒子，字号/字体改了会重排。

### 第八处：`editor.go`，块的高度给 `ScrollToParagraph`

要让「点图示改源码」的源码区在长图下方也看得见，得能滚过去；而滚不到。

- `richtext` 里一个块的 `pv.h` 是 **0**（`layout()`：`if pv.block { pv.h = 0 }`），块的实际高度来自
  它画的元素。`ScrollToParagraph` 用 `lines := pv.h - above - below` 算「这个段落有多少内容」，
  对块就是 0，于是 `style.End` 的 `Reveal(i, above+0-H, H)` 揭示的是**行框上方**的一段，
  块本身没滚进来（实测：点了流程图，源码区停在 y=649，编辑器视口底 788，一半在窗口外）。
- 补丁只在「块且 `pv.h == 0`、元素有效」时改用 `pv.blockEl.Bounds().H` 当 `lines`。
  文本段落一行不动。
- 应用侧 `revealBlockSource`（`editor_diagram_source.go`）在打开源码区后 80ms 用
  `Document.ScrollToParagraph(i, style.End)` 滚到块尾；实测块顶 y=34.9、代码框 616..777，全部在视口内。

### 第九处：`block_fence.go`/`markdown_parse.go`，多行公式写回保持多行

`$$` 单独一行、TeX 在中间、`$$` 再一行的写法（KaTeX 与大多数人的写法），解析本来就能识别成数学块，
但 `MathText.Markdown()` 永远写成 `$$tex$$` 一行，于是「往返不等于原文」——应用按自己的规则退回**源码模式**，
公式在源码里就是文字。

- `MathText` 加 `OwnLines`：解析到 `parser.MathBlock` 时看源码 `src[b0.Start:]` 是否以 `"$$\n"` 开头；
- `Markdown()` 在 `Display && OwnLines` 时写 `"$$\n" + TeX + "\n$$"`，其余照旧；
- 结果：多行公式笔记打开进所见即所得、画成公式，**存盘仍保持多行写法**（真机实测三个 `$$` 块都还是多行）。

### 第十处：`text.go`/`layout.go`/`paint.go`，附件可以「落到基线以下」

行内公式要真排版，就得让盒子占住基线下方的空间（分数的分母），否则那一行不会变高、下一行压上来。
框架的文本引擎本来就支持（`text.Span.ObjectDescent`，`internal/text` 里 `line.Descent = max(…, ObjectDescent)`），
只是 `richtext` 没把附件的深传下去。

- `Attachment` 加 `Depth`（「盒子往基线以下伸这么远」）；
- `runLook` 加 `od`，`runLookOf` 取 `at.Depth`，宽度缩放时一并缩放，`sp.ObjectDescent = r.od`；
- `paintObjects` 的矩形高度改成 `rl.oh + rl.od`，盒子底就在基线以下 `od` 处。

应用侧 `mathAttachment` 的行内分支改成画排好的盒子（`Width/Height/Depth` 取 `mbox.w/h/d`），
行内分母不再被下一行压住。

### 第十一处：`block_fence.go`/`markdown_parse.go`/`markdown.go`，行内上下标

`H<sub>2</sub>O` 这种写法在原版的 webview 里就是浏览器渲染的上下标；编辑器的「一条字」只有字号与颜色，
没有自己的基线，所以既降不下去也升不上来。之前 richtext 直接把 `<sub>`/`<sup>` 当文字留着（为了往返
不改动笔记，见 `tag()` 里的注释），于是所见即所得里显示成字面标签。

- `block_fence.go` 加钩子 `InlineScript func(tag, text string) *Attachment` 与数据 `ScriptText{Tag, Text}`，
  `Markdown()` 写回 `<tag>…</tag>`；
- `markdown_parse.go` 的 `parser.HTML` 分支先看这是不是一对 `sub`/`sup`：是同层兄弟里往后找到闭合标签，
  把中间的文字交给钩子做成一个附件，并跳过这些节点（`script`/`scriptTag`）；中间夹了别的节点（强调、公式）
  就不动它，仍按原样留成文字；
- `markdown.go` 写回时认出 `ScriptText`，写成原来的标签，笔记字节不变。

应用侧 `editor_script.go` 把那段字按 0.75 倍大小画成升高（上标 0.32 em）或降低（下标 0.12 em）的附件，
`Height`/`Depth` 取它占住的空间，行高随之长高。

### 第十二处：`internal/text`/`ui`，合成加粗（字体没有粗体面时）

设置里的 `TsangerJinKai02` 只有常规一款字重：`font-weight: 700` 在浏览器里靠合成加粗，而这个引擎只会
挑现成的字重，于是 `**粗体**` 与正文一模一样。实测同一个字在 400 与 700 下取到同一张 CTFont、同一宽度。

- `text.Font.bold` 与 `Font.Bold()`：这份字体的字形要按合成加粗画；
- `coretext_darwin.go` 的 `ctFont`：`Weight ≥ 600` 且这张 CTFont 没有 `kCTFontBoldTrait` 时，复制一份
  CTFont（`CTFontCreateCopyWithAttributes`，尺寸与描述符不变），记进 `synthetic` 表，这个 style 用它 ——
  复制成独立对象，粗体那段字才有自己的字形缓存；`forgetPrimary` 释放样式字体时清掉过期键；
- `fontOf` 先认 `synthetic`，造 `bold: true` 的 `Font`（同样 retain + own，生命周期与别的 Font 一致）；
- **画的时候画两遍**：`ui/paint.go` 与 `ui/glyphs.go` 里，`g.Font.Bold()` 的字形在场景里再追加一个
  四分之一 DIP 偏移的同一个字形（`syntheticBoldOffset`）。曾经试过在光栅化时把覆盖位图外扩一像素
  （`embolden`），但那样每笔都会多出一圈 55% 的边，大字号下看着像字被人用线描了一圈，于是改回
  浏览器那样的「同一字形画两次」。

实测：同一句「王子服游学期间，偶遇一位佳人。」粗体那行比正文多 30% 着墨像素，**排版宽度一模一样**
（112.00 DIP），折行与光标位置不受影响；2 倍放大下粗体是实心加粗，没有描边感。

### 第十三处：`markdown/parser` 与 `richtext`/`markdown`，行内高亮 `==…==`

原版把 `==巧笑如花==` 画成高亮（浅黄底），这是 Markdown 之外的扩展，解析器原本不认，所见即所得与阅读页
都显示成字面的 `==`。改成从解析器开始支持，两条渲染路径就都通了：

- `markdown/parser/inline.go`：新增 `Highlight` 节点（追加在末尾，别的节点编号不变）；`=` 走
  `handleDelim`，但**只有恰好两个**成对（落单的 `=`、`===` 长串仍是文字）；`delimClass` 给 `=` 单独一档
  （`openersBottom` 由 `[3][6]` 放宽到 `[3][8]`）；`insertMark` 把两个 `==` 之间的节点包成一个 `Highlight`；
- `markdown/parser/html.go`：`Highlight` 写成 `<mark>…</mark>`；
- `richtext/markdown_parse.go`：`parser.Highlight` → `Attributes.Highlight`；`rundown` 里的
  `Theme.Highlight`（默认 `#F7E7B6` / 0.85，带圆角）由 `runLookOf` 取用；markdown 写回 `==…==`
  （HTML 是 `<mark>`）——编辑器里高亮、往返不失字节；
- `markdown/spans.go`：`parser.Highlight` → 段落 span 的 `mark`，用 `Theme.Mark` 做底色（原生预览也高亮）。

应用侧两处：`markdown_page.go` 的行内生成器加一条 `==…==` → `<mark>`（单引号等号仍是文字），
`app/web/miaoyan/css/base.css` 加一条 `mark` 的底色规则（原版只在 `.heti mark` 下给底色，阅读页的正文
不一定带 `heti` 类）。

实测：所见即所得里 `此女子==巧笑如花==` 是浅黄底；把同一段交给 `markdownPage` 生成的阅读页 HTML，
在浏览器里打开也是同一块底色；`a=b` 仍是文字，`c==d==e` 只有 `d` 高亮。

### 第十四处：`ui.MeasureTextBaseline`，一段文字真实的基线

`MeasureText` 只返回 `(draw, w, h)`，`draw` 的 y 是这一行排版的**顶**，基线在它下面 `line.Baseline` 处；
这个值由文字栈按字号取整给出，并不是字号的一个固定比例。`mathlayout.go` 原先用 `mathAscent` 按比例估
（`h - 0.362×字号`），同一个公式里两段字就落在两条高低不同的基线上：`\frac{element_n}{time^n}` 的分母
比分子低了约 4 DIP，分式的上下空隙怎么调都对不匀。

`vendor/github.com/egoist/mygo/ui/textsize.go` 新增导出的 `MeasureTextBaseline`：参数与 `MeasureText`
相同，多返回 `line.Baseline`（空串或字号 ≤ 0 时退回 `h`）。公式排版改用它，字形就都落在真正的基线上；
顺带把分式的分子分母按**墨迹**量（`runInk`：小写字母 x 高 0.44、上伸字母与大写 0.70、数字 0.64、
降部 0.20），两侧空隙由构造保证相等。

实测（2 倍截图，`\frac{element_n}{time^n}`）：分子墨迹底在第 256 行、横线 263–265、分母墨迹顶 272 ——
**上下各 6px（3 DIP），对称**；`\sum_{n=1}^{\infty}` 的 `∞` 到 Σ 顶 4px、Σ 底到 `n=1` 3px，与 0.9.89
认可的一致。

### 第十五处：`richtext`，脚注引用画成上标

`[^1]` 这类脚注引用，原来的解析把它当文字排成 `[1]`，写回时也写成 `[1]` —— 笔记的字节就变了，
再解析就不是脚注了。现在：

- `block_fence.go` 新增钩子 `InlineFootnote func(label string) *Attachment` 与数据 `FootnoteText{Label}`
  （`Markdown()` 写回 `[^label]`）；
- `markdown_parse.go` 的 `FootnoteRef` 分支：钩子给了附件就把引用做成一个附件（和 `<sup>` 一样走
  `ObjectReplacement`），否则退回文字，且写成 `[^label]`（保留插入符）；
- `markdown.go` 写回时认出 `FootnoteText`，写成 `[^label]`。

应用侧 `editor_footnote.go` 把标记按上标画（复用 `scriptAttachment("sup", label)`：0.75 字号、上抬
0.32 em）。

实测：`# 脚注` 那条笔记的正文里，`[^1]` 现在是上抬的小号「1」（2 倍截图里，标记顶端在正文顶端之上
2 行）；`richtext.ParseMarkdown` 往返后字节不变（`TestAFootnoteSurvivesTheEditor`）。

### 第十六处：`richtext`，按下行内附件交给应用

脚注引用（第十五处的附件）要能点开看内容，而编辑器只给**块级**附件留了 `OnPressInside`，
行内附件按下去只会把光标放到旁边。新增：

- `EditorOptions.OnAttachment func(mark *Attachment, p ui.Point) bool`：行内附件被按下时问应用，
  返回 true 表示这次按下由应用接管（显示脚注卡片、打开公式编辑器之类）；
- `input.go` 的 `press` 在放置光标之前先问：`attachmentAt(p, i)` 与 `linkAt` 同一套走
  `pv.runs` + `selection(start, end)` 的矩形命中，命中即回调。

同一处还有 `EditorOptions.OnPress func(p ui.Point)`：每次按下都先通知应用（光标尚未移动），
应用据此关掉自己开在正文上的卡片 —— 和网页里 `mousedown` 关掉 `.footnote-popover` 一样。

应用侧 `editor_footnote_card.go`：命中的是 `FootnoteText` 就按标签在笔记自己的 `[^x]: …` 里找
定义（含缩进续行），在标记下方画一张卡片；按别处、滚动、Escape 或下一次编辑关掉。
标记用链接色（`brandInk`）画，和正文墨色不同 —— 它是个可点的记号。

### 第十八处：`ui` 的列表与 `richtext`，滚动的位置可读可设

分栏模式要让编辑器与阅读视图互相跟随，得知道编辑器滚到哪儿、并把它设到哪里；原来只有相对滚动
（`ScrollBy`）与「滚到某段」（`ScrollToParagraph`）。新增：

- `ui.ListElement.ScrollY() (y, content, view float32, ok bool)`：读列表滚进内容的距离、内容与视口
  的高度（`virtual.bar()` 的三个值）；
- `ui.ListElement.SetScrollY(y float32)`：把列表放到内容的 y 处（`virtual.moveTo`）；
- `ui.ListElement.OnScroll(fn func())` 与 `richtext.EditorOptions.OnScroll`：列表滚动时通知应用
  （应用现在用轮询，留着这条事件通道备用）；
- `ui.Element.ScrollY() float32` / `ui.Element.ScrollToY(y float32)` / `ui.Element.ScrollSize() (content, view float32)`：
  按元素读设滚动位置（`engine.go`）；编辑器的滚轮走的是 `engine.scrollBy` 这一条（`x.scrollY`），
  不经过列表的滚动钩子，所以轮询时读的是元素的这一层；
- `richtext.Document.ScrollY()` / `richtext.Document.SetScrollY(y)`：同上，按文档当前所在的编辑器，
  `virtual` 那一层报 0 时回退读元素的滚动位置。

应用侧 `split_scroll.go`：分栏打开时每 120ms 在绘制线程上看一眼编辑器滚到哪儿（它自己不报告滚轮），
变了就按比例 `window.__yajiSplit.to(f)` 让页面跟；页面自己滚时，页面的 `scroll` 监听（节流 60ms）
把比例经 `messageHandlers.editorscroll` 发回，应用 `Post` 到绘制线程上 `SetScrollY`。
「谁动了谁带路」按「和上次看到的位置不同」判断，而不是死区：分栏打开时编辑器停在顶部，
死区写法会把右侧刚拖下去的页面按回顶部（0.10.12 修）。
页面的消息要经 `window.__yajiPost` 进 `__yajiOutbox`：WebKit 自己会在文档加载时换上它的
`window.webkit.messageHandlers`，`hostShim` 装的处理器会被冲掉，所以取消息前先 `__yajiHandlers()` 补装。

### 第十九处：`richtext` 的注释与 HTML 块，由应用自己画

浏览器里 `<!-- … -->` 什么都不显示，而演示文稿的指令（`<!-- .slide: … -->`、`<!-- .element: … -->`）
正是注释。编辑器的 Markdown 读取把它们当普通文本，于是指令原文出现在项目符号中间。新增两个钩子：

- `richtext.InlineComment func(text string) *Attachment`：行内注释变成应用自己的附件，
  应用画成零宽（`editor_comment.go`），`CommentText.Markdown()` 原样写回；
- `richtext.HTMLBlock func(text string) *Attachment`：整块原始 HTML 交给应用先看，
  应用认出的块（`<div style="display:flex">` 的双栏布局、整行注释）自己画，
  `RawHTMLText.Markdown()` 原样写回；返回 nil 就仍交给读取器。

写入侧两处配合：`markdown.go` 里 `*CommentText` 与 `*RawHTMLText` 各写回原文，
注释后紧跟的空 run 不再重复写行尾（否则每个注释后会多出一个空行，源码模式判断题也会误判）。

同一处还加了两个写回细节：

- `CommentText.Tight`：指令紧贴下一块写（`<!-- .slide: … -->` 紧接下一行标题）时，读取器按块后
  是否空行记下；写入时隔一个换行而不是空行，否则指令会与它所指的幻灯片分开、笔记也平白多一个空行；
- `<p class="fragment">…</p>` 这类成块的段落也交给应用：`paragraphBlockAttachment` 画出其中的文字，
  `RawHTMLText` 写回原标签（不交给读取器就会被拆成纯段落、丢掉标签）。

应用侧：`editor_comment.go`（注释零宽）、`editor_columns.go`（`columnsToFences` 把双栏布局整块
交给编辑器、`editorColumns` 用行排两栏、`paragraphBlockAttachment` 画 `<p>` 块、写回原始 HTML）。
阅读页 `markdown_page.go` 里 `<p …>…</p>` 单行同样只画其中的文字。阅读视图另走 `markdown_page.go` 与
`markdown_columns.go`：注释直接丢弃，双栏布局生成嵌套 div 交给浏览器的 flexbox。

### 第二十处：`richtext` 的 `Document.Recolor`，应用给文本上色

源码模式要把 Markdown 原文按原版编辑器那样上色（`#` 灰、标题紫、加粗金、链接青…），但
`Document` 只有 `Edit`（会记一步撤销）与 `SetText`（会清撤销历史），没有「只改颜色、不改
文字、不进撤销」的路。新增：

```go
type ColorRange struct{ Start, End int; Color style.Color }
func (d *Document) Recolor(ranges []ColorRange)
```

它按 rune 偏移逐个 `Text.Format` 上色，最后 `d.changed(lo, hi, hi)` 记一次零长度变更
（与格式化命令同一形状），于是编辑器照常重排重画，而 `PlainText()` 与撤销栈都不动。

应用侧：`editor_source_color.go`（`sourceColor` 给文档上色、`sourceText` 给只读预览上色、
`sourceRanges` 扫 Markdown）、`editor.go` 的 `observe()`（版本变了但文字没变 = 只是上色，
不算编辑、不触发保存）、`toggleMode`/`newSession`/草稿与历史预览等处。

## 重新生成 vendor 之后必须再打一次

`go mod vendor` 会覆盖上面的改动。重新生成后请重新应用本节描述的补丁，
或先看 MyGo 是否已在上游修好（判断方法：`internal/text` 的 `AppendSelection` 是否仍返回
`line.Height`，以及 `paint.go` 是否仍直接用该矩形画 `rl.code` 的底色）。若上游已修好，
直接删掉这段补丁与本文即可。

## 验证

- `go build ./...`、`go vet ./...`、`go test ./...` 全绿。
- 真机（0.8.87 开发构建，QA 库《语法指南》）：`山中有舍，与母同居。` 的灰底贴着文字，
  不再是一整行高的灰条；围栏代码块的面板与行内高亮不变；`约16世纪末期` 的「世纪」是上标。
