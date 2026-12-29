//go:build windows

package display

import (
	"encoding/binary"
	"fmt"
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// Window is a desktop window showing a panel, drawn with plain Win32 calls
// through package syscall: no cgo and no extra module. The mouse acts as
// touch. F11 toggles full screen on the window's monitor (for a monitor
// behind a hardware bezel); Esc leaves it.
//
// Each window has its own OS thread with a message loop, so a busy window
// never holds up another. Show may be called from any goroutine.
type Window struct {
	hwnd    uintptr
	opts    WindowOptions
	touches chan Touch
	keys    chan string
	done    chan struct{}

	mu    sync.Mutex
	w, h  int    // client area
	pix   []byte // last frame, BGRA, top-down
	pw    int    // pix size
	ph    int
	user  bool // the user closed it
	gone  bool // destroyed
	items []MenuItem
	sys   uintptr // the window's system menu
	popup uintptr // the right-click menu

	// window thread only
	down   bool
	full   bool
	onTop  bool    // kept above other programs' windows
	style  uintptr // style before full screen
	normal rect    // outer rectangle before full screen
	wheel  int     // wheel delta not yet a whole notch (touchpads)
}

// Menu commands: multiples of 16 below 0xF000, as WM_SYSCOMMAND keeps the
// low four bits for itself.
const cmdFull = 0x1000

func cmdOf(id int) uintptr { return cmdFull + uintptr(id)*16 }

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	pAppendMenuW                   = user32.NewProc("AppendMenuW")
	pCheckMenuItem                 = user32.NewProc("CheckMenuItem")
	pClientToScreen                = user32.NewProc("ClientToScreen")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pGetSystemMenu                 = user32.NewProc("GetSystemMenu")
	pScreenToClient                = user32.NewProc("ScreenToClient")
	pSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pAttachThreadInput             = user32.NewProc("AttachThreadInput")
	pBringWindowToTop              = user32.NewProc("BringWindowToTop")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	pIsIconic                      = user32.NewProc("IsIconic")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pGetCurrentThreadId            = kernel32.NewProc("GetCurrentThreadId")
	pBeginPaint                    = user32.NewProc("BeginPaint")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pEndPaint                      = user32.NewProc("EndPaint")
	pFillRect                      = user32.NewProc("FillRect")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	pGetWindowLongW                = user32.NewProc("GetWindowLongW")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pInvalidateRect                = user32.NewProc("InvalidateRect")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pLoadIconW                     = user32.NewProc("LoadIconW")
	pMonitorFromRect               = user32.NewProc("MonitorFromRect")
	pMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pReleaseCapture                = user32.NewProc("ReleaseCapture")
	pSetCapture                    = user32.NewProc("SetCapture")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	pSetWindowLongW                = user32.NewProc("SetWindowLongW")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pGetStockObject                = gdi32.NewProc("GetStockObject")
	pStretchDIBits                 = gdi32.NewProc("StretchDIBits")
	pGetModuleHandleW              = kernel32.NewProc("GetModuleHandleW")
	pRtlMoveMemory                 = kernel32.NewProc("RtlMoveMemory")
)

const (
	wmDestroy        = 0x0002
	wmSize           = 0x0005
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmKeyDown        = 0x0100
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmCaptureChanged = 0x0215
	wmExitSizeMove   = 0x0232
	wmDPIChanged     = 0x02E0
	wmAppClose       = 0x8000 + 1 // WM_APP+1: Close from another goroutine
	wmAppRaise       = 0x8000 + 2 // WM_APP+2: Raise from another goroutine
	wmAppSize        = 0x8000 + 3 // WM_APP+3: SetClientSize from another goroutine
	wmAppOnTop       = 0x8000 + 4 // WM_APP+4: SetOnTop from another goroutine
	wmSysCommand     = 0x0112
	wmRButtonUp      = 0x0205
	wmMouseWheel     = 0x020A
	wheelDelta       = 120
	mkShift          = 0x0004

	mfString      = 0x0000
	mfChecked     = 0x0008
	mfSeparator   = 0x0800
	tpmRightBtn   = 0x0002
	tpmReturnCmd  = 0x0100
	spiGetWorkArg = 0x0030

	wsOverlappedWindow = 0x00CF0000
	wsResizable        = 0x00050000 // WS_THICKFRAME, WS_MAXIMIZEBOX: in wsOverlappedWindow
	cwUseDefault       = -0x80000000
	csVRedraw          = 0x0001
	csHRedraw          = 0x0002
	swShowNormal       = 1
	sizeMinimized      = 1
	vkEscape           = 0x1B
	vkF11              = 0x7A

	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpShowWindow    = 0x0040
	swRestore        = 9
	swpNoZOrder      = 0x0004
	swpNoActivate    = 0x0010
	swpFrameChanged  = 0x0020
	swpNoOwnerZOrder = 0x0200

	monitorDefaultToNull    = 0
	monitorDefaultToNearest = 2

	blackBrush     = 4
	idcArrow       = 32512
	idiApplication = 32512
	dibRGBColors   = 0
	srcCopy        = 0x00CC0020
)

