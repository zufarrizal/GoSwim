//go:build windows

package ui

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"GoSwim/internal/browser"
	"GoSwim/internal/shields"
	"GoSwim/internal/storage"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	chromeHeightWithBookmarks = 94
	chromeHeightCompact       = 68

	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsClipChildren     = 0x02000000
	wsChild            = 0x40000000
	esAutoHScroll      = 0x0080

	wmDestroy     = 0x0002
	wmSize        = 0x0005
	wmPaint       = 0x000F
	wmEraseBkgnd  = 0x0014
	wmSettingChg  = 0x001A
	wmGetMinMax   = 0x0024
	wmSetFont     = 0x0030
	wmCtlColorEd  = 0x0133
	wmTimer       = 0x0113
	wmKeyDown     = 0x0100
	wmChar        = 0x0102
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmMouseLeave  = 0x02A3
	wmApp         = 0x8000
	wmRunUITask   = wmApp + 1

	vkReturn = 0x0D
	vkEscape = 0x1B
	vkF5     = 0x74

	swShow = 5

	mfString     = 0x00000000
	mfPopup      = 0x00000010
	mfSeparator  = 0x00000800
	mfChecked    = 0x00000008
	mfGrayed     = 0x00000001
	tpmReturnCmd = 0x0100

	emSetSel     = 0x00B1
	emSetMargins = 0x00D3
	ecLeftMargin = 0x0001
	ecRightMarg  = 0x0002
	gwlpWndProc  = ^uintptr(3)

	dtLeft       = 0x00000000
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtEndEllip   = 0x00008000
	dtCenter     = 0x00000001

	srccopy     = 0x00CC0020
	transparent = 1
	cleartype   = 5

	toastTimerID = 1
)

type themePalette struct {
	dark     bool
	base     uint32
	surface  uint32
	elevated uint32
	hover    uint32
	border   uint32
	accent   uint32
	priv     uint32
	text     uint32
	muted    uint32
}

var (
	darkPalette = themePalette{
		dark: true, base: 0x181311, surface: 0x221B18, elevated: 0x302622,
		hover: 0x3C302A, border: 0x463731, accent: 0x2B54FB, priv: 0xED3A7C,
		text: 0xF6F4F3, muted: 0xAFA39C,
	}
	lightPalette = themePalette{
		dark: false, base: 0xF6F4F3, surface: 0xFFFFFF, elevated: 0xEBE7E5,
		hover: 0xDBD5D1, border: 0xE1D5CB, accent: 0x2B54FB, priv: 0xED3A7C,
		text: 0x181311, muted: 0x80726B,
	}
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	procDwmSetWindowAttribute         = dwmapi.NewProc("DwmSetWindowAttribute")

	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procMoveWindow                    = user32.NewProc("MoveWindow")
	procInvalidateRect                = user32.NewProc("InvalidateRect")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procFillRect                      = user32.NewProc("FillRect")
	procFrameRect                     = user32.NewProc("FrameRect")
	procDrawTextW                     = user32.NewProc("DrawTextW")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procGetWindowTextLengthW          = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW                = user32.NewProc("GetWindowTextW")
	procSetWindowTextW                = user32.NewProc("SetWindowTextW")
	procSetFocus                      = user32.NewProc("SetFocus")
	procGetFocus                      = user32.NewProc("GetFocus")
	procGetKeyState                   = user32.NewProc("GetKeyState")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	procDestroyMenu                   = user32.NewProc("DestroyMenu")
	procAppendMenuW                   = user32.NewProc("AppendMenuW")
	procTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	procTrackMouseEvent               = user32.NewProc("TrackMouseEvent")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procCreateIconFromResourceEx      = user32.NewProc("CreateIconFromResourceEx")
	procSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW               = user32.NewProc("CallWindowProcW")

	procCreateSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
	procCreateFontW         = gdi32.NewProc("CreateFontW")
	procSelectObject        = gdi32.NewProc("SelectObject")
	procSetBkMode           = gdi32.NewProc("SetBkMode")
	procSetBkColor          = gdi32.NewProc("SetBkColor")
	procSetTextColor        = gdi32.NewProc("SetTextColor")
	procCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC            = gdi32.NewProc("DeleteDC")
	procCreateCompatibleBmp = gdi32.NewProc("CreateCompatibleBitmap")
	procBitBlt              = gdi32.NewProc("BitBlt")
	procStretchDIBits       = gdi32.NewProc("StretchDIBits")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }
type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}
type paintStruct struct {
	Hdc        uintptr
	FErase     int32
	RcPaint    rect
	FRestore   int32
	FIncUpdate int32
	Rgb        [32]byte
}
type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type hitItem struct {
	r      rect
	action func()
}

type minMaxInfo struct {
	PtReserved     point
	PtMaxSize      point
	PtMaxPosition  point
	PtMinTrackSize point
	PtMaxTrackSize point
}

