package hid

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	hidDLL   = syscall.NewLazyDLL("hid.dll")
	setupDLL = syscall.NewLazyDLL("setupapi.dll")

	procGetHidGuid       = hidDLL.NewProc("HidD_GetHidGuid")
	procGetSerial        = hidDLL.NewProc("HidD_GetSerialNumberString")
	procGetProduct       = hidDLL.NewProc("HidD_GetProductString")
	procSetFeature       = hidDLL.NewProc("HidD_SetFeature")
	procGetPreparsed     = hidDLL.NewProc("HidD_GetPreparsedData")
	procFreePreparsed    = hidDLL.NewProc("HidD_FreePreparsedData")
	procGetCaps          = hidDLL.NewProc("HidP_GetCaps")
	procGetClassDevs     = setupDLL.NewProc("SetupDiGetClassDevsW")
	procEnumInterfaces   = setupDLL.NewProc("SetupDiEnumDeviceInterfaces")
	procInterfaceDetail  = setupDLL.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procDestroyDevicList = setupDLL.NewProc("SetupDiDestroyDeviceInfoList")
)

const (
	digcfPresent         = 0x02
	digcfDeviceInterface = 0x10
	hidpStatusSuccess    = 0x00110000
	shareAll             = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE
)

type deviceInterfaceData struct {
	size     uint32
	class    syscall.GUID
	flags    uint32
	reserved uintptr
}

// caps is HIDP_CAPS.
type caps struct {
	Usage, UsagePage          uint16
	Input, Output, Feature    uint16 // report lengths, with the report id byte
	reserved                  [17]uint16
	linkNodes                 uint16
	inButtons, inValues, inDI uint16
	rest                      [6]uint16
}

// List returns the paths of the devices with this USB vendor and product
// id. It opens none.
func List(vid, pid uint16) ([]string, error) {
	var guid syscall.GUID
	procGetHidGuid.Call(uintptr(unsafe.Pointer(&guid)))
	set, _, err := procGetClassDevs.Call(uintptr(unsafe.Pointer(&guid)), 0, 0, digcfPresent|digcfDeviceInterface)
	if syscall.Handle(set) == syscall.InvalidHandle {
		return nil, fmt.Errorf("hid: listing devices: %w", err)
	}
	defer procDestroyDevicList.Call(set)
	want := fmt.Sprintf("vid_%04x&pid_%04x", vid, pid)
	var out []string
	for i := uintptr(0); ; i++ {
		var d deviceInterfaceData
		d.size = uint32(unsafe.Sizeof(d))
		if ok, _, _ := procEnumInterfaces.Call(set, 0, uintptr(unsafe.Pointer(&guid)), i, uintptr(unsafe.Pointer(&d))); ok == 0 {
			return out, nil // no more
		}
		// SP_DEVICE_INTERFACE_DETAIL_DATA_W: a uint32 size, then the path
		var buf [1024]uint16
		size := uint32(8)
		if unsafe.Sizeof(uintptr(0)) == 4 {
			size = 6
		}
		*(*uint32)(unsafe.Pointer(&buf[0])) = size
		if ok, _, _ := procInterfaceDetail.Call(set, uintptr(unsafe.Pointer(&d)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), 0, 0); ok == 0 {
			continue
		}
		path := syscall.UTF16ToString(buf[2:])
		if strings.Contains(strings.ToLower(path), want) {
			out = append(out, path)
		}
	}
}

// Describe asks a device what it is.
func Describe(path string) (Info, error) {
	h, err := open(path, 0, 0) // no access asked: names only
	if err != nil {
		return Info{}, fmt.Errorf("hid: open: %w", err)
	}
	defer syscall.CloseHandle(h)
	return Info{Serial: hidString(procGetSerial, h), Product: hidString(procGetProduct, h)}, nil
}

func open(path string, access, flags uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return syscall.CreateFile(p, access, shareAll, nil, syscall.OPEN_EXISTING, flags, 0)
}

func hidString(proc *syscall.LazyProc, h syscall.Handle) string {
	var b [128]uint16
	if ok, _, _ := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*2)); ok&0xFF == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(b[:]))
}

// Device is an open device.
type Device struct {
	f    *os.File // input reports, overlapped so that Close ends a Read
	caps caps

	mu  sync.Mutex
	ctl syscall.Handle // the control calls; 0 when closed
}

// Open opens a device, shared with every other program.
func Open(path string) (*Device, error) {
	h, err := open(path, syscall.GENERIC_READ, syscall.FILE_FLAG_OVERLAPPED)
	if err != nil {
		return nil, fmt.Errorf("hid: open: %w", err)
	}
	d := &Device{f: os.NewFile(uintptr(h), path)}
	// A second handle for the control calls: they must not complete on the
	// first one's completion port, which the Go runtime reads.
	if d.ctl, err = open(path, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0); err != nil {
		d.f.Close()
		return nil, fmt.Errorf("hid: open: %w", err)
	}
	var pp uintptr
	if ok, _, err := procGetPreparsed.Call(uintptr(d.ctl), uintptr(unsafe.Pointer(&pp))); ok&0xFF == 0 {
		d.Close()
		return nil, fmt.Errorf("hid: report layout: %w", err)
	}
	st, _, _ := procGetCaps.Call(pp, uintptr(unsafe.Pointer(&d.caps)))
	procFreePreparsed.Call(pp)
	if uint32(st) != hidpStatusSuccess {
		d.Close()
		return nil, fmt.Errorf("hid: report layout: status %#x", uint32(st))
	}
	return d, nil
}

// Read reads one input report, with the report id as its first byte. It
// waits for the device to send one; Close ends the wait. b must hold a
// whole report.
func (d *Device) Read(b []byte) (int, error) { return d.f.Read(b) }

// SetFeature sends a feature report, the report id first. It is padded to
// the length the device declares.
func (d *Device) SetFeature(report []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctl == 0 {
		return os.ErrClosed
	}
	b := make([]byte, max(1, len(report), int(d.caps.Feature)))
	copy(b, report)
	if ok, _, err := procSetFeature.Call(uintptr(d.ctl), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); ok&0xFF == 0 {
		return fmt.Errorf("hid: feature report: %w", err)
	}
	return nil
}

// Close closes the device and ends a waiting Read.
func (d *Device) Close() error {
	d.mu.Lock()
	if d.ctl != 0 {
		syscall.CloseHandle(d.ctl)
		d.ctl = 0
	}
	d.mu.Unlock()
	return d.f.Close()
}