// gwlStyle is GWL_STYLE (-16) as the uintptr the call takes.
var gwlStyle = ^uintptr(15)

// HWND_TOPMOST (-1) and HWND_NOTOPMOST (-2) as the uintptr the call takes.
var hwndTopmost, hwndNoTopmost = ^uintptr(0), ^uintptr(1)

// dpiPerMonitorV2 is DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4): the
// window gets real pixels on every monitor, so text stays sharp instead
// of being stretched by Windows.
var dpiPerMonitorV2 = ^uintptr(3)

type rect struct{ left, top, right, bottom int32 }

type point struct{ x, y int32 }

type msg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type paintStruct struct {
	hdc        uintptr
	erase      int32
	rcPaint    rect
	restore    int32
	incUpdate  int32
	rgbReserve [32]byte
}

type monitorInfo struct {
	size    uint32
	monitor rect
	work    rect
	flags   uint32
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

var (
	setupOnce sync.Once
	setupErr  error
	className *uint16
	instance  uintptr

	windowsMu sync.Mutex
	windows   = map[uintptr]*Window{} // by window handle, for wndProc
)

// WindowsAvailable reports whether this host can open desktop windows.
func WindowsAvailable() bool { return pCreateWindowExW.Find() == nil }

// setup makes the process DPI aware and registers the window class, once.
func setup() error {
	setupOnce.Do(func() {
		if err := pCreateWindowExW.Find(); err != nil {
			setupErr = ErrNoWindows
			return
		}
		if pSetProcessDpiAwarenessContext.Find() == nil {
			pSetProcessDpiAwarenessContext.Call(dpiPerMonitorV2)
		} else if pSetProcessDPIAware.Find() == nil {
			pSetProcessDPIAware.Call()
		}
		className, _ = syscall.UTF16PtrFromString("fshubPanel")
		instance, _, _ = pGetModuleHandleW.Call(0)
		cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
		icon, _, _ := pLoadIconW.Call(0, idiApplication)
		brush, _, _ := pGetStockObject.Call(blackBrush)
		wc := wndClassEx{
			style:      csHRedraw | csVRedraw,
			wndProc:    syscall.NewCallback(wndProc),
			instance:   instance,
			icon:       icon,
			cursor:     cursor,
			background: brush,
			className:  className,
			iconSm:     icon,
		}
		wc.size = uint32(unsafe.Sizeof(wc))
		if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			setupErr = fmt.Errorf("display: register window class: %w", err)
		}
	})
	return setupErr
}

