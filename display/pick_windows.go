//go:build windows

package display

import (
	"fmt"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	pGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	pCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
	pCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	pCoUninitialize       = ole32.NewProc("CoUninitialize")
)

const (
	ofnHideReadOnly  = 0x00000004
	ofnNoChangeDir   = 0x00000008
	ofnPathMustExist = 0x00000800
	ofnFileMustExist = 0x00001000
	ofnExplorer      = 0x00080000

	coinitApartment = 0x2
)

// openFileName is OPENFILENAMEW.
type openFileName struct {
	size          uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

// CanPickFile reports whether PickFile works on this host.
func CanPickFile() bool { return pGetOpenFileNameW.Find() == nil }

// PickFile asks the user for a file that is there, and waits for the answer:
// "" when they cancel. kind and pattern are the files offered first ("CSV
// files", "*.csv"). owner is the window the question is about, which takes no
// clicks meanwhile, or nil.
func PickFile(owner *Window, title, kind, pattern string) (string, error) {
	if err := setup(); err != nil { // sharp on a scaled desktop
		return "", err
	}
	// the dialog has a message loop, and shell extensions use COM: both belong
	// to one thread
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInitializeEx.Call(0, coinitApartment); int32(r) >= 0 {
		defer pCoUninitialize.Call()
	}
	t, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	filter := pickFilter(kind, pattern)
	var path [4096]uint16
	o := openFileName{filter: &filter[0], filterIndex: 1, file: &path[0], maxFile: uint32(len(path)), title: t,
		flags: ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnHideReadOnly | ofnNoChangeDir}
	o.size = uint32(unsafe.Sizeof(o))
	if owner != nil {
		o.owner = owner.hwnd
	}
	ok, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(filter)
	if ok == 0 {
		if code, _, _ := pCommDlgExtendedError.Call(); code != 0 {
			return "", fmt.Errorf("display: the file dialog failed (code %#x)", code)
		}
		return "", nil
	}
	return syscall.UTF16ToString(path[:]), nil
}

// pickFilter is the filter list of the dialog: pairs of a name and a pattern,
// each ended by a zero, and a zero at the end.
func pickFilter(kind, pattern string) []uint16 {
	return utf16.Encode([]rune(kind + " (" + pattern + ")\x00" + pattern + "\x00All files (*.*)\x00*.*\x00\x00"))
}
