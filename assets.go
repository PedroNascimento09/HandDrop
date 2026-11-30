package handdrop

import "embed"

//go:embed all:frontend/mobile
var MobileFS embed.FS

//go:embed all:frontend/drop
var DropFS embed.FS

//go:embed all:frontend/receive
var ReceiveFS embed.FS

//go:embed all:frontend/phone
var PhoneFS embed.FS

//go:embed frontend/icon.svg
var IconSVG []byte

//go:embed frontend/tokens.css
var TokensCSS []byte

//go:embed frontend/theme.css
var ThemeCSS []byte

//go:embed frontend/theme.js
var ThemeJS []byte

//go:embed frontend/fonts/newsreader.woff2 frontend/fonts/newsreader-italic.woff2 frontend/fonts/inter.woff2
var FontsFS embed.FS