type trackMouseEvent struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type faviconBitmap struct {
	w      int32
	h      int32
	pixels []byte
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

// AppWindow hosts the native Win32 chrome and Chromium WebView2 manager.
type AppWindow struct {
	hwnd     uintptr
	editHWND uintptr
	origEdit uintptr
	font     uintptr
	boldFont uintptr
	brBase   uintptr
	brSurf   uintptr
	brElev   uintptr
	brHover  uintptr
	brBorder uintptr
	brAccent uintptr
	brPriv   uintptr
	theme    themePalette

	taskMu sync.Mutex
	tasks  []func()

	store   *storage.Store
	filter  *shields.FilterEngine
	manager *browser.Manager

	tabs      []browser.TabInfo
	activeID  string
	hits      []hitItem
	hoverIdx  int
	tracking  bool
	toast     string
	lastURL   string

	favMu      sync.RWMutex
	favicons   map[string]*faviconBitmap
	favPending map[string]bool
}

// Run starts the native Win32 GoSwim browser on the locked OS UI thread.
func Run() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	procSetProcessDpiAwarenessContext.Call(^uintptr(3))

	_ = ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	defer ole.CoUninitialize()

	st, err := storage.NewStore("")
	if err != nil {
		st, _ = storage.NewStore(".")
	}
	fe := shields.NewFilterEngine()
	cfg := st.GetSettings()
	if len(cfg.CustomRules) > 0 {
		fe.LoadCustomRules(cfg.CustomRules)
	}

	w := &AppWindow{
		store:      st,
		filter:     fe,
		hoverIdx:   -1,
		favicons:   make(map[string]*faviconBitmap),
		favPending: make(map[string]bool),
	}

	shields.SyncFilterLists(st.Dir(), fe, cfg.FilterLists, func(count int) {
		w.postUI(func() {
			w.showToast(fmt.Sprintf("Filters: %d rules", count))
		})
	})

	w.manager = browser.NewManager(
		fe,
		st,
		w.postUI,
		func(tabs []browser.TabInfo, activeID string) {
			w.postUI(func() {
				w.tabs = tabs
				w.activeID = activeID
				w.syncAddressBar()
				w.repaintChrome()
			})
		},
		func(title, rawURL string) {
			id := fmt.Sprintf("h-%d", time.Now().UnixNano())
			_ = st.AddHistory(id, title, rawURL)
		},
	)

	if err := w.createMainWindow(); err != nil {
		return err
	}

	if err := w.manager.AttachMainWindow(w.hwnd); err != nil {
		return err
	}
	startURL := ""
	if len(os.Args) > 1 {
		startURL = os.Args[1]
	}
	w.manager.CreateTab(startURL, false)

	stopTicker := make(chan struct{})
	go func() {
		tk := time.NewTicker(30 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-tk.C:
				if w.store.GetSettings().AutoHibernate {
					w.manager.HibernateInactiveTabs(60 * time.Second)
				}
			case <-stopTicker:
				return
			}
		}
	}()

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if m.Message == wmKeyDown && w.handleShortcut(m.WParam) {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	close(stopTicker)
	w.manager.Shutdown()
	w.cleanupGDI()
	return nil
}

//go:embed goswim.ico
var appIconICO []byte

func loadEmbeddedIcon(targetSize int) uintptr {
	if len(appIconICO) < 6 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(appIconICO[4:6]))
	bestIdx := -1
	for i := 0; i < count; i++ {
		off := 6 + i*16
		if off+16 > len(appIconICO) {
			break
		}
		w := int(appIconICO[off])
		if w == 0 {
			w = 256
		}
		if w == targetSize || bestIdx == -1 {
			bestIdx = i
			if w == targetSize {
				break
			}
		}
	}
	if bestIdx == -1 {
		return 0
	}
	entry := 6 + bestIdx*16
	resSize := binary.LittleEndian.Uint32(appIconICO[entry+8 : entry+12])
	resOff := binary.LittleEndian.Uint32(appIconICO[entry+12 : entry+16])
	if int(resOff+resSize) > len(appIconICO) || resSize == 0 {
		return 0
	}
	hIcon, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&appIconICO[resOff])),
		uintptr(resSize),
		1,
		0x00030000,
		uintptr(targetSize),
		uintptr(targetSize),
		0,
	)
	return hIcon
}

func isWindowsDarkMode() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true
	}
	return val == 0
}

func (w *AppWindow) applyTheme() {
	if isWindowsDarkMode() {
		w.theme = darkPalette
	} else {
		w.theme = lightPalette
	}
	for _, obj := range []*uintptr{&w.brBase, &w.brSurf, &w.brElev, &w.brHover, &w.brBorder, &w.brAccent, &w.brPriv} {
		if *obj != 0 {
			procDeleteObject.Call(*obj)
			*obj = 0
		}
	}
	w.brBase, _, _ = procCreateSolidBrush.Call(uintptr(w.theme.base))
	w.brSurf, _, _ = procCreateSolidBrush.Call(uintptr(w.theme.surface))
	w.brElev, _, _ = procCreateSolidBrush.Call(uintptr(w.theme.elevated))
	w.brHover, _, _ = procCreateSolidBrush.Call(uintptr(w.theme.hover))
	w.brBorder, _, _ = procCreateSolidBrush.Call(uintptr(w.theme.border))
	w.brAccent, _, _ = procCreateSolidBrush.Call(uintptr(w.theme.accent))
	w.brPriv, _, _ = procCreateSolidBrush.Call(uintptr(w.theme.priv))

	if w.hwnd != 0 {
		var darkFlag int32
		if w.theme.dark {
			darkFlag = 1
		}
		// DWMWA_USE_IMMERSIVE_DARK_MODE = 20
		procDwmSetWindowAttribute.Call(w.hwnd, 20, uintptr(unsafe.Pointer(&darkFlag)), 4)
		if w.editHWND != 0 {
			procInvalidateRect.Call(w.editHWND, 0, 1)
		}
	}
}

