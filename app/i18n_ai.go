package main

import (
	"fmt"
	"strings"
)

// The AI page, the AI chat drawer, the result card and the status messages, the
// last slice of the interface language.
//
// A status line is not always one fixed sentence: some carry a path, a count or
// an error after a colon. Those are kept as prefixes (or as %-templates fed to
// trf) so the sentence around the dynamic part still follows the language.
var aiWords = map[string][3]string{
	// key (简体中文): English, 日本語, 繁體中文
	// AI page
	"启用 AI 动作": {"Enable AI actions", "AI アクションを有効にする", "啟用 AI 動作"},
	// New-note defaults the app writes into a fresh note.
	"新笔记":      {"New Note", "新しいノート", "新筆記"},
	"从这里开始写作。": {"Start writing here.", "ここから書き始めましょう。", "從這裡開始寫作。"},
	"选中一段文字，就能润色、总结、翻译或续写": {"Select some text, then polish, summarise, translate or continue it", "文章を選ぶと、推敲・要約・翻訳・続きの生成ができます", "選取一段文字，就能潤飾、總結、翻譯或續寫"},
	"导入 Markdown…": {"Import Markdown…", "Markdown を読み込む…", "匯入 Markdown…"},
	"导入文件夹…":       {"Import Folder…", "フォルダを読み込む…", "匯入檔案夾…"},
	"导出 HTML…":     {"Export HTML…", "HTML に書き出す…", "匯出 HTML…"},
	"导入 Markdown":  {"Import Markdown", "Markdown の読み込み", "匯入 Markdown"},
	"导出 HTML":      {"Export HTML", "HTML への書き出し", "匯出 HTML"},
	"导出图片…":        {"Export Image…", "画像に書き出す…", "匯出圖片…"},
	"导出图片":         {"Export Image", "画像への書き出し", "匯出圖片"},
	"选择要导入的 Markdown 文件；它们会复制到当前文件夹，不会覆盖同名笔记。":   {"Choose the Markdown files to import; they are copied into the folder in view and never overwrite a note of the same name.", "読み込む Markdown ファイルを選んでください。表示中のフォルダにコピーされ、同名のノートは上書きしません。", "選擇要匯入的 Markdown 檔案；它們會複製到目前檔案夾，不會覆蓋同名筆記。"},
	"选择要导入的文件夹；其中的 Markdown 会复制到当前文件夹，不会覆盖同名笔记。": {"Choose the folder to import; the Markdown inside it is copied into the folder in view and never overwrites a note of the same name.", "読み込むフォルダを選んでください。中の Markdown が表示中のフォルダにコピーされ、同名のノートは上書きしません。", "選擇要匯入的檔案夾；其中的 Markdown 會複製到目前檔案夾，不會覆蓋同名筆記。"},
	"清理未使用附件…":                {"Clean Unused Attachments…", "未使用の添付を整理…", "清理未使用附件…"},
	"清理未使用的附件":                {"Clean Unused Attachments", "未使用の添付の整理", "清理未使用的附件"},
	"没有未使用的附件":                {"No unused attachments", "未使用の添付はありません", "沒有未使用的附件"},
	"把 %d 个未使用的附件移入废纸篓？":      {"Move %d unused attachment(s) to Trash?", "未使用の添付 %d 件をゴミ箱に移しますか？", "把 %d 個未使用的附件移入垃圾桶？"},
	"它们没有被任何笔记引用；移入废纸篓后仍可找回。": {"No note refers to them; they can still be retrieved from the Trash.", "どのノートからも参照されていません。ゴミ箱から取り戻せます。", "它們沒有被任何筆記引用；移入垃圾桶後仍可找回。"},
	"移入废纸篓":                   {"Move to Trash", "ゴミ箱に入れる", "移入垃圾桶"},
	"已把 %d 个未使用附件移入废纸篓":       {"Moved %d unused attachment(s) to Trash", "未使用の添付 %d 件をゴミ箱に移しました", "已把 %d 個未使用附件移入垃圾桶"},
	"%d 个附件没能移走":              {"%d attachment(s) could not be moved", "%d 件の添付を移動できませんでした", "%d 個附件沒能移走"},
	"没有可导入的 Markdown 文件":      {"No Markdown files to import", "読み込める Markdown ファイルがありません", "沒有可匯入的 Markdown 檔案"},
	"已导入 %d 篇":                {"Imported %d notes", "%d 件のノートを読み込みました", "已匯入 %d 篇"},
	"%d 篇失败":                  {"%d failed", "%d 件失敗", "%d 篇失敗"},
	"搜索标题、路径和完整正文；空格分隔多个词，回车查看结果": {"Search titles, paths and the whole body; separate words with spaces and press Return to see the hits", "タイトル・パス・本文全体を検索します。語をスペースで区切り、Return で結果を表示します", "搜尋標題、路徑和完整正文；空格分隔多個詞，按 Return 查看結果"},
	"边写边续": {"Continue as you write", "書きながら続きを提案", "邊寫邊續"},
	"停顿片刻后，光标后浮出一句灰字，按 Tab 接受。只发送光标前的一段文字": {"After a pause a grey line appears after the cursor; Tab takes it. Only the text before the cursor is sent.", "少し止まると、カーソルの後ろに灰色の一文が出ます。Tab で受け入れます。カーソルより前の文章だけを送ります。", "停頓片刻後，游標後浮出一句灰字，按 Tab 接受。只送出游標前的一段文字"},
	"图片模型": {"Image model", "画像モデル", "圖片模型"},
	"用于 AI 插图；这家服务不支持就留空": {"For AI illustrations; leave it empty when the service has none", "AI 挿絵に使用。対応していない場合は空欄にします", "用於 AI 插圖；這家服務不支援就留空"},
	"服务商与模型": {"Providers and models", "プロバイダとモデル", "服務商與模型"},
	"一家服务商可以挂多个模型；密钥只进系统钥匙串": {"A provider can carry several models; the key only goes into the system keychain", "1 つのプロバイダに複数のモデルを登録できます。キーはシステムのキーチェーンにのみ保存します", "一家服務商可以掛多個模型；密鑰只進系統鑰匙圈"},
	"放大":    {"Zoom In", "拡大", "放大"},
	"缩小":    {"Zoom Out", "縮小", "縮小"},
	"实际大小":  {"Actual Size", "実際のサイズ", "實際大小"},
	"字号：%d": {"Font size: %d", "文字サイズ：%d", "字級：%d"},
	"添加提供商": {"Add provider", "プロバイダを追加", "新增供應商"},
	"选择预设…": {"Choose a preset…", "プリセットを選択…", "選擇預設…"},
	"自定义…":  {"Custom…", "カスタム…", "自訂…"},
	"还没有服务商：用上面的「添加提供商」挑一家。": {"No provider yet: pick one with Add provider above.", "プロバイダがまだありません。上の「プロバイダを追加」から選んでください。", "還沒有服務商：用上方的「新增供應商」挑一家。"},
	"密钥": {"API key", "キー", "密鑰"},
	"只写入 macOS 钥匙串，之后不回显；留空表示沿用已保存的": {"Written to the macOS keychain only and never shown again; leave it empty to keep the saved one", "macOS のキーチェーンにのみ書き込み、後から表示しません。空欄なら保存済みのものを使います", "只寫入 macOS 鑰匙圈，之後不回顯；留空表示沿用已儲存的"},
	"保存密钥":         {"Save key", "キーを保存", "儲存密鑰"},
	"对话模型":         {"Chat model", "対話モデル", "對話模型"},
	"用哪一家的哪个模型来回答": {"Which provider's model answers", "どのプロバイダのどのモデルが答えるか", "用哪一家的哪個模型來回答"},
	"检查连接":         {"Check the connection", "接続を確認", "檢查連線"},
	"AI 已接入真实的 OpenAI 兼容服务：服务商与模型、钥匙串密钥、取模型（GET /models）、测试连接（一次流式 chat/completions）都会真的发请求。编辑器里选中文字后可用「编辑 → AI」的润色/总结/翻译/续写/逐句修订（⌘⌥1–5），结果卡在正文下方，替换或插入都走编辑器的撤销栈；边写边续的灰字尚未实现，那个开关只保存偏好；不发图、不发嵌入。": {
		"AI uses a real OpenAI-compatible service: providers, models, the keychain key, Fetch models and Test all send real requests. Edit → AI (⌘⌥1–5) acts on a selection, and Replace and Insert use the editor's undo stack. The continue-as-you-write line is not implemented yet. No images, no embeddings.",
		"AI は実際の OpenAI 互換サービスを使います。プロバイダ、モデル、キーチェーンのキー、モデル取得、接続テストはすべて実際にリクエストを送ります。「編集 → AI」（⌘⌥1–5）は選択範囲に働き、置換も挿入も取り消し履歴を通ります。書きながら続きを提案する一文は未実装です。画像も埋め込みも送りません。",
		"AI 使用真實的 OpenAI 相容服務：服務商、模型、鑰匙圈密鑰、取得模型與測試連線都會真的發請求。「編輯 → AI」（⌘⌥1–5）作用於選取範圍，替換與插入都走復原堆疊。邊寫邊續尚未實作。不送圖片、不送嵌入。",
	},
	"只发一条很短的测试消息": {"Sends one very short test message", "ごく短いテストメッセージを 1 つ送ります", "只送一條很短的測試訊息"},
	"测试":          {"Test", "テスト", "測試"},
	"取模型":         {"Fetch models", "モデルを取得", "取得模型"},
	"无需密钥":        {"No key needed", "キー不要", "無需密鑰"},
	"已保存密钥":       {"Key saved", "キー保存済み", "已儲存密鑰"},
	"未保存密钥":       {"No key saved", "キー未保存", "未儲存密鑰"},
	"尚未添加服务商":     {"No provider added yet", "プロバイダが未追加です", "尚未新增服務商"},
	"尚未配置服务商":     {"No provider configured", "プロバイダが未設定です", "尚未設定服務商"},
	"先选一家服务商":     {"Pick a provider first", "先にプロバイダを選んでください", "先選一家服務商"},
	"先填写密钥":       {"Fill in the key first", "先にキーを入力してください", "先填寫密鑰"},
	"当前":          {"current", "現在", "目前"},
	"%s：已替换":      {"%s: replaced", "%s：置換しました", "%s：已替換"},
	"%s：已插入":      {"%s: inserted", "%s：挿入しました", "%s：已插入"},
	"先填写服务地址":     {"Fill in the service address first", "先にサービス URL を入力してください", "先填寫服務位址"},
	"先选择对话模型":     {"Choose a chat model first", "先に対話モデルを選んでください", "先選擇對話模型"},
	"正在取模型…":      {"Fetching models…", "モデルを取得しています…", "正在取得模型…"},
	"正在测试…":       {"Testing…", "テストしています…", "正在測試…"},
	"已删除服务商":      {"Provider removed", "プロバイダを削除しました", "已刪除服務商"},
	"先保存这把密钥（只在钥匙串）":            {"Save this key first (keychain only)", "先にこのキーを保存してください（キーチェーンのみ）", "先儲存這把密鑰（只在鑰匙圈）"},
	"先保存这家服务商的密钥（设置 → AI → 密钥）": {"Save this provider's key first (Settings → AI → API key)", "先にこのプロバイダのキーを保存してください（設定 → AI → キー）", "先儲存這家服務商的密鑰（設定 → AI → 密鑰）"},
	"先在设置里填好服务地址":               {"Fill in the service address in Settings first", "先に設定でサービス URL を入力してください", "先在設定裡填好服務位址"},
	"先在设置里添加一家服务商":              {"Add a provider in Settings first", "先に設定でプロバイダを追加してください", "先在設定裡新增一家服務商"},
	"先在设置里选择对话模型":               {"Choose a chat model in Settings first", "先に設定で対話モデルを選んでください", "先在設定裡選擇對話模型"},
	"先在设置里打开 AI 动作":             {"Turn on AI actions in Settings first", "先に設定で AI アクションを有効にしてください", "先在設定裡開啟 AI 動作"},
	// Templates fed through trf
	"已添加 %s":    {"Added %s", "%s を追加しました", "已新增 %s"},
	"取到 %d 个模型": {"Fetched %d models", "%d 個のモデルを取得しました", "取得 %d 個模型"},
	"已保存 %s 的密钥（只在钥匙串）":     {"Saved the key for %s (keychain only)", "%s のキーを保存しました（キーチェーンのみ）", "已儲存 %s 的密鑰（只在鑰匙圈）"},
	"已连接，回了一句 %d 个字":        {"Connected; it answered with %d characters", "接続できました。%d 文字の返答がありました", "已連線，回了一句 %d 個字"},
	"发现 %d 份本地恢复草稿；请选择恢复方式": {"Found %d local drafts to recover; choose how", "復元できるローカル下書きが %d 件あります。方法を選んでください", "發現 %d 份本機回復草稿；請選擇回復方式"},
	// AI chat drawer
	"AI 问答":   {"AI chat", "AI チャット", "AI 問答"},
	"AI 问答面板": {"AI chat panel", "AI チャットパネル", "AI 問答面板"},
	"AI 对话":   {"AI conversation", "AI の会話", "AI 對話"},
	"问问这篇笔记":  {"Ask about this note", "このノートについて質問", "問問這篇筆記"},
	"新对话":     {"New chat", "新しい会話", "新對話"},
	"关闭":      {"Close", "閉じる", "關閉"},
	"问点什么：总结这篇笔记、解释一段、接着往下写…": {"Ask something: summarise this note, explain a passage, keep writing…", "何でも聞いてください。要約、一節の説明、続きの執筆など…", "問點什麼：總結這篇筆記、解釋一段、接著往下寫…"},
	"问这篇笔记…":          {"Ask this note…", "このノートに聞く…", "問這篇筆記…"},
	"问点什么，或输入 / 使用技能": {"Ask anything, or type / for skills", "何でも聞いてください。スキルは / で", "問點什麼，或輸入 / 使用技能"},
	"我能帮你做什么":         {"What can I do for you", "何ができますか", "我能幫你做什麼"},
	"只有这篇笔记会发给模型":     {"Only this note is sent to your model", "このノートの内容だけがモデルに送られます", "只有這篇筆記會傳給模型"},
	"总结这篇笔记":          {"Summarize this note", "このノートを要約", "總結這篇筆記"},
	"接着往下写":           {"Continue writing", "続きを書く", "接著往下寫"},
	"改得更简洁":           {"Make it tighter", "もっと簡潔に", "改得更簡潔"},
	"历史对话":            {"History", "履歴", "歷史對話"},
	"AI 设置":           {"AI settings", "AI 設定", "AI 設定"},
	"模型":              {"Model", "モデル", "模型"},
	"在设置里修改…":         {"Edit in Settings…", "設定で編集…", "在設定裡修改…"},
	"在设置里更换模型…":       {"Change model in Settings…", "設定でモデルを変更…", "在設定裡更換模型…"},
	"先在设置里添加服务商":      {"Add a provider in Settings first", "先に設定でサービスを追加してください", "先在設定裡新增服務商"},
	"还没有模型":           {"No models yet", "モデルはまだありません", "還沒有模型"},
	"停止":              {"Stop", "停止", "停止"},
	"已停止":             {"Stopped", "停止しました", "已停止"},
	"这篇笔记还没有对话历史":     {"No history for this note yet", "このノートの履歴はまだありません", "這篇筆記還沒有對話歷史"},
	"清除这篇笔记的历史":       {"Clear history for this note", "このノートの履歴を消去", "清除這篇筆記的歷史"},
	"未命名":             {"Untitled", "無題", "未命名"},
	"先打开一篇笔记":         {"Open a note first", "先にノートを開いてください", "先開啟一篇筆記"},
	"AI 输入":           {"AI input", "AI 入力", "AI 輸入"},
	"AI 状态":           {"AI status", "AI の状態", "AI 狀態"},
	"发送":              {"Send", "送信", "傳送"},
	"正在回答…":           {"Answering…", "回答しています…", "正在回答…"},
	"完成":              {"Done", "完了", "完成"},
	"笔记已切换，重新打开 AI 面板再问": {"The note changed; reopen the AI panel and ask again", "ノートが切り替わりました。AI パネルを開き直してから質問してください", "筆記已切換，重新開啟 AI 面板再問"},
	// Result card
	"AI 动作": {"AI actions", "AI アクション", "AI 動作"},
	"AI 结果": {"AI result", "AI の結果", "AI 結果"},
	"复制":    {"Copy", "コピー", "複製"},
	"已复制":   {"Copied", "コピーしました", "已複製"},
	"完成 · 替换或插入后仍可 ⌘Z 撤销": {"Done · ⌘Z still undoes a replace or an insert", "完了 · 置換・挿入の後も ⌘Z で取り消せます", "完成 · 替換或插入後仍可 ⌘Z 復原"},
	"插入":           {"Insert", "挿入", "插入"},
	"替换":           {"Replace", "置換", "替換"},
	"正在请求…":        {"Asking…", "リクエスト中…", "正在請求…"},
	"还没有结果":        {"No result yet", "まだ結果がありません", "還沒有結果"},
	"润色":           {"Polish", "推敲", "潤飾"},
	"总结":           {"Summarise", "要約", "總結"},
	"翻译":           {"Translate", "翻訳", "翻譯"},
	"续写":           {"Continue", "続きを書く", "續寫"},
	"逐句修订":         {"Revise by sentence", "一文ずつ修正", "逐句修訂"},
	"先选中一段文字":      {"Select some text first", "先に文章を選択してください", "先選取一段文字"},
	"笔记已切换，结果没有写入": {"The note changed; nothing was written", "ノートが切り替わりました。結果は書き込んでいません", "筆記已切換，結果沒有寫入"},
	// Status messages: whole sentences
	"待保存…":     {"Not saved yet…", "未保存…", "待儲存…"},
	"正在保存…":    {"Saving…", "保存しています…", "正在儲存…"},
	"文件夹已更新":   {"Folder updated", "フォルダを更新しました", "檔案夾已更新"},
	"笔记库已刷新":   {"Library refreshed", "ライブラリを更新しました", "筆記庫已重新整理"},
	"笔记库已自动刷新": {"Library refreshed automatically", "ライブラリを自動で更新しました", "筆記庫已自動重新整理"},
	"笔记库已重新连接 · 自动刷新已恢复": {"Library reconnected · auto refresh is back", "ライブラリに再接続しました · 自動更新が戻りました", "筆記庫已重新連線 · 自動重新整理已恢復"},
	"新笔记已创建": {"New note created", "新しいノートを作成しました", "新筆記已建立"},
	"已重命名":   {"Renamed", "名前を変更しました", "已重新命名"},
	"已移入废纸篓 · 可点击恢复最近删除":                  {"Moved to Trash · recently deleted can be restored", "ゴミ箱に入れました · 最近削除したものは復元できます", "已移入垃圾桶 · 可點擊回復最近刪除"},
	"已载入 · 打开文件未改写":                       {"Loaded · the file on disk was not rewritten", "読み込みました · 開いたファイルは書き換えていません", "已載入 · 開啟檔案未改寫"},
	"所见即所得编辑":                             {"WYSIWYG editing", "WYSIWYG 編集", "所見即所得編輯"},
	"源码模式 · 保留原始 Markdown；切换富文本后编辑将规范化格式": {"Source mode · the Markdown stays as it is; switching to rich text normalises it", "ソースモード · Markdown をそのまま保ちます。リッチテキストに切り替えると整形されます", "原始碼模式 · 保留原始 Markdown；切換富文字後編輯將規範化格式"},
	"已切换编辑模式；尚未修改文件":                      {"Edit mode switched; the file is unchanged", "編集モードを切り替えました。ファイルは未変更です", "已切換編輯模式；尚未修改檔案"},
	"已恢复历史版本；恢复前内容已备份":                    {"Version restored; the earlier content was backed up", "履歴を復元しました。復元前の内容はバックアップ済みです", "已回復歷史版本；回復前內容已備份"},
	"设置已保存":    {"Settings saved", "設定を保存しました", "設定已儲存"},
	"输入要查找的文字": {"Type what to search for", "検索する文字を入力してください", "輸入要尋找的文字"},
	"选择目标文件夹；整个目录移动，同名目标不会被覆盖":        {"Choose the target folder; the whole folder moves and a same-named target is never overwritten", "移動先フォルダを選んでください。フォルダごと移動し、同名の移動先は上書きしません", "選擇目標檔案夾；整個目錄移動，同名目標不會被覆蓋"},
	"本地编辑已保存为独立副本；原文件未覆盖":             {"Local edits were saved as a separate copy; the original file was not overwritten", "ローカルの編集は別ファイルとして保存しました。元のファイルは上書きしていません", "本機編輯已儲存為獨立副本；原始檔案未覆蓋"},
	"草稿存储尚未启用":                        {"Draft storage is not enabled", "下書きの保存は有効になっていません", "草稿儲存尚未啟用"},
	"草稿存储不可用，已取消退出；请保存或另存副本":          {"Draft storage is unavailable, so the quit was cancelled; save or duplicate instead", "下書きを保存できないため終了を中止しました。保存するか別名で保存してください", "草稿儲存不可用，已取消結束；請儲存或另存副本"},
	"草稿已载入安全源码模式 · 尚未保存；按 ⌘S 保存或另存副本": {"The draft opened in safe source mode · not saved yet; press ⌘S or duplicate", "下書きを安全なソースモードで開きました · 未保存です。⌘S で保存するか別名で保存してください", "草稿已載入安全原始碼模式 · 尚未儲存；按 ⌘S 儲存或另存副本"},
	"Markdown 格式无需调整":                 {"The Markdown needs no change", "Markdown の整形は不要です", "Markdown 格式無需調整"},
	// Status messages: a sentence in front of a path, a count or an error
	"操作失败：":  {"Failed: ", "失敗しました：", "操作失敗："},
	"已保存 · ": {"Saved · ", "保存しました · ", "已儲存 · "},
	"已连接 · ": {"Connected · ", "接続しました · ", "已連線 · "},
	"已连接，但无法记住笔记库：": {"Connected, but the library could not be remembered: ", "接続しましたが、ライブラリを記憶できませんでした：", "已連線，但無法記住筆記庫："},
	"已恢复：":    {"Restored: ", "復元しました：", "已回復："},
	"已导出：":    {"Exported: ", "書き出しました：", "已匯出："},
	"没有匹配：":   {"No match: ", "一致なし：", "沒有符合："},
	"已移动文件夹：": {"Folder moved: ", "フォルダを移動しました：", "已移動檔案夾："},
	"文件夹已更新，但刷新失败：": {"The folder changed, but refreshing failed: ", "フォルダは更新されましたが、更新の反映に失敗しました：", "檔案夾已更新，但重新整理失敗："},
	"已固定：":   {"Pinned: ", "固定しました：", "已置頂："},
	"已取消固定：": {"Unpinned: ", "固定を解除しました：", "已取消置頂："},
	"回复已显示，但没有存下历史：": {"The reply is shown, but its history was not saved: ", "返答は表示しましたが、履歴を保存できませんでした：", "回覆已顯示，但沒有存下歷史："},
}

// trf translates a %-template and fills it in, so a sentence with a count in it
// still reads in the chosen language.
func trf(format string, args ...any) string {
	return fmt.Sprintf(tr(format), args...)
}

// trStatus translates a status line: a whole sentence from the catalog, or a
// known sentence in front of a path, a count or an error. Anything else is left
// as it is — a path or an error's own words are not ours to translate.
func trStatus(text string) string {
	if text == "" {
		return ""
	}
	if word, ok := catalog[language()][text]; ok {
		return word
	}
	for prefix := range statusPrefixes {
		if strings.HasPrefix(text, prefix) {
			return tr(prefix) + strings.TrimPrefix(text, prefix)
		}
	}
	return text
}

// statusPrefixes are the sentences a status line can start with before a value
// the app does not own: a path, a count or an error's own words.
var statusPrefixes = func() map[string]bool {
	out := map[string]bool{}
	for key := range aiWords {
		if strings.HasSuffix(key, "：") || strings.HasSuffix(key, " · ") {
			out[key] = true
		}
	}
	return out
}()

func init() {
	for key, words := range aiWords {
		for i, name := range languages[1:] {
			table := catalog[name]
			if _, ok := table[key]; ok {
				continue
			}
			table[key] = words[i]
		}
	}
}
