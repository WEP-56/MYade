package voice

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/cpu"
	"golang.org/x/sys/windows"
)

func decodeLocal(ctx context.Context, spec modelSpec, path string, pcm <-chan []int16) (string, error) {
	app, err := os.Executable()
	if err != nil {
		return "", errUnavailable
	}
	home := filepath.Dir(app)
	helper := filepath.Join(home, "myade-voice.exe")
	if cpu.X86.HasAVX2 && cpu.X86.HasFMA && cpu.X86.HasSSE42 {
		fast := filepath.Join(home, "myade-voice-avx2.exe")
		if info, e := os.Lstat(fast); e == nil && info.Mode().IsRegular() {
			helper = fast
		}
	}
	if !hasModel(path, spec.Size) {
		return "", errInvalidModel
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", errInvalidModel
	}
	// Exclude writers/deletion until the worker has finished reading the same
	// verified file. Do not let concurrent app instances replace it mid-load.
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_SEQUENTIAL_SCAN, 0)
	if err != nil {
		return "", errInvalidModel
	}
	file := os.NewFile(uintptr(handle), path)
	defer file.Close()
	if err = verify(ctx, file, spec); err != nil {
		return "", err
	}
	// No PATH or project directory lookup, no shell, no command text or audio
	// on the command line. Only an absolute path to a catalogued model.
	cmd := exec.CommandContext(ctx, helper, path)
	cmd.Dir = home
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	text, err := runDecoder(ctx, cmd, pcm)
	if err != nil {
		return "", err
	}
	return simplified(text), nil
}

var mapString = windows.NewLazySystemDLL("kernel32.dll").NewProc("LCMapStringEx")

// Chinese Whisper may alternate scripts even with language set to zh.
// Convert characters using the local Windows NLS table, without rewriting
// Latin case, digits, punctuation or terms using an LLM.
func simplified(value string) string {
	const simplifiedChinese = 0x02000000
	src, e := windows.UTF16FromString(value)
	if e != nil || len(src) < 2 {
		return value
	}
	locale, _ := windows.UTF16PtrFromString("zh-CN")
	dst := make([]uint16, 2*len(src))
	n, _, _ := mapString.Call(uintptr(unsafe.Pointer(locale)), simplifiedChinese,
		uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)-1), uintptr(unsafe.Pointer(&dst[0])),
		uintptr(len(dst)), 0, 0, 0)
	if n == 0 || n > uintptr(len(dst)) {
		return value
	}
	return windows.UTF16ToString(dst[:n])
}
