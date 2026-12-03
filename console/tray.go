//go:build windows

package main

import (
	"os"
	"sync"
	"time"

	"github.com/getlantern/systray"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var (
	trayInitialized = false
	menuShow        *systray.MenuItem
	menuStatus      *systray.MenuItem
	menuQuit        *systray.MenuItem
	trayLang        = "en" // until the window says which (SetTrayLanguage)

	// trayExitedCh closes once systray's own message loop has confirmed the
	// icon is removed (see onExit's doc comment). Callers that are about to
	// os.Exit wait on this — with their own timeout and their own exit code,
	// so a crash path can never be masked into reporting success.
	trayExitedCh   = make(chan struct{})
	trayExitedOnce sync.Once
)

// markTrayExited signals trayExitedCh exactly once. Called from onExit.
func markTrayExited() {
	trayExitedOnce.Do(func() { close(trayExitedCh) })
}

// waitForTrayExit blocks until the tray icon is confirmed removed or timeout
// elapses, whichever is first. If the tray was never initialized this simply
// waits out the full timeout — callers should check trayInitialized first to
// skip that wait entirely.
func waitForTrayExit(timeout time.Duration) {
	select {
	case <-trayExitedCh:
	case <-time.After(timeout):
	}
}

// SetTrayLanguage is Wails-bound: the frontend calls it at startup and on
// every language change so the tray follows the window's language live.
func (c *Console) SetTrayLanguage(lang string) {
	if _, ok := trayStrings[lang]; !ok {
		return
	}
	trayMu.Lock()
	trayLang = lang
	trayMu.Unlock()
	c.renderTray()
}

// trayMu guards trayLang and trayNow, which the poller and the bindings both
// touch.
var (
	trayMu  sync.Mutex
	trayNow trayState
)

// renderTray draws the current state in the current language: the menu's
// titles, the status line, the tooltip, and the icon (a storage fault has
// its own).
func (c *Console) renderTray() {
	if !trayInitialized || menuShow == nil {
		return
	}
	trayMu.Lock()
	lang, st := trayLang, trayNow
	trayMu.Unlock()
	open, openTip, closeT, closeTip := trayMenu(lang, st.Product)
	menuShow.SetTitle(open)
	menuShow.SetTooltip(openTip)
	menuQuit.SetTitle(closeT)
	menuQuit.SetTooltip(closeTip)
	status, tip := trayLines(lang, st, time.Now())
	menuStatus.SetTitle(status)
	systray.SetTooltip(tip)
	if st.StorageFault {
		systray.SetIcon(storageErrorIcon())
	} else {
		systray.SetIcon(TrayIconData)
	}
}

// pollTray keeps the tray's state current: the run in flight every 3 s, the
// rest every minute (tray_poll.go). It runs for the life of the console.
func (c *Console) pollTray() {
	slow := time.Time{}
	for {
		now := time.Now()
		trayMu.Lock()
		st := trayNow
		trayMu.Unlock()
		st.ServiceDown = !c.trayActive(&st)
		if !st.ServiceDown && now.Sub(slow) >= time.Minute {
			c.traySlow(&st, now)
			slow = now
		}
		trayMu.Lock()
		trayNow = st
		trayMu.Unlock()
		c.renderTray()
		time.Sleep(3 * time.Second)
	}
}

// setupSystemTray initializes the system tray icon and menu
func (c *Console) setupSystemTray() {
	if trayInitialized {
		return
	}

	writeInfoLog("Setting up system tray")

	// Setup tray in goroutine to avoid blocking
	go func() {
		systray.Run(onReady(c), onExit)
	}()

	trayInitialized = true
}

func onReady(c *Console) func() {
	return func() {
		// Set tray icon from embedded PNG data (icon.go)
		systray.SetIcon(TrayIconData)
		systray.SetTitle(neutralProduct)
		open, openTip, closeT, closeTip := trayMenu(trayLang, "")
		systray.SetTooltip(neutralProduct)

		// The words follow the window's language (SetTrayLanguage) and the
		// organization's product name (pollTray).
		menuShow = systray.AddMenuItem(open, openTip)
		systray.AddSeparator()

		menuStatus = systray.AddMenuItem("", "")
		menuStatus.Disable() // a line to read, not an action

		systray.AddSeparator()
		menuQuit = systray.AddMenuItem(closeT, closeTip)
		go c.pollTray()

		// Handle menu item clicks
		go func() {
			for {
				select {
				case <-menuShow.ClickedCh:
					writeInfoLog("Tray: Open clicked")
					// Show the main window
					runtime.WindowShow(c.ctx)
					runtime.WindowUnminimise(c.ctx)
				case <-menuQuit.ClickedCh:
					writeInfoLog("Tray: Close clicked (the service keeps running)")
					// Ask systray to remove the icon (Shell_NotifyIcon NIM_DELETE)
					// and request Wails shutdown in parallel.
					systray.Quit()
					runtime.Quit(c.ctx)
					// Exit once the icon is confirmed gone, or after a bound in
					// case the message loop is ever stuck — imperceptible to the
					// user either way, and it's what actually closes the race
					// that used to leak the icon on every Quit.
					go func() {
						waitForTrayExit(3 * time.Second)
						writeInfoLog("Tray: exiting after Quit")
						os.Exit(0)
					}()
				}
			}
		}()

		writeInfoLog("System tray initialized")
	}
}

// onExit is called by the systray library's own Windows message loop, and
// ONLY after it has already called Shell_NotifyIcon(NIM_DELETE) on our icon —
// it fires from the WM_DESTROY/WM_ENDSESSION handler, right after nid.delete().
// That makes it the one point where we know the icon is actually gone, so any
// process-ending os.Exit should wait for this (via waitForTrayExit) rather
// than racing it on a fixed timer.
//
// This is what most of the leaked/duplicate tray icons CJ is seeing come from:
// getlantern/systray never sets NOTIFYICONDATA's GUID (NIF_GUID), so Windows
// has no stable identity for the icon across restarts — it only ever gets
// removed if THIS process calls Shell_NotifyIcon(NIM_DELETE) before exiting.
// Every os.Exit that skipped this callback (the old fixed 2s timer here, and
// any crash) left a ghost entry in the notification area, which Windows keeps
// until it's hovered or explorer.exe restarts — hence icons piling up over a
// dev session of repeated kills/restarts. A Task Manager kill, debugger stop,
// or power loss is still unrecoverable in userspace; no app-level fix changes
// that. Restarting explorer.exe (or a reboot) clears whatever has already
// leaked.
func onExit() {
	writeInfoLog("System tray exiting (icon removed)")
	markTrayExited()
}

// minimizeToTray hides the window and minimizes to tray
func (c *Console) minimizeToTray() {
	writeInfoLog("Minimizing to tray")
	runtime.WindowHide(c.ctx)
}

// attemptTrayCleanupBeforeCrash gives a panic a brief, bounded chance to
// remove the tray icon before main's recover() calls os.Exit(1). Called from
// logging.go's recoverAndReport, which has no OS constraint — this Windows
// implementation is paired with a no-op in tray_stub.go so that call site
// doesn't need to know whether a tray exists on this platform.
//
// systray.Quit() only posts a window message, so this cannot hang the crash
// handler; the bound is short and deliberately does NOT change the caller's
// exit code — a crash must still report failure even when the tray happens
// to clean up in time.
func attemptTrayCleanupBeforeCrash() {
	if !trayInitialized {
		return
	}
	systray.Quit()
	waitForTrayExit(300 * time.Millisecond)
}

// updateStorageTray records the storage fault the window just read, so the
// tray shows it at once rather than at the poller's next minute.
func (c *Console) updateStorageTray(status map[string]interface{}) {
	text, _ := status["error"].(string)
	trayMu.Lock()
	trayNow.StorageFault = text != ""
	trayMu.Unlock()
	c.renderTray()
}
