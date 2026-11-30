//go:build windows

package cef

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	APIVersion15000 = 15000

	RuntimeStyleDefault = 0
	RuntimeStyleChrome  = 1
	RuntimeStyleAlloy   = 2

	RVCancel   = 0
	RVContinue = 1

	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsClipChildren = 0x02000000
	wsClipSiblings = 0x04000000
)

var (
	libcef *windows.LazyDLL

	procApiHash                  *windows.LazyProc
	procExecuteProcess           *windows.LazyProc
	procInitialize               *windows.LazyProc
	procShutdown                 *windows.LazyProc
	procBrowserHostCreateBrowser *windows.LazyProc
	procStringSet                *windows.LazyProc
	procStringClear              *windows.LazyProc
	procStringUserFree           *windows.LazyProc
	procRequestCtxCreate         *windows.LazyProc
	procPrefManagerGetGlobal     *windows.LazyProc
	procValueCreate              *windows.LazyProc
	procPostTask                 *windows.LazyProc

	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	user32               = windows.NewLazySystemDLL("user32.dll")
	procDestroyWindow    = user32.NewProc("DestroyWindow")

	// Global ref-count callbacks for Go-allocated CEF handler structs (kept alive for process lifetime).
	cbAddRef    = syscall.NewCallback(func(self uintptr) uintptr { return 0 })
	cbRelease   = syscall.NewCallback(func(self uintptr) uintptr { return 1 })
	cbHasOneRef = syscall.NewCallback(func(self uintptr) uintptr { return 1 })
	cbHasAtLeas = syscall.NewCallback(func(self uintptr) uintptr { return 1 })
)

// String matches cef_string_t (UTF-16 on Windows).
type String struct {
	Str    uintptr
	Length uintptr
	Dtor   uintptr
}

// Rect matches cef_rect_t.
type Rect struct {
	X, Y, Width, Height int32
}

// MainArgs matches cef_main_args_t.
type MainArgs struct {
	Instance uintptr
}

// BaseRefCounted matches cef_base_ref_counted_t.
type BaseRefCounted struct {
	Size              uintptr
	AddRef            uintptr
	Release           uintptr
	HasOneRef         uintptr
	HasAtLeastOneRef  uintptr
}

func makeBase(size uintptr) BaseRefCounted {
	return BaseRefCounted{
		Size:             size,
		AddRef:           cbAddRef,
		Release:          cbRelease,
		HasOneRef:        cbHasOneRef,
		HasAtLeastOneRef: cbHasAtLeas,
	}
}

// Settings matches cef_settings_t for CEF API 15000.
type Settings struct {
	Size                             uintptr
	NoSandbox                        int32
	_pad0                            int32
	BrowserSubprocessPath            String
	FrameworkDirPath                 String
	MainBundlePath                   String
	MultiThreadedMessageLoop         int32
	ExternalMessagePump              int32
	WindowlessRenderingEnabled       int32
	CommandLineArgsDisabled          int32
	CachePath                        String
	RootCachePath                    String
	PersistSessionCookies            int32
	_pad1                            int32
	UserAgent                        String
	UserAgentProduct                 String
	Locale                           String
	LogFile                          String
	LogSeverity                      int32
	LogItems                         int32
	JavascriptFlags                  String
	ResourcesDirPath                 String
	LocalesDirPath                   String
	RemoteDebuggingPort              int32
	UncaughtExceptionStackSize       int32
	BackgroundColor                  uint32
	_pad2                            int32
	AcceptLanguageList               String
	CookieableSchemesList            String
	CookieableSchemesExcludeDefaults int32
	_pad3                            int32
	ChromePolicyID                   String
	ChromeAppIconID                  int32
	DisableSignalHandlers            int32
	UseViewsDefaultPopup             int32
	_pad4                            int32
}

// WindowInfo matches cef_window_info_t on Windows.
type WindowInfo struct {
	Size                      uintptr
	ExStyle                   uint32
	_pad0                     uint32
	WindowName                String
	Style                     uint32
	Bounds                    Rect
	ParentWindow              uintptr
	Menu                      uintptr
	WindowlessRenderingEnable int32
	SharedTextureEnabled      int32
	ExternalBeginFrameEnabled int32
	_pad1                     int32
	Window                    uintptr
	RuntimeStyle              int32
	_pad2                     int32
}

