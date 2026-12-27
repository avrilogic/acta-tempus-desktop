// Package assets embeds the icons that tools/genicons draws. The exe icon
// (app.ico) goes in through build/winres.json instead.
package assets

//go:generate go run ../tools/genicons -out .

import _ "embed"

// Logo is an SVG element.
//
//go:embed logo.svg
var Logo string

// TrayRecording and TrayPaused are the notification-area icons.
var (
	//go:embed tray-recording.ico
	TrayRecording []byte

	//go:embed tray-paused.ico
	TrayPaused []byte
)