// OpenWindow opens a window and returns once it is on the screen.
func OpenWindow(o WindowOptions) (*Window, error) {
	if err := setup(); err != nil {
		return nil, err
	}
	win := &Window{opts: o, touches: make(chan Touch, 64), keys: make(chan string, 16), done: make(chan struct{}),
		items: append([]MenuItem(nil), o.Items...)}
	ready := make(chan error, 1)
	go win.loop(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return win, nil
}

// loop creates the window and runs its message loop on one locked OS
// thread, as Win32 requires: a window's messages arrive on the thread
// that created it.
func (win *Window) loop(ready chan<- error) {
	runtime.LockOSThread()
	defer close(win.done)
	o := win.opts
	cw, ch := o.W, o.H
	if cw <= 0 || ch <= 0 {
		cw, ch = 800, 600
	}
	dpi := systemDPI()
	cw, ch = cw*dpi/96, ch*dpi/96
	// a large panel (a GDU 1210 with its bezel) starts within the desktop
	var wa rect
	if ok, _, _ := pSystemParametersInfoW.Call(spiGetWorkArg, 0, uintptr(unsafe.Pointer(&wa)), 0); ok != 0 {
		mw, mh := int(wa.right-wa.left)*9/10, int(wa.bottom-wa.top)*9/10
		if cw > mw || ch > mh {
			k := min(float64(mw)/float64(cw), float64(mh)/float64(ch))
			cw, ch = int(float64(cw)*k), int(float64(ch)*k)
		}
	}
	r := rect{0, 0, int32(cw), int32(ch)}
	style := uintptr(wsOverlappedWindow)
	if o.Fixed {
		style &^= wsResizable
	}
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	x, y, w, h := int32(cwUseDefault), int32(cwUseDefault), r.right-r.left, r.bottom-r.top
	if at := o.At; at.W > 0 && at.H > 0 && onMonitor(at) {
		x, y = int32(at.X), int32(at.Y)
		if !o.Fixed {
			w, h = int32(at.W), int32(at.H)
		}
	}
	title, _ := syscall.UTF16PtrFromString(o.Title)
	hwnd, _, err := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		style, uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, instance, 0)
	if hwnd == 0 {
		ready <- fmt.Errorf("display: create window: %w", err)
		return
	}
	win.hwnd = hwnd
	var cr rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	win.w, win.h = int(cr.right-cr.left), int(cr.bottom-cr.top)
	win.menus()
	windowsMu.Lock()
	windows[hwnd] = win
	windowsMu.Unlock()
	defer func() {
		windowsMu.Lock()
		delete(windows, hwnd)
		windowsMu.Unlock()
		pDestroyMenu.Call(win.popup) // the system menu goes with the window
	}()
	// Windows applies the start-up window style of the process (the
	// installer's Startup shortcut starts fshub minimised) to the first
	// ShowWindow call of the process, whatever it asks for. The second call
	// is honoured, so a panel window always comes up shown.
	pShowWindow.Call(hwnd, swShowNormal)
	pShowWindow.Call(hwnd, swShowNormal)
	if o.At.Full {
		win.toggleFull()
	}
	if o.OnTop {
		win.setOnTop(true)
	}
	ready <- nil

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 { // WM_QUIT, or an error
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// wndProc is the one window procedure for every fshub window.
func wndProc(hwnd, message, wp, lp uintptr) uintptr {
	windowsMu.Lock()
	win := windows[hwnd]
	windowsMu.Unlock()
	if win == nil { // messages sent while CreateWindowEx runs
		r, _, _ := pDefWindowProcW.Call(hwnd, message, wp, lp)
		return r
	}
	switch message {
	case wmPaint:
		win.paint()
		return 0
	case wmEraseBkgnd:
		return 1 // paint covers the whole client area; erasing only flickers
	case wmSize:
		if wp != sizeMinimized { // keep the last size while minimised
			win.mu.Lock()
			win.w, win.h = int(lp&0xffff), int(lp>>16&0xffff)
			win.mu.Unlock()
		}
		return 0
	case wmLButtonDown:
		pSetCapture.Call(hwnd) // keep getting the drag outside the window
		win.down = true
		win.touch(lp, true)
		return 0
	case wmMouseMove:
		if win.down {
			win.touch(lp, true)
		}
		return 0
	case wmLButtonUp:
		if win.down {
			win.down = false
			pReleaseCapture.Call()
			win.touch(lp, false)
		}
		return 0
	case wmCaptureChanged:
		if win.down { // capture taken away (alt-tab): lift the finger
			win.down = false
			win.send(Touch{Down: false})
		}
		return 0
	case wmKeyDown:
		if wp == vkF11 || (wp == vkEscape && win.full) {
			win.toggleFull()
			win.placed()
			return 0
		}
		if name := vkName(wp); name != "" {
			select {
			case win.keys <- name:
			default:
			}
			return 0
		}
	case wmMouseWheel:
		win.wheel += int(int16(wp >> 16 & 0xffff))
		n := win.wheel / wheelDelta
		win.wheel -= n * wheelDelta
		if n != 0 {
			p := point{int32(int16(lp & 0xffff)), int32(int16(lp >> 16 & 0xffff))} // screen
			pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&p)))
			win.send(Touch{X: int(p.x), Y: int(p.y), Wheel: n, Shift: wp&mkShift != 0})
		}
		return 0
	case wmRButtonUp:
		p := point{int32(int16(lp & 0xffff)), int32(int16(lp >> 16 & 0xffff))}
		pClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&p)))
		cmd, _, _ := pTrackPopupMenu.Call(win.popup, tpmReturnCmd|tpmRightBtn, uintptr(p.x), uintptr(p.y), 0, hwnd, 0)
		win.command(cmd)
		return 0
	case wmSysCommand:
		if win.command(wp &^ 0xf) {
			return 0
		}
	case wmAppSize:
		win.setClientSize(int(wp), int(lp))
		return 0
	case wmAppOnTop:
		win.setOnTop(wp != 0)
		return 0
	case wmExitSizeMove:
		win.placed()
		return 0
	case wmDPIChanged:
		// moved to a monitor with other scaling: take the size Windows
		// suggests, so the panel keeps its size on the desk
		var r rect
		pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&r)), lp, unsafe.Sizeof(r))
		pSetWindowPos.Call(hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), swpNoZOrder|swpNoActivate)
		return 0
	case wmClose:
		win.mu.Lock()
		win.user = true
		win.mu.Unlock()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmAppClose:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmAppRaise:
		win.raise()
		return 0
	case wmDestroy:
		win.mu.Lock()
		win.gone = true
		win.mu.Unlock()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wp, lp)
	return r
}