// BrowserSettings matches cef_browser_settings_t for CEF API 15000.
type BrowserSettings struct {
	Size                        uintptr
	WindowlessFrameRate         int32
	_pad0                       int32
	StandardFontFamily          String
	FixedFontFamily             String
	SerifFontFamily             String
	SansSerifFontFamily         String
	CursiveFontFamily           String
	FantasyFontFamily           String
	DefaultFontSize             int32
	DefaultFixedFontSize        int32
	MinimumFontSize             int32
	MinimumLogicalFontSize      int32
	DefaultEncoding             String
	RemoteFonts                 int32
	Javascript                  int32
	JavascriptCloseWindows      int32
	JavascriptAccessClipboard   int32
	JavascriptDomPaste          int32
	ImageLoading                int32
	ImageShrinkStandaloneToFit  int32
	TextAreaResize              int32
	TabToLinks                  int32
	LocalStorage                int32
	DatabasesDeprecated         int32
	WebGL                       int32
	BackgroundColor             uint32
	ChromeStatusBubble          int32
	ChromeZoomBubble            int32
}

// RequestContextSettings matches cef_request_context_settings_t.
type RequestContextSettings struct {
	Size                             uintptr
	CachePath                        String
	PersistSessionCookies            int32
	_pad0                            int32
	AcceptLanguageList               String
	CookieableSchemesList            String
	CookieableSchemesExcludeDefaults int32
	_pad1                            int32
}

// Task matches cef_task_t.
type Task struct {
	Base    BaseRefCounted
	Execute uintptr
}

// App matches cef_app_t.
type App struct {
	Base                          BaseRefCounted
	OnBeforeCommandLineProcessing uintptr
	OnRegisterCustomSchemes       uintptr
	GetResourceBundleHandler      uintptr
	GetBrowserProcessHandler      uintptr
	GetRenderProcessHandler       uintptr
}

// Client matches cef_client_t.
type Client struct {
	Base                     BaseRefCounted
	GetAudioHandler          uintptr
	GetCommandHandler        uintptr
	GetContextMenuHandler    uintptr
	GetDialogHandler         uintptr
	GetDisplayHandler        uintptr
	GetDownloadHandler       uintptr
	GetDragHandler           uintptr
	GetFindHandler           uintptr
	GetFocusHandler          uintptr
	GetFrameHandler          uintptr
	GetPermissionHandler     uintptr
	GetJSDialogHandler       uintptr
	GetKeyboardHandler       uintptr
	GetLifeSpanHandler       uintptr
	GetLoadHandler           uintptr
	GetPrintHandler          uintptr
	GetRenderHandler         uintptr
	GetRequestHandler        uintptr
	OnProcessMessageReceived uintptr
}

// LifeSpanHandler matches cef_life_span_handler_t.
type LifeSpanHandler struct {
	Base                    BaseRefCounted
	OnBeforePopup           uintptr
	OnBeforePopupAborted    uintptr
	OnBeforeDevToolsPopup   uintptr
	OnAfterCreated          uintptr
	DoClose                 uintptr
	OnBeforeClose           uintptr
}

// DisplayHandler matches cef_display_handler_t.
type DisplayHandler struct {
	Base                      BaseRefCounted
	OnAddressChange           uintptr
	OnTitleChange             uintptr
	OnFaviconURLChange        uintptr
	OnFullscreenModeChange    uintptr
	OnTooltip                 uintptr
	OnStatusMessage           uintptr
	OnConsoleMessage          uintptr
	OnAutoResize              uintptr
	OnLoadingProgressChange   uintptr
	OnCursorChange            uintptr
	OnMediaAccessChange       uintptr
	OnContentsBoundsChange    uintptr
	GetRootWindowScreenRect   uintptr
}

// LoadHandler matches cef_load_handler_t.
type LoadHandler struct {
	Base                 BaseRefCounted
	OnLoadingStateChange uintptr
	OnLoadStart          uintptr
	OnLoadEnd            uintptr
	OnLoadError          uintptr
}

