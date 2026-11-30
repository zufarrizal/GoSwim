# GoSwim

A lightweight, privacy-first Windows browser built with **Go + CEF 150 (Chromium Embedded Framework)** and a **native Win32 UI** (zero WebView2, Wails, or Electron dependencies).

## Features
- **Standalone Go + Chromium (CEF 150)**:
  - Native Win32 chrome with automatic **Windows Dark / Light mode** detection (`AppsUseLightTheme` + DWM titlebar).
  - Compact icon-first toolbar (`+`, `P+`, `←`, `→`, `↻`, `▸`, `◈`, `★`, `☰`, `◷`, `⚙`) and **favicon-only Bookmarks Bar**.
  - **Tab Hibernation (Memory Saver)**: Auto-unloads idle background tabs after 60s (or manually via `◈` / `⚙`).
- **GoSwim Shields & Filter Lists**:
  - Native `on_before_resource_load` ad & tracker blocking with 55+ toggleable filter lists across **General, YouTube & Annoyances** (EasyList, EasyPrivacy, EasyList Cookie, Fanboy's Annoyances, AI suggestions, Newsletter popups, Mobile app promos, Social media, YouTube Shorts/Playables/Members-only/Thumbnails/End elements/Mobile distractions, AdGuard URL Tracking, Chat apps) and **Regional & Special** lists (Anti-Porn, Arabic, Bulgarian, Chinese, Czech/Slovak, Dutch, Estonian, Finnish, French, German, Greek, Hebrew, Hindi, Hungarian, Icelandic, Indonesian ABPindo, Italian, Japanese, Korean, Latvian, Lithuanian, Macedonian, Nordic, Persian, Polish, Romanian, Russian, Slovenian, Spanish, Portuguese, Swedish, Thai, Turkish, Vietnamese, Experimental).
  - YouTube `document_start` JSON-pruning scriptlet (`adPlacements`, `playerAds`, `adSlots`) + in-stream ad fallback to avoid anti-adblock bait triggers.
  - Automatic HTTP-to-HTTPS upgrades, tracking query-parameter stripping (`utm_*`, `fbclid`, `gclid`, etc.), **Secure DNS (DNS-over-HTTPS)** provider selector (Cloudflare, Quad9, AdGuard DNS, Google, NextDNS, Mullvad, OpenDNS), and basic DNT/WebGL fingerprint hardening.
- **Multi-Tab & Private Mode**:
  - Normal and isolated **Private** tabs (in-memory `CefRequestContext`, no history recorded).
  - Keyboard shortcuts: `Ctrl+T` (New Tab), `Ctrl+Shift+N` (Private Tab), `Ctrl+W` (Close Tab), `Ctrl+L` (Address Bar), `Ctrl+R` / `F5` (Reload).

## Setup & Build (Windows x64)
1. **Run tests**:
   ```powershell
   go test -v ./...
   ```
2. **Download CEF runtime** (populates `third_party/cef/` and `build/bin/`):
   ```powershell
   .\scripts\setup-cef.ps1
   ```
3. **Build `GoSwim.exe`**:
   ```powershell
   go build -ldflags="-s -w -H windowsgui" -o build\bin\GoSwim.exe .
   ```

## Windows Installer & Release Packaging
- Run `.\scripts\build-release.ps1` to generate `dist\GoSwim-win-x64-portable.zip` (and `dist\GoSwim-Setup-win-x64.exe` if [Inno Setup 6](https://jrsoftware.org/isinfo.php) is installed).
- Pushing a `v*` tag triggers [release.yml](.github/workflows/release.yml) on GitHub Actions to build and attach both `GoSwim-Setup-win-x64.exe` and `GoSwim-win-x64-portable.zip` to the GitHub Release.

## License
[MIT](LICENSE)
