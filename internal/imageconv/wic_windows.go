//go:build windows

package imageconv

// HEIC previews without an external tool.
//
// Windows ships an imaging stack (WIC) and, when the free "HEIF Image
// Extension" is present, it decodes HEIC/HEIF itself. Phone photos are the
// main traffic this app carries, so a machine with no heif-convert, magick or
// ffmpeg should still show a thumbnail instead of a placeholder. The Windows
// codec is asked first; the command-line converters remain the fallback for
// machines without the extension, and their error text is unchanged.
//
// The decoded frame is turned into the same JPEG the external converters
// produce, so orientation normalisation and caching downstream do not need to
// know which path ran.

import (
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	ole32WIC                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeExWIC   = ole32WIC.NewProc("CoInitializeEx")
	procCoUninitializeWIC   = ole32WIC.NewProc("CoUninitialize")
	procCoCreateInstanceWIC = ole32WIC.NewProc("CoCreateInstance")
)

var (
	clsidWICImagingFactory = syscall.GUID{
		Data1: 0xCACAF262, Data2: 0x9370, Data3: 0x4615,
		Data4: [8]byte{0xA1, 0x3B, 0x9F, 0x55, 0x39, 0xDA, 0x4C, 0x0A},
	}
	iidWICImagingFactory = syscall.GUID{
		Data1: 0xEC5EC8A9, Data2: 0xC395, Data3: 0x4314,
		Data4: [8]byte{0x9C, 0x77, 0x54, 0xD7, 0xA9, 0x35, 0xFF, 0x70},
	}
)

// WIC pixel formats are GUIDs, compared as bytes. They share one prefix and
// differ only in the last byte: 0x0C for 24bppBGR, 0x0E for 32bppBGR and
// 0x0F for 32bppBGRA (wincodec.h).
var (
	format24bppBGR = [16]byte{
		0x24, 0xC3, 0xDD, 0x6F, 0x03, 0x4E, 0xFE, 0x4B,
		0xB1, 0x85, 0x3D, 0x77, 0x76, 0x8D, 0xC9, 0x0C,
	}
	format32bppBGR = [16]byte{
		0x24, 0xC3, 0xDD, 0x6F, 0x03, 0x4E, 0xFE, 0x4B,
		0xB1, 0x85, 0x3D, 0x77, 0x76, 0x8D, 0xC9, 0x0E,
	}
	format32bppBGRA = [16]byte{
		0x24, 0xC3, 0xDD, 0x6F, 0x03, 0x4E, 0xFE, 0x4B,
		0xB1, 0x85, 0x3D, 0x77, 0x76, 0x8D, 0xC9, 0x0F,
	}
)

const (
	clsctxInprocServerWIC = 0x1
	coinitApartment       = 0x2
	genericRead           = 0x80000000
	wicDecodeOnDemand     = 0
)

// wicObject is a raw COM interface pointer: its first word points at the
// interface vtable, and methods are called in declaration order.
type wicObject struct {
	ptr unsafe.Pointer
}

func (o wicObject) method(index uintptr) uintptr {
	vtable := *(*unsafe.Pointer)(o.ptr)
	entry := unsafe.Add(vtable, index*unsafe.Sizeof(uintptr(0)))
	return *(*uintptr)(entry)
}

func (o wicObject) call(index int, args ...uintptr) int32 {
	method := o.method(uintptr(index))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(o.ptr))
	all = append(all, args...)
	result, _, _ := syscall.SyscallN(method, all...)
	return int32(result)
}

// wicFailure separates "this machine has no codec for that file" from a real
// failure. The HEIF container is handled by the free HEIF Image Extension, but
// HEVC still needs the HEVC Video Extension; without it the decoder answers
// MF_E_TOPO_CODEC_NOT_FOUND (0xC00D5212). That is a supported configuration and
// must fall through to the command-line converters, not look like a bug.
func wicFailure(step string, code uint32) error {
	switch code {
	case 0xC00D5212, // MF_E_TOPO_CODEC_NOT_FOUND
		0x88982F50, // WINCODEC_ERR_COMPONENTNOTFOUND
		0x88982F61: // WINCODEC_ERR_UNSUPPORTEDPIXELFORMAT
		return ErrUnavailable
	}
	return fmt.Errorf("WIC %s: 0x%08x", step, code)
}

func (o wicObject) release() {
	if o.ptr != nil {
		o.call(2)
	}
}

// nativeAvailable reports whether this process can ask the operating system
// to decode still images at all. The HEIF codec itself is checked the first
// time a file is converted, so a missing extension costs one failed call and
// then falls through to the command-line tools.
func nativeAvailable() bool {
	return runtime.GOOS == "windows"
}