func (w *AppWindow) createMainWindow() error {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := windows.UTF16PtrFromString("GoSwimBrowserWindow")
	winTitle, _ := windows.UTF16PtrFromString("GoSwim")
	cursor, _, _ := procLoadCursorW.Call(0, 32512)
	hIcon := loadEmbeddedIcon(48)
	hIconSm := loadEmbeddedIcon(16)

	w.applyTheme()

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(w.wndProc),
		HInstance:     hInst,
		HIcon:         hIcon,
		HCursor:       cursor,
		HbrBackground: w.brBase,
		LpszClassName: className,
		HIconSm:       hIconSm,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winTitle)),
		wsOverlappedWindow|wsVisible|wsClipChildren,
		100, 80, 1200, 800,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return err
	}
	w.hwnd = hwnd

	w.initFonts()
	w.createAddressBar(hInst)
	w.layoutAddressBar()
	w.applyTheme()

	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)
	return nil
}

func (w *AppWindow) scale() float64 {
	if w.hwnd == 0 {
		return 1.0
	}
	dpi, _, _ := procGetDpiForWindow.Call(w.hwnd)
	if dpi == 0 {
		return 1.0
	}
	return float64(dpi) / 96.0
}

func (w *AppWindow) px(css int32) int32 {
	return int32(float64(css) * w.scale())
}

func (w *AppWindow) initFonts() {
	s := w.scale()
	face, _ := windows.UTF16PtrFromString("Segoe UI")
	h := ^uintptr(int32(14*s) - 1)
	w.font, _, _ = procCreateFontW.Call(h, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, cleartype, 0, uintptr(unsafe.Pointer(face)))
	w.boldFont, _, _ = procCreateFontW.Call(h, 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, cleartype, 0, uintptr(unsafe.Pointer(face)))
}

func (w *AppWindow) createAddressBar(hInst uintptr) {
	editClass, _ := windows.UTF16PtrFromString("EDIT")
	w.editHWND, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(editClass)),
		0,
		wsChild|wsVisible|esAutoHScroll,
		0, 0, 400, 24,
		w.hwnd, 0, hInst, 0,
	)
	procSendMessageW.Call(w.editHWND, wmSetFont, w.font, 1)
	margin := uintptr(w.px(6))
	procSendMessageW.Call(w.editHWND, emSetMargins, ecLeftMargin|ecRightMarg, margin|(margin<<16))

	editProc := syscall.NewCallback(func(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
		if msg == wmKeyDown {
			if wp == vkReturn {
				w.navigateFromEdit()
				return 0
			}
			if wp == vkEscape {
				w.manager.FocusActiveWebView()
				return 0
			}
			if wp == 'A' && isCtrlDown() {
				procSendMessageW.Call(hwnd, emSetSel, 0, ^uintptr(0))
				return 0
			}
		}
		if msg == wmChar && (wp == vkReturn || wp == vkEscape) {
			return 0
		}
		ret, _, _ := procCallWindowProcW.Call(w.origEdit, hwnd, uintptr(msg), wp, lp)
		return ret
	})
	w.origEdit, _, _ = procSetWindowLongPtrW.Call(w.editHWND, gwlpWndProc, editProc)
}

func (w *AppWindow) chromeHeightCSS() int32 {
	if w.store != nil && !w.store.GetSettings().ShowBookmarksBar {
		return chromeHeightCompact
	}
	return chromeHeightWithBookmarks
}

func (w *AppWindow) toolbarEditBounds(width int32) (left, right int32) {
	left = w.px(108)
	right = width - w.px(248)
	if right < left+w.px(120) {
		right = left + w.px(120)
	}
	return left, right
}

func (w *AppWindow) layoutAddressBar() {
	if w.editHWND == 0 || w.hwnd == 0 {
		return
	}
	var rc rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	width := rc.Right - rc.Left

	editLeft, editRight := w.toolbarEditBounds(width)
	editW := (editRight - editLeft) - w.px(4)
	if editW < w.px(100) {
		editW = w.px(100)
	}
	procMoveWindow.Call(w.editHWND, uintptr(editLeft+w.px(2)), uintptr(w.px(41)), uintptr(editW), uintptr(w.px(18)), 1)
}

func (w *AppWindow) wndProc(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	switch message {
	case wmRunUITask:
		w.drainTasks()
		return 0
	case wmGetMinMax:
		mmi := (*minMaxInfo)(unsafe.Pointer(lp))
		mmi.PtMinTrackSize.X = w.px(740)
		mmi.PtMinTrackSize.Y = w.px(480)
		return 0
	case wmSize:
		w.layoutAddressBar()
		w.manager.ResizeActive(float64(w.chromeHeightCSS()))
		w.repaintChrome()
		return 0
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		w.paintChrome()
		return 0
	case wmMouseMove:
		if !w.tracking {
			tme := trackMouseEvent{CbSize: uint32(unsafe.Sizeof(trackMouseEvent{})), DwFlags: 2, HwndTrack: hwnd}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			w.tracking = true
		}
		x := int32(int16(lp & 0xFFFF))
		y := int32(int16((lp >> 16) & 0xFFFF))
		nextHover := w.hitIndexAt(x, y)
		if nextHover != w.hoverIdx {
			w.hoverIdx = nextHover
			w.repaintChrome()
		}
		return 0
	case wmMouseLeave:
		w.tracking = false
		if w.hoverIdx != -1 {
			w.hoverIdx = -1
			w.repaintChrome()
		}
		return 0
	case wmLButtonDown:
		x := int32(int16(lp & 0xFFFF))
		y := int32(int16((lp >> 16) & 0xFFFF))
		w.handleClick(x, y)
		return 0
	case wmSettingChg:
		if isWindowsDarkMode() != w.theme.dark {
			w.applyTheme()
			w.repaintChrome()
		}
		return 0
	case wmCtlColorEd:
		procSetTextColor.Call(wp, uintptr(w.theme.text))
		procSetBkColor.Call(wp, uintptr(w.theme.base))
		return w.brBase
	case wmTimer:
		if wp == toastTimerID {
			procKillTimer.Call(w.hwnd, toastTimerID)
			w.toast = ""
			w.repaintChrome()
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wp, lp)
	return ret
}

func (w *AppWindow) postUI(fn func()) {
	w.taskMu.Lock()
	w.tasks = append(w.tasks, fn)
	w.taskMu.Unlock()
	if w.hwnd != 0 {
		procPostMessageW.Call(w.hwnd, wmRunUITask, 0, 0)
	}
}

func (w *AppWindow) drainTasks() {
	for {
		w.taskMu.Lock()
		if len(w.tasks) == 0 {
			w.taskMu.Unlock()
			return
		}
		fn := w.tasks[0]
		w.tasks = w.tasks[1:]
		w.taskMu.Unlock()
		fn()
	}
}

func (w *AppWindow) repaintChrome() {
	if w.hwnd == 0 {
		return
	}
	var rc rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	rc.Bottom = w.px(w.chromeHeightCSS())
	procInvalidateRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)), 0)
}

