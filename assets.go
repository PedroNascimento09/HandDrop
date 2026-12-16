package handdrop

import "embed"

// The page files are listed one by one instead of embedding their folders.
// `all:frontend/drop` put dropzip.test.js inside every release binary, where
// no route could ever serve it, and it invited the same mistake in the other
// three pages.

//go:embed frontend/mobile/index.html frontend/mobile/app.js frontend/mobile/style.css frontend/mobile/manifest.webmanifest
var MobileFS embed.FS

//go:embed frontend/drop/index.html frontend/drop/drop.css frontend/drop/drop.js frontend/drop/dropzip.js
var DropFS embed.FS

//go:embed frontend/receive/index.html frontend/receive/receive.css frontend/receive/receive.js
var ReceiveFS embed.FS

//go:embed frontend/phone/index.html frontend/phone/phone.css frontend/phone/phone.js frontend/phone/phone.webmanifest frontend/phone/history.html frontend/phone/history.css frontend/phone/history.js frontend/phone/sw.js
var PhoneFS embed.FS

//go:embed frontend/icon.svg
var IconSVG []byte

//go:embed frontend/tokens.css
var TokensCSS []byte

//go:embed frontend/theme.css
var ThemeCSS []byte

//go:embed frontend/theme.js
var ThemeJS []byte

//go:embed frontend/i18n.js
var I18nJS []byte

//go:embed frontend/i18n.langs.js
var I18nLangsJS []byte

//go:embed frontend/history/index.html frontend/history/history.css frontend/history/history.js
var HistoryFS embed.FS

//go:embed frontend/view/index.html frontend/view/view.css frontend/view/view.js
var ViewFS embed.FS

//go:embed frontend/fonts/newsreader.woff2 frontend/fonts/newsreader-italic.woff2 frontend/fonts/inter.woff2
var FontsFS embed.FS
