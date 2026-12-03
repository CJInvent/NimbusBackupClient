package main

// Elevate permissions (docs/V4-LOCAL-API.md section 6, phase P4).
//
// A window that is not elevated can browse and restore only what its account
// may reach, and cannot change settings or local jobs (the service decides:
// section 4). The Elevate button starts a second instance of this program with
// the shell's "runas" verb, so Windows asks for consent or credentials; that
// instance shows one tab, is judged by its own elevated token on every
// request, and when it ends the first window comes back on the tab the person
// ended it on. Nothing about the elevation is remembered by the service.

import (
	"errors"
	"flag"
	"os"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// elevatedTabs is the tab each elevated window can be started on, and its exit
// code: the code is how the elevated process tells the first window which tab
// to return to. 0 means the window was simply closed.
var elevatedTabs = []string{"restore", "setup", "backup"}

const exitCodeBase = 10

func tabExitCode(tab string) int {
	for i, t := range elevatedTabs {
		if t == tab {
			return exitCodeBase + i
		}
	}
	// Any other tab the person chose in the elevated window: they asked to
	// leave, and the first window returns to the status page.
	return exitCodeBase + len(elevatedTabs)
}

// tabForExitCode is tabExitCode's inverse for the first window; the extra
// code and 0 both mean Status.
func tabForExitCode(code int, fallback string) string {
	if code == 0 {
		return fallback
	}
	if i := code - exitCodeBase; i >= 0 && i < len(elevatedTabs) {
		return elevatedTabs[i]
	}
	return "status"
}

// elevatedTab is the --elevated-tab flag: set only in the elevated instance.
var elevatedTab = flag.String("elevated-tab", "", "internal: run as the elevated window for one tab")

func validElevatedTab(tab string) bool {
	for _, t := range elevatedTabs {
		if t == tab {
			return true
		}
	}
	return false
}

// GetStartTab is the tab this window was started for: empty in the normal
// window, one of the elevated tabs in the elevated window.
func (c *Console) GetStartTab() string {
	if validElevatedTab(*elevatedTab) {
		return *elevatedTab
	}
	return ""
}

// GetCaller is what the service reads from this window's token: whether it is
// elevated (the Elevate button shows only while it is not) and whether it is
// an administrator's.
func (c *Console) GetCaller() (map[string]interface{}, error) {
	cl, err := c.service()
	if err != nil {
		return nil, err
	}
	who, err := cl.Caller()
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"elevated": who.Elevated, "admin": who.Admin}, nil
}

// errElevateCancelled is the person declining Windows' prompt: nothing changed.
var errElevateCancelled = errors.New(errElevationCancelled)

// Elevate starts the elevated window for tab, hides this one while it runs,
// and returns the tab to show when it ends. A declined prompt is the coded
// NB-3023 and changes nothing.
func (c *Console) Elevate(tab string) (string, error) {
	if !validElevatedTab(tab) {
		return "", errors.New(errElevationUnavailable)
	}
	if *elevatedTab != "" {
		return "", errors.New(errElevationUnavailable) // already elevated
	}
	exe, err := os.Executable()
	if err != nil {
		return "", errors.New(errElevationUnavailable)
	}
	writeInfoLog("[Console] starting the elevated window for " + tab)
	if c.ctx != nil {
		defer runtime.WindowShow(c.ctx)
	}
	code, err := runElevated(exe, []string{"--elevated-tab=" + tab}, func() {
		// UAC approved and the process started: now the first window steps aside.
		if c.ctx != nil {
			runtime.WindowHide(c.ctx)
		}
	})
	if err != nil {
		if errors.Is(err, errElevationDeclined) {
			return "", errElevateCancelled
		}
		writeWarnLog("[Console] the elevated window could not start: " + err.Error())
		return "", errors.New(errElevationUnavailable)
	}
	return tabForExitCode(code, tab), nil
}

// EndElevated is the elevated window's way out: it exits with the tab the
// person chose, and the first window, waiting on this process, shows it.
// Called in the normal window it does nothing.
func (c *Console) EndElevated(tab string) {
	if *elevatedTab == "" {
		return
	}
	writeInfoLog("[Console] the elevated window ends for " + tab)
	go func() { time.Sleep(50 * time.Millisecond); os.Exit(tabExitCode(tab)) }()
}
