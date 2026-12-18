//go:build windows

package screenshot

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"syscall"
	"unsafe"
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	gdi32                  = syscall.NewLazyDLL("gdi32.dll")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procBitBlt             = gdi32.NewProc("BitBlt")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

func CapturePNG() ([]byte, int, int, error) {
	const (
		smCxScreen   = 0
		smCyScreen   = 1
		srcCopy      = 0x00CC0020
		dibRgbColors = 0
	)
	widthRaw, _, _ := procGetSystemMetrics.Call(smCxScreen)
	heightRaw, _, _ := procGetSystemMetrics.Call(smCyScreen)
	width, height := int(widthRaw), int(heightRaw)
	if width <= 0 || height <= 0 {
		return nil, 0, 0, errors.New("invalid screen size")
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, 0, 0, errors.New("GetDC failed")
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, 0, 0, errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memDC)

	info := bitmapInfo{}
	info.Header.Size = uint32(unsafe.Sizeof(info.Header))
	info.Header.Width = int32(width)
	info.Header.Height = -int32(height)
	info.Header.Planes = 1
	info.Header.BitCount = 32
	info.Header.Compression = 0

	var bits unsafe.Pointer
	bitmap, _, createErr := procCreateDIBSection.Call(
		screenDC,
		uintptr(unsafe.Pointer(&info)),
		dibRgbColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if bitmap == 0 || bits == nil {
		return nil, 0, 0, fmt.Errorf("CreateDIBSection failed: %v", createErr)
	}
	defer procDeleteObject.Call(bitmap)

	oldObject, _, selectErr := procSelectObject.Call(memDC, bitmap)
	if oldObject == 0 {
		return nil, 0, 0, fmt.Errorf("SelectObject failed: %v", selectErr)
	}
	bitBltOK, _, bitBltErr := procBitBlt.Call(
		memDC,
		0,
		0,
		uintptr(width),
		uintptr(height),
		screenDC,
		0,
		0,
		srcCopy,
	)
	procSelectObject.Call(memDC, oldObject)
	if bitBltOK == 0 {
		return nil, 0, 0, fmt.Errorf("BitBlt failed: %v", bitBltErr)
	}

	pixelBytes := unsafe.Slice((*byte)(bits), width*height*4)
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < width*height; i++ {
		img.Pix[i*4] = pixelBytes[i*4+2]
		img.Pix[i*4+1] = pixelBytes[i*4+1]
		img.Pix[i*4+2] = pixelBytes[i*4]
		img.Pix[i*4+3] = 255
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), width, height, nil
}
