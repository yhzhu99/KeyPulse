package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	const size = 1024
	canvas := image.NewNRGBA(image.Rect(0, 0, size, size))

	// Apple-style full-bleed rounded-square emerald gradient (no opaque dark outer frame).
	// Matches macOS App Icon squircle geometry with transparent corners.
	topLeft := [3]float64{56, 204, 148}     // #38CC94
	bottomRight := [3]float64{22, 138, 97} // #168A61
	fillRoundedGradient(canvas, 0, 0, size, size, 228, topLeft, bottomRight)

	// Subtle soft drop shadow beneath the central white keyboard card.
	fillRoundedAA(canvas, 178, 254, 846, 796, 92, color.NRGBA{R: 12, G: 78, B: 56, A: 48})

	// Clean white rounded keyboard/monitor card.
	fillRoundedAA(canvas, 178, 238, 846, 780, 92, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	// Five calm keycap dots across the upper row.
	ink := color.NRGBA{R: 28, G: 40, B: 64, A: 255}
	const (
		dotRadius = 32.0
		dotY      = 378.0
		dotStart  = 312.0
		dotStep   = 100.0
	)
	for i := 0; i < 5; i++ {
		fillCircleAA(canvas, dotStart+float64(i)*dotStep, dotY, dotRadius, ink)
	}

	// Smooth antialiased rhythm/pulse wave in the lower half of the card.
	drawSmoothWave(canvas, 282, 742, 594, 82, 22, ink)

	writePNG(filepath.Join("resources", "icon.png"), canvas)
}

func writePNG(path string, source image.Image) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		panic(err)
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0644); err != nil {
		panic(err)
	}
}

func roundedRectSDF(px, py, x0, y0, x1, y1, radius float64) float64 {
	cx := (x0 + x1) * 0.5
	cy := (y0 + y1) * 0.5
	hx := (x1-x0)*0.5 - radius
	hy := (y1-y0)*0.5 - radius
	qx := math.Abs(px-cx) - hx
	qy := math.Abs(py-cy) - hy
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - radius
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func blendPixel(img *image.NRGBA, x, y int, src color.NRGBA, cov float64) {
	if cov <= 0 || x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		return
	}
	sa := (float64(src.A) / 255.0) * clamp01(cov)
	dst := img.NRGBAAt(x, y)
	da := float64(dst.A) / 255.0
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return
	}
	r := (float64(src.R)*sa + float64(dst.R)*da*(1-sa)) / outA
	g := (float64(src.G)*sa + float64(dst.G)*da*(1-sa)) / outA
	b := (float64(src.B)*sa + float64(dst.B)*da*(1-sa)) / outA
	img.SetNRGBA(x, y, color.NRGBA{
		R: uint8(math.Round(r)),
		G: uint8(math.Round(g)),
		B: uint8(math.Round(b)),
		A: uint8(math.Round(outA * 255.0)),
	})
}

func fillRoundedGradient(img *image.NRGBA, x0, y0, x1, y1, radius float64, c0, c1 [3]float64) {
	w := x1 - x0
	h := y1 - y0
	for y := int(y0); y < int(y1); y++ {
		py := float64(y) + 0.5
		for x := int(x0); x < int(x1); x++ {
			px := float64(x) + 0.5
			d := roundedRectSDF(px, py, x0, y0, x1, y1, radius)
			cov := clamp01(0.5 - d)
			if cov <= 0 {
				continue
			}
			t := clamp01(((px-x0)/w + (py-y0)/h) * 0.5)
			c := color.NRGBA{
				R: uint8(math.Round(c0[0] + (c1[0]-c0[0])*t)),
				G: uint8(math.Round(c0[1] + (c1[1]-c0[1])*t)),
				B: uint8(math.Round(c0[2] + (c1[2]-c0[2])*t)),
				A: 255,
			}
			blendPixel(img, x, y, c, cov)
		}
	}
}

func fillRoundedAA(img *image.NRGBA, x0, y0, x1, y1, radius float64, fill color.NRGBA) {
	minX := int(math.Floor(x0)) - 1
	maxX := int(math.Ceil(x1)) + 1
	minY := int(math.Floor(y0)) - 1
	maxY := int(math.Ceil(y1)) + 1
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			d := roundedRectSDF(px, py, x0, y0, x1, y1, radius)
			cov := clamp01(0.5 - d)
			if cov > 0 {
				blendPixel(img, x, y, fill, cov)
			}
		}
	}
}

func fillCircleAA(img *image.NRGBA, cx, cy, radius float64, fill color.NRGBA) {
	minX := int(math.Floor(cx-radius)) - 2
	maxX := int(math.Ceil(cx+radius)) + 2
	minY := int(math.Floor(cy-radius)) - 2
	maxY := int(math.Ceil(cy+radius)) + 2
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			d := math.Hypot(px-cx, py-cy) - radius
			cov := clamp01(0.5 - d)
			if cov > 0 {
				blendPixel(img, x, y, fill, cov)
			}
		}
	}
}

func drawSmoothWave(img *image.NRGBA, x0, x1, cy, amp, halfWidth float64, fill color.NRGBA) {
	// Sample dense polyline along 1.5 cycles of sine wave and compute antialiased distance to segments.
	const steps = 240
	pts := make([][2]float64, steps+1)
	span := x1 - x0
	for i := 0; i <= steps; i++ {
		u := float64(i) / float64(steps)
		x := x0 + u*span
		// Balanced wave starting mid-down, peaking cleanly at center, dipping right, finishing level.
		angle := u * 3.0 * math.Pi
		y := cy + amp*math.Sin(angle)
		pts[i] = [2]float64{x, y}
	}
	minX := int(math.Floor(x0-halfWidth)) - 2
	maxX := int(math.Ceil(x1+halfWidth)) + 2
	minY := int(math.Floor(cy-amp-halfWidth)) - 2
	maxY := int(math.Ceil(cy+amp+halfWidth)) + 2
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			minDist := math.MaxFloat64
			for i := 0; i < steps; i++ {
				ax, ay := pts[i][0], pts[i][1]
				bx, by := pts[i+1][0], pts[i+1][1]
				vx, vy := bx-ax, by-ay
				wx, wy := px-ax, py-ay
				t := clamp01((wx*vx + wy*vy) / (vx*vx + vy*vy))
				d := math.Hypot(px-(ax+t*vx), py-(ay+t*vy))
				if d < minDist {
					minDist = d
				}
			}
			cov := clamp01(0.5 - (minDist - halfWidth))
			if cov > 0 {
				blendPixel(img, x, y, fill, cov)
			}
		}
	}
}
