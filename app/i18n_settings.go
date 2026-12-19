package main

// The settings panel's words, the third slice of the interface language: the
// tab bar, the rows of all five pages, the drop-downs' labels and their option
// labels, the pills and the row of buttons under the pages.
//
// An option's label is not its stored value: preferences.json keeps the
// original's Chinese words ("浅色", "磨砂", …) and only the popup's text
// follows the interface language, so a language switch never rewrites what is
// saved. settingsSelectWords does that mapping.
var settingsWords = map[string][3]string{
	// key (简体中文): English, 日本語, 繁體中文
	"设置":    {"Settings", "設定", "設定"},
	"打开设置":  {"Open Settings", "設定を開く", "開啟設定"},
	"窗口按钮":  {"Window buttons", "ウインドウのボタン", "視窗按鈕"},
	"最小化窗口": {"Minimize", "最小化", "最小化"},
	"最大化窗口": {"Zoom", "拡大／縮小", "縮放"},
	"设置分类":  {"Settings section", "設定の分類", "設定分類"},
	"通用":    {"General", "一般", "一般"},
	"编辑器":   {"Editor", "エディタ", "編輯器"},
	"字体":    {"Font", "フォント", "字型"},
	"同步":    {"Sync", "同期", "同步"},
	"笔记位置":  {"Note library", "ノートの保存場所", "筆記位置"},
	"更改":    {"Change", "変更", "更改"},
	"外观":    {"Appearance", "外観", "外觀"},
	"跟随系统，或固定浅色、深色": {"Follow the system, or fix light or dark", "システムに合わせるか、ライト／ダークを固定します", "跟隨系統，或固定淺色、深色"},
	"跟随系统":        {"System", "システム", "跟隨系統"},
	"浅色":          {"Light", "ライト", "淺色"},
	"深色":          {"Dark", "ダーク", "深色"},
	"皮肤":          {"Skin", "スキン", "皮膚"},
	"柔和的侧栏，实心的页面": {"A soft sidebar, solid pages", "やわらかなサイドバー、無地のページ", "柔和的側邊欄，實心的頁面"},
	"纸色":          {"Paper", "ペーパー", "紙色"},
	"磨砂":          {"Frosted", "すりガラス", "磨砂"},
	"语言":          {"Language", "言語", "語言"},
	"界面文字；本版覆盖主窗口外壳、菜单栏与对话框": {"Interface text; this version covers the shell, the menu bar and the dialogs", "インターフェースの文字。この版は外枠・メニューバー・ダイアログを対象にしています", "介面文字；本版涵蓋主視窗外殼、選單列與對話框"},
	"按钮显示":     {"Button display", "ボタンの表示", "按鈕顯示"},
	"自动隐藏顶部按钮": {"Auto-hide top buttons", "上部ボタンを自動的に隠す", "自動隱藏頂部按鈕"},
	"鼠标移到标题栏右侧按钮区域时才显示": {"Show them only when the pointer moves over the button area at the title bar's right", "タイトルバー右側のボタン領域にポインタを移動したときだけ表示", "滑鼠移到標題列右側按鈕區域時才顯示"},
	"标题栏按钮何时显示":         {"When the title bar's buttons show", "タイトルバーのボタンを表示するとき", "標題列按鈕何時顯示"},
	"始终":                {"Always", "常に表示", "始終"},
	"悬停时":               {"On hover", "ホバー時", "懸停時"},
	"窗口置顶":              {"Always on top", "常に最前面", "視窗置頂"},
	"窗口始终显示在其他应用上方":     {"The window stays above other apps", "ほかのアプリより前面に表示します", "視窗始終顯示在其他應用程式上方"},
	"唤起快捷键":             {"Activation shortcut", "呼び出しショートカット", "喚起快速鍵"},
	"语言已覆盖主窗口外壳、菜单栏与全部对话框；设置页、AI、同步与状态消息仍为中文。": {"The language reaches the main window's shell, the menu bar and every dialog; this settings panel, AI, sync and status messages stay in Chinese.", "言語はメインウィンドウの外枠、メニューバー、すべてのダイアログに反映されます。この設定画面、AI、同期、ステータスメッセージは中国語のままです。", "語言已涵蓋主視窗外殼、選單列與全部對話框；設定頁、AI、同步與狀態訊息仍為中文。"},
	// Editor page
	"默认模式": {"Default mode", "既定のモード", "預設模式"},
	"只显示编辑区，或在旁边并排预览": {"The editor alone, or a preview beside it", "エディタのみ、または横にプレビュー", "只顯示編輯區，或在旁邊並排預覽"},
	"编辑":           {"Editor", "エディタ", "編輯"},
	"分栏":           {"Split", "分割", "分欄"},
	"侧栏旁边是否显示笔记列表": {"Whether the note list shows beside the sidebar", "サイドバーの横にノート一覧を表示するか", "側邊欄旁是否顯示筆記列表"},
	"换行方式":         {"Line breaks", "改行の扱い", "換行方式"},
	"预览中每次换行都会另起一行": {"Every newline starts a new line in the preview", "プレビューでは改行ごとに新しい行にします", "預覽中每次換行都會另起一行"},
	"每次换行":       {"Every newline", "改行ごと", "每次換行"},
	"仅空行":        {"Blank lines only", "空行のみ", "僅空行"},
	"预览宽度":       {"Preview width", "プレビューの幅", "預覽寬度"},
	"预览中正文的最大宽度": {"The widest the body gets in the preview", "プレビューでの本文の最大幅", "預覽中正文的最大寬度"},
	"图片上传、换行方式与预览打开位置尚未实现：切换不会改变现有行为，仍是每次换行、从当前位置打开。": {"Image upload, the line-break mode and where the preview opens are not implemented yet: changing them changes nothing — every newline still breaks, and the preview opens where you are.", "画像のアップロード、改行の扱い、プレビューを開く位置は未実装です。切り替えても動作は変わらず、改行ごとに改行し、現在の位置から開きます。", "圖片上傳、換行方式與預覽開啟位置尚未實作：切換不會改變現有行為，仍是每次換行、從目前位置開啟。"},
	// Font page
	"编辑字体":      {"Editor font", "エディタのフォント", "編輯字型"},
	"用于编辑区":     {"Used in the editor", "エディタで使用", "用於編輯區"},
	"预览字体":      {"Preview font", "プレビューのフォント", "預覽字型"},
	"用于预览和导出":   {"Used in the preview and exports", "プレビューと書き出しで使用", "用於預覽和匯出"},
	"代码字体":      {"Code font", "コードのフォント", "程式碼字型"},
	"用于代码块":     {"Used in code blocks", "コードブロックで使用", "用於程式碼區塊"},
	"跟随正文":      {"Follow the body", "本文に合わせる", "跟隨正文"},
	"界面字体":      {"Interface font", "インターフェースのフォント", "介面字型"},
	"用于侧栏和笔记列表": {"Used in the sidebar and the note list", "サイドバーとノート一覧で使用", "用於側邊欄和筆記列表"},
	"演示字号":      {"Slide size", "スライドの文字サイズ", "簡報字級"},
	// Sync page
	"WebDAV 地址": {"WebDAV address", "WebDAV アドレス", "WebDAV 位址"},
	"使用 HTTPS；两端共享 Markdown 和附件": {"Use HTTPS; both ends share the Markdown and its attachments", "HTTPS を使います。両端で Markdown と添付を共有します", "使用 HTTPS；兩端共用 Markdown 和附件"},
	"用户名":              {"User name", "ユーザ名", "使用者名稱"},
	"仅用于 WebDAV 登录":    {"Only for the WebDAV sign-in", "WebDAV のログインにのみ使用", "僅用於 WebDAV 登入"},
	"未配置":              {"Not set up", "未設定", "未設定"},
	"密码":               {"Password", "パスワード", "密碼"},
	"密码只存储在 macOS 钥匙串": {"Kept in the macOS keychain only", "macOS のキーチェーンにのみ保存します", "只儲存在 macOS 鑰匙圈"},
	"字号":               {"Size", "サイズ", "字級"},
	"冲突保留两份；暂不传播删除或重命名": {"Conflicts keep both copies; deletes and renames do not travel", "衝突は両方を残します。削除と名前変更は伝わりません", "衝突保留兩份；暫不傳播刪除或重新命名"},
	"连接":   {"Connection", "接続", "連線"},
	"测试连接": {"Test Connection", "接続をテスト", "測試連線"},
	"先保存，再测试；仅读取目录，不写入文件": {"Save first, then test; it only lists the folder, writing nothing", "先に保存してからテストします。一覧を読むだけで書き込みません", "先儲存，再測試；僅讀取目錄，不寫入檔案"},
	"WebDAV 地址、用户名与钥匙串密码已接入。测试连接只发一次 PROPFIND；同步会双向合并库里的 Markdown 与 i/ 附件：只在一端的新文件会补到另一端，两端都改过的笔记保留两份（<名称>.conflict-<hash>.md），删除与重命名不传播。同步请先回到笔记卡片列表再点。iCloud 同步未实现。": {
		"The address, the user name and the keychain password are wired up. Test Connection sends one PROPFIND; Sync merges both ways the library's Markdown and the i/ attachments — a file only one end has is copied over, a note both ends changed is kept twice (<name>.conflict-<hash>.md), and deletes or renames do not travel. Go back to the card wall before syncing. iCloud sync is not implemented.",
		"アドレス、ユーザ名、キーチェーンのパスワードは接続済みです。接続のテストは PROPFIND を 1 回送るだけです。同期はライブラリの Markdown と i/ の添付を双方向に統合します。片方にしかないファイルはもう片方に補われ、両方で変更されたノートは 2 つ残ります（<名前>.conflict-<ハッシュ>.md）。削除と名前変更は伝わりません。同期の前にカード一覧へ戻ってください。iCloud 同期は未実装です。",
		"位址、使用者名稱與鑰匙圈密碼已接入。測試連線只送一次 PROPFIND；同步會雙向合併筆記庫裡的 Markdown 與 i/ 附件：只在一端的新檔案會補到另一端，兩端都改過的筆記保留兩份（<名稱>.conflict-<hash>.md），刪除與重新命名不傳播。同步請先回到筆記卡片列表再點。iCloud 同步尚未實作。",
	},
	// Buttons under the pages
	"恢复默认设置": {"Restore Defaults", "既定に戻す", "回復預設設定"},
	"取消设置":   {"Cancel", "キャンセル", "取消設定"},
	"应用设置":   {"Apply", "適用", "套用設定"},
}

func init() {
	for key, words := range settingsWords {
		for i, name := range languages[1:] {
			table := catalog[name]
			// A word an earlier slice already translated keeps that translation.
			if _, ok := table[key]; ok {
				continue
			}
			table[key] = words[i]
		}
	}
}
