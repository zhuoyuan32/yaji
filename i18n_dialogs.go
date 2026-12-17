package main

// The dialogs' words (folder, move/copy, history, drafts), the second slice of
// the interface language. They live apart from i18n.go's shell table so each
// slice's list stays readable; init merges them, and the parity test covers the
// merged catalog.
var dialogWords = map[string][3]string{
	// key (简体中文): English, 日本語, 繁體中文
	"文件夹操作":  {"Folder Actions", "フォルダ操作", "檔案夾操作"},
	"添加":     {"Add", "追加", "加入"},
	"重命名文件夹": {"Rename Folder", "フォルダの名前を変更", "重新命名檔案夾"},
	"重命名":    {"Rename", "名前変更", "重新命名"},
	"移入废纸篓…": {"Move to Trash…", "ゴミ箱に移動…", "移到垃圾桶…"},
	"将「%s」文件夹连同里面的内容一起移到废纸篓？": {"Move the folder “%s” and everything in it to the Trash?", "フォルダ「%s」とその中のすべてのファイルをゴミ箱に移動しますか？", "將「%s」檔案夾連同裡面的內容一起移到垃圾桶？"},
	"删除":      {"Delete", "削除", "刪除"},
	"移动文件夹":   {"Move Folder", "フォルダを移動", "移動檔案夾"},
	"移动":      {"Move", "移動", "移動"},
	"文件夹移动目标": {"Folders move into", "フォルダの移動先", "檔案夾的移動目標"},
	"保留整个目录内容与笔记历史；不合并或覆盖同名文件夹。": {"Keeps the whole folder and its history; does not merge or overwrite a folder of the same name.", "フォルダの中身と履歴をそのまま保ちます。同名のフォルダは統合も上書きもしません。", "保留整個檔案夾內容與筆記歷史；不合併或覆蓋同名檔案夾。"},
	"文件夹名称": {"Folder name", "フォルダ名", "檔案夾名稱"},
	"位置：":   {"Location: ", "場所：", "位置："},
	"取消":    {"Cancel", "キャンセル", "取消"},
	// The panel a drawing's block opens: the fence it was made of, to edit.
	"图源码面板":    {"Diagram Source", "図のソース", "圖原始碼"},
	"编辑图的源码":   {"Edit the Drawing's Source", "図のソースを編集", "編輯圖的原始碼"},
	"图源码":      {"Diagram Source", "図のソース", "圖原始碼"},
	"应用到笔记":    {"Apply to Note", "ノートに適用", "套用到筆記"},
	"文件夹":      {"Folder", "フォルダ", "檔案夾"},
	"笔记移动复制面板": {"Move or copy a note", "ノートの移動・コピー", "移動或複製筆記"},
	"移动笔记":     {"Move Note", "ノートを移動", "移動筆記"},
	"复制笔记":     {"Copy Note", "ノートをコピー", "複製筆記"},
	"选择目标文件夹；同名笔记不会被覆盖": {"Choose the folder to move into; a note of the same name is never overwritten", "移動先のフォルダを選びます。同名のノートは上書きしません", "選擇目標資料夾；同名筆記不會被覆蓋"},
	"目标文件夹（/ 为笔记库根目录）":  {"Target folder (/ is the library's root)", "移動先フォルダ（/ はライブラリのルート）", "目標資料夾（/ 為筆記庫根目錄）"},
	"目标文件夹":  {"Target folder", "移動先フォルダ", "目標資料夾"},
	"副本名称":   {"Copy name", "コピー名", "副本名稱"},
	"取消笔记操作": {"Cancel the note action", "ノート操作をキャンセル", "取消筆記操作"},
	"确定笔记操作": {"Confirm the note action", "ノート操作を実行", "確定筆記操作"},
	"笔记历史":   {"Version History", "変更履歴", "版本記錄"},
	"选择历史版本预览；恢复前会备份当前内容": {"Choose a version to read; restoring backs the current note up first", "履歴を選んで内容を確認します。復元の前に現在の内容をバックアップします", "選擇版本預覽；還原前會備份目前內容"},
	"历史版本列表": {"Versions", "履歴一覧", "版本列表"},
	"尚无历史版本；修改并保存后会保留旧内容。": {"No versions yet; saving an edit keeps the one it replaces.", "まだ履歴はありません。編集して保存すると、それ以前の内容が残ります。", "尚無版本；修改並儲存後會保留舊內容。"},
	"历史版本：":          {"Version: ", "履歴：", "版本："},
	"历史原文预览":         {"Version text", "履歴の原文", "版本原文"},
	"确认将当前笔记恢复为所选版本": {"Restore the current note to the chosen version", "現在のノートを選んだ履歴に戻す", "確認將目前筆記還原為所選版本"},
	"关闭笔记历史":         {"Close the version history", "変更履歴を閉じる", "關閉版本記錄"},
	"恢复所选版本":         {"Restore this version", "この履歴に戻す", "還原所選版本"},
	"恢复本地草稿":         {"Restore Local Draft", "ローカル下書きの復元", "還原本機草稿"},
	"先预览，再载入或另存副本。原笔记不会在打开面板时被改写。": {"Read a draft first, then load it or save a copy. Opening this panel does not touch the note.", "まず内容を確認し、読み込むか副本として保存します。パネルを開いただけではノートは変わりません。", "先預覽，再載入或另存副本。開啟面板時不會改寫原筆記。"},
	"恢复草稿列表":     {"Drafts", "下書き一覧", "草稿列表"},
	"没有可恢复的本地草稿": {"No local drafts to restore", "復元できるローカル下書きはありません", "沒有可還原的本機草稿"},
	"恢复草稿：":      {"Draft: ", "下書き：", "草稿："},
	"恢复草稿原文":     {"Draft text", "下書きの原文", "草稿原文"},
	"关闭草稿恢复":     {"Close the draft panel", "下書きパネルを閉じる", "關閉草稿還原"},
	"刷新草稿列表":     {"Refresh the drafts", "下書き一覧を更新", "重新整理草稿列表"},
	"载入所选草稿":     {"Load this draft", "この下書きを読み込む", "載入所選草稿"},
	"草稿另存副本":     {"Save the draft as a copy", "下書きを副本として保存", "草稿另存副本"},
	"丢弃所选草稿":     {"Discard this draft", "この下書きを破棄", "丟棄所選草稿"},
	"确认永久丢弃所选草稿": {"Discard this draft for good", "この下書きを完全に破棄する", "確認永久丟棄所選草稿"},
	"选择草稿预览；恢复不会自动覆盖原文件": {"Choose a draft to read; restoring never overwrites the file on its own", "下書きを選んで内容を確認します。復元でファイルを勝手に上書きしません", "選擇草稿預覽；還原不會自動覆蓋原檔案"},
	"仅备份已提交到正文的编辑":       {"Only edits that reached the note are backed up", "本文に反映された編集だけをバックアップします", "僅備份已送出到正文的編輯"},
	// The app menu (menu.go) and the three panels it opens (about.go).
	"开源许可":              {"Open Source Licenses", "オープンソースライセンス", "開源授權"},
	"检查更新":              {"Check for Updates", "アップデートを確認", "檢查更新"},
	"全局唤起雅记":            {"Bring Yaji to the Front", "雅记を呼び出す", "全域喚起雅記"},
	"隐藏雅记":              {"Hide Yaji", "雅记を隠す", "隱藏雅記"},
	"隐藏其他":              {"Hide Others", "ほかを隠す", "隱藏其他"},
	"显示全部":              {"Show All", "すべてを表示", "顯示全部"},
	"清理未使用的附件":          {"Clean Unused Attachments", "未使用の添付ファイルを整理", "清理未使用的附件"},
	"退出雅记":              {"Quit Yaji", "雅记を終了", "結束雅記"},
	"版本":                {"Version", "バージョン", "版本"},
	"开发构建":              {"Development Build", "開発ビルド", "開發版本"},
	"本地优先的 Markdown 笔记": {"A local-first Markdown notebook", "ローカル優先の Markdown ノート", "本機優先的 Markdown 筆記"},
	"此构建不连接更新服务器；要更新，请用新构建替换「应用程序」里的雅记 Native。": {
		"This build does not contact an update server; to update, replace Yaji Native in Applications with a newer build.",
		"このビルドは更新サーバーに接続しません。更新するには、新しいビルドで「アプリケーション」の雅记 Native を置き換えてください。",
		"此建置不連線更新伺服器；要更新，請用新版本替換「應用程式」裡的雅記 Native。",
	},
}

func init() {
	for key, words := range dialogWords {
		if catalog["English"] == nil {
			catalog["English"] = map[string]string{}
		}
		catalog["English"][key] = words[0]
		if catalog["日本語"] == nil {
			catalog["日本語"] = map[string]string{}
		}
		catalog["日本語"][key] = words[1]
		if catalog["繁體中文"] == nil {
			catalog["繁體中文"] = map[string]string{}
		}
		catalog["繁體中文"][key] = words[2]
	}
}
