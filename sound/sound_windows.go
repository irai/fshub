package sound

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// Windows: the tone through winmm's PlaySound from memory, and the voice
// through SAPI's SpVoice (COM), both plain system calls.

var (
	winmm      = syscall.NewLazyDLL("winmm.dll")
	pPlaySound = winmm.NewProc("PlaySoundW")
	ole32      = syscall.NewLazyDLL("ole32.dll")
	pCoInit    = ole32.NewProc("CoInitializeEx")
	pCoUninit  = ole32.NewProc("CoUninitialize")
	pCoCreate  = ole32.NewProc("CoCreateInstance")
)

const (
	sndSync      = 0x0000
	sndMemory    = 0x0004
	sndNoDefault = 0x0002

	coinitApartment = 0x2
	clsctxAll       = 0x17

	spfIsNotXML = 0x10 // speak the text as it is

	// ISpVoice vtable slots: IUnknown (0-2), ISpNotifySource (3-9),
	// ISpEventSource (10-12), then ISpVoice: SetOutput 13 ... Speak 20.
	vtRelease = 2
	vtSpeak   = 20
)

// CLSID_SpVoice and IID_ISpVoice (sapi.h).
var (
	clsidSpVoice = syscall.GUID{Data1: 0x96749377, Data2: 0x3391, Data3: 0x11d2, Data4: [8]byte{0x9e, 0xe3, 0x00, 0xc0, 0x4f, 0x79, 0x73, 0x96}}
	iidISpVoice  = syscall.GUID{Data1: 0x6c44df74, Data2: 0x72b9, Data3: 0x4992, Data4: [8]byte{0xa1, 0xec, 0xef, 0x99, 0x6e, 0x04, 0x22, 0xd4}}
)

type winBackend struct {
	voice    unsafe.Pointer // ISpVoice*, nil if SAPI could not start
	voiceErr error
	com      bool // CoInitializeEx succeeded: undo it on close
}

// newBackend starts COM on this thread, which the player keeps (SAPI's
// voice is used from the thread that made it).
func newBackend() backend {
	runtime.LockOSThread()
	b := &winBackend{}
	if hr, _, _ := pCoInit.Call(0, coinitApartment); int32(hr) >= 0 {
		b.com = true
	}
	hr, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsidSpVoice)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidISpVoice)), uintptr(unsafe.Pointer(&b.voice)))
	if int32(hr) < 0 || b.voice == nil {
		b.voice, b.voiceErr = nil, fmt.Errorf("SAPI voice: HRESULT %#x", uint32(hr))
	}
	return b
}

func (b *winBackend) tone(wav []byte) error {
	// synchronous, so the words after it wait for it; wav stays alive
	// until PlaySound returns
	ok, _, err := pPlaySound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, sndMemory|sndSync|sndNoDefault)
	if ok == 0 {
		return fmt.Errorf("PlaySound: %w", err)
	}
	return nil
}

func (b *winBackend) say(text string) error {
	if b.voice == nil {
		return b.voiceErr
	}
	s, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	// synchronous: the player's goroutine waits until the words are said
	hr := comCall(b.voice, vtSpeak, uintptr(unsafe.Pointer(s)), spfIsNotXML, 0)
	if int32(hr) < 0 {
		return fmt.Errorf("SAPI Speak: HRESULT %#x", uint32(hr))
	}
	return nil
}

func (b *winBackend) close() {
	if b.voice != nil {
		comCall(b.voice, vtRelease)
		b.voice = nil
	}
	if b.com {
		pCoUninit.Call()
	}
	runtime.UnlockOSThread()
}

// comCall calls method slot of the COM object obj with args after "this".
func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}
