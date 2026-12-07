package dashboard

import _ "embed"

//go:embed assets/index.html
var pageHTML string

//go:embed assets/style.css
var pageCSS string

//go:embed assets/app.js
var pageJS string
