package server

import (
	"io/fs"
	"net/http"

	"github.com/PedroNascimento09/handdrop"
)

// routes registers every route this process serves: the phone pages, the
// window's loopback API and the assets they load. It lives outside New so the
// wiring can be read as one list; the order matters only at the end, where the
// embedded file server takes the root.
func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /api/peer", s.handlePeer)
	mux.HandleFunc("GET /icon.svg", s.handleIcon)
	mux.HandleFunc("GET /icon.png", s.handleIconPNG)
	mux.HandleFunc("GET /icon-192.png", s.handleIcon192PNG)
	mux.HandleFunc("GET /hand.png", s.handleHand)
	mux.HandleFunc("GET /tokens.css", s.handleTokensCSS)
	mux.HandleFunc("GET /theme.css", s.handleThemeCSS)
	mux.HandleFunc("GET /theme.js", s.handleThemeJS)
	mux.HandleFunc("GET /i18n.js", s.handleI18nJS)
	mux.HandleFunc("GET /i18n.langs.js", s.handleI18nLangsJS)
	s.local("POST /api/language", s.handleLanguage)
	s.local("GET /history", s.handleHistoryPage)
	s.local("GET /api/history", s.handleHistoryAPI)
	s.local("POST /api/history/open", s.handleHistoryOpen)
	s.local("POST /api/history/remove", s.handleHistoryRemove)
	s.local("POST /api/history/clear", s.handleHistoryClear)
	mux.HandleFunc("GET /history.css", s.handleHistoryAsset("history.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /history.js", s.handleHistoryAsset("history.js", "text/javascript; charset=utf-8"))
	s.local("GET /view", s.handleViewPage)
	mux.HandleFunc("GET /view.css", s.handleViewAsset("view.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /view.js", s.handleViewAsset("view.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /fonts/inter.woff2", s.handleFont("inter.woff2"))
	mux.HandleFunc("GET /fonts/newsreader.woff2", s.handleFont("newsreader.woff2"))
	mux.HandleFunc("GET /fonts/newsreader-italic.woff2", s.handleFont("newsreader-italic.woff2"))
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("POST /api/pin", s.handlePin)
	mux.HandleFunc("POST /api/forget", s.handleForget)
	mux.HandleFunc("GET /api/files", s.handleFiles)
	mux.HandleFunc("GET /api/share", s.handleShare)
	mux.HandleFunc("POST /api/upload", s.handleUpload)
	mux.HandleFunc("GET /f/{id}", s.handleFile)
	s.local("GET /qr.png", s.handleQR)

	s.local("GET /api/state", s.handleState)

	// PC to PC: the sender's local actions and the receivers' LAN door.
	s.local("GET /api/peers", s.handlePeers)
	s.local("POST /api/peers/add", s.handlePeersAdd)
	s.local("POST /api/beam", s.handleBeamSend)
	s.local("GET /api/beam", s.handleBeamState)
	s.local("POST /api/beam/forget", s.handleBeamForget)
	s.local("POST /api/beam/offers/{id}/accept", s.handleBeamAccept)
	s.local("POST /api/beam/offers/{id}/refuse", s.handleBeamRefuse)
	s.local("POST /api/beam/link/join", s.handleBeamLinkJoin)
	s.local("POST /api/beam/link/leave", s.handleBeamLinkLeave)
	mux.HandleFunc("POST /api/beam/join", s.handleBeamJoin)
	mux.HandleFunc("POST /api/beam/offer", s.handleBeamOffer)
	mux.HandleFunc("GET /api/beam/offer/{id}", s.handleBeamOfferStatus)
	mux.HandleFunc("POST /api/beam/offer/{id}/files", s.handleBeamFiles)
	mux.HandleFunc("POST /api/beam/offer/{id}/file/{index}", s.handleBeamFilePart)
	mux.HandleFunc("GET /api/beam/offer/{id}/progress", s.handleBeamProgress)
	mux.HandleFunc("POST /api/beam/offer/{id}/finish", s.handleBeamFinish)
	s.local("POST /api/hotspot/start", s.handleHotspotStart)
	s.local("POST /api/hotspot/stop", s.handleHotspotStop)
	s.local("GET /api/hotspot/wifi.png", s.handleHotspotWiFiQR)
	s.local("POST /api/keepalive", s.handleKeepAlive)
	s.local("POST /api/pause-report", s.handlePauseReport)
	s.local("GET /api/diagnostics", s.handleDiagnostics)
	s.local("GET /api/diagnostics/report", s.handleDiagnosticsReport)
	s.local("POST /api/settings", s.handleSettings)
	s.local("POST /api/hotkeys/pause", s.handleHotkeysPause)
	s.local("POST /api/hotkeys/resume", s.handleHotkeysResume)
	s.local("POST /api/update/check", s.handleUpdateCheck)
	s.local("POST /api/update/apply", s.handleUpdateApply)
	s.local("GET /api/update/progress", s.handleUpdateProgress)
	s.local("POST /api/update/restart", s.handleUpdateRestart)
	s.local("POST /api/share/upload", s.handleShareUpload)
	s.local("POST /api/share/reset", s.handleShareReset)
	s.local("GET /api/received", s.handleReceived)
	s.local("POST /api/received/warm", s.handleReceivedWarm)
	s.local("POST /api/received/clear", s.handleClearReceived)
	s.local("POST /api/received/open", s.handleOpenFolder)
	s.local("POST /api/received/{id}/open", s.handleReceivedAction)
	s.local("POST /api/received/{id}/reveal", s.handleReceivedAction)
	s.local("POST /api/logs/open", s.handleOpenLog)
	s.local("GET /received/{id}", s.handleReceivedFile)

	// One QR per screenshot, not one per session: the tray uploads through
	// /api/drop and the popup draws the returned link.
	s.local("POST /api/drop", s.handleDropCreate)
	s.local("POST /api/drop/text", s.handleDropText)
	s.local("DELETE /api/drop/{id}", s.handleDropDelete)
	mux.HandleFunc("GET /d/{id}", s.handleDropPage)
	mux.HandleFunc("POST /d/{id}/scan", s.handleDropScan)
	mux.HandleFunc("POST /d/{id}/unlock", s.handleDropUnlock)
	s.local("GET /api/drop/{id}/status", s.handleDropStatus)
	mux.HandleFunc("GET /d/{id}/state", s.handleDropState)
	mux.HandleFunc("GET /d/{id}/photo", s.handleDropPhoto)
	mux.HandleFunc("GET /d/{id}/zip", s.handleDropZip)
	mux.HandleFunc("GET /d/{id}/qr.png", s.handleDropQR)
	mux.HandleFunc("POST /d/{id}/claim", s.handleDropClaim)
	mux.HandleFunc("POST /d/{id}/done", s.handleDropDone)
	mux.HandleFunc("POST /d/{id}/discard", s.handleDropDiscard)
	mux.HandleFunc("GET /drop.css", s.handleDropAsset("drop.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /drop.js", s.handleDropAsset("drop.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /dropzip.js", s.handleDropAsset("dropzip.js", "text/javascript; charset=utf-8"))

	// Phone to PC: the PC opens a disposable receive code, the phone scans
	// it and sends straight into the destination folder. One use, no PIN.
	s.local("POST /api/receive", s.handleReceiveCreate)
	s.local("DELETE /api/receive/{id}", s.handleReceiveCancel)
	s.local("GET /api/receive/{id}", s.handleReceiveState)
	s.local("GET /api/receive/{id}/events", s.handleReceiveEvents)
	s.local("GET /api/receive/{id}/qr.png", s.handleReceiveQR)
	s.local("GET /api/receive/{id}/preview", s.handleReceivePreview)
	s.local("POST /api/receive/{id}/save", s.handleReceiveSave)
	s.local("POST /api/receive/{id}/discard", s.handleReceiveDiscard)
	s.local("POST /api/folder", s.handleFolderPick)
	s.local("POST /api/security/pin", s.handleSecurityPIN)
	mux.HandleFunc("GET /r/{id}", s.handleReceivePage)
	mux.HandleFunc("POST /r/{id}/scan", s.handleReceiveScan)
	mux.HandleFunc("POST /r/{id}/unlock", s.handleReceiveUnlock)
	mux.HandleFunc("GET /r/{id}/state", s.handleReceivePageState)
	mux.HandleFunc("POST /r/{id}/send", s.handleReceiveSend)
	mux.HandleFunc("GET /receive.css", s.handleReceiveAsset("receive.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /receive.js", s.handleReceiveAsset("receive.js", "text/javascript; charset=utf-8"))

	// A phone that completed a receive code is linked to this PC. The stable
	// /phone page then sends without a new QR or PIN; the receive QR remains
	// the guest door and the only way to create a new link.
	mux.HandleFunc("GET /phone", s.handlePhonePage)
	mux.HandleFunc("GET /phone.css", s.handlePhoneAsset("phone.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /phone.js", s.handlePhoneAsset("phone.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /phone.webmanifest", s.handlePhoneManifest)
	mux.HandleFunc("GET /phone/sw.js", s.handlePhoneAsset("sw.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /api/phone", s.handlePhoneInfo)
	mux.HandleFunc("GET /api/phone/history", s.handlePhoneHistory)
	mux.HandleFunc("GET /phone/history", s.handlePhoneHistoryPage)
	mux.HandleFunc("GET /phone/history.css", s.handlePhoneAsset("history.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /phone/history.js", s.handlePhoneAsset("history.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("POST /api/phone/upload", s.handlePhoneUpload)
	mux.HandleFunc("POST /api/phone/chunk", s.handlePhoneChunk)
	mux.HandleFunc("GET /phone/share", s.handlePhoneShare)
	mux.HandleFunc("POST /api/phone/forget", s.handlePhoneForget)
	s.local("GET /api/phone/inbox", s.handlePhoneInbox)
	s.local("GET /api/pairs", s.handlePairs)
	s.local("DELETE /api/pairs/{id}", s.handlePairDelete)

	// The mobile page is four known files, so each one gets its content type
	// here. http.FileServer asked the operating system for MIME types, which
	// meant reading the Windows registry on every start for four extensions.
	for _, asset := range []struct{ path, file, contentType string }{
		{"GET /{$}", "index.html", "text/html; charset=utf-8"},
		{"GET /index.html", "index.html", "text/html; charset=utf-8"},
		{"GET /app.js", "app.js", "text/javascript; charset=utf-8"},
		{"GET /style.css", "style.css", "text/css; charset=utf-8"},
		{"GET /manifest.webmanifest", "manifest.webmanifest", "application/manifest+json"},
	} {
		asset := asset
		mux.HandleFunc(asset.path, func(w http.ResponseWriter, r *http.Request) {
			body, err := fs.ReadFile(handdrop.MobileFS, "frontend/mobile/"+asset.file)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			writeStatic(w, r, body, asset.contentType)
		})
	}

}
