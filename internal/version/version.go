// Package version names the application and carries its version.
package version

// Name is the product name shown in the tray, window titles and installer.
const Name = "ActaTempus Desktop"

// Version is set at build time:
//
//	go build -ldflags "-X screen-dvr/internal/version.Version=1.2.3" ./cmd/screen-dvr
var Version = "dev"