// RequestHandler matches cef_request_handler_t.
type RequestHandler struct {
	Base                           BaseRefCounted
	OnBeforeBrowse                 uintptr
	OnOpenURLFromTab               uintptr
	GetResourceRequestHandler      uintptr
	GetAuthCredentials             uintptr
	OnCertificateError             uintptr
	OnSelectClientCertificate      uintptr
	OnRenderViewReady              uintptr
	OnRenderProcessUnresponsive    uintptr
	OnRenderProcessResponsive      uintptr
	OnRenderProcessTerminated      uintptr
	OnDocumentAvailableInMainFrame uintptr
}

// ResourceRequestHandler matches cef_resource_request_handler_t.
type ResourceRequestHandler struct {
	Base                      BaseRefCounted
	GetCookieAccessFilter     uintptr
	OnBeforeResourceLoad      uintptr
	GetResourceHandler        uintptr
	OnResourceRedirect        uintptr
	OnResourceResponse        uintptr
	GetResourceResponseFilter uintptr
	OnResourceLoadComplete    uintptr
	OnProtocolExecution       uintptr
}

var (
	initOnce sync.Once
	initErr  error
)

// Init loads libcef.dll from the executable directory and configures CEF API 15000.
func Init() error {
	initOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			initErr = err
			return
		}
		dir := filepath.Dir(exe)
		_ = windows.SetDllDirectory(dir)

		libcef = windows.NewLazyDLL(filepath.Join(dir, "libcef.dll"))
		if err := libcef.Load(); err != nil {
			initErr = err
			return
		}

		procApiHash = libcef.NewProc("cef_api_hash")
		procExecuteProcess = libcef.NewProc("cef_execute_process")
		procInitialize = libcef.NewProc("cef_initialize")
		procShutdown = libcef.NewProc("cef_shutdown")
		procBrowserHostCreateBrowser = libcef.NewProc("cef_browser_host_create_browser")
		procStringSet = libcef.NewProc("cef_string_utf16_set")
		procStringClear = libcef.NewProc("cef_string_utf16_clear")
		procStringUserFree = libcef.NewProc("cef_string_userfree_utf16_free")
		procRequestCtxCreate = libcef.NewProc("cef_request_context_create_context")
		procPrefManagerGetGlobal = libcef.NewProc("cef_preference_manager_get_global")
		procValueCreate = libcef.NewProc("cef_value_create")
		procPostTask = libcef.NewProc("cef_post_task")

		procApiHash.Call(APIVersion15000, 0)
	})
	return initErr
}

