# 第三方来源与许可

## Paseo

MYade 的 Codex 模式预设和工具活动分组参考并改写自 [Paseo](https://github.com/getpaseo/paseo/tree/83dbccec44ef9daa245c25865323eac8f4583464)，以 Go 实现，适配 MYade 的会话和界面模型。上游的 Apache 2.0 许可适用于这些改写内容。

Copyright (c) 2025-present Mohamed Boudra

[Apache License 2.0](LICENSE) · [上游许可声明](https://github.com/getpaseo/paseo/blob/83dbccec44ef9daa245c25865323eac8f4583464/LICENSE)

## Kettu

会话界面的设计和动态活动标记参考了 [Kettu](https://github.com/KettuAI/Kettu)。根目录中的 `image-1.png` 和 `image-2.png` 是 Kettu 界面的参考截图，保留原有权利归属，不包含在 MYade 的 Apache 2.0 许可授权范围内。Kettu 的[许可证](https://github.com/KettuAI/Kettu/blob/e1a4bd501cc0f8a67df43a61ef3880f2a047544e/LICENSE)和[附加许可说明](https://github.com/KettuAI/Kettu/blob/e1a4bd501cc0f8a67df43a61ef3880f2a047544e/LICENSE-EXCEPTION)适用于其相应内容。

Copyright (C) 2026 Amigoer

## Lucide

界面使用了 [Lucide](https://github.com/lucide-icons/lucide) 图标。相关版权声明与许可条款见 [Lucide LICENSE](internal/icons/LICENSE)。

## Agent 产品图标

[本地素材与 MIT 许可](internal/icons/agents/LICENSE)随程序嵌入，用于标识 MYade 可连接的产品，不是 MYade 自有标识。产品名、商标及相关权利归各自权利人所有；图标素材的许可不等于商标授权，也不代表合作、推荐或背书。

- **Pi**：采用 [Earendil 的 Pi 原始 SVG](https://github.com/earendil-works/pi/blob/a514508d17d74a8327222a3815ef8defe5085d81/apps/p4-mac/App/AppIcon.icon/Assets/pi-logo.svg)（[许可](https://github.com/earendil-works/pi/blob/a514508d17d74a8327222a3815ef8defe5085d81/LICENSE)）。
- **OpenCode**：取自 [OpenCode 品牌资源](https://opencode.ai/brand)的[浅色](https://opencode.ai/brand/files/opencode-logo-light.svg)和[深色](https://opencode.ai/brand/files/opencode-logo-dark.svg)版本（[许可](https://github.com/anomalyco/opencode/blob/dev/LICENSE)）。沿用原比例、路径和配色，合并到同一 SVG，省略全画幅蒙版，按应用主题选色。
- **Codex、Claude Code、Google Antigravity**：采用 [Lobe Icons](https://github.com/lobehub/lobe-icons) 社区绘制的产品图标，并非厂商官方资源包。取自 [@lobehub/icons-static-svg 1.107.0](https://www.npmjs.com/package/@lobehub/icons-static-svg/v/1.107.0) 的 `codex-color.svg`、`claudecode-color.svg` 和 `antigravity.svg`，只将外层网页样式与 em 尺寸改为原生尺寸（[许可](https://github.com/lobehub/lobe-icons/blob/979a584b5e04a0354532c3ec296092ce57d9a9c9/LICENSE)）。Antigravity 的彩色版采用 [@lobehub/icons-static-png 2.13.0](https://www.npmjs.com/package/@lobehub/icons-static-png/v/2.13.0) 的 `light/antigravity-color.png`，等比缩小到 96 像素（[许可](https://github.com/lobehub/lobe-icons/blob/141ca93e765a089fe445164614751e507d9b27b2/LICENSE)）。

## go-qrcode (github.com/skip2/go-qrcode, MIT)

Copyright (c) 2014 Tom Harwood

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.

## ascii.rest

新建会话和首次引导使用 [ascii.rest 场景](https://github.com/bas3line/ascii/tree/5f46144f3071fa83353db60fa50902520ae1eabc/src/pieces)。
Copyright (c) 2026 bas3line (https://github.com/bas3line)。[完整 MIT 许可](internal/scenes/LICENSE-ascii.rest)随应用内置，可在「关于」中查看。
28 个场景在构建前由原作采样并压缩，运行时在本地按需读取，不下载素材或执行外部脚本。

原作：ascii.rest / bas3line。[行星尺度](https://ascii.rest/planet-scale/)借用 PlanetScale 标记，[盐原](https://ascii.rest/salt-flat/)借用 Vercel 标记；[风暴平原](https://ascii.rest/storm-plains/)和[火山之夜](https://ascii.rest/volcano-night/)含闪电，仅可手动选用。商标归对应权利人所有。

## Windows 本地听写

Windows x64 版附带了从 [whisper.cpp v1.9.6](https://github.com/ggml-org/whisper.cpp/tree/v1.9.6) 源码构建的 CPU 转写程序（[MIT 许可](resources/windows-amd64/voice-licenses/whisper.cpp-LICENSE.txt)）。[OpenAI Whisper](https://github.com/openai/whisper) 多语言权重采用 [MIT 许可](resources/windows-amd64/voice-licenses/OpenAI-Whisper-LICENSE.txt)，由用户主动从 [ggerganov/whisper.cpp](https://huggingface.co/ggerganov/whisper.cpp) 下载量化版本，安装包不含权重。安装目录的 `voice-licenses` 包含两项许可。