// convertNative decodes src through WIC and writes a JPEG to dst. It returns
// ErrUnavailable when the system has no decoder for the format, which is the
// signal to try an external converter instead.
func convertNative(src, dst string) error {
	if !nativeAvailable() {
		return ErrUnavailable
	}

	// COM is apartment-threaded: keep this goroutine on one OS thread for the
	// whole call, and only uninitialise what this call initialised.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	result, _, _ := procCoInitializeExWIC.Call(0, coinitApartment)
	if int32(result) < 0 && uint32(result) != 0x80010106 { // RPC_E_CHANGED_MODE is usable
		return fmt.Errorf("ole32 CoInitializeEx: 0x%08x", uint32(result))
	}
	if int32(result) >= 0 {
		defer procCoUninitializeWIC.Call()
	}

	var factory unsafe.Pointer
	result, _, _ = procCoCreateInstanceWIC.Call(
		uintptr(unsafe.Pointer(&clsidWICImagingFactory)),
		0,
		clsctxInprocServerWIC,
		uintptr(unsafe.Pointer(&iidWICImagingFactory)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if int32(result) < 0 || factory == nil {
		return fmt.Errorf("WIC factory: 0x%08x", uint32(result))
	}
	imaging := wicObject{ptr: factory}
	defer imaging.release()

	path, err := syscall.UTF16PtrFromString(src)
	if err != nil {
		return err
	}

	// IWICImagingFactory::CreateDecoderFromFilename
	var decoder unsafe.Pointer
	result, _, _ = imaging.callRaw(3, uintptr(unsafe.Pointer(path)), 0, genericRead, wicDecodeOnDemand,
		uintptr(unsafe.Pointer(&decoder)))
	if int32(result) < 0 || decoder == nil {
		// This is what a machine without the HEIF extension answers: the file
		// is fine, the codec is missing. Not an error the caller should show.
		return ErrUnavailable
	}
	image0 := wicObject{ptr: decoder}
	defer image0.release()

	// IWICBitmapDecoder::GetFrame
	var frame unsafe.Pointer
	result, _, _ = image0.callRaw(13, 0, uintptr(unsafe.Pointer(&frame)))
	if int32(result) < 0 || frame == nil {
		return fmt.Errorf("WIC frame: 0x%08x", uint32(result))
	}
	decoded := wicObject{ptr: frame}
	defer decoded.release()

	source := decoded
	var converter wicObject

	var width, height int32
	// IWICBitmapSource::GetSize
	if code, _, _ := source.callRaw(3, uintptr(unsafe.Pointer(&width)), uintptr(unsafe.Pointer(&height))); int32(code) < 0 {
		return fmt.Errorf("WIC size: 0x%08x", uint32(code))
	}
	if width <= 0 || height <= 0 {
		return errors.New("WIC reported an empty image")
	}

	// The HEIF decoder hands back 32bppBGR, which is already a layout this
	// function can write; anything else is converted to 32bppBGRA first rather
	// than guessed at.
	var format [16]byte
	// IWICBitmapSource::GetPixelFormat
	if code, _, _ := source.callRaw(4, uintptr(unsafe.Pointer(&format))); int32(code) < 0 {
		return fmt.Errorf("WIC pixel format: 0x%08x", uint32(code))
	}

	bytesPerPixel := 4
	switch format {
	case format32bppBGR, format32bppBGRA:
		// Read as-is.
	case format24bppBGR:
		bytesPerPixel = 3
	default:
		// IWICImagingFactory::CreateFormatConverter
		var rawConverter unsafe.Pointer
		if code, _, _ := imaging.callRaw(10, uintptr(unsafe.Pointer(&rawConverter))); int32(code) < 0 || rawConverter == nil {
			return fmt.Errorf("WIC format converter: 0x%08x", uint32(code))
		}
		converter = wicObject{ptr: rawConverter}
		defer converter.release()
		target := format32bppBGRA
		// IWICFormatConverter::Initialize
		if code, _, _ := converter.callRaw(9, uintptr(unsafe.Pointer(source.ptr)),
			uintptr(unsafe.Pointer(&target)), 0, 0, 0, 0); int32(code) < 0 {
			return fmt.Errorf("WIC initialise converter: 0x%08x (frame format %x)", uint32(code), format)
		}
		source = converter
		if code, _, _ := source.callRaw(3, uintptr(unsafe.Pointer(&width)), uintptr(unsafe.Pointer(&height))); int32(code) < 0 {
			return fmt.Errorf("WIC converted size: 0x%08x", uint32(code))
		}
		if width <= 0 || height <= 0 {
			return errors.New("WIC reported an empty converted image")
		}
	}

	stride := int(width) * bytesPerPixel
	buffer := make([]byte, stride*int(height))
	// IWICBitmapSource::CopyPixels
	if code, _, _ := source.callRaw(7, 0, uintptr(stride), uintptr(len(buffer)),
		uintptr(unsafe.Pointer(&buffer[0]))); int32(code) < 0 {
		return wicFailure("copy pixels", uint32(code))
	}

	picture := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	for y := 0; y < int(height); y++ {
		row := buffer[y*stride:]
		target := picture.Pix[y*picture.Stride:]
		for x := 0; x < int(width); x++ {
			pixel := row[x*bytesPerPixel:]
			blue, green, red := pixel[0], pixel[1], pixel[2]
			target[x*4] = red
			target[x*4+1] = green
			target[x*4+2] = blue
			target[x*4+3] = 0xFF
		}
	}

	handle, err := os.Create(dst)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(handle, picture, &jpeg.Options{Quality: 92}); err != nil {
		handle.Close()
		os.Remove(dst)
		return err
	}
	return handle.Close()
}

// callRaw is call with a raw vtable index, used where the object is typed by
// the interface it implements rather than by a concrete name.
func (o wicObject) callRaw(index int, args ...uintptr) (uintptr, uintptr, error) {
	method := o.method(uintptr(index))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(o.ptr))
	all = append(all, args...)
	return syscall.SyscallN(method, all...)
}
