//go:build windows

// Package folderpicker opens the native Windows folder chooser. It is kept
// out of the native-tray build tag because the web app also uses it in an
// ordinary server build.
package folderpicker

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var ErrCancelled = errors.New("folder selection cancelled")

var (
	shell32 = syscall.NewLazyDLL("shell32.dll")
	ole32   = syscall.NewLazyDLL("ole32.dll")
	user32  = syscall.NewLazyDLL("user32.dll")

	procSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	procSHCreateItemFromName = shell32.NewProc("SHCreateItemFromParsingName")
	procCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
	procCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	procCoUninitialize       = ole32.NewProc("CoUninitialize")
	procCoCreateInstance     = ole32.NewProc("CoCreateInstance")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
)

const (
	bifReturnOnlyFSDirs = 0x00000001
	bifEditBox          = 0x00000010
	bifNewDialogStyle   = 0x00000040
	bifShareable        = 0x00008000
	coinitApartment     = 0x00000002

	clsctxInprocServer = 0x00000001
	fosPickFolders     = 0x00000020
	fosForceFilesystem = 0x00000040
	fosNoChangeDir     = 0x00000008
	fosPathMustExist   = 0x00000800
	sigdnFilesysPath   = 0x80058000

	// HRESULT_FROM_WIN32(ERROR_CANCELLED).
	hresultCancelled = -2147023673 // 0x800704C7 as int32
)

var (
	clsidFileOpenDialog = syscall.GUID{
		Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE,
		Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7},
	}
	iidFileOpenDialog = syscall.GUID{
		Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768,
		Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60},
	}
	iidShellItem = syscall.GUID{
		Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE,
		Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE},
	}
)

// browseInfo mirrors BROWSEINFOW, used only if the modern dialog cannot be
// created. The callback and image fields are unused but must remain in the
// struct so the Windows ABI sees the right layout.
type browseInfo struct {
	owner        uintptr
	root         uintptr
	displayName  *uint16
	title        *uint16
	flags        uint32
	callback     uintptr
	callbackData uintptr
	image        int32
}

// comObject is a raw COM interface pointer. Its first word points at the
// interface vtable; methods are called in declaration order.
type comObject struct {
	ptr unsafe.Pointer
}

func (object comObject) method(index uintptr) uintptr {
	vtable := *(*unsafe.Pointer)(object.ptr)
	entry := unsafe.Add(vtable, index*unsafe.Sizeof(uintptr(0)))
	return *(*uintptr)(entry)
}

func (object comObject) call(index int, args ...uintptr) int32 {
	method := object.method(uintptr(index))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(object.ptr))
	all = append(all, args...)
	result, _, _ := syscall.SyscallN(method, all...)
	return int32(result)
}

func (object comObject) release() {
	if object.ptr != nil {
		object.call(2)
	}
}

// Pick opens the native Explorer-style folder browser. The window has the
// familiar navigation pane and a "Select Folder" confirmation button.
func Pick(initial string) (string, error) {
	// COM and the shell dialog are thread-affine. Keep this goroutine on one
	// OS thread while the modal dialog is open.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	initialized := false
	if result, _, _ := procCoInitializeEx.Call(0, coinitApartment); int32(result) >= 0 {
		initialized = true
	}
	if initialized {
		defer procCoUninitialize.Call()
	}

	path, err, cancelled := pickModern(initial)
	if cancelled {
		return "", ErrCancelled
	}
	if err == nil && path != "" {
		return path, nil
	}

	// A machine can have the shell but not the modern dialog (or COM can be
	// in an unexpected apartment). The classic picker is still native and
	// works; only a deliberate cancel stops the chain.
	path, classicErr := pickClassic(initial)
	if classicErr != nil {
		if errors.Is(classicErr, ErrCancelled) {
			return "", ErrCancelled
		}
		if err != nil {
			return "", fmt.Errorf("folder chooser: %w", err)
		}
		return "", classicErr
	}
	return path, nil
}

func pickModern(initial string) (string, error, bool) {
	var dialog unsafe.Pointer
	result, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidFileOpenDialog)),
		uintptr(unsafe.Pointer(&dialog)),
	)
	if int32(result) < 0 || dialog == nil {
		return "", fmt.Errorf("CoCreateInstance: 0x%08x", uint32(result)), false
	}
	object := comObject{ptr: dialog}
	defer object.release()

	if initial != "" {
		if initialPath, pathErr := syscall.UTF16PtrFromString(initial); pathErr == nil {
			var folderItem unsafe.Pointer
			created, _, _ := procSHCreateItemFromName.Call(
				uintptr(unsafe.Pointer(initialPath)),
				0,
				uintptr(unsafe.Pointer(&iidShellItem)),
				uintptr(unsafe.Pointer(&folderItem)),
			)
			if int32(created) >= 0 && folderItem != nil {
				object.call(12, uintptr(folderItem)) // SetFolder
				comObject{ptr: folderItem}.release()
			}
		}
	}

	title, err := syscall.UTF16PtrFromString("Choose where FotoShare saves received photos")
	if err != nil {
		return "", err, false
	}
	_ = object.call(17, uintptr(unsafe.Pointer(title))) // SetTitle
	options := uint32(fosPickFolders | fosForceFilesystem | fosPathMustExist | fosNoChangeDir)
	object.call(9, uintptr(options)) // SetOptions

	owner, _, _ := procGetForegroundWindow.Call()
	show := object.call(3, owner) // IModalWindow::Show
	if show == hresultCancelled {
		return "", ErrCancelled, true
	}
	if show < 0 {
		return "", fmt.Errorf("the folder dialog failed: 0x%08x", uint32(show)), false
	}

	var item unsafe.Pointer
	result = uintptr(object.call(20, uintptr(unsafe.Pointer(&item)))) // GetResult
	if int32(result) < 0 || item == nil {
		return "", fmt.Errorf("the folder dialog returned no folder: 0x%08x", uint32(result)), false
	}
	selected := comObject{ptr: item}
	defer selected.release()

	var display *uint16
	result = uintptr(selected.call(5, sigdnFilesysPath, uintptr(unsafe.Pointer(&display))))
	if int32(result) < 0 || display == nil {
		return "", fmt.Errorf("GetDisplayName: 0x%08x", uint32(result)), false
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(display)))

	path := syscall.UTF16ToString(unsafe.Slice(display, 32*1024))
	if path == "" {
		return "", ErrCancelled, true
	}
	return path, nil, false
}

// pickClassic is the fallback SHBrowseForFolder path. It uses the same native
// shell but an older tree-view layout.
func pickClassic(initial string) (string, error) {
	_ = initial

	title, err := syscall.UTF16PtrFromString("Choose where FotoShare saves received photos")
	if err != nil {
		return "", err
	}
	display := make([]uint16, syscall.MAX_PATH)
	owner, _, _ := procGetForegroundWindow.Call()
	info := browseInfo{
		owner:       owner,
		displayName: &display[0],
		title:       title,
		flags:       bifReturnOnlyFSDirs | bifEditBox | bifNewDialogStyle | bifShareable,
	}

	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&info)))
	if pidl == 0 {
		return "", ErrCancelled
	}
	defer procCoTaskMemFree.Call(pidl)

	path := make([]uint16, syscall.MAX_PATH)
	ok, _, pathErr := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&path[0])))
	if ok == 0 {
		return "", pathErr
	}
	selected := syscall.UTF16ToString(path)
	if selected == "" {
		return "", ErrCancelled
	}
	return selected, nil
}
