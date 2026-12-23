package main

// What the tray says (docs/V4-GUI-AUDIT.md 3.12), kept apart from the tray
// itself so it is tested on every platform. The tray is drawn by Windows, so
// it cannot follow the window's theme or font; it follows its language and
// its brand.

import (
	"fmt"
	"strings"
	"time"
)

// trayState is what the tray knows, from the service.
type trayState struct {
	Product      string     // the organization's product name, or the neutral one
	Running      bool       // a run is in flight
	Percent      int        // its percentage
	LastAt       *time.Time // when the newest finished run ended
	LastOK       bool       // and whether it succeeded
	LastWarn     bool       // it was stored, but is not whole
	NextAt       *time.Time // the next scheduled run, if any
	StorageFault bool       // the storage identity holds a real fault
	ServiceDown  bool       // the service does not answer
}

// neutralProduct is the product's own name, for a standalone machine and
// before a brand arrives (4.12).
const neutralProduct = "Nimbus Backup"

// trayTooltipMax is NOTIFYICONDATA's szTip, less its terminator.
const trayTooltipMax = 127

var trayStrings = map[string]map[string]string{
	"en": {
		"open": "Open {product}", "openTip": "Open the {product} window",
		"close": "Close (backups keep running)", "closeTip": "Close this window and the tray icon; the backup service keeps running",
		"running": "Backing up: {pct}%", "lastOK": "Last backup OK, {ago}", "lastFailed": "Last backup failed, {ago}",
		"lastWarn": "Last backup incomplete, {ago}",
		"never":    "No backup yet", "next": "next {when}", "storage": "Disks need attention",
		"down": "The backup service is not answering",
		"now":  "just now", "min": "{n} min ago", "hour": "{n} h ago", "day": "{n} d ago",
	},
	"fr": {
		"open": "Ouvrir {product}", "openTip": "Ouvrir la fenêtre {product}",
		"close": "Fermer (les sauvegardes continuent)", "closeTip": "Fermer cette fenêtre et l'icône ; le service de sauvegarde continue",
		"running": "Sauvegarde : {pct} %", "lastOK": "Dernière sauvegarde réussie, {ago}", "lastFailed": "Dernière sauvegarde échouée, {ago}",
		"lastWarn": "Dernière sauvegarde incomplète, {ago}",
		"never":    "Aucune sauvegarde pour l'instant", "next": "prochaine {when}", "storage": "Les disques demandent votre attention",
		"down": "Le service de sauvegarde ne répond pas",
		"now":  "à l'instant", "min": "il y a {n} min", "hour": "il y a {n} h", "day": "il y a {n} j",
	},
	"es": {
		"open": "Abrir {product}", "openTip": "Abrir la ventana de {product}",
		"close": "Cerrar (las copias siguen)", "closeTip": "Cerrar esta ventana y el icono; el servicio de copias sigue funcionando",
		"running": "Copiando: {pct} %", "lastOK": "Última copia correcta, {ago}", "lastFailed": "Última copia fallida, {ago}",
		"lastWarn": "Última copia incompleta, {ago}",
		"never":    "Aún no hay copias", "next": "próxima {when}", "storage": "Los discos requieren atención",
		"down": "El servicio de copias no responde",
		"now":  "ahora mismo", "min": "hace {n} min", "hour": "hace {n} h", "day": "hace {n} d",
	},
}

func trayWord(lang, key string) string {
	if m, ok := trayStrings[lang]; ok {
		if s, ok := m[key]; ok {
			return s
		}
	}
	return trayStrings["en"][key]
}

func fill(s string, kv ...string) string {
	for i := 0; i+1 < len(kv); i += 2 {
		s = strings.ReplaceAll(s, "{"+kv[i]+"}", kv[i+1])
	}
	return s
}

// trayAgo is a past moment in words.
func trayAgo(lang string, at, now time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return trayWord(lang, "now")
	case d < time.Hour:
		return fill(trayWord(lang, "min"), "n", fmt.Sprint(int(d.Minutes())))
	case d < 48*time.Hour:
		return fill(trayWord(lang, "hour"), "n", fmt.Sprint(int(d.Hours())))
	default:
		return fill(trayWord(lang, "day"), "n", fmt.Sprint(int(d.Hours()/24)))
	}
}

// trayWhen is a coming moment: the time today, else the weekday and time.
func trayWhen(at, now time.Time) string {
	at = at.Local()
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Local().Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return at.Format("15:04")
	}
	return at.Format("Mon 15:04")
}

// trayLines is the status menu line and the tooltip for a state.
func trayLines(lang string, s trayState, now time.Time) (status, tooltip string) {
	product := s.Product
	if product == "" {
		product = neutralProduct
	}
	switch {
	case s.ServiceDown:
		status = trayWord(lang, "down")
	case s.Running:
		status = fill(trayWord(lang, "running"), "pct", fmt.Sprint(clampPct(s.Percent)))
	case s.StorageFault:
		status = trayWord(lang, "storage")
	case s.LastAt == nil:
		status = trayWord(lang, "never")
	default:
		key := "lastFailed"
		if s.LastWarn {
			key = "lastWarn"
		} else if s.LastOK {
			key = "lastOK"
		}
		status = fill(trayWord(lang, key), "ago", trayAgo(lang, *s.LastAt, now))
	}
	if !s.Running && !s.ServiceDown && s.NextAt != nil {
		status += ", " + fill(trayWord(lang, "next"), "when", trayWhen(*s.NextAt, now))
	}
	tooltip = product + ": " + status
	if r := []rune(tooltip); len(r) > trayTooltipMax {
		tooltip = string(r[:trayTooltipMax-1]) + "…"
	}
	return status, tooltip
}

func clampPct(p int) int {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// trayMenu is the open and close items' titles and tips.
func trayMenu(lang, product string) (open, openTip, closeT, closeTip string) {
	if product == "" {
		product = neutralProduct
	}
	return fill(trayWord(lang, "open"), "product", product), fill(trayWord(lang, "openTip"), "product", product),
		trayWord(lang, "close"), trayWord(lang, "closeTip")
}
