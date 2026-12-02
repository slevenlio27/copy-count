package main

import _ "embed"

// Windows exige un .ico.
//
//go:embed icon.ico
var icon []byte
