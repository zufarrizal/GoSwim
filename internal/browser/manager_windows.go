//go:build windows

package browser

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"GoSwim/internal/cef"
	"GoSwim/internal/shields"
	"GoSwim/internal/storage"

	"golang.org/x/sys/windows"
)

const (
	swHide = 0
	swShow = 5

	swpNoActivate = 0x0010
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	procShowWindow      = user32.NewProc("ShowWindow")
	procSetWindowPos    = user32.NewProc("SetWindowPos")
	procGetClientRect   = user32.NewProc("GetClientRect")
	procGetDpiForWindow = user32.NewProc("GetDpiForWindow")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

// TabInfo is the snapshot of a browser tab for the native UI.
type TabInfo struct {
	ID           string
	Title        string
	URL          string
	Private      bool
	ShieldsOn    bool
	BlockedCount int64
	BlockedItems []string
	Loading      bool
	Hibernated   bool
}

type tabInstance struct {
	info         TabInfo
	browser      uintptr
	hwnd         uintptr
	reqCtx       uintptr
	bundle       *cef.ClientBundle
	blockedCnt   atomic.Int64
	blockedItems []string
	shieldsOn    atomic.Bool
	lastActiveAt time.Time
	hibernated   bool
}

// Manager manages standalone CEF Chromium tabs with Tab Hibernation and Shields.
type Manager struct {
	mu          sync.RWMutex
	mainHWND    uintptr
	cefReady    bool
	tabs        map[string]*tabInstance
	tabOrder    []string
	activeTabID string
	topCSSPx    float64
	nextID      atomic.Int64
	lastEmit    time.Time

	filter  *shields.FilterEngine
	store   *storage.Store
	postUI  func(func())
	onState func(tabs []TabInfo, activeID string)
	onVisit func(title, url string)
}

// NewManager creates a new standalone CEF browser Manager.
func NewManager(
	filter *shields.FilterEngine,
	store *storage.Store,
	postUI func(func()),
	onState func(tabs []TabInfo, activeID string),
	onVisit func(title, url string),
) *Manager {
	return &Manager{
		tabs:     make(map[string]*tabInstance),
		topCSSPx: 94,
		filter:   filter,
		store:    store,
		postUI:   postUI,
		onState:  onState,
		onVisit:  onVisit,
	}
}

// DNSProviderDef defines a built-in DNS-over-HTTPS (DoH) provider.
type DNSProviderDef struct {
	ID       string
	Label    string
	Template string
}

// AvailableDNSProviders lists popular DNS-over-HTTPS options.
var AvailableDNSProviders = []DNSProviderDef{
	{ID: "system", Label: "System Default (OS DNS)", Template: ""},
	{ID: "cloudflare", Label: "Cloudflare (1.1.1.1)", Template: "https://cloudflare-dns.com/dns-query"},
	{ID: "cloudflare_family", Label: "Cloudflare Family (Malware + Adult)", Template: "https://family.cloudflare-dns.com/dns-query"},
	{ID: "quad9", Label: "Quad9 (9.9.9.9 Security)", Template: "https://dns.quad9.net/dns-query"},
	{ID: "adguard", Label: "AdGuard DNS (Ad & Tracker Block)", Template: "https://dns.adguard-dns.com/dns-query"},
	{ID: "google", Label: "Google Public DNS (8.8.8.8)", Template: "https://dns.google/dns-query"},
	{ID: "nextdns", Label: "NextDNS", Template: "https://dns.nextdns.io/dns-query"},
	{ID: "mullvad", Label: "Mullvad DNS (No-Log)", Template: "https://dns.mullvad.net/dns-query"},
	{ID: "opendns", Label: "OpenDNS", Template: "https://doh.opendns.com/dns-query"},
}

func dnsTemplateForID(id string) string {
	for _, p := range AvailableDNSProviders {
		if p.ID == id {
			return p.Template
		}
	}
	return ""
}

// AttachMainWindow initializes CEF and binds the Win32 parent HWND.
func (m *Manager) AttachMainWindow(hwnd uintptr) error {
	m.mainHWND = hwnd
	if m.cefReady {
		return nil
	}
	cfgDir, _ := os.UserConfigDir()
	cachePath := filepath.Join(cfgDir, "GoSwim", "cef_profile")
	_ = os.MkdirAll(cachePath, 0o755)
	exe, _ := os.Executable()
	dohURL := dnsTemplateForID(m.store.GetSettings().DNSProvider)
	if !cef.Initialize(cachePath, filepath.Dir(exe), dohURL) {
		return fmt.Errorf("cef.Initialize failed")
	}
	m.cefReady = true
	return nil
}

// ApplyDNSProvider updates CEF's DNS-over-HTTPS preference live without restarting.
func (m *Manager) ApplyDNSProvider(id string) {
	if m.cefReady {
		cef.SetSecureDNS(dnsTemplateForID(id))
	}
}

// CreateTab opens a new tab and navigates it to rawInput.
func (m *Manager) CreateTab(rawInput string, private bool) string {
	id := fmt.Sprintf("tab-%d", m.nextID.Add(1))
	cfg := m.store.GetSettings()
	targetURL := rawInput
	if targetURL == "" {
		targetURL = cfg.HomeURL
	} else {
		targetURL = shields.NormalizeInput(targetURL, cfg.SearchEngine)
	}
	targetURL, _, _ = shields.SanitizeURL(targetURL, cfg.HTTPSUpgrade && cfg.ShieldsEnabled, cfg.StripTracking && cfg.ShieldsEnabled)

	tab := &tabInstance{
		info: TabInfo{
			ID:        id,
			Title:     "New Tab",
			URL:       targetURL,
			Private:   private,
			ShieldsOn: cfg.ShieldsEnabled,
			Loading:   true,
		},
		lastActiveAt: time.Now(),
	}
	tab.shieldsOn.Store(cfg.ShieldsEnabled)

	m.mu.Lock()
	prevActive := m.activeTabID
	m.tabs[id] = tab
	m.tabOrder = append(m.tabOrder, id)
	m.activeTabID = id
	m.mu.Unlock()

	if prevActive != "" {
		m.hideTab(prevActive)
	}

	m.mountTabBrowser(tab, targetURL)
	m.emitState()
	return id
}

func (m *Manager) mountTabBrowser(tab *tabInstance, targetURL string) {
	if !m.cefReady || m.mainHWND == 0 {
		return
	}
	tab.hibernated = false
	tab.lastActiveAt = time.Now()

	tab.bundle = cef.NewClientHandlers(
		func(browser uintptr) {
			host := cef.BrowserGetHost(browser)
			var childHWND uintptr
			if host != 0 {
				childHWND = cef.HostGetWindowHandle(host)
				cef.ReleaseObj(host)
			}
			m.mu.Lock()
			tab.browser = browser
			tab.hwnd = childHWND
			isActive := m.activeTabID == tab.info.ID
			m.mu.Unlock()

			if m.postUI != nil {
				m.postUI(func() {
					if isActive {
						m.applyBoundsToTab(tab)
						if tab.hwnd != 0 {
							procShowWindow.Call(tab.hwnd, swShow)
						}
					} else if tab.hwnd != 0 {
						procShowWindow.Call(tab.hwnd, swHide)
					}
				})
			}
		},
		func(title string) {
			if title == "" {
				return
			}
			m.mu.Lock()
			tab.info.Title = title
			m.mu.Unlock()
			m.emitState()
		},
		func(rawURL string) {
			if rawURL == "" {
				return
			}
			m.mu.Lock()
			tab.info.URL = rawURL
			m.mu.Unlock()
			m.emitState()
		},
		func() {
			m.mu.RLock()
			b := tab.browser
			rawURL := tab.info.URL
			m.mu.RUnlock()

			cfg := m.store.GetSettings()
			if b != 0 && tab.shieldsOn.Load() && cfg.ShieldsEnabled {
				if js := shields.BuildSiteScriptWithFilter(rawURL, true, cfg.FingerprintShield, m.filter); js != "" {
					if f := cef.BrowserGetMainFrame(b); f != 0 {
						cef.FrameExecuteJS(f, js)
						cef.ReleaseObj(f)
					}
				}
			}
		},
		func(isMain bool) {
			if !isMain {
				return
			}
			m.mu.RLock()
			b := tab.browser
			rawURL := tab.info.URL
			m.mu.RUnlock()

			cfg := m.store.GetSettings()
			if b != 0 && tab.shieldsOn.Load() && cfg.ShieldsEnabled {
				if js := shields.BuildSiteScriptWithFilter(rawURL, true, cfg.FingerprintShield, m.filter); js != "" {
					if f := cef.BrowserGetMainFrame(b); f != 0 {
						cef.FrameExecuteJS(f, js)
						cef.ReleaseObj(f)
					}
				}
			}
		},
		func(isMain bool) {
			if !isMain {
				return
			}
			m.mu.Lock()
			tab.info.Loading = false
			title := tab.info.Title
			rawURL := tab.info.URL
			priv := tab.info.Private
			b := tab.browser
			m.mu.Unlock()

			cfg := m.store.GetSettings()
			if b != 0 && tab.shieldsOn.Load() && cfg.ShieldsEnabled {
				if js := shields.BuildSiteScriptWithFilter(rawURL, true, cfg.FingerprintShield, m.filter); js != "" {
					if f := cef.BrowserGetMainFrame(b); f != 0 {
						cef.FrameExecuteJS(f, js)
						cef.ReleaseObj(f)
					}
				}
			}

			if !priv && m.onVisit != nil && rawURL != "" {
				m.onVisit(title, rawURL)
			}
			m.emitState()
		},
		func(rawURL string) bool {
			if !tab.shieldsOn.Load() || !m.store.GetSettings().ShieldsEnabled {
				return false
			}
			m.mu.RLock()
			pageHost := ""
			if u, err := url.Parse(tab.info.URL); err == nil {
				pageHost = u.Hostname()
			}
			m.mu.RUnlock()
			if blocked, reason := m.filter.ShouldBlockForPage(rawURL, pageHost); blocked {
				tab.blockedCnt.Add(1)
				label := reason
				if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
					label = u.Hostname()
				}
				m.mu.Lock()
				if len(tab.blockedItems) < 25 {
					tab.blockedItems = append([]string{label}, tab.blockedItems...)
				}
				shouldEmit := time.Since(m.lastEmit) >= 120*time.Millisecond
				m.mu.Unlock()
				if shouldEmit {
					m.emitState()
				}
				return true
			}
			return false
		},
	)

	var reqCtx uintptr
	if tab.info.Private {
		reqCtx = cef.CreateIncognitoContext()
		tab.reqCtx = reqCtx
	}

	x, y, w, h := m.calcViewportRect()
	cef.CreateChildBrowser(m.mainHWND, x, y, w, h, targetURL, &tab.bundle.Client, reqCtx)
}

