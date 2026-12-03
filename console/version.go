package main

// appVersion is injected at build time (-ldflags "-X main.appVersion=...",
// the CI version job's L.CC.RR). The service carries its own copy of the same
// stamp (gui/version.go); both are set from the same build step.
var appVersion = "dev"

// appBuild is the commit the binary was built from (-X main.appBuild=<short
// sha>); the About tab shows it beside the version (docs/V4-GUI-AUDIT.md 3.11).
var appBuild = ""