// ExecuteProcess runs CEF child subprocesses if applicable; returns >= 0 to exit.
func ExecuteProcess() int {
	if err := Init(); err != nil {
		return -1
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	args := MainArgs{Instance: hInst}
	r, _, _ := procExecuteProcess.Call(uintptr(unsafe.Pointer(&args)), 0, 0)
	return int(int32(r))
}

// Initialize starts the CEF browser process with multi_threaded_message_loop = 1.
func Initialize(cachePath, exeDir, dohTemplate string) bool {
	if err := Init(); err != nil {
		return false
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	args := MainArgs{Instance: hInst}

	var settings Settings
	settings.Size = unsafe.Sizeof(settings)
	settings.NoSandbox = 1
	settings.MultiThreadedMessageLoop = 1
	settings.DisableSignalHandlers = 1
	settings.LogSeverity = 99 // LOGSEVERITY_DISABLE
	SetString(&settings.RootCachePath, cachePath)
	SetString(&settings.CachePath, cachePath)
	SetString(&settings.ResourcesDirPath, exeDir)
	SetString(&settings.LocalesDirPath, filepath.Join(exeDir, "locales"))
	SetString(&settings.JavascriptFlags, "--max-old-space-size=128")

	r, _, _ := procInitialize.Call(
		uintptr(unsafe.Pointer(&args)),
		uintptr(unsafe.Pointer(&settings)),
		0, 0,
	)
	ClearString(&settings.RootCachePath)
	ClearString(&settings.CachePath)
	ClearString(&settings.ResourcesDirPath)
	ClearString(&settings.LocalesDirPath)
	ClearString(&settings.JavascriptFlags)
	if r == 0 {
		return false
	}
	SetSecureDNS(dohTemplate)
	return true
}

var (
	pendingDNSMode string
	pendingDNSTmpl string
	dnsTaskMu      sync.Mutex
	dnsTaskKeep    *Task
)

// SetSecureDNS applies Chromium's dns_over_https.mode and dns_over_https.templates
// live on CEF's UI thread via cef_preference_manager_get_global().
func SetSecureDNS(dohTemplate string) {
	if procPostTask == nil || procPrefManagerGetGlobal == nil || procValueCreate == nil {
		return
	}
	dnsTaskMu.Lock()
	if dohTemplate == "" {
		pendingDNSMode = "automatic"
		pendingDNSTmpl = ""
	} else {
		pendingDNSMode = "secure"
		pendingDNSTmpl = dohTemplate
	}
	if dnsTaskKeep == nil {
		dnsTaskKeep = &Task{
			Base: makeBase(unsafe.Sizeof(Task{})),
			Execute: syscall.NewCallback(func(_ uintptr) uintptr {
				dnsTaskMu.Lock()
				mode := pendingDNSMode
				tmpl := pendingDNSTmpl
				dnsTaskMu.Unlock()

				pm, _, _ := procPrefManagerGetGlobal.Call()
				if pm == 0 {
					return 0
				}
				setPrefString(pm, "dns_over_https.mode", mode)
				setPrefString(pm, "dns_over_https.templates", tmpl)
				ReleaseObj(pm)
				return 0
			}),
		}
	}
	tPtr := uintptr(unsafe.Pointer(dnsTaskKeep))
	dnsTaskMu.Unlock()
	procPostTask.Call(0, tPtr) // TID_UI = 0
}

func setPrefString(pm uintptr, key, val string) {
	v, _, _ := procValueCreate.Call()
	if v == 0 {
		return
	}
	var vs String
	SetString(&vs, val)
	vtableCall(v, 23, uintptr(unsafe.Pointer(&vs))) // cef_value_t.set_string
	ClearString(&vs)

	var ks, errStr String
	SetString(&ks, key)
	vtableCall(pm, 9, uintptr(unsafe.Pointer(&ks)), v, uintptr(unsafe.Pointer(&errStr))) // set_preference
	ClearString(&ks)
	ClearString(&errStr)
}

// Shutdown shuts down CEF cleanly.
func Shutdown() {
	if procShutdown != nil {
		procShutdown.Call()
	}
}

// SetString sets a UTF-16 String from a Go string.
func SetString(dst *String, s string) {
	u16, _ := windows.UTF16FromString(s)
	n := len(u16) - 1
	if n <= 0 {
		procStringSet.Call(0, 0, uintptr(unsafe.Pointer(dst)), 1)
		return
	}
	procStringSet.Call(uintptr(unsafe.Pointer(&u16[0])), uintptr(n), uintptr(unsafe.Pointer(dst)), 1)
}

// ClearString frees a String allocated by SetString.
func ClearString(s *String) {
	if s != nil {
		procStringClear.Call(uintptr(unsafe.Pointer(s)))
	}
}

// ReadString copies a *String into a Go string.
func ReadString(s *String) string {
	if s == nil || s.Str == 0 || s.Length == 0 {
		return ""
	}
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(s.Str)), int(s.Length))
	return windows.UTF16ToString(u16)
}

// ReadAndFreeUserFreeString reads a cef_string_userfree_t and frees it.
func ReadAndFreeUserFreeString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	s := (*String)(unsafe.Pointer(ptr))
	out := ReadString(s)
	procStringUserFree.Call(ptr)
	return out
}

// CreateIncognitoContext creates an isolated in-memory RequestContext for Private tabs.
func CreateIncognitoContext() uintptr {
	var rc RequestContextSettings
	rc.Size = unsafe.Sizeof(rc)
	ctx, _, _ := procRequestCtxCreate.Call(uintptr(unsafe.Pointer(&rc)), 0)
	return ctx
}

