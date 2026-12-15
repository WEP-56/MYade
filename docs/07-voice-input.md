# Windows 语音输入

在「设置 → 语音输入」下载多语言模型，打开开关，在 MYade 窗口的对话中按住快捷键说话，松开转写，按 Esc 取消。默认只回填文字；若已有草稿，识别结果追加到末尾。单次录音最长两分钟。Base 较轻，Small 通常更慢；选型以目标机器实测为准。中文转写不保证命令、路径或人名准确，请先核对，尤其不要依赖语音做审批。

## 本地处理

- 应用不随启动访问麦克风。录音使用 Windows 默认输入，采样为 16 kHz、单声道、16 位 PCM。波形使用真实分频数据。若无法录音，先检查系统默认麦克风和「隐私和安全性 → 麦克风 → 允许桌面应用访问麦克风」。
- 只有点「下载」才向 Hugging Face 请求模型；保存到用户配置目录下的 `MYade/voice`，不写工作区。两个版本分别为 59,707,625 和 190,085,487 字节，下载完成前是临时文件。按固定 SHA-256 和字节数校验后才替换。启动转写前再次校验。下载可取消，安装的模型可以移除。
- 一次按键对应一个本地 CPU 进程，录音时并行加载模型。松手后将内存里的 PCM 通过私有 stdin 管道送入，只从 stdout 接收 UTF-8 文本。没有监听端口、录音文件或常驻语音服务。取消会丢弃录音和迟到的结果。模型输出经本机 Windows NLS 转为简体，不做额外联网润色。发送给 Agent 的文字仍遵循原有会话和供应商的处理方式。

## 构建与验证

Windows x64 安装包和便携目录应将 `myade-voice.exe`、`myade-voice-avx2.exe` 与 `voice-licenses/` 放在 `MYade.exe` 旁。程序只从此位置启动，不从项目目录或 PATH 查找它们。不要将模型文件放入 resources。源码仓库不提交已编译的程序。普通 `go run .` 的临时输出目录没有这些文件；完整验证请使用 MyGo 构建产物。

在 Ubuntu 上安装 CMake、Make、curl 和 `g++-mingw-w64-x86-64-posix`，按项目原有流程准备依赖，然后执行：

```sh
bash scripts/build-voice-windows.sh
CGO_ENABLED=0 go test ./internal/voice
CGO_ENABLED=0 go tool mygo build -platform windows/amd64 .
```

脚本只在构建机获取固定版本的 whisper.cpp 源码，核对 SHA-256 和许可，再以静态链接方式编译通用 x64 和 AVX2 两个版本。也可通过环境变量 `WHISPER_ARCHIVE` 指向相同源码压缩包；仍须通过校验。输出在 `resources/windows-amd64/`，MyGo 会按目标平台自动打包。发布工作流已包含该步骤。

可选离线测试：设置 `MYADE_VOICE_TEST_WORKER` 为与测试机系统相符的辅助程序路径、`MYADE_VOICE_TEST_MODEL` 为已下载的模型路径、`MYADE_VOICE_TEST_ID` 为 base 或 small，`MYADE_VOICE_TEST_PCM` 为含中文语音的 16 kHz 单声道 s16le 原始 PCM 文件，再运行 `go test -count=1 -run TestNativeWorkerFixture ./internal/voice`。不需要上传自己的录音。非 Windows 机器可用 `cmake -S native/voice -B /tmp/myade-voice -DWHISPER_SOURCE=/绝对路径/whisper.cpp-1.9.6 -DMYADE_AVX2=OFF -DCMAKE_BUILD_TYPE=Release`、`cmake --build /tmp/myade-voice --target myade-voice` 构建对应本机的测试程序。

实机验收：测试无权限/无设备、短按、正常录音、松手收尾、静音、Esc、切换对话/窗口、转写中取消、下载中断与重启、已有草稿和附件、开关和快捷键持久化。Windows 系统设备权限、麦克风可用性、NLS、首尾音及延迟都需要在实机复测。
