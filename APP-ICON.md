# macOS 应用图标

Native 使用原 Swift 雅记已经安装的同一份应用图标，不重新绘制或从侧栏品牌图片生成。

- 源文件：`/Applications/雅记.app/Contents/Resources/app.icns`
- 项目资源：`resources/app.icns`
- SHA-256：`6b1ec065dfff1fd057cac3d6fde1a4ce0f0ec8a1c1b690397db765e201484f25`
- 构建声明：`mygo.json` 的 `macos.icon`

MyGo 直接将 `.icns` 打包并生成 Info.plist 的图标声明。修复应保留在项目配置中，不能仅手工修改已经安装的应用；安装后须检查 plist、资源哈希及系统返回的实际图标。

0.4.0 构建与安装均声明 `CFBundleIconFile = AppIcon.icns`。已校验安装后系统读取图标和运行进程图标与原版逐像素一致；256×256 RGBA 像素 SHA-256 为 `7de12fa85fbbf16c0373bafcb1f5baada507f88f9922cb4de75b4e024e751a4e`。

该资源沿用当前雅记项目的品牌和使用范围，不新增第三方图像授权声明。
