//go:build !production && !dev

package main

import "embed"

// Go tests and Wails binding generation run before the frontend is built.
var assets embed.FS
