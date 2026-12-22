module pbsnbd

go 1.27.0

require (
	github.com/gdamore/tcell/v2 v2.13.10
	github.com/pojntfx/go-nbd v0.3.2
	github.com/rivo/tview v0.42.0
	pbscommon v0.0.0
)

require (
	github.com/dchest/siphash v1.2.3 // indirect
	github.com/gdamore/encoding v1.0.1 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.5.0 // indirect
	github.com/pilebones/go-udev v0.10.0 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.16.0 // indirect
)

// Local package replacements
replace pbscommon => ../pbscommon
