//go:build windows

package win32

import (
	"math"
	"sync"
	"syscall"
	"unsafe"
)

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

// BorderOverlay renders a click-through, anti-aliased rounded border around a target rectangle.
type BorderOverlay struct {
	mu      sync.Mutex
	hwnd    HWND
	visible bool
}

var overlayClassOnce sync.Once

const overlayClassName = "FrameFlowBorderOverlay"

// NewBorderOverlay creates the hidden layered overlay window. Must be called on the UI/message-pump thread.
func NewBorderOverlay() *BorderOverlay {
	inst := GetModuleHandle()
	overlayClassOnce.Do(func() {
		cn, _ := syscall.UTF16PtrFromString(overlayClassName)
		wc := WNDCLASSEXW{
			CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
			LpfnWndProc:   syscall.NewCallback(func(hwnd uintptr, msg uint32, w, l uintptr) uintptr { return DefWindowProc(HWND(hwnd), msg, w, l) }),
			HInstance:     inst,
			LpszClassName: cn,
		}
		RegisterClassEx(&wc)
	})

	exStyle := uint32(WS_EX_LAYERED | WS_EX_TRANSPARENT | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE | WS_EX_TOPMOST)
	hwnd := CreateWindowEx(exStyle, overlayClassName, "", WS_POPUP, 0, 0, 1, 1, 0, 0, inst)
	return &BorderOverlay{hwnd: hwnd}
}

// Hide hides the border overlay.
func (o *BorderOverlay) Hide() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.hwnd == 0 || !o.visible {
		return
	}
	ShowWindow(o.hwnd, SW_HIDE)
	o.visible = false
}

// Destroy destroys the overlay window.
func (o *BorderOverlay) Destroy() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.hwnd != 0 {
		DestroyWindow(o.hwnd)
		o.hwnd = 0
		o.visible = false
	}
}

// Update positions and renders the anti-aliased rounded border around rect.
func (o *BorderOverlay) Update(rect RECT, width int, radius int, hexColor string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.hwnd == 0 {
		return
	}
	if width <= 0 || rect.Width() <= 0 || rect.Height() <= 0 {
		if o.visible {
			ShowWindow(o.hwnd, SW_HIDE)
			o.visible = false
		}
		return
	}

	// Expand slightly so the border sits cleanly around the window edge
	pad := width
	x := rect.Left - int32(pad)
	y := rect.Top - int32(pad)
	w := rect.Width() + int32(pad*2)
	h := rect.Height() + int32(pad*2)

	if w <= 0 || h <= 0 {
		return
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return
	}
	defer procDeleteDC.Call(memDC)

	bi := bitmapInfo{
		BmiHeader: bitmapInfoHeader{
			BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			BiWidth:       w,
			BiHeight:      -h, // top-down DIB
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: 0, // BI_RGB
		},
	}

	var bits unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bi)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbmp == 0 || bits == nil {
		return
	}
	defer procDeleteObject.Call(hbmp)

	oldBmp, _, _ := procSelectObject.Call(memDC, hbmp)
	defer procSelectObject.Call(memDC, oldBmp)

	// Render SDF anti-aliased rounded border into pixel buffer
	pixels := unsafe.Slice((*uint32)(bits), int(w)*int(h))
	argb := ParseHexColorARGB(hexColor)
	cr := byte((argb >> 16) & 0xFF)
	cg := byte((argb >> 8) & 0xFF)
	cb := byte(argb & 0xFF)

	renderRoundedBorder(pixels, int(w), int(h), float64(pad), float64(width), float64(radius), cr, cg, cb)

	ptDst := POINT{X: x, Y: y}
	sz := SIZE{CX: w, CY: h}
	ptSrc := POINT{X: 0, Y: 0}
	blend := blendFunction{
		BlendOp:             AC_SRC_OVER,
		BlendFlags:          0,
		SourceConstantAlpha: 255,
		AlphaFormat:         AC_SRC_ALPHA,
	}

	_, _, _ = procUpdateLayeredWindow.Call(
		uintptr(o.hwnd),
		screenDC,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		memDC,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ULW_ALPHA,
	)

	if !o.visible {
		ShowWindow(o.hwnd, SW_SHOWNOACTIVATE)
		o.visible = true
	}
	SetWindowPos(o.hwnd, HWND_TOPMOST, x, y, w, h, SWP_NOACTIVATE|SWP_SHOWWINDOW)
}

// renderRoundedBorder draws an anti-aliased rounded rectangle stroke using a signed distance field.
// Only the border band rows/columns are computed for speed.
func renderRoundedBorder(pixels []uint32, w, h int, pad, strokeWidth, radius float64, r, g, b byte) {
	// Inner box half-extents centered at (cx, cy)
	cx := float64(w) * 0.5
	cy := float64(h) * 0.5
	// The border sits around [pad .. w-pad] x [pad .. h-pad]
	halfW := float64(w)*0.5 - pad + strokeWidth*0.5
	halfH := float64(h)*0.5 - pad + strokeWidth*0.5

	maxR := math.Min(halfW, halfH)
	if radius > maxR {
		radius = maxR
	}
	if radius < 0 {
		radius = 0
	}

	bx := halfW - radius
	by := halfH - radius
	halfStroke := strokeWidth * 0.5
	margin := int(math.Ceil(pad + strokeWidth + radius + 2))

	for py := 0; py < h; py++ {
		// Skip interior rows that are strictly inside the hollow center
		inMiddleY := py > margin && py < h-margin
		dy := math.Abs(float64(py)+0.5-cy) - by
		qy := math.Max(dy, 0)

		rowOff := py * w
		for px := 0; px < w; px++ {
			if inMiddleY && px > margin && px < w-margin {
				// Fast skip hollow interior
				px = w - margin - 1
				continue
			}

			dx := math.Abs(float64(px)+0.5-cx) - bx
			qx := math.Max(dx, 0)

			// Signed distance to the rounded rectangle centerline
			dist := math.Sqrt(qx*qx+qy*qy) + math.Min(math.Max(dx, dy), 0) - radius
			// Distance from stroke band
			dStroke := math.Abs(dist) - halfStroke

			// Anti-aliased coverage in [0, 1]
			alphaF := 0.5 - dStroke
			if alphaF <= 0 {
				continue
			}
			if alphaF > 1 {
				alphaF = 1
			}
			a := uint32(alphaF * 255.0)
			// Premultiplied BGRA
			pr := (uint32(r) * a) / 255
			pg := (uint32(g) * a) / 255
			pb := (uint32(b) * a) / 255
			pixels[rowOff+px] = (a << 24) | (pr << 16) | (pg << 8) | pb
		}
	}
}
