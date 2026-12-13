# MYade · Android

原生 Kotlin，Android 8.0（API 26）及以上。打开仓库里 **android** 目录作为 Android Studio 项目，保留上一级的 `mygo.json`、`resources/icon.png` 和 `internal/app/camp`。应用 ID、版本名和最低 Android 版本读取桌面配置；版本号沿用 Paseo 的三段映射（0.1.1 为 1001）。

## 运行

连接同一局域网，在 Windows 左下角打开「连接你的手机」。手机任选扫码或输入授权码；在 Windows 核对六位数字并授权。手机会在前台检查连接，手动刷新或重新进入应用时获取最新索引。初次配对和手机退出连接均需电脑在线。若电脑已撤销授权且停止监听，手机只会看到离线，退出后可重新配对。

- 对话按项目展开，可搜索标题，按需打开最近 30 条文字消息。切到后台会关闭正文。首次配对及旧版连接默认只读；「续聊」「审批与回答」由电脑端针对每台手机分别开启或关闭。
- 在已有会话里续聊，手机一次只发送一条普通文字（最多 4000 字，不支持斜杠命令）。桌面任务进行中或待审批时不插队。通过看板进入的也是同一个会话。
- 核对电脑、项目、会话和完整请求后，逐项选择「仅允许一次」或「拒绝」并二次确认。问题支持原始选项、可选多选及自定义文字。私密问题或无法完整展示的请求请回电脑处理。
- 消息和回答只在用户点击时提交，不会自动重试。若结果不明确请刷新核对；临时草稿按会话保留在内存，退出连接或应用进程结束后清除。
- 看板左右滑动切换角色，或使用左右箭头。「需要你」默认展开。营地复用桌面端的主题背景；`campers.png` 来自桌面 `overview_camp_sprites.go` 的 5 × 5 个原创姿态，每格 28 像素。
- 连接、亮暗主题、减少动态效果在设置里。受信设备只能由电脑管理。扫码使用本机相机和 ZXing，不上传图像。没有相机或拒绝权限也可输入授权码。
- 连接协议、限制、验收清单和正式签名见 [双端连接说明](../docs/06-mobile-link.md)。

## 构建

使用 JDK 17/21、Android SDK 35 与 Build Tools 35.0.0。标准 Gradle 8.11.1 路径（从本目录运行）：

```sh
gradle :app:testDebugUnitTest :app:assembleRelease
```

输出 `app/build/outputs/apk/release/app-release-unsigned.apk`。调试可用 Android Studio 的 Run 或 `:app:assembleDebug`，不要将调试签名用于发布。

Linux 下还可从仓库根目录执行以下发行构建，无需 Gradle 插件仓库（需设置 ANDROID_HOME、安装 Java、curl、Python 3、sha256sum 和 zip）：

```sh
bash android/release.sh
```

该脚本校验 `jars.lock` 的依赖散列，运行协议与扫码单元测试，使用 Kotlin 2.1.20、aapt2、D8 8.8.34 和 zipalign 生成 `android/build/MYade-<version>-unsigned.apk`。两条路径均不读取私钥；正式安装还需独立签名并用 apksigner 校验。切勿把密钥、口令、真实授权码或设备数据提交至仓库。