func (w *AppWindow) paintChrome() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	width := rc.Right - rc.Left
	chromeCSS := w.chromeHeightCSS()
	chromeH := w.px(chromeCSS)

	memDC, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBmp.Call(hdc, uintptr(width), uintptr(chromeH))
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	defer func() {
		procSelectObject.Call(memDC, oldBmp)
		procDeleteObject.Call(bmp)
		procDeleteDC.Call(memDC)
	}()

	procSetBkMode.Call(memDC, transparent)
	procSelectObject.Call(memDC, w.font)

	w.hits = w.hits[:0]

	tabBarH := w.px(32)
	fillRect(memDC, rect{0, 0, width, tabBarH}, w.brBase)

	rightControlsW := w.px(74)
	tabAreaW := width - rightControlsW - w.px(10)
	tabCount := len(w.tabs)
	if tabCount == 0 {
		tabCount = 1
	}
	tabW := tabAreaW / int32(tabCount)
	if tabW > w.px(190) {
		tabW = w.px(190)
	}
	if tabW < w.px(80) {
		tabW = w.px(80)
	}

	x := w.px(6)
	for _, t := range w.tabs {
		tab := t
		tr := rect{x, w.px(3), x + tabW - w.px(2), tabBarH}
		bg := w.brSurf
		if tab.ID == w.activeID {
			bg = w.brElev
		}
		fillRect(memDC, tr, bg)
		if tab.ID == w.activeID {
			accent := w.brAccent
			if tab.Private {
				accent = w.brPriv
			}
			fillRect(memDC, rect{tr.Left, tr.Top, tr.Right, tr.Top + w.px(2)}, accent)
		}

		label := tab.Title
		if tab.Private {
			label = "[P] " + label
		}
		if tab.Hibernated {
			label = "[Zzz] " + label
		}
		textCol := w.theme.muted
		if tab.ID == w.activeID {
			textCol = w.theme.text
		}
		closeW := w.px(20)
		drawText(memDC, label, rect{tr.Left + w.px(8), tr.Top, tr.Right - closeW, tr.Bottom}, textCol, dtLeft|dtVCenter|dtSingleLine|dtEndEllip)

		closeR := rect{tr.Right - closeW, tr.Top, tr.Right, tr.Bottom}
		drawText(memDC, "×", closeR, w.theme.muted, dtCenter|dtVCenter|dtSingleLine)
		w.hits = append(w.hits, hitItem{r: closeR, action: func() { w.manager.CloseTab(tab.ID) }})
		w.hits = append(w.hits, hitItem{r: rect{tr.Left, tr.Top, closeR.Left, tr.Bottom}, action: func() { w.manager.SwitchTab(tab.ID) }})
		x += tabW
	}

	newTabR := rect{width - w.px(72), w.px(4), width - w.px(42), tabBarH - w.px(3)}
	w.drawButton(memDC, newTabR, "+", w.brElev, w.theme.text, func() { w.manager.CreateTab("", false) })

	privR := rect{width - w.px(38), w.px(4), width - w.px(6), tabBarH - w.px(3)}
	w.drawButton(memDC, privR, "P+", w.brPriv, 0xFFFFFF, func() { w.manager.CreateTab("", true) })

	navTop := tabBarH
	navBot := w.px(68)
	fillRect(memDC, rect{0, navTop, width, navBot}, w.brSurf)
	fillRect(memDC, rect{0, navBot - 1, width, navBot}, w.brBorder)

	btnY1, btnY2 := navTop+w.px(5), navBot-w.px(5)
	w.drawButton(memDC, rect{w.px(6), btnY1, w.px(36), btnY2}, "←", w.brElev, w.theme.text, func() { w.manager.GoBack() })
	w.drawButton(memDC, rect{w.px(40), btnY1, w.px(70), btnY2}, "→", w.brElev, w.theme.text, func() { w.manager.GoForward() })
	w.drawButton(memDC, rect{w.px(74), btnY1, w.px(104), btnY2}, "↻", w.brElev, w.theme.text, func() { w.manager.Reload() })

	editLeft, editRight := w.toolbarEditBounds(width)
	editBox := rect{editLeft, btnY1, editRight, btnY2}
	fillRect(memDC, editBox, w.brBase)
	procFrameRect.Call(memDC, uintptr(unsafe.Pointer(&editBox)), w.brBorder)

	rx := editRight + w.px(4)
	w.drawButton(memDC, rect{rx, btnY1, rx + w.px(30), btnY2}, "▸", w.brAccent, 0xFFFFFF, w.navigateFromEdit)
	rx += w.px(34)

	active := w.activeTab()
	shieldsLabel := "◈ 0"
	shieldsCol := w.theme.accent
	if active != nil {
		if active.ShieldsOn {
			shieldsLabel = fmt.Sprintf("◈ %d", active.BlockedCount)
		} else {
			shieldsLabel = "◈ OFF"
			shieldsCol = w.theme.muted
		}
	}
	w.drawButton(memDC, rect{rx, btnY1, rx + w.px(66), btnY2}, shieldsLabel, w.brElev, shieldsCol, w.openShieldsMenu)
	rx += w.px(70)

	w.drawButton(memDC, rect{rx, btnY1, rx + w.px(30), btnY2}, "★", w.brElev, w.theme.text, w.saveCurrentBookmark)
	rx += w.px(34)
	w.drawButton(memDC, rect{rx, btnY1, rx + w.px(30), btnY2}, "☰", w.brElev, w.theme.text, w.openBookmarksMenu)
	rx += w.px(34)
	w.drawButton(memDC, rect{rx, btnY1, rx + w.px(30), btnY2}, "◷", w.brElev, w.theme.text, w.openHistoryMenu)
	rx += w.px(34)
	w.drawButton(memDC, rect{rx, btnY1, rx + w.px(30), btnY2}, "⚙", w.brElev, w.theme.text, w.openSettingsMenu)

	if chromeCSS == chromeHeightWithBookmarks {
		bmTop := navBot
		bmBot := chromeH
		fillRect(memDC, rect{0, bmTop, width, bmBot}, w.brBase)
		fillRect(memDC, rect{0, bmBot - 1, width, bmBot}, w.brBorder)

		bookmarks := w.store.ListBookmarks()
		bx := w.px(6)
		maxBmX := width - w.px(180)
		if len(bookmarks) == 0 {
			drawText(memDC, "Click ★ to pin a site icon", rect{bx, bmTop, maxBmX, bmBot}, w.theme.muted, dtLeft|dtVCenter|dtSingleLine|dtEndEllip)
		} else {
			iconBtnW := w.px(26)
			iconSize := w.px(16)
			for _, bm := range bookmarks {
				b := bm
				if bx+iconBtnW > maxBmX {
					break
				}
				br := rect{bx, bmTop + w.px(3), bx + iconBtnW, bmBot - w.px(3)}
				idx := len(w.hits)
				bg := w.brSurf
				if idx == w.hoverIdx {
					bg = w.brHover
				}
				fillRect(memDC, br, bg)
				procFrameRect.Call(memDC, uintptr(unsafe.Pointer(&br)), w.brBorder)

				if fav := w.getOrFetchFavicon(b.URL); fav != nil {
					ix := br.Left + (iconBtnW-iconSize)/2
					iy := br.Top + ((br.Bottom-br.Top)-iconSize)/2
					drawFavicon(memDC, fav, ix, iy, iconSize, iconSize)
				} else {
					ch := "?"
					if u, err := url.Parse(b.URL); err == nil && len(u.Hostname()) > 0 {
						ch = strings.ToUpper(u.Hostname()[:1])
					}
					drawText(memDC, ch, br, w.theme.text, dtCenter|dtVCenter|dtSingleLine)
				}
				w.hits = append(w.hits, hitItem{r: br, action: func() {
					w.manager.Navigate("", b.URL)
				}})
				bx += iconBtnW + w.px(4)
			}
		}

		if w.toast != "" {
			drawText(memDC, w.toast, rect{width - w.px(176), bmTop, width - w.px(6), bmBot}, w.theme.accent, dtLeft|dtVCenter|dtSingleLine|dtEndEllip)
		}
	}

	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(chromeH), memDC, 0, 0, srccopy)
}