// CreateChildBrowser embeds a new CEF browser inside parentHWND.
func CreateChildBrowser(parentHWND uintptr, x, y, w, h int32, urlStr string, client *Client, reqCtx uintptr) bool {
	var wi WindowInfo
	wi.Size = unsafe.Sizeof(wi)
	wi.Style = wsChild | wsVisible | wsClipChildren | wsClipSiblings
	wi.Bounds = Rect{X: x, Y: y, Width: w, Height: h}
	wi.ParentWindow = parentHWND
	wi.RuntimeStyle = RuntimeStyleAlloy

	var bs BrowserSettings
	bs.Size = unsafe.Sizeof(bs)
	bs.BackgroundColor = 0xFF111318

	var u String
	SetString(&u, urlStr)
	defer ClearString(&u)

	r, _, _ := procBrowserHostCreateBrowser.Call(
		uintptr(unsafe.Pointer(&wi)),
		uintptr(unsafe.Pointer(client)),
		uintptr(unsafe.Pointer(&u)),
		uintptr(unsafe.Pointer(&bs)),
		0,
		reqCtx,
	)
	return r != 0
}

// Vtable helpers matching exact CEF 150 C-struct field indices (after 5-field BaseRefCounted).

func vtableCall(obj uintptr, slot uintptr, args ...uintptr) uintptr {
	if obj == 0 {
		return 0
	}
	fn := *(*uintptr)(unsafe.Pointer(obj + slot*unsafe.Sizeof(uintptr(0))))
	if fn == 0 {
		return 0
	}
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func ReleaseObj(obj uintptr) { vtableCall(obj, 2) }

// Browser methods (cef_browser_t slots after 5-word BaseRefCounted)
func BrowserGetHost(b uintptr) uintptr      { return vtableCall(b, 6) }
func BrowserGoBack(b uintptr)               { vtableCall(b, 8) }
func BrowserGoForward(b uintptr)            { vtableCall(b, 10) }
func BrowserReload(b uintptr)               { vtableCall(b, 12) }
func BrowserGetMainFrame(b uintptr) uintptr { return vtableCall(b, 19) }

// BrowserHost methods (cef_browser_host_t)
func HostCloseBrowser(h uintptr, force bool) {
	var f uintptr
	if force {
		f = 1
	}
	vtableCall(h, 6, f)
}
func HostSetFocus(h uintptr, focus bool) {
	var f uintptr
	if focus {
		f = 1
	}
	vtableCall(h, 9, f)
}
func HostGetWindowHandle(h uintptr) uintptr { return vtableCall(h, 10) }
func HostWasResized(h uintptr)              { vtableCall(h, 39) }

// Frame methods (cef_frame_t)
func FrameLoadURL(f uintptr, rawURL string) {
	var s String
	SetString(&s, rawURL)
	defer ClearString(&s)
	vtableCall(f, 18, uintptr(unsafe.Pointer(&s)))
}
func FrameExecuteJS(f uintptr, code string) {
	var s, u String
	SetString(&s, code)
	SetString(&u, "about:blank")
	defer ClearString(&s)
	defer ClearString(&u)
	vtableCall(f, 19, uintptr(unsafe.Pointer(&s)), uintptr(unsafe.Pointer(&u)), 0)
}

// CommandLine methods (cef_command_line_t)
func CommandLineAppendSwitchWithValue(cmdLine uintptr, name, value string) {
	var n, v String
	SetString(&n, name)
	SetString(&v, value)
	defer ClearString(&n)
	defer ClearString(&v)
	vtableCall(cmdLine, 20, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&v)))
}

// Request methods (cef_request_t)
func RequestGetURL(req uintptr) string {
	ptr := vtableCall(req, 6)
	return ReadAndFreeUserFreeString(ptr)
}

// ClientBundle keeps Client and all child handler structs alive for Go's GC.
type ClientBundle struct {
	Client Client
	ls     *LifeSpanHandler
	dp     *DisplayHandler
	ld     *LoadHandler
	rq     *RequestHandler
	rr     *ResourceRequestHandler
}

