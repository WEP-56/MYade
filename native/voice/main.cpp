// Local-only one-shot worker. Binary PCM16 goes over a private pipe, never a file.
// No context, transcription, or microphone access survives the recording.
#include "whisper.h"

#include <algorithm>
#include <array>
#include <cstdint>
#include <cstdio>
#include <memory>
#include <string>
#include <thread>
#include <vector>

#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
int wmain(int argc, wchar_t **argv) {
    if (argc != 2 || _setmode(_fileno(stdin), _O_BINARY) < 0 ||
        _setmode(_fileno(stdout), _O_BINARY) < 0) return 1;
    FILE *model = _wfopen(argv[1], L"rb");
#else
int main(int argc, char **argv) {
    if (argc != 2) return 1;
    FILE *model = std::fopen(argv[1], "rb");
#endif
    if (!model) return 2;
    whisper_model_loader loader{};
    loader.context = model;
    loader.read = [](void *f, void *p, size_t n) { return std::fread(p, 1, n, static_cast<FILE *>(f)); };
    loader.eof = [](void *f) { return std::feof(static_cast<FILE *>(f)) != 0; };
    loader.close = [](void *f) { std::fclose(static_cast<FILE *>(f)); };
    auto config = whisper_context_default_params();
    config.use_gpu = false;
    std::unique_ptr<whisper_context, decltype(&whisper_free)> ctx(
        whisper_init_with_params(&loader, config), whisper_free);
    if (!ctx) return 3;

    std::vector<float> audio;
    std::array<int16_t, 4096> block{};
    while (auto count = std::fread(block.data(), sizeof(int16_t), block.size(), stdin)) {
        if (audio.size() + count > WHISPER_SAMPLE_RATE * 120) return 4;
        for (size_t i = 0; i < count; ++i) audio.push_back(block[i] / 32768.f);
    }
    if (std::ferror(stdin) || audio.empty()) return 4;

    auto params = whisper_full_default_params(WHISPER_SAMPLING_GREEDY);
    params.language = "zh";
    params.translate = false;
    params.n_threads = static_cast<int>(std::clamp(std::thread::hardware_concurrency(), 1u, 6u));
    params.no_context = true;
    params.print_progress = params.print_realtime = params.print_timestamps = params.print_special = false;
    params.greedy.best_of = 1;
    params.temperature_inc = 0;
    // Keep the full audio context. Aggressive truncation led to repeated text
    // in Mandarin tests. Long clips are split at Whisper's natural boundaries.
    if (whisper_full(ctx.get(), params, audio.data(), static_cast<int>(audio.size())) != 0) return 5;
    for (int i = 0; i < whisper_full_n_segments(ctx.get()); ++i) {
        if (whisper_full_get_segment_no_speech_prob(ctx.get(), i) > 0.80f) continue;
        if (std::fputs(whisper_full_get_segment_text(ctx.get(), i), stdout) == EOF) return 6;
    }
    return 0;
}