func (w *AppWindow) drawButton(hdc uintptr, r rect, label string, bg uintptr, textCol uint32, action func()) {
	idx := len(w.hits)
	if idx == w.hoverIdx && bg == w.brElev {
		bg = w.brHover
	}
	fillRect(hdc, r, bg)
	procFrameRect.Call(hdc, uintptr(unsafe.Pointer(&r)), w.brBorder)
	drawText(hdc, label, rect{r.Left + 4, r.Top, r.Right - 4, r.Bottom}, textCol, dtCenter|dtVCenter|dtSingleLine|dtEndEllip)
	w.hits = append(w.hits, hitItem{r: r, action: action})
}

func (w *AppWindow) hitIndexAt(x, y int32) int {
	for i := len(w.hits) - 1; i >= 0; i-- {
		r := w.hits[i].r
		if x >= r.Left && x <= r.Right && y >= r.Top && y <= r.Bottom {
			return i
		}
	}
	return -1
}

func (w *AppWindow) handleClick(x, y int32) {
	if idx := w.hitIndexAt(x, y); idx >= 0 {
		w.hits[idx].action()
	}
}

func (w *AppWindow) handleShortcut(vk uintptr) bool {
	if vk == vkF5 {
		w.manager.Reload()
		return true
	}
	if !isCtrlDown() {
		return false
	}
	switch vk {
	case 'T':
		w.manager.CreateTab("", false)
		return true
	case 'N':
		if isShiftDown() {
			w.manager.CreateTab("", true)
			return true
		}
	case 'W':
		if w.activeID != "" {
			w.manager.CloseTab(w.activeID)
		}
		return true
	case 'L':
		procSetFocus.Call(w.editHWND)
		procSendMessageW.Call(w.editHWND, emSetSel, 0, ^uintptr(0))
		return true
	case 'R':
		w.manager.Reload()
		return true
	}
	return false
}