// touch sends a mouse position (signed: a captured drag can leave the
// window) as a touch.
func (win *Window) touch(lp uintptr, down bool) {
	win.send(Touch{X: int(int16(lp & 0xffff)), Y: int(int16(lp >> 16 & 0xffff)), Down: down})
}

func (win *Window) send(t Touch) {
	select {
	case win.touches <- t:
	default: // Run is behind; drop rather than block the window
	}
}

func (win *Window) paint() {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(win.hwnd, uintptr(unsafe.Pointer(&ps)))
	win.mu.Lock()
	if len(win.pix) == 0 {
		brush, _, _ := pGetStockObject.Call(blackBrush)
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&ps.rcPaint)), brush)
	} else {
		bi := bitmapInfoHeader{width: int32(win.pw), height: -int32(win.ph), planes: 1, bitCount: 32}
		bi.size = uint32(unsafe.Sizeof(bi))
		// the frame normally matches the client area; while the user
		// drags the border it is stretched until the next frame
		pStretchDIBits.Call(hdc, 0, 0, uintptr(win.w), uintptr(win.h), 0, 0, uintptr(win.pw), uintptr(win.ph),
			uintptr(unsafe.Pointer(&win.pix[0])), uintptr(unsafe.Pointer(&bi)), dibRGBColors, srcCopy)
	}
	win.mu.Unlock()
	pEndPaint.Call(win.hwnd, uintptr(unsafe.Pointer(&ps)))
}

// toggleFull switches between a normal window and a borderless window
// covering its monitor. Window thread only.
func (win *Window) toggleFull() {
	defer func() { win.tick(cmdFull, win.full) }()
	getLong, setLong := windowLongProcs()
	if win.full {
		win.full = false
		setLong.Call(win.hwnd, gwlStyle, win.style)
		r := win.normal
		pSetWindowPos.Call(win.hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top),
			swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
		return
	}
	mon, _, _ := pMonitorFromWindow.Call(win.hwnd, monitorDefaultToNearest)
	mi := monitorInfo{}
	mi.size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	style, _, _ := getLong.Call(win.hwnd, gwlStyle)
	pGetWindowRect.Call(win.hwnd, uintptr(unsafe.Pointer(&win.normal)))
	win.style, win.full = style, true
	setLong.Call(win.hwnd, gwlStyle, style&^wsOverlappedWindow)
	m := mi.monitor
	pSetWindowPos.Call(win.hwnd, 0, uintptr(m.left), uintptr(m.top), uintptr(m.right-m.left), uintptr(m.bottom-m.top),
		swpNoOwnerZOrder|swpFrameChanged)
}

// raise brings the window to the front and gives it the keyboard.
// Windows lets only the foreground program take the foreground, and fshub
// is in the background (the click was in the browser). Attaching to the
// foreground window's input for the call is the accepted way round it;
// if Windows still refuses, the topmost toggle at least puts the window on
// top of the others. Window thread only.
func (win *Window) raise() {
	if iconic, _, _ := pIsIconic.Call(win.hwnd); iconic != 0 {
		pShowWindow.Call(win.hwnd, swRestore)
	}
	fg, _, _ := pGetForegroundWindow.Call()
	me, _, _ := pGetCurrentThreadId.Call()
	var other uintptr
	if fg != 0 && fg != win.hwnd {
		other, _, _ = pGetWindowThreadProcessId.Call(fg, 0)
	}
	if other != 0 && other != me {
		pAttachThreadInput.Call(me, other, 1)
		defer pAttachThreadInput.Call(me, other, 0)
	}
	const flags = swpNoMove | swpNoSize | swpShowWindow
	pSetWindowPos.Call(win.hwnd, hwndTopmost, 0, 0, 0, 0, flags)
	if !win.onTop {
		pSetWindowPos.Call(win.hwnd, hwndNoTopmost, 0, 0, 0, 0, flags)
	}
	pBringWindowToTop.Call(win.hwnd)
	pSetForegroundWindow.Call(win.hwnd)
}

