package main

import "sync"

// The original's LanguageType (Types.swift) with GeneralPrefs' four choices.
// Its translations live in Localizable.strings; the words below follow those
// files where they cover a label and the product's own wording elsewhere.
var languages = []string{"简体中文", "English", "日本語", "繁體中文"}

var (
	languageMu    sync.RWMutex
	currentLang   = languages[0]
	catalogLoaded = true
)

// setLanguage switches the words tr returns. The settings save it; the window
// rebuilds itself, so a change shows at once (the original asks for a relaunch).
func setLanguage(name string) {
	languageMu.Lock()
	defer languageMu.Unlock()
	currentLang = name
}

// language is the one in use.
func language() string {
	languageMu.RLock()
	defer languageMu.RUnlock()
	return currentLang
}

// tr translates a label: the key is the simplified Chinese word, which is what
// the code reads as. A language that has no entry keeps the Chinese, so a
// missing string never shows as blank or as an identifier.
func tr(zh string) string {
	if currentLang == languages[0] {
		return zh
	}
	languageMu.RLock()
	table := catalog[currentLang]
	languageMu.RUnlock()
	if word, ok := table[zh]; ok {
		return word
	}
	return zh
}

// catalog holds the words this version translates: the main window's shell —
// its sidebar, its two headers, its empty state — and the menu bar. Everything
// else (dialogs, settings pages, AI, sync, status messages) stays in Chinese
// until the next slice, which the settings page says.
var catalog = map[string]map[string]string{
	"English": {
		// Sidebar
		"全部":    "All Notes",
		"全部笔记":  "All Notes",
		"废纸篓":   "Trash",
		"新建文件夹": "New Folder",
		"新建笔记":  "New Note",
		"展开：":   "Expand: ",
		"收起：":   "Collapse: ",
		"文件夹：":  "Folder: ",
		"打开笔记：": "Open note: ",
		"打开目录：": "Open folder: ",
		"恢复笔记：": "Restore note: ",
		// Empty state and the card wall
		"这里还没有笔记":   "No notes here yet",
		"没有找到匹配的笔记": "No notes match",
		// Note list header
		"显示或隐藏侧栏": "Hide or show the sidebar",
		"搜索笔记":    "Search notes",
		"Search":  "Search",
		"列表笔记：":   "Note in the list: ",
		"笔记列表":    "Note list",
		// Editor header
		"笔记名称":             "Note title",
		"编辑标题后按回车重命名":      "Rename by typing a title and pressing Return",
		"格式化 Markdown":     "Format the Markdown",
		"切换分栏":             "Toggle the split view",
		"切换所见即所得 / 源码":     "Toggle WYSIWYG / source",
		"切换演示":             "Toggle the presentation",
		"按 Esc 退出演示":       "Press Esc to exit",
		"幻灯片大纲":            "Slide Outline",
		"在终端中打开":           "Open in Terminal",
		"用 --- 分隔幻灯片后才能演示": "Separate slides with --- to present",
		"更多操作":             "More actions",
		"切换侧栏":             "Toggle the sidebar",
		"切换笔记列表":           "Toggle the note list",
		"编辑区头部":            "Editor header",
		"标题栏按钮":            "Title bar buttons",
		// App menu and File
		"关于雅记":           "About Yaji",
		"根目录":            "Root folder",
		"笔记正文":           "Note body",
		"开始写作…":          "Start writing…",
		"设置…":            "Settings…",
		"文件":             "File",
		"新建笔记…":          "New Note",
		"打开笔记库…":         "Open Library…",
		"独立编辑模式…":        "Single Mode…",
		"离开独立编辑模式":       "Leave Single Mode",
		"按 ⌘⇧W 退出独立编辑模式": "Press ⌘⇧W to leave single-file mode",
		"独立编辑模式下不同步":     "Sync is off in single mode",
		"独立编辑模式：选择一个文件或文件夹": "Single mode: choose one file or folder",
		"搜索笔记…":        "Search Notes…",
		"重命名笔记":        "Rename Note",
		"另存副本":         "Duplicate",
		"在文件管理器中显示":    "Reveal in Finder",
		"重新载入当前笔记":     "Reload Note",
		"保存":           "Save",
		"移动笔记…":        "Move Note…",
		"复制笔记到…":       "Copy Note to…",
		"笔记历史…":        "Version History…",
		"导出 Markdown…": "Export Markdown…",
		"导出纯文本…":       "Export Plain Text…",
		"移入废纸篓":        "Move to Trash",
		"恢复本地草稿…":      "Restore Local Draft…",
		"保留草稿并退出":      "Keep Drafts and Quit",
		"关闭窗口":         "Close Window",
		"固定笔记":         "Pin Note",
		"取消固定笔记":       "Unpin Note",
		// Folder menu
		"文件夹":     "Folder",
		"新建文件夹…":  "New Folder…",
		"重命名文件夹…": "Rename Folder…",
		"移动文件夹…":  "Move Folder…",
		"移入废纸篓…":  "Move to Trash…",
		// View menu
		"视图":        "View",
		"排序方式":      "Sort by",
		"显示或隐藏笔记列表": "Hide/Show the note list",
		"演示":        "Presentation",
		"分栏预览":      "Split Preview",
		"预览":        "Preview",
		"大纲目录":      "Outline",
		"始终置顶":      "Always On Top",
		"返回卡片墙":     "Back to the Card Wall",
		"修改时间":      "Modification date",
		"创建时间":      "Creation date",
		"标题":        "Title",
		"升序":        "Ascending",
		"降序":        "Descending",
		// Format and Edit
		"格式":    "Format",
		"加粗":    "Bold",
		"斜体":    "Italic",
		"下划线":   "Underline",
		"删除线":   "Strikethrough",
		"行内代码":  "Inline Code",
		"代码块":   "Code Block",
		"清单":    "Todo",
		"编辑":    "Edit",
		"查找…":   "Find…",
		"查找下一个": "Find Next",
		"查找上一个": "Find Previous",
		"窗口":    "Window",
	},
	"日本語": {
		"全部":               "すべてのノート",
		"全部笔记":             "すべてのノート",
		"废纸篓":              "ゴミ箱",
		"新建文件夹":            "新規フォルダ",
		"新建笔记":             "新しいノート",
		"展开：":              "展開：",
		"收起：":              "折りたたむ：",
		"文件夹：":             "フォルダ：",
		"打开笔记：":            "ノートを開く：",
		"打开目录：":            "フォルダを開く：",
		"恢复笔记：":            "ノートを復元：",
		"这里还没有笔记":          "ノートはまだありません",
		"没有找到匹配的笔记":        "一致するノートはありません",
		"显示或隐藏侧栏":          "サイドバーの表示/非表示",
		"搜索笔记":             "ノートを検索",
		"Search":           "検索",
		"列表笔记：":            "リストのノート：",
		"笔记列表":             "ノートリスト",
		"笔记名称":             "ノートのタイトル",
		"编辑标题后按回车重命名":      "タイトルを入力して Return で名前を変更",
		"格式化 Markdown":     "Markdown を整形",
		"切换分栏":             "分割表示を切り替え",
		"切换所见即所得 / 源码":     "WYSIWYG / ソースを切り替え",
		"切换演示":             "プレゼンを切り替え",
		"按 Esc 退出演示":       "ESC キーを押して終了します。",
		"幻灯片大纲":            "スライドのアウトライン",
		"在终端中打开":           "ターミナルで開く",
		"用 --- 分隔幻灯片后才能演示": "--- でスライドを区切るとプレゼンテーションできます",
		"更多操作":             "その他の操作",
		"切换侧栏":             "サイドバーを切り替え",
		"切换笔记列表":           "ノートリストを切り替え",
		"编辑区头部":            "エディタのヘッダ",
		"标题栏按钮":            "タイトルバーのボタン",
		"关于雅记":             "雅记について",
		"设置…":              "設定…",
		"根目录":              "ルート",
		"笔记正文":             "ノート本文",
		"开始写作…":            "書き始めましょう…",
		"文件":               "ファイル",
		"新建笔记…":            "新しいノート",
		"打开笔记库…":           "ノートライブラリを開く…",
		"独立编辑模式…":          "シングルモード…",
		"离开独立编辑模式":         "シングルモードを終了",
		"按 ⌘⇧W 退出独立编辑模式":   "シングルモードでは、Command+Shift+W で終了します",
		"独立编辑模式下不同步":       "シングルモードでは同期しません",
		"独立编辑模式：选择一个文件或文件夹": "シングルモード：ファイルまたはフォルダを選択",
		"搜索笔记…":        "ノートを検索…",
		"重命名笔记":        "ノートの名前を変更",
		"另存副本":         "複写する",
		"在文件管理器中显示":    "Finderで表示",
		"重新载入当前笔记":     "再読み込み",
		"保存":           "保存",
		"移动笔记…":        "ノートを移動…",
		"复制笔记到…":       "ノートをコピー…",
		"笔记历史…":        "変更履歴…",
		"导出 Markdown…": "Markdown を書き出す…",
		"导出纯文本…":       "テキストを書き出す…",
		"移入废纸篓":        "ゴミ箱に移動",
		"恢复本地草稿…":      "ローカル下書きを復元…",
		"保留草稿并退出":      "下書きを保持して終了",
		"关闭窗口":         "ウインドウを閉じる",
		"固定笔记":         "ノートをピン留め",
		"取消固定笔记":       "ノートのピン留めを解除",
		"文件夹":          "フォルダ",
		"新建文件夹…":       "新規フォルダ…",
		"重命名文件夹…":      "フォルダの名前を変更…",
		"移动文件夹…":       "フォルダを移動…",
		"移入废纸篓…":       "ゴミ箱に移動…",
		"视图":           "表示",
		"排序方式":         "並び替え",
		"显示或隐藏笔记列表":    "ノートリストの表示/非表示",
		"演示":           "プレゼン",
		"分栏预览":         "分割プレビュー",
		"预览":           "プレビュー",
		"大纲目录":         "アウトライン",
		"始终置顶":         "常に最前面に表示",
		"返回卡片墙":        "カード一覧に戻る",
		"修改时间":         "変更日時",
		"创建时间":         "作成日時",
		"标题":           "タイトル",
		"升序":           "昇順",
		"降序":           "降順",
		"格式":           "整形",
		"加粗":           "ボールド",
		"斜体":           "イタリック",
		"下划线":          "アンダーライン",
		"删除线":          "取り消し線",
		"行内代码":         "インラインコード",
		"代码块":          "コードブロック",
		"清单":           "ToDo",
		"编辑":           "編集",
		"查找…":          "検索…",
		"查找下一个":        "次を検索",
		"查找上一个":        "前を検索",
		"窗口":           "ウインドウ",
	},
	"繁體中文": {
		"全部":               "全部",
		"全部笔记":             "全部",
		"废纸篓":              "垃圾桶",
		"新建文件夹":            "新建檔案夾",
		"新建笔记":             "新增筆記",
		"展开：":              "展開：",
		"收起：":              "收合：",
		"文件夹：":             "檔案夾：",
		"打开笔记：":            "開啟筆記：",
		"打开目录：":            "開啟檔案夾：",
		"恢复笔记：":            "還原筆記：",
		"这里还没有笔记":          "這裡還沒有筆記",
		"没有找到匹配的笔记":        "沒有符合的筆記",
		"显示或隐藏侧栏":          "顯示/隱藏側邊欄",
		"搜索笔记":             "搜尋筆記",
		"Search":           "搜尋",
		"列表笔记：":            "列表中的筆記：",
		"笔记列表":             "筆記列表",
		"笔记名称":             "筆記標題",
		"编辑标题后按回车重命名":      "編輯標題後按 Return 重新命名",
		"格式化 Markdown":     "排版 Markdown",
		"切换分栏":             "切換分欄",
		"切换所见即所得 / 源码":     "切換所見即所得／原始碼",
		"切换演示":             "切換演示",
		"按 Esc 退出演示":       "按 ESC 鍵結束簡報模式",
		"幻灯片大纲":            "投影片大綱",
		"在终端中打开":           "在終端機中開啟",
		"用 --- 分隔幻灯片后才能演示": "用 --- 分隔投影片後才能簡報",
		"更多操作":             "更多操作",
		"切换侧栏":             "切換側邊欄",
		"切换笔记列表":           "切換筆記列表",
		"编辑区头部":            "編輯區標頭",
		"根目录":              "根目錄",
		"笔记正文":             "筆記內文",
		"开始写作…":            "開始寫作…",
		"标题栏按钮":            "標題列按鈕",
		"关于雅记":             "關於雅記",
		"设置…":              "設定…",
		"文件":               "檔案",
		"新建笔记…":            "新增筆記",
		"打开笔记库…":           "開啟筆記庫…",
		"独立编辑模式…":          "單獨編輯器模式…",
		"离开独立编辑模式":         "結束單獨編輯器模式",
		"按 ⌘⇧W 退出独立编辑模式":   "在單獨編輯器模式中，可以敲下 Command+Shift+W 結束",
		"独立编辑模式下不同步":       "單獨編輯器模式下不同步",
		"独立编辑模式：选择一个文件或文件夹": "單獨編輯器模式：選擇一個檔案或檔案夾",
		"搜索笔记…":        "搜尋筆記…",
		"重命名笔记":        "重新命名筆記",
		"另存副本":         "製作副本",
		"在文件管理器中显示":    "在 Finder 中顯示",
		"重新载入当前笔记":     "重新載入筆記",
		"保存":           "儲存",
		"移动笔记…":        "移動筆記…",
		"复制笔记到…":       "複製筆記到…",
		"笔记历史…":        "版本記錄…",
		"导出 Markdown…": "匯出 Markdown…",
		"导出纯文本…":       "匯出純文字…",
		"移入废纸篓":        "移到垃圾桶",
		"恢复本地草稿…":      "還原本機草稿…",
		"保留草稿并退出":      "保留草稿並結束",
		"关闭窗口":         "關閉視窗",
		"固定笔记":         "置頂筆記",
		"取消固定笔记":       "取消置頂",
		"文件夹":          "檔案夾",
		"新建文件夹…":       "新建檔案夾…",
		"重命名文件夹…":      "重新命名檔案夾…",
		"移动文件夹…":       "移動檔案夾…",
		"移入废纸篓…":       "移到垃圾桶…",
		"视图":           "顯示方式",
		"排序方式":         "排序方式",
		"显示或隐藏笔记列表":    "顯示/隱藏筆記列表",
		"演示":           "演示",
		"分栏预览":         "分欄預覽",
		"预览":           "預覽",
		"大纲目录":         "大綱目錄",
		"始终置顶":         "視窗置頂",
		"返回卡片墙":        "返回卡片牆",
		"修改时间":         "修改時間",
		"创建时间":         "建立時間",
		"标题":           "標題",
		"升序":           "升冪",
		"降序":           "降冪",
		"格式":           "排版",
		"加粗":           "粗體",
		"斜体":           "斜體",
		"下划线":          "底線",
		"删除线":          "刪除線",
		"行内代码":         "行內程式碼",
		"代码块":          "程式碼區塊",
		"清单":           "待辦",
		"编辑":           "編輯",
		"查找…":          "搜尋…",
		"查找下一个":        "找下一個",
		"查找上一个":        "找上一個",
		"窗口":           "視窗",
	},
}

// knownLanguage reports whether a stored language is one of the four the
// settings offer.
func knownLanguage(name string) bool {
	for _, l := range languages {
		if l == name {
			return true
		}
	}
	return false
}