func (w *AppWindow) navigateFromEdit() {
	n, _, _ := procGetWindowTextLengthW.Call(w.editHWND)
	buf := make([]uint16, n+1)
	if n > 0 {
		procGetWindowTextW.Call(w.editHWND, uintptr(unsafe.Pointer(&buf[0])), uintptr(n+1))
	}
	input := strings.TrimSpace(windows.UTF16ToString(buf))
	if input != "" {
		w.manager.Navigate("", input)
		w.manager.FocusActiveWebView()
	}
}

func (w *AppWindow) syncAddressBar() {
	active := w.activeTab()
	if active == nil {
		return
	}
	focused, _, _ := procGetFocus.Call()
	if focused == w.editHWND || active.URL == w.lastURL {
		return
	}
	w.lastURL = active.URL
	ptr, _ := windows.UTF16PtrFromString(active.URL)
	procSetWindowTextW.Call(w.editHWND, uintptr(unsafe.Pointer(ptr)))
}

func (w *AppWindow) activeTab() *browser.TabInfo {
	for i := range w.tabs {
		if w.tabs[i].ID == w.activeID {
			return &w.tabs[i]
		}
	}
	return nil
}

func (w *AppWindow) showToast(msg string) {
	w.toast = msg
	w.repaintChrome()
	procSetTimer.Call(w.hwnd, toastTimerID, 2500, 0)
}

func (w *AppWindow) saveCurrentBookmark() {
	active := w.activeTab()
	if active == nil || active.URL == "" {
		return
	}
	id := fmt.Sprintf("b-%d", time.Now().UnixNano())
	host := hostFromURL(active.URL)
	favFile := ""
	if host != "" {
		favFile = host + ".png"
	}
	_ = w.store.AddBookmark(id, active.Title, active.URL, favFile)
	w.getOrFetchFavicon(active.URL)
	w.showToast("Bookmark saved")
}

func hostFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func (w *AppWindow) getOrFetchFavicon(rawURL string) *faviconBitmap {
	host := hostFromURL(rawURL)
	if host == "" {
		return nil
	}
	w.favMu.RLock()
	fav := w.favicons[host]
	pending := w.favPending[host]
	w.favMu.RUnlock()
	if fav != nil {
		return fav
	}
	if pending {
		return nil
	}

	w.favMu.Lock()
	if w.favPending[host] {
		w.favMu.Unlock()
		return nil
	}
	w.favPending[host] = true
	w.favMu.Unlock()

	go func() {
		favDir := filepath.Join(w.store.Dir(), "favicons")
		_ = os.MkdirAll(favDir, 0o755)
		cachePath := filepath.Join(favDir, host+".png")

		data, err := os.ReadFile(cachePath)
		if err != nil || len(data) == 0 {
			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Get("https://www.google.com/s2/favicons?domain=" + url.QueryEscape(host) + "&sz=32")
			if err == nil {
				data, _ = io.ReadAll(io.LimitReader(resp.Body, 256*1024))
				resp.Body.Close()
				if len(data) > 0 {
					_ = os.WriteFile(cachePath, data, 0o644)
				}
			}
		}
		if len(data) > 0 {
			if decoded := decodeFaviconBGRA(data); decoded != nil {
				w.favMu.Lock()
				w.favicons[host] = decoded
				w.favMu.Unlock()
				w.postUI(w.repaintChrome)
			}
		}
	}()
	return nil
}

func decodeFaviconBGRA(data []byte) *faviconBitmap {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	px := make([]byte, w*h*4)
	// Pre-blend onto colSurface (#181B22)
	const bgR, bgG, bgB = 0x18, 0x1B, 0x22
	idx := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			a := uint32(a16 >> 8)
			inv := 255 - a
			r := (uint32(r16>>8)*a + bgR*inv) / 255
			g := (uint32(g16>>8)*a + bgG*inv) / 255
			bl := (uint32(b16>>8)*a + bgB*inv) / 255
			px[idx+0] = byte(bl)
			px[idx+1] = byte(g)
			px[idx+2] = byte(r)
			px[idx+3] = 255
			idx += 4
		}
	}
	return &faviconBitmap{w: int32(w), h: int32(h), pixels: px}
}

func drawFavicon(hdc uintptr, fav *faviconBitmap, x, y, w, h int32) {
	if fav == nil || len(fav.pixels) == 0 {
		return
	}
	var bi bitmapInfo
	bi.BmiHeader = bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       fav.w,
		BiHeight:      -fav.h,
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: 0,
	}
	procStretchDIBits.Call(
		hdc,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, uintptr(fav.w), uintptr(fav.h),
		uintptr(unsafe.Pointer(&fav.pixels[0])),
		uintptr(unsafe.Pointer(&bi)),
		0,
		srccopy,
	)
}