// NewClientHandlers builds a ClientBundle for a tab.
func NewClientHandlers(
	onAfterCreated func(browser uintptr),
	onTitle func(title string),
	onAddress func(rawURL string),
	onDocAvailable func(),
	onLoadStart func(isMain bool),
	onLoadEnd func(isMain bool),
	onBeforeResource func(rawURL string) bool,
) *ClientBundle {
	ls := &LifeSpanHandler{Base: makeBase(unsafe.Sizeof(LifeSpanHandler{}))}
	dp := &DisplayHandler{Base: makeBase(unsafe.Sizeof(DisplayHandler{}))}
	ld := &LoadHandler{Base: makeBase(unsafe.Sizeof(LoadHandler{}))}
	rq := &RequestHandler{Base: makeBase(unsafe.Sizeof(RequestHandler{}))}
	rr := &ResourceRequestHandler{Base: makeBase(unsafe.Sizeof(ResourceRequestHandler{}))}
	bundle := &ClientBundle{
		Client: Client{Base: makeBase(unsafe.Sizeof(Client{}))},
		ls:     ls,
		dp:     dp,
		ld:     ld,
		rq:     rq,
		rr:     rr,
	}
	cl := &bundle.Client

	ls.OnAfterCreated = syscall.NewCallback(func(_ uintptr, browser uintptr) uintptr {
		if onAfterCreated != nil {
			onAfterCreated(browser)
		}
		return 0
	})
	ls.DoClose = syscall.NewCallback(func(_ uintptr, browser uintptr) uintptr {
		if h := BrowserGetHost(browser); h != 0 {
			if hwnd := HostGetWindowHandle(h); hwnd != 0 {
				procDestroyWindow.Call(hwnd)
			}
			ReleaseObj(h)
		}
		return 1 // prevent CEF from sending WM_CLOSE to parent GoSwim window
	})

	dp.OnAddressChange = syscall.NewCallback(func(_ uintptr, _ uintptr, frame uintptr, urlPtr uintptr) uintptr {
		if onAddress != nil {
			onAddress(ReadString((*String)(unsafe.Pointer(urlPtr))))
		}
		return 0
	})
	dp.OnTitleChange = syscall.NewCallback(func(_ uintptr, _ uintptr, titlePtr uintptr) uintptr {
		if onTitle != nil {
			onTitle(ReadString((*String)(unsafe.Pointer(titlePtr))))
		}
		return 0
	})

	ld.OnLoadStart = syscall.NewCallback(func(_ uintptr, _ uintptr, frame uintptr, _ uintptr) uintptr {
		if onLoadStart != nil {
			onLoadStart(true)
		}
		return 0
	})
	ld.OnLoadEnd = syscall.NewCallback(func(_ uintptr, _ uintptr, frame uintptr, _ uintptr) uintptr {
		if onLoadEnd != nil {
			onLoadEnd(true)
		}
		return 0
	})

	rr.OnBeforeResourceLoad = syscall.NewCallback(func(_ uintptr, _ uintptr, _ uintptr, req uintptr, _ uintptr) uintptr {
		if onBeforeResource != nil {
			u := RequestGetURL(req)
			if onBeforeResource(u) {
				return RVCancel
			}
		}
		return RVContinue
	})

	rrPtr := uintptr(unsafe.Pointer(rr))
	rq.GetResourceRequestHandler = syscall.NewCallback(func(_ uintptr, _ uintptr, _ uintptr, _ uintptr, _ uintptr, _ uintptr, _ uintptr, _ uintptr) uintptr {
		return rrPtr
	})
	rq.OnDocumentAvailableInMainFrame = syscall.NewCallback(func(_ uintptr, _ uintptr) uintptr {
		if onDocAvailable != nil {
			onDocAvailable()
		}
		return 0
	})

	lsPtr := uintptr(unsafe.Pointer(ls))
	dpPtr := uintptr(unsafe.Pointer(dp))
	ldPtr := uintptr(unsafe.Pointer(ld))
	rqPtr := uintptr(unsafe.Pointer(rq))

	cl.GetLifeSpanHandler = syscall.NewCallback(func(_ uintptr) uintptr { return lsPtr })
	cl.GetDisplayHandler = syscall.NewCallback(func(_ uintptr) uintptr { return dpPtr })
	cl.GetLoadHandler = syscall.NewCallback(func(_ uintptr) uintptr { return ldPtr })
	cl.GetRequestHandler = syscall.NewCallback(func(_ uintptr) uintptr { return rqPtr })

	return bundle
}
