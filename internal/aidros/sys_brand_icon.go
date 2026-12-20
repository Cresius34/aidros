package aidros

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
)

const trayIconSize = 32

var (
	brandBlack = color.RGBA{0x00, 0x00, 0x00, 0xff}
	brandWhite = color.RGBA{0xff, 0xff, 0xff, 0xff}
	brandClear = color.RGBA{0, 0, 0, 0}
)

const (
	marqueCentre    = 6.0
	marqueRayonExt  = 4.70
	marqueRayonInt  = 2.70
	marqueTeteRayon = 1.02
	marqueBecRayon  = 0.62
)

var marqueTetes = []float64{-60, 60, 180}

func marqueDisques() (anneauCentre, anneauRayonExt, anneauEpaisseur float64, disques [][3]float64) {
	anneauCentre = marqueCentre
	anneauRayonExt = marqueRayonExt
	anneauEpaisseur = marqueRayonExt - marqueRayonInt
	for _, deg := range marqueTetes {
		r := deg * math.Pi / 180
		cosr, sinr := math.Cos(r), math.Sin(r)
		cx, cy := marqueCentre+marqueRayonExt*cosr, marqueCentre+marqueRayonExt*sinr
		disques = append(disques, [3]float64{cx, cy, marqueTeteRayon})
		bx := cx - marqueRayonExt*0.22*sinr
		by := cy + marqueRayonExt*0.22*cosr
		disques = append(disques, [3]float64{bx, by, marqueBecRayon})
	}
	return
}

func marqueMotif(gx, gy float64) bool {
	c, rExt, e, disques := marqueDisques()
	rInt := rExt - e
	if d2 := (gx-c)*(gx-c) + (gy-c)*(gy-c); d2 <= rExt*rExt && d2 >= rInt*rInt {
		return true
	}
	for _, d := range disques {
		if hx, hy := gx-d[0], gy-d[1]; hx*hx+hy*hy <= d[2]*d[2] {
			return true
		}
	}
	return false
}

func brandIconImage(n int, bg, fg color.RGBA) *image.RGBA {
	const r = 2.0
	outside := func(gx, gy float64) bool {
		corner := func(cx, cy float64) bool {
			dx, dy := gx-cx, gy-cy
			return dx*dx+dy*dy > r*r
		}
		switch {
		case gx < r && gy < r:
			return corner(r, r)
		case gx > 12-r && gy < r:
			return corner(12-r, r)
		case gx < r && gy > 12-r:
			return corner(r, 12-r)
		case gx > 12-r && gy > 12-r:
			return corner(12-r, 12-r)
		}
		return false
	}
	const ss = 4
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	scale := float64(n) / 12
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					gx := (float64(x) + (float64(sx)+0.5)/ss) / scale
					gy := (float64(y) + (float64(sy)+0.5)/ss) / scale
					if outside(gx, gy) {
						continue
					}
					c := bg
					if marqueMotif(gx, gy) {
						c = fg
					}
					ca := float64(c.A) / 255
					r += float64(c.R) * ca
					g += float64(c.G) * ca
					b += float64(c.B) * ca
					a += ca
				}
			}
			const total = ss * ss
			img.SetRGBA(x, y, color.RGBA{uint8(r/total + 0.5), uint8(g/total + 0.5), uint8(b/total + 0.5), uint8(a*255/total + 0.5)})
		}
	}
	return img
}

var brandIconSizes = map[int]bool{16: true, 32: true, 48: true, 64: true, 96: true, 128: true, 192: true, 256: true, 512: true}

func encodePNG(img *image.RGBA) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func BrandIconPNG(n int) []byte { return encodePNG(brandIconImage(n, brandBlack, brandWhite)) }

func nombre(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func marqueSVGInline() string {
	c, rExt, e, disques := marqueDisques()
	rInt := rExt - e
	var b strings.Builder
	fmt.Fprintf(&b, "<circle cx=%q cy=%q r=%q fill=%q stroke=%q stroke-width=%q/>",
		nombre(c), nombre(c), nombre((rExt+rInt)/2), "none", "currentColor", nombre(e))
	for _, d := range disques {
		fmt.Fprintf(&b, "<circle cx=%q cy=%q r=%q fill=%q/>",
			nombre(d[0]), nombre(d[1]), nombre(d[2]), "currentColor")
	}
	return b.String()
}

func marqueSVG() string {
	c, rExt, e, disques := marqueDisques()
	rInt := rExt - e
	var b strings.Builder
	b.WriteString(`<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 12 12'>`)
	b.WriteString(`<rect width='12' height='12' rx='2' ry='2' fill='%23000'/>`)
	fmt.Fprintf(&b, "<circle cx='%s' cy='%s' r='%s' fill='none' stroke='%%23fff' stroke-width='%s'/>",
		nombre(c), nombre(c), nombre((rExt+rInt)/2), nombre(e))
	for _, d := range disques {
		fmt.Fprintf(&b, "<circle cx='%s' cy='%s' r='%s' fill='%%23fff'/>",
			nombre(d[0]), nombre(d[1]), nombre(d[2]))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func BrandMarqueSVG() string { return marqueSVG() }

func BrandMarqueSVGInline() string { return marqueSVGInline() }

//lint:ignore U1000 utilisée par sys_tray_darwin.go, invisible sans CGO/macOS
func brandTemplatePNG(n int) []byte {
	return encodePNG(brandIconImage(n, brandBlack, brandClear))
}

func BrandICO(sizes ...int) []byte {
	if len(sizes) == 0 {
		sizes = []int{trayIconSize}
	}
	imgs := make([][]byte, 0, len(sizes))
	for _, n := range sizes {
		imgs = append(imgs, BrandIconPNG(n))
	}
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, uint16(0))
	binary.Write(&ico, binary.LittleEndian, uint16(1))
	binary.Write(&ico, binary.LittleEndian, uint16(len(imgs)))
	offset := uint32(6 + 16*len(imgs))
	for i, p := range imgs {
		n := sizes[i]
		ico.WriteByte(byte(n % 256))
		ico.WriteByte(byte(n % 256))
		ico.WriteByte(0)
		ico.WriteByte(0)
		binary.Write(&ico, binary.LittleEndian, uint16(1))
		binary.Write(&ico, binary.LittleEndian, uint16(32))
		binary.Write(&ico, binary.LittleEndian, uint32(len(p)))
		binary.Write(&ico, binary.LittleEndian, offset)
		offset += uint32(len(p))
	}
	for _, p := range imgs {
		ico.Write(p)
	}
	return ico.Bytes()
}