func (w *AppWindow) openShieldsMenu() {
	active := w.activeTab()
	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)

	stateLabel := "Shields: UP (Click to Disable)"
	if active != nil && !active.ShieldsOn {
		stateLabel = "Shields: DOWN (Click to Enable)"
	}
	appendMenuItem(menu, 1, mfString, stateLabel)
	appendMenuItem(menu, 2, mfString, "Hibernate Inactive Tabs (Memory Saver)")
	appendMenuItem(menu, 0, mfSeparator, "")

	if active != nil && len(active.BlockedItems) > 0 {
		appendMenuItem(menu, 0, mfString|mfGrayed, fmt.Sprintf("Blocked (%d):", active.BlockedCount))
		limit := len(active.BlockedItems)
		if limit > 10 {
			limit = 10
		}
		for i := 0; i < limit; i++ {
			appendMenuItem(menu, 0, mfString|mfGrayed, "  • "+active.BlockedItems[i])
		}
	} else {
		appendMenuItem(menu, 0, mfString|mfGrayed, "No ads/trackers blocked on this page")
	}

	cmd := w.trackMenu(menu, w.px(260))
	switch cmd {
	case 1:
		on := w.manager.ToggleActiveShields()
		if on {
			w.showToast("Shields enabled")
		} else {
			w.showToast("Shields disabled")
		}
	case 2:
		n := w.manager.HibernateInactiveTabs(0)
		w.showToast(fmt.Sprintf("Hibernated %d tab(s)", n))
	}
}

func (w *AppWindow) openBookmarksMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)

	list := w.store.ListBookmarks()
	if len(list) == 0 {
		appendMenuItem(menu, 0, mfString|mfGrayed, "No bookmarks saved")
	} else {
		for i, bm := range list {
			label := bm.Title
			if label == "" {
				label = bm.URL
			}
			appendMenuItem(menu, uintptr(100+i), mfString, label)
		}
		if active := w.activeTab(); active != nil {
			for _, bm := range list {
				if bm.URL == active.URL {
					appendMenuItem(menu, 0, mfSeparator, "")
					appendMenuItem(menu, 999, mfString, "Remove Current Page Bookmark")
					break
				}
			}
		}
	}

	cmd := w.trackMenu(menu, w.px(200))
	if cmd == 999 {
		if active := w.activeTab(); active != nil {
			for _, bm := range list {
				if bm.URL == active.URL {
					_ = w.store.RemoveBookmark(bm.ID)
					w.showToast("Bookmark removed")
					break
				}
			}
		}
		return
	}
	if cmd >= 100 && int(cmd-100) < len(list) {
		w.manager.Navigate("", list[cmd-100].URL)
	}
}

func (w *AppWindow) openHistoryMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)

	list := w.store.ListHistory(15)
	if len(list) == 0 {
		appendMenuItem(menu, 0, mfString|mfGrayed, "No browsing history")
	} else {
		for i, h := range list {
			label := h.Title
			if label == "" {
				label = h.URL
			}
			appendMenuItem(menu, uintptr(200+i), mfString, label)
		}
		appendMenuItem(menu, 0, mfSeparator, "")
		appendMenuItem(menu, 998, mfString, "Clear All History")
	}

	cmd := w.trackMenu(menu, w.px(130))
	if cmd == 998 {
		_ = w.store.ClearHistory()
		w.showToast("History cleared")
		return
	}
	if cmd >= 200 && int(cmd-200) < len(list) {
		w.manager.Navigate("", list[cmd-200].URL)
	}
}

