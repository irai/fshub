package instructor

import (
	"fmt"
	"log/slog"
	"runtime"
	"syscall"
	"unsafe"
)

// sapi is the voice of Windows (SAPI 5, ISpVoice), which every Windows has.
// COM objects stay on the thread that made them, so one goroutine, locked
// to its thread, owns the voice. It is made when there is something to say.
type sapi struct {
	say chan said
}

type said struct {
	text string
	voice
}

func newSpeaker() speaker { return &sapi{} }

// Say implements speaker. It is called with the panel's lock held, so it
// never waits: a voice that does not keep up loses the line.
func (s *sapi) Say(text string, as voice) { s.send(said{text, as}) }

// Hush implements speaker.
func (s *sapi) Hush() {
	if s.say != nil {
		s.send(said{voice: voice{now: true}})
	}
}

func (s *sapi) send(m said) {
	if s.say == nil {
		s.say = make(chan said, 16)
		go speakLoop(s.say)
	}
	select {
	case s.say <- m:
	default:
	}
}

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	ole32            = syscall.NewLazyDLL("ole32.dll")
	coInitializeEx   = ole32.NewProc("CoInitializeEx")
	coCreateInstance = ole32.NewProc("CoCreateInstance")

	clsidSpVoice = guid{0x96749377, 0x3391, 0x11D2, [8]byte{0x9E, 0xE3, 0x00, 0xC0, 0x4F, 0x79, 0x73, 0x96}}
	iidISpVoice  = guid{0x6C44DF74, 0x72B9, 0x4992, [8]byte{0xA1, 0xEC, 0xEF, 0x99, 0x6E, 0x04, 0x22, 0xD4}}
)

// Methods of ISpVoice by their place in its table (sapi.h), and the flags
// of Speak.
const (
	vtblSpeak   = 20
	vtblSetRate = 28

	spfAsync  = 1
	spfPurge  = 2  // stop what is being said
	spfNotXML = 16 // a "<" is a "<"
)

// ispVoice is a pointer to the object: its first word is the method table.
type ispVoice struct {
	vtbl *[64]uintptr
}

func (v *ispVoice) call(method int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(v.vtbl[method], append([]uintptr{uintptr(unsafe.Pointer(v))}, args...)...)
	if int32(hr) < 0 {
		return fmt.Errorf("sapi: method %d: %#x", method, uint32(hr))
	}
	return nil
}

func speakLoop(in <-chan said) {
	runtime.LockOSThread() // for good: the thread ends with the goroutine
	coInitializeEx.Call(0, 0)
	var v *ispVoice
	const clsctxAll = 23
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidSpVoice)), 0, clsctxAll, uintptr(unsafe.Pointer(&iidISpVoice)), uintptr(unsafe.Pointer(&v)))
	if int32(hr) < 0 || v == nil {
		slog.Error("instructor: no voice on this computer", "hresult", fmt.Sprintf("%#x", uint32(hr)))
		for range in { // keep taking the lines
		}
		return
	}
	warned := false
	for m := range in {
		flags := uintptr(spfAsync | spfNotXML)
		if m.now {
			flags |= spfPurge
		}
		rate := 0
		if m.atc {
			rate = 2
		}
		v.call(vtblSetRate, uintptr(rate))
		t, err := syscall.UTF16PtrFromString(m.text)
		if err != nil {
			continue
		}
		err = v.call(vtblSpeak, uintptr(unsafe.Pointer(t)), flags, 0)
		runtime.KeepAlive(t)
		if err != nil && !warned {
			warned = true
			slog.Error("instructor: the voice failed", "error", err)
		}
	}
}
