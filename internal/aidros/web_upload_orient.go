package aidros

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
)

const (
	maxImageDim      = 1568
	imageJPEGQuality = 88
)

func prepareImageForModel(raw []byte, mime string) ([]byte, string) {
	orient := 0
	if mime == "image/jpeg" {
		orient = exifOrientation(raw)
	}
	needOrient := orient >= 2 && orient <= 8

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return raw, mime
	}
	b := src.Bounds()
	needResize := b.Dx() > maxImageDim || b.Dy() > maxImageDim
	if !needOrient && !needResize {
		return raw, mime
	}

	img := src
	if needOrient {
		img = applyOrientation(img, orient)
	}
	if img.Bounds().Dx() > maxImageDim || img.Bounds().Dy() > maxImageDim {
		img = scaleDownToMax(img, maxImageDim)
	}

	var buf bytes.Buffer
	if mime == "image/png" {
		if err := png.Encode(&buf, img); err != nil {
			return raw, mime
		}
		return buf.Bytes(), "image/png"
	}
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: imageJPEGQuality}); err != nil {
		return raw, mime
	}
	return buf.Bytes(), "image/jpeg"
}

func toNRGBA(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok {
		return n
	}
	b := src.Bounds()
	n := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(n, n.Bounds(), src, b.Min, draw.Src)
	return n
}

func scaleDownToMax(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		return src
	}
	scale := float64(maxDim) / float64(w)
	if h > w {
		scale = float64(maxDim) / float64(h)
	}
	nw := int(math.Round(float64(w) * scale))
	nh := int(math.Round(float64(h) * scale))
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	s := toNRGBA(src)
	dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for dy := 0; dy < nh; dy++ {
		sy0 := dy * h / nh
		sy1 := (dy + 1) * h / nh
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for dx := 0; dx < nw; dx++ {
			sx0 := dx * w / nw
			sx1 := (dx + 1) * w / nw
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var r, g, bl, a, cnt uint64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					i := s.PixOffset(s.Rect.Min.X+sx, s.Rect.Min.Y+sy)
					r += uint64(s.Pix[i])
					g += uint64(s.Pix[i+1])
					bl += uint64(s.Pix[i+2])
					a += uint64(s.Pix[i+3])
					cnt++
				}
			}
			di := dst.PixOffset(dx, dy)
			dst.Pix[di] = byte(r / cnt)
			dst.Pix[di+1] = byte(g / cnt)
			dst.Pix[di+2] = byte(bl / cnt)
			dst.Pix[di+3] = byte(a / cnt)
		}
	}
	return dst
}

func exifOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 0
	}
	pos := 2
	for pos+4 <= len(b) {
		if b[pos] != 0xFF {
			return 0
		}
		marker := b[pos+1]
		if marker == 0xDA || marker == 0xD9 {
			return 0
		}
		segLen := int(binary.BigEndian.Uint16(b[pos+2 : pos+4]))
		if segLen < 2 || pos+2+segLen > len(b) {
			return 0
		}
		seg := b[pos+4 : pos+2+segLen]
		if marker == 0xE1 && len(seg) >= 6 && string(seg[:6]) == "Exif\x00\x00" {
			return exifOrientationFromTIFF(seg[6:])
		}
		pos += 2 + segLen
	}
	return 0
}

func exifOrientationFromTIFF(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	if bo.Uint16(t[2:4]) != 0x002A {
		return 0
	}
	ifdOff := int(bo.Uint32(t[4:8]))
	if ifdOff < 8 || ifdOff+2 > len(t) {
		return 0
	}
	n := int(bo.Uint16(t[ifdOff : ifdOff+2]))
	entry := ifdOff + 2
	for i := 0; i < n; i++ {
		if entry+12 > len(t) {
			return 0
		}
		tag := bo.Uint16(t[entry : entry+2])
		if tag == 0x0112 {
			return int(bo.Uint16(t[entry+8 : entry+10]))
		}
		entry += 12
	}
	return 0
}

func applyOrientation(src image.Image, orient int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	swap := orient >= 5
	dw, dh := w, h
	if swap {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			var nx, ny int
			switch orient {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			default:
				nx, ny = x, y
			}
			dst.Set(nx, ny, c)
		}
	}
	return dst
}
