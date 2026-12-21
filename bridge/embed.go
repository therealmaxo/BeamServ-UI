// Package bridge contains the Cobalt extension that connects the website with the game server.
package bridge

import _ "embed"

//go:embed WebBridge.lua
var Lua []byte
