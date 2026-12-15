package voice

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm                 = windows.NewLazySystemDLL("winmm.dll")
	waveInOpen            = winmm.NewProc("waveInOpen")
	waveInPrepareHeader   = winmm.NewProc("waveInPrepareHeader")
	waveInUnprepareHeader = winmm.NewProc("waveInUnprepareHeader")
	waveInAddBuffer       = winmm.NewProc("waveInAddBuffer")
	waveInStart           = winmm.NewProc("waveInStart")
	waveInStop            = winmm.NewProc("waveInStop")
	waveInReset           = winmm.NewProc("waveInReset")
	waveInClose           = winmm.NewProc("waveInClose")
	errMic                = errors.New("无法录音，请检查默认麦克风及 Windows 隐私设置中的桌面应用麦克风权限")
)

// WAVEFORMATEX and WAVEHDR, with pointer-sized fields for both Windows ABIs.
type waveFormat struct {
	tag, channels                    uint16
	samplesPerSec, bytesPerSec       uint32
	blockAlign, bitsPerSample, extra uint16
}
type waveHeader struct {
	data             uintptr
	length, recorded uint32
	user             uintptr
	flags, loops     uint32
	next, reserved   uintptr
}

func recordMicrophone(ctx context.Context, stop <-chan struct{}, started func(), accept func([]int16) error) error {
	const (
		waveMapper      = 0xffffffff
		callbackEvent   = 0x50000
		headerDone      = 1
		bufferCount     = 8
		samplesPerBlock = sampleRate / 50 // 20 ms
	)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	wake, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return errMic
	}
	defer windows.CloseHandle(wake)
	var device uintptr
	format := waveFormat{1, 1, sampleRate, 2 * sampleRate, 2, 16, 0}
	status, _, _ := waveInOpen.Call(uintptr(unsafe.Pointer(&device)), waveMapper,
		uintptr(unsafe.Pointer(&format)), uintptr(wake), 0, callbackEvent)
	if status != 0 {
		return errMic
	}

	// WinMM owns pointers to these blocks between queue and reset; they must
	// not be moved by Go or live on a movable stack during that interval.
	var pins runtime.Pinner
	var buffers [bufferCount][samplesPerBlock]int16
	var headers [bufferCount]waveHeader
	pins.Pin(&headers)
	pins.Pin(&buffers)
	defer pins.Unpin()
	prepared := 0
	call := func(p *windows.LazyProc, i int) bool {
		result, _, _ := p.Call(device, uintptr(unsafe.Pointer(&headers[i])), unsafe.Sizeof(headers[i]))
		return result == 0
	}
	defer func() {
		waveInReset.Call(device)
		for i := 0; i < prepared; i++ {
			call(waveInUnprepareHeader, i)
		}
		waveInClose.Call(device)
	}()
	for i := range headers {
		headers[i].data = uintptr(unsafe.Pointer(&buffers[i][0]))
		headers[i].length = samplesPerBlock * 2
		if !call(waveInPrepareHeader, i) {
			return errMic
		}
		prepared++
		if !call(waveInAddBuffer, i) {
			return errMic
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-stop:
		return nil
	default:
	}
	if status, _, _ := waveInStart.Call(device); status != 0 {
		return errMic
	}
	started()
	index := 0
	last := time.Now()
	drain := func(requeue bool) error {
		for range bufferCount {
			h := &headers[index]
			if atomic.LoadUint32(&h.flags)&headerDone == 0 {
				break
			}
			if h.recorded > h.length || h.recorded%2 != 0 {
				return errMic
			}
			if h.recorded > 0 {
				last = time.Now()
				if err := accept(buffers[index][:h.recorded/2]); err != nil {
					return err
				}
			}
			if requeue {
				h.recorded = 0
				if !call(waveInAddBuffer, index) {
					return errMic
				}
			}
			index = (index + 1) % bufferCount
		}
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-stop:
			// Return the partially filled final block as well as full ones.
			if n, _, _ := waveInStop.Call(device); n != 0 {
				return errMic
			}
			if n, _, _ := waveInReset.Call(device); n != 0 {
				return errMic
			}
			return drain(false)
		default:
		}
		if _, err := windows.WaitForSingleObject(wake, 20); err != nil {
			return errMic
		}
		if err := drain(true); err != nil {
			return err
		}
		if time.Since(last) > 3*time.Second {
			return errMic
		}
	}
}
