//go:build windows

package update

import (
	"fmt"
	"syscall"
	"unsafe"
)

// The installer is executed with administrator rights, so the checksum alone
// answers "did this arrive intact?" but not "who produced it". When the build
// is signed, WinVerifyTrust answers the second question too. The structures
// below are the documented WinTrust layout; cbStruct tells the API how much of
// them to read.

var (
	wintrustDLL    = syscall.NewLazyDLL("wintrust.dll")
	winVerifyTrust = wintrustDLL.NewProc("WinVerifyTrust")
)

// WINTRUST_ACTION_GENERIC_VERIFY_V2.
var winTrustActionGenericVerifyV2 = syscall.GUID{
	Data1: 0x00AAC56B,
	Data2: 0xCD44,
	Data3: 0x11D0,
	Data4: [8]byte{0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE},
}

type wintrustFileInfo struct {
	cbStruct       uint32
	pcwszFilePath  *uint16
	hFile          syscall.Handle
	pgKnownSubject *syscall.GUID
}

type wintrustData struct {
	cbStruct            uint32
	pPolicyCallbackData uintptr
	pSIPClientData      uintptr
	dwUIChoice          uint32
	fdwRevocationChecks uint32
	dwUnionChoice       uint32
	pFile               uintptr
	dwStateAction       uint32
	hWVTStateData       syscall.Handle
	pwszURLReference    *uint16
	dwProvFlags         uint32
	dwUIContext         uint32
	pSignatureSettings  uintptr
}

const (
	wtdUIChoiceNone          = 2
	wtdRevocationCheckNone   = 0x10
	wtdCacheOnlyURLRetrieval = 0x1000
	wtdStateActionVerify     = 1
	wtdStateActionClose      = 2
	wtdChoiceFile            = 1

	trustENoSignature        = 0x800B0100
	trustESubjectFormUnknown = 0x800B0003
	trustEProviderUnknown    = 0x800B0001
)

// signatureState reports whether the file carries a signature this machine
// trusts. An unsigned installer is allowed: the published builds are unsigned
// today and the release checksum is the only guarantee, as SECURITY.md says.
// A signature that exists and does not verify is refused, because it means the
// file changed after it was signed.
func signatureState(path string) error {
	filePath, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	file := wintrustFileInfo{
		cbStruct:      uint32(unsafe.Sizeof(wintrustFileInfo{})),
		pcwszFilePath: filePath,
	}
	data := wintrustData{
		cbStruct:            uint32(unsafe.Sizeof(wintrustData{})),
		dwUIChoice:          wtdUIChoiceNone,
		fdwRevocationChecks: wtdRevocationCheckNone,
		dwUnionChoice:       wtdChoiceFile,
		pFile:               uintptr(unsafe.Pointer(&file)),
		dwStateAction:       wtdStateActionVerify,
		// No network lookup: an update must work on a LAN without internet,
		// and a revocation fetch would turn a slow link into a failed update.
		dwProvFlags: wtdCacheOnlyURLRetrieval,
	}
	defer func() {
		data.dwStateAction = wtdStateActionClose
		_, _, _ = winVerifyTrust.Call(0,
			uintptr(unsafe.Pointer(&winTrustActionGenericVerifyV2)),
			uintptr(unsafe.Pointer(&data)))
	}()

	result, _, _ := winVerifyTrust.Call(0,
		uintptr(unsafe.Pointer(&winTrustActionGenericVerifyV2)),
		uintptr(unsafe.Pointer(&data)))
	switch uint32(result) {
	case 0, trustENoSignature, trustESubjectFormUnknown, trustEProviderUnknown:
		return nil
	default:
		return fmt.Errorf("WinVerifyTrust returned 0x%08x", uint32(result))
	}
}
