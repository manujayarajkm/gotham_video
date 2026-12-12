//go:build windows

package window

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsClipSiblings = 0x04000000

	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000

	csHRedraw = 0x0002
	csVRedraw = 0x0001

	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	swHide        = 0

	idcArrow   = 32512
	blackBrush = 4
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	procShowWindow       = user32.NewProc("ShowWindow")
	procGetClientRect    = user32.NewProc("GetClientRect")
	procClientToScreen   = user32.NewProc("ClientToScreen")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
	procIsIconic         = user32.NewProc("IsIconic")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procLoadCursorW      = user32.NewProc("LoadCursorW")

	procGetStockObject   = gdi32.NewProc("GetStockObject")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     windows.Handle
	hIcon         windows.Handle
	hCursor       windows.Handle
	hbrBackground windows.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       windows.Handle
}

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type point struct {
	X int32
	Y int32
}

var (
	registerOnce sync.Once
	registerErr  error
	classNamePtr *uint16
)

func defWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func registerSurfaceClass() error {
	registerOnce.Do(func() {
		classNamePtr, registerErr = windows.UTF16PtrFromString("NoxVideoSurface")
		if registerErr != nil {
			return
		}

		hInst, _, _ := procGetModuleHandleW.Call(0)
		hCursor, _, _ := procLoadCursorW.Call(0, uintptr(idcArrow))
		hBrush, _, _ := procGetStockObject.Call(uintptr(blackBrush))

		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			style:         csHRedraw | csVRedraw,
			lpfnWndProc:   syscall.NewCallback(defWndProc),
			hInstance:     windows.Handle(hInst),
			hCursor:       windows.Handle(hCursor),
			hbrBackground: windows.Handle(hBrush),
			lpszClassName: classNamePtr,
		}

		atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			registerErr = fmt.Errorf("RegisterClassExW failed: %w", err)
		}
	})
	return registerErr
}

// VideoSurface owns a borderless Win32 owned popup HWND positioned directly behind
// the transparent WebView2 main window so libmpv hardware-accelerated video renders
// cleanly beneath the glass HUD without WS_EX_NOREDIRECTIONBITMAP clipping.
type VideoSurface struct {
	mu     sync.Mutex
	owner  uintptr
	hwnd   uintptr
}

// NewVideoSurface creates a borderless owned popup HWND (WS_POPUP | WS_VISIBLE | WS_CLIPSIBLINGS,
// WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE) aligned to the owner's client area and placed
// immediately behind the owner window in Z-order.
func NewVideoSurface(ownerHWND uintptr) (*VideoSurface, error) {
	if ownerHWND == 0 {
		return nil, fmt.Errorf("owner HWND is zero")
	}
	if err := registerSurfaceClass(); err != nil {
		return nil, err
	}

	var rc rect
	procGetClientRect.Call(ownerHWND, uintptr(unsafe.Pointer(&rc)))
	width := rc.Right - rc.Left
	height := rc.Bottom - rc.Top

	var pt point
	procClientToScreen.Call(ownerHWND, uintptr(unsafe.Pointer(&pt)))

	hInst, _, _ := procGetModuleHandleW.Call(0)
	// Unowned popup (hWndParent = 0) so Windows never forces videoHwnd above ownerHWND in Z-order.
	// WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE keeps it off taskbar/Alt+Tab and never steals focus.
	hwnd, _, err := procCreateWindowExW.Call(
		uintptr(wsExToolWindow|wsExNoActivate),
		uintptr(unsafe.Pointer(classNamePtr)),
		0,
		uintptr(wsPopup|wsVisible|wsClipSiblings),
		uintptr(pt.X),
		uintptr(pt.Y),
		uintptr(width),
		uintptr(height),
		0,
		0,
		hInst,
		0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW failed: %w", err)
	}

	// Place immediately behind the transparent WebView2 owner window.
	procSetWindowPos.Call(
		hwnd,
		ownerHWND,
		uintptr(pt.X),
		uintptr(pt.Y),
		uintptr(width),
		uintptr(height),
		uintptr(swpNoActivate|swpShowWindow),
	)

	return &VideoSurface{
		owner: ownerHWND,
		hwnd:  hwnd,
	}, nil
}

// HWND returns the native Win32 window handle for libmpv's --wid option.
func (s *VideoSurface) HWND() uintptr {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hwnd
}

// SyncBounds aligns the video surface to the owner's client rect in screen coordinates
// and keeps it directly behind the owner window in Z-order.
func (s *VideoSurface) SyncBounds() {
	s.mu.Lock()
	hwnd := s.hwnd
	owner := s.owner
	s.mu.Unlock()

	if hwnd == 0 || owner == 0 {
		return
	}

	vis, _, _ := procIsWindowVisible.Call(owner)
	iconic, _, _ := procIsIconic.Call(owner)
	if vis == 0 || iconic != 0 {
		procShowWindow.Call(hwnd, uintptr(swHide))
		return
	}

	var rc rect
	ok, _, _ := procGetClientRect.Call(owner, uintptr(unsafe.Pointer(&rc)))
	if ok == 0 {
		return
	}

	var pt point
	procClientToScreen.Call(owner, uintptr(unsafe.Pointer(&pt)))

	width := rc.Right - rc.Left
	height := rc.Bottom - rc.Top
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}

	procSetWindowPos.Call(
		hwnd,
		owner,
		uintptr(pt.X),
		uintptr(pt.Y),
		uintptr(width),
		uintptr(height),
		uintptr(swpNoActivate|swpShowWindow),
	)
}

// Close destroys the video surface HWND.
func (s *VideoSurface) Close() {
	s.mu.Lock()
	hwnd := s.hwnd
	s.hwnd = 0
	s.mu.Unlock()

	if hwnd != 0 {
		procDestroyWindow.Call(hwnd)
	}
}