func (m *Manager) hideTab(id string) {
	m.mu.RLock()
	t := m.tabs[id]
	m.mu.RUnlock()
	if t != nil && t.hwnd != 0 {
		t.lastActiveAt = time.Now()
		procShowWindow.Call(t.hwnd, swHide)
	}
}

// SwitchTab activates id, waking it if hibernated.
func (m *Manager) SwitchTab(id string) {
	m.mu.Lock()
	next, ok := m.tabs[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	prevID := m.activeTabID
	m.activeTabID = id
	next.lastActiveAt = time.Now()
	m.mu.Unlock()

	if prevID != "" && prevID != id {
		m.hideTab(prevID)
	}
	if next.hibernated || next.browser == 0 {
		m.mountTabBrowser(next, next.info.URL)
	} else {
		m.applyBoundsToTab(next)
		if next.hwnd != 0 {
			procShowWindow.Call(next.hwnd, swShow)
		}
	}
	m.emitState()
}

// CloseTab destroys a tab and activates a neighbor.
func (m *Manager) CloseTab(id string) {
	m.mu.Lock()
	tab, ok := m.tabs[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	delete(m.tabs, id)
	idx := -1
	for i, tid := range m.tabOrder {
		if tid == id {
			idx = i
			m.tabOrder = append(m.tabOrder[:i], m.tabOrder[i+1:]...)
			break
		}
	}
	if m.activeTabID == id {
		if len(m.tabOrder) == 0 {
			m.activeTabID = ""
		} else if idx >= len(m.tabOrder) {
			m.activeTabID = m.tabOrder[len(m.tabOrder)-1]
		} else {
			m.activeTabID = m.tabOrder[idx]
		}
	}
	nextActive := m.activeTabID
	m.mu.Unlock()

	m.destroyTabBrowser(tab)
	if nextActive == "" {
		m.CreateTab("", false)
		return
	}
	m.SwitchTab(nextActive)
}

func (m *Manager) destroyTabBrowser(tab *tabInstance) {
	if tab.browser != 0 {
		if host := cef.BrowserGetHost(tab.browser); host != 0 {
			cef.HostCloseBrowser(host, true)
			cef.ReleaseObj(host)
		}
		tab.browser = 0
		tab.hwnd = 0
	}
	if tab.reqCtx != 0 {
		cef.ReleaseObj(tab.reqCtx)
		tab.reqCtx = 0
	}
}

// HibernateInactiveTabs unloads background tabs idle longer than maxIdle.
func (m *Manager) HibernateInactiveTabs(maxIdle time.Duration) int {
	m.mu.RLock()
	var candidates []*tabInstance
	now := time.Now()
	for _, id := range m.tabOrder {
		if id == m.activeTabID {
			continue
		}
		t := m.tabs[id]
		if t != nil && !t.hibernated && t.browser != 0 && now.Sub(t.lastActiveAt) >= maxIdle {
			candidates = append(candidates, t)
		}
	}
	m.mu.RUnlock()

	if len(candidates) == 0 {
		return 0
	}

	run := func() {
		for _, t := range candidates {
			m.mu.Lock()
			isActive := t.info.ID == m.activeTabID
			m.mu.Unlock()
			if isActive || t.hibernated {
				continue
			}
			m.destroyTabBrowser(t)
			t.hibernated = true
		}
		m.emitState()
	}

	if m.postUI != nil {
		m.postUI(run)
	} else {
		run()
	}
	return len(candidates)
}

// Navigate loads rawInput in the active (or specified) tab.
func (m *Manager) Navigate(id string, rawInput string) {
	cfg := m.store.GetSettings()
	target := shields.NormalizeInput(rawInput, cfg.SearchEngine)
	target, _, _ = shields.SanitizeURL(target, cfg.HTTPSUpgrade && cfg.ShieldsEnabled, cfg.StripTracking && cfg.ShieldsEnabled)

	m.mu.Lock()
	if id == "" {
		id = m.activeTabID
	}
	tab := m.tabs[id]
	if tab != nil {
		tab.info.URL = target
		tab.info.Loading = true
		tab.blockedCnt.Store(0)
		tab.blockedItems = nil
		tab.lastActiveAt = time.Now()
	}
	m.mu.Unlock()

	if tab == nil {
		return
	}
	if tab.hibernated || tab.browser == 0 {
		m.mountTabBrowser(tab, target)
	} else {
		if f := cef.BrowserGetMainFrame(tab.browser); f != 0 {
			cef.FrameLoadURL(f, target)
			cef.ReleaseObj(f)
		}
	}
	m.emitState()
}

func (m *Manager) activeBrowser() uintptr {
	m.mu.RLock()
	t := m.tabs[m.activeTabID]
	m.mu.RUnlock()
	if t == nil {
		return 0
	}
	return t.browser
}

func (m *Manager) GoBack() {
	if b := m.activeBrowser(); b != 0 {
		cef.BrowserGoBack(b)
	}
}

func (m *Manager) GoForward() {
	if b := m.activeBrowser(); b != 0 {
		cef.BrowserGoForward(b)
	}
}

func (m *Manager) Reload() {
	if b := m.activeBrowser(); b != 0 {
		cef.BrowserReload(b)
	}
}

// FocusActiveWebView moves keyboard focus to the active Chromium browser.
func (m *Manager) FocusActiveWebView() {
	if b := m.activeBrowser(); b != 0 {
		if h := cef.BrowserGetHost(b); h != 0 {
			cef.HostSetFocus(h, true)
			cef.ReleaseObj(h)
		}
	}
}

// ToggleActiveShields toggles Shields on/off for the active tab and reloads.
func (m *Manager) ToggleActiveShields() bool {
	m.mu.Lock()
	tab := m.tabs[m.activeTabID]
	if tab == nil {
		m.mu.Unlock()
		return false
	}
	next := !tab.shieldsOn.Load()
	tab.shieldsOn.Store(next)
	tab.info.ShieldsOn = next
	m.mu.Unlock()

	m.emitState()
	m.Reload()
	return next
}

// ResizeActive resizes the active tab's CEF child window to fit below topCSSPx.
func (m *Manager) ResizeActive(topCSSPx float64) {
	m.mu.Lock()
	if topCSSPx > 0 {
		m.topCSSPx = topCSSPx
	}
	tab := m.tabs[m.activeTabID]
	m.mu.Unlock()
	if tab != nil {
		m.applyBoundsToTab(tab)
	}
}

func (m *Manager) calcViewportRect() (x, y, w, h int32) {
	if m.mainHWND == 0 {
		return 0, 94, 1000, 650
	}
	var rc winRect
	procGetClientRect.Call(m.mainHWND, uintptr(unsafe.Pointer(&rc)))
	dpi, _, _ := procGetDpiForWindow.Call(m.mainHWND)
	scale := 1.0
	if dpi > 0 {
		scale = float64(dpi) / 96.0
	}

	m.mu.RLock()
	topPx := int32(m.topCSSPx * scale)
	m.mu.RUnlock()

	width := rc.Right - rc.Left
	height := (rc.Bottom - rc.Top) - topPx
	if width < 100 {
		width = 100
	}
	if height < 100 {
		height = 100
	}
	return 0, topPx, width, height
}

func (m *Manager) applyBoundsToTab(tab *tabInstance) {
	if tab == nil || tab.hwnd == 0 || m.mainHWND == 0 {
		return
	}
	x, y, width, height := m.calcViewportRect()
	procSetWindowPos.Call(
		tab.hwnd, 0,
		uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		swpNoActivate,
	)
	if tab.browser != 0 {
		if h := cef.BrowserGetHost(tab.browser); h != 0 {
			cef.HostWasResized(h)
			cef.ReleaseObj(h)
		}
	}
}

// Snapshot returns the current ordered tab list and active tab ID.
func (m *Manager) Snapshot() ([]TabInfo, string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]TabInfo, 0, len(m.tabOrder))
	for _, id := range m.tabOrder {
		if t, ok := m.tabs[id]; ok {
			info := t.info
			info.BlockedCount = t.blockedCnt.Load()
			info.BlockedItems = append([]string(nil), t.blockedItems...)
			info.ShieldsOn = t.shieldsOn.Load()
			info.Hibernated = t.hibernated
			out = append(out, info)
		}
	}
	return out, m.activeTabID
}

func (m *Manager) emitState() {
	if m.onState != nil {
		m.mu.Lock()
		m.lastEmit = time.Now()
		m.mu.Unlock()
		tabs, active := m.Snapshot()
		m.onState(tabs, active)
	}
}

// Shutdown closes all tabs and shuts down CEF.
func (m *Manager) Shutdown() {
	m.mu.RLock()
	var all []*tabInstance
	for _, t := range m.tabs {
		all = append(all, t)
	}
	m.mu.RUnlock()
	for _, t := range all {
		m.destroyTabBrowser(t)
	}
	if m.cefReady {
		cef.Shutdown()
		m.cefReady = false
	}
}
