package web

import _ "embed"

//go:embed index.html
var Index string

//go:embed app.js
var Script string

//go:embed style.css
var Style string