// Raise brings the window to the front, restoring it if minimised.
func (win *Window) Raise() {
	win.mu.Lock()
	defer win.mu.Unlock()
	if !win.gone {
		pPostMessageW.Call(win.hwnd, wmAppRaise, 0, 0)
	}
}

// SetOnTop keeps the window above the other programs' windows, or lets
// them cover it again. It does not take the keyboard from the program in
// use.
func (win *Window) SetOnTop(on bool) {
	win.mu.Lock()
	defer win.mu.Unlock()
	if !win.gone {
		var wp uintptr
		if on {
			wp = 1
		}
		pPostMessageW.Call(win.hwnd, wmAppOnTop, wp, 0)
	}
}

// setOnTop does SetOnTop. Window thread only.
func (win *Window) setOnTop(on bool) {
	win.onTop = on
	after := hwndNoTopmost
	if on {
		after = hwndTopmost
	}
	pSetWindowPos.Call(win.hwnd, after, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

// placed reports the window's placement to OnPlace. Window thread only.
func (win *Window) placed() {
	if win.opts.OnPlace == nil {
		return
	}
	r := win.normal
	if !win.full {
		pGetWindowRect.Call(win.hwnd, uintptr(unsafe.Pointer(&r)))
	}
	p := Placement{X: int(r.left), Y: int(r.top), W: int(r.right - r.left), H: int(r.bottom - r.top), Full: win.full}
	go win.opts.OnPlace(p)
}

// menus adds the ticks to the window's system menu and builds the same
// menu for a right-click. Window thread only, before the window is shown.
func (win *Window) menus() {
	win.sys, _, _ = pGetSystemMenu.Call(win.hwnd, 0)
	win.popup, _, _ = pCreatePopupMenu.Call()
	add := func(m, cmd uintptr, text string, on bool) {
		t, _ := syscall.UTF16PtrFromString(text)
		flags := uintptr(mfString)
		if on {
			flags |= mfChecked
		}
		pAppendMenuW.Call(m, flags, cmd, uintptr(unsafe.Pointer(t)))
	}
	if win.sys != 0 {
		pAppendMenuW.Call(win.sys, mfSeparator, 0, 0)
	}
	for _, m := range []uintptr{win.sys, win.popup} {
		if m == 0 {
			continue
		}
		add(m, cmdFull, "Full screen\tF11", false)
		for _, it := range win.items {
			add(m, cmdOf(it.ID), it.Text, it.Checked)
		}
	}
}

// command runs a menu command and reports whether it was one of ours.
// Window thread only.
func (win *Window) command(cmd uintptr) bool {
	if cmd == cmdFull {
		win.toggleFull()
		win.placed()
		return true
	}
	win.mu.Lock()
	for i, it := range win.items {
		if cmdOf(it.ID) == cmd {
			on := !it.Checked
			win.items[i].Checked = on
			win.mu.Unlock()
			win.tick(cmd, on)
			if f := win.opts.OnItem; f != nil {
				go f(it.ID, on)
			}
			return true
		}
	}
	win.mu.Unlock()
	return false
}

// tick sets a command's tick in both menus.
func (win *Window) tick(cmd uintptr, on bool) {
	flags := uintptr(0) // MF_BYCOMMAND | MF_UNCHECKED
	if on {
		flags = mfChecked
	}
	for _, m := range []uintptr{win.sys, win.popup} {
		if m != 0 {
			pCheckMenuItem.Call(m, cmd, flags)
		}
	}
}

// Check sets a menu tick from outside (the setting changed elsewhere).
func (win *Window) Check(id int, on bool) {
	win.mu.Lock()
	found := false
	for i := range win.items {
		if win.items[i].ID == id {
			win.items[i].Checked, found = on, true
		}
	}
	win.mu.Unlock()
	if found {
		win.tick(cmdOf(id), on)
	}
}

// SetClientSize resizes the window so its client area is w x h pixels,
// keeping its top-left corner. A full screen window keeps its size.
func (win *Window) SetClientSize(w, h int) {
	win.mu.Lock()
	defer win.mu.Unlock()
	if !win.gone && w > 0 && h > 0 {
		pPostMessageW.Call(win.hwnd, wmAppSize, uintptr(w), uintptr(h))
	}
}

func (win *Window) setClientSize(w, h int) {
	if win.full {
		return
	}
	getLong, _ := windowLongProcs()
	style, _, _ := getLong.Call(win.hwnd, gwlStyle)
	r := rect{0, 0, int32(w), int32(h)}
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	pSetWindowPos.Call(win.hwnd, 0, 0, 0, uintptr(r.right-r.left), uintptr(r.bottom-r.top), swpNoMove|swpNoZOrder|swpNoActivate)
	win.placed()
}

// Keys implements Keyboard.
func (win *Window) Keys() <-chan string { return win.keys }

// vkName is the Keyboard name of a virtual-key code, "" for keys not
// passed on.
func vkName(vk uintptr) string {
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9':
		return string(rune(vk))
	}
	switch vk {
	case 0x25:
		return "Left"
	case 0x26:
		return "Up"
	case 0x27:
		return "Right"
	case 0x28:
		return "Down"
	case 0x0D:
		return "Enter"
	case 0x08:
		return "Backspace"
	case vkEscape:
		return "Escape"
	case 0x21:
		return "PageUp"
	case 0x22:
		return "PageDown"
	case 0xBB, 0x6B: // = / + key, keypad +
		return "Plus"
	case 0xBD, 0x6D: // - key, keypad -
		return "Minus"
	}
	return ""
}

// windowLongProcs: the Ptr calls exist only in 64-bit user32.
func windowLongProcs() (get, set *syscall.LazyProc) {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		return pGetWindowLongPtrW, pSetWindowLongPtrW
	}
	return pGetWindowLongW, pSetWindowLongW
}