func (w *AppWindow) openSettingsMenu() {
	cfg := w.store.GetSettings()
	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)

	flag := func(b bool) uintptr {
		if b {
			return mfString | mfChecked
		}
		return mfString
	}

	appendMenuItem(menu, 1, flag(cfg.ShieldsEnabled), "Shields Enabled by Default")
	appendMenuItem(menu, 2, flag(cfg.HTTPSUpgrade), "Upgrade HTTP to HTTPS")
	appendMenuItem(menu, 3, flag(cfg.StripTracking), "Strip Tracking Params")
	appendMenuItem(menu, 4, flag(cfg.FingerprintShield), "Fingerprint Protection")

	filterSub, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(filterSub)
	genSub, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(genSub)
	regSub, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(regSub)

	enabledMap := make(map[string]bool, len(cfg.FilterLists))
	for _, id := range cfg.FilterLists {
		enabledMap[id] = true
	}
	for i, def := range shields.AvailableFilterLists {
		if def.Category == "regional" {
			appendMenuItem(regSub, uintptr(100+i), flag(enabledMap[def.ID]), def.Label)
		} else {
			appendMenuItem(genSub, uintptr(100+i), flag(enabledMap[def.ID]), def.Label)
		}
	}
	genTitle, _ := windows.UTF16PtrFromString("General, YouTube & Annoyances")
	procAppendMenuW.Call(filterSub, mfPopup, genSub, uintptr(unsafe.Pointer(genTitle)))
	regTitle, _ := windows.UTF16PtrFromString("Regional & Special Lists")
	procAppendMenuW.Call(filterSub, mfPopup, regSub, uintptr(unsafe.Pointer(regTitle)))
	appendMenuItem(filterSub, 0, mfSeparator, "")
	appendMenuItem(filterSub, 199, mfString, fmt.Sprintf("Sync Lists (%d rules active)", w.filter.RuleCount()))
	subTitle, _ := windows.UTF16PtrFromString("Filter Lists (Adblock & Annoyances)")
	procAppendMenuW.Call(menu, mfPopup, filterSub, uintptr(unsafe.Pointer(subTitle)))

	appendMenuItem(menu, 0, mfSeparator, "")
	appendMenuItem(menu, 5, flag(cfg.ShowBookmarksBar), "Show Bookmarks Bar")
	appendMenuItem(menu, 6, flag(cfg.AutoHibernate), "Auto-Hibernate Inactive Tabs (60s)")
	appendMenuItem(menu, 0, mfSeparator, "")
	dnsSub, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(dnsSub)
	for i, p := range browser.AvailableDNSProviders {
		appendMenuItem(dnsSub, uintptr(200+i), flag(cfg.DNSProvider == p.ID), p.Label)
	}
	dnsTitle, _ := windows.UTF16PtrFromString("DNS (Secure DoH)")
	procAppendMenuW.Call(menu, mfPopup, dnsSub, uintptr(unsafe.Pointer(dnsTitle)))
	appendMenuItem(menu, 0, mfSeparator, "")
	appendMenuItem(menu, 10, flag(cfg.SearchEngine == "duckduckgo"), "Search: DuckDuckGo")
	appendMenuItem(menu, 11, flag(cfg.SearchEngine == "startpage"), "Search: Startpage")
	appendMenuItem(menu, 12, flag(cfg.SearchEngine == "google"), "Search: Google")
	appendMenuItem(menu, 0, mfSeparator, "")
	appendMenuItem(menu, 20, mfString, "Set Current Page as Home Page")
	appendMenuItem(menu, 21, mfString, "Reset Home Page to DuckDuckGo")
	appendMenuItem(menu, 0, mfSeparator, "")
	appendMenuItem(menu, 30, mfString, "Hibernate Inactive Tabs Now")
	appendMenuItem(menu, 31, mfString, "Clear Browsing History")

	cmd := w.trackMenu(menu, w.px(60))
	switch cmd {
	case 1:
		cfg.ShieldsEnabled = !cfg.ShieldsEnabled
	case 2:
		cfg.HTTPSUpgrade = !cfg.HTTPSUpgrade
	case 3:
		cfg.StripTracking = !cfg.StripTracking
	case 4:
		cfg.FingerprintShield = !cfg.FingerprintShield
	case 5:
		cfg.ShowBookmarksBar = !cfg.ShowBookmarksBar
		_ = w.store.SaveSettings(cfg)
		w.manager.ResizeActive(float64(w.chromeHeightCSS()))
		w.repaintChrome()
		return
	case 6:
		cfg.AutoHibernate = !cfg.AutoHibernate
	case 10:
		cfg.SearchEngine = "duckduckgo"
	case 11:
		cfg.SearchEngine = "startpage"
	case 12:
		cfg.SearchEngine = "google"
	case 20:
		if active := w.activeTab(); active != nil && active.URL != "" {
			cfg.HomeURL = active.URL
		}
	case 21:
		cfg.HomeURL = "https://duckduckgo.com"
	case 30:
		n := w.manager.HibernateInactiveTabs(0)
		w.showToast(fmt.Sprintf("Hibernated %d tab(s)", n))
		return
	case 31:
		_ = w.store.ClearHistory()
		w.showToast("History cleared")
		return
	default:
		if cmd >= 100 && int(cmd-100) < len(shields.AvailableFilterLists) {
			def := shields.AvailableFilterLists[cmd-100]
			var next []string
			found := false
			for _, id := range cfg.FilterLists {
				if id == def.ID {
					found = true
					continue
				}
				next = append(next, id)
			}
			if !found {
				next = append(next, def.ID)
			}
			cfg.FilterLists = next
			_ = w.store.SaveSettings(cfg)
			shields.SyncFilterLists(w.store.Dir(), w.filter, cfg.FilterLists, func(count int) {
				w.postUI(func() {
					w.showToast(fmt.Sprintf("Filters: %d rules", count))
				})
			})
			return
		}
		if cmd == 199 {
			shields.SyncFilterLists(w.store.Dir(), w.filter, cfg.FilterLists, func(count int) {
				w.postUI(func() {
					w.showToast(fmt.Sprintf("Synced: %d rules", count))
				})
			})
			return
		}
		if cmd >= 200 && int(cmd-200) < len(browser.AvailableDNSProviders) {
			p := browser.AvailableDNSProviders[cmd-200]
			cfg.DNSProvider = p.ID
			_ = w.store.SaveSettings(cfg)
			w.manager.ApplyDNSProvider(p.ID)
			w.showToast("DNS: " + p.Label)
			return
		}
		return
	}
	_ = w.store.SaveSettings(cfg)
	w.showToast("Settings saved")
}

func (w *AppWindow) trackMenu(menu uintptr, rightOffset int32) uintptr {
	var wr rect
	procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&wr)))
	x := wr.Right - rightOffset
	y := wr.Top + w.px(w.chromeHeightCSS()+4)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd, uintptr(x), uintptr(y), 0, w.hwnd, 0)
	return cmd
}

func (w *AppWindow) cleanupGDI() {
	for _, obj := range []uintptr{w.font, w.boldFont, w.brBase, w.brSurf, w.brElev, w.brHover, w.brBorder, w.brAccent, w.brPriv} {
		if obj != 0 {
			procDeleteObject.Call(obj)
		}
	}
}

func fillRect(hdc uintptr, r rect, brush uintptr) {
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), brush)
}

func drawText(hdc uintptr, text string, r rect, col uint32, flags uintptr) {
	procSetTextColor.Call(hdc, uintptr(col))
	ptr, _ := windows.UTF16PtrFromString(text)
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}

func appendMenuItem(menu, id, flags uintptr, text string) {
	if flags&mfSeparator != 0 {
		procAppendMenuW.Call(menu, mfSeparator, 0, 0)
		return
	}
	ptr, _ := windows.UTF16PtrFromString(text)
	procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
}

func isCtrlDown() bool {
	s, _, _ := procGetKeyState.Call(0x11)
	return (s & 0x8000) != 0
}

func isShiftDown() bool {
	s, _, _ := procGetKeyState.Call(0x10)
	return (s & 0x8000) != 0
}