// onMonitor reports whether p is on a monitor that is connected now, so a
// window saved on an unplugged second monitor is not opened off screen.
func onMonitor(p Placement) bool {
	r := rect{int32(p.X), int32(p.Y), int32(p.X + p.W), int32(p.Y + p.H)}
	mon, _, _ := pMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultToNull)
	return mon != 0
}

// systemDPI is the desktop's scaling in dots per inch (96 = 100%).
func systemDPI() int {
	if pGetDpiForSystem.Find() != nil {
		return 96
	}
	d, _, _ := pGetDpiForSystem.Call()
	if d == 0 {
		return 96
	}
	return int(d)
}

// DPI implements DPIer: the scaling of the monitor the window is on.
func (win *Window) DPI() int {
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(win.hwnd); d != 0 {
			return int(d)
		}
	}
	return systemDPI()
}

// Size implements Device: the client area in pixels.
func (win *Window) Size() (int, int) {
	win.mu.Lock()
	defer win.mu.Unlock()
	return win.w, win.h
}

// Show implements Device. On a window already closed it does nothing:
// Run ends through Closed, so a frame drawn just as the user closed the
// window is not an error.
func (win *Window) Show(img *image.RGBA) error {
	b := img.Rect
	w, h := b.Dx(), b.Dy()
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.gone {
		return nil
	}
	n := w * h * 4
	if cap(win.pix) < n {
		win.pix = make([]byte, n)
	}
	win.pix = win.pix[:n]
	for y := 0; y < h; y++ {
		src := img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):][:4*w]
		dst := win.pix[y*w*4:][:4*w]
		// RGBA to BGRA, a pixel at a time
		for x := 0; x < 4*w; x += 4 {
			v := binary.LittleEndian.Uint32(src[x:])
			binary.LittleEndian.PutUint32(dst[x:], v&0x0000ff00|v>>16&0xff|(v&0xff)<<16|0xff000000)
		}
	}
	win.pw, win.ph = w, h
	pInvalidateRect.Call(win.hwnd, 0, 0)
	return nil
}

// Touches implements Device: the left mouse button as a finger.
func (win *Window) Touches() <-chan Touch { return win.touches }

// Close implements Device. It closes the window without counting as the
// user closing it, and waits for its thread to end.
func (win *Window) Close() error {
	win.mu.Lock()
	gone := win.gone
	win.mu.Unlock()
	if !gone {
		pPostMessageW.Call(win.hwnd, wmAppClose, 0, 0)
	}
	<-win.done
	return nil
}

// Closed implements Closer: closed when the window is gone.
func (win *Window) Closed() <-chan struct{} { return win.done }

// UserClosed reports whether the user closed the window (its close
// button or Alt+F4), as opposed to Close.
func (win *Window) UserClosed() bool {
	win.mu.Lock()
	defer win.mu.Unlock()
	return win.user
}
