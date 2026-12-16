package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	const size = 512
	canvas := image.NewNRGBA(image.Rect(0, 0, size, size))
	background := color.NRGBA{R: 31, G: 42, B: 68, A: 255}
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: background}, image.Point{}, draw.Src)
	fillRounded(canvas, image.Rect(55, 55, 457, 457), 86, color.NRGBA{R: 73, G: 184, B: 142, A: 255})
	fillRounded(canvas, image.Rect(126, 144, 386, 350), 34, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	for x := 158; x < 355; x += 42 {
		fillRounded(canvas, image.Rect(x, 185, x+22, 207), 8, background)
	}
	wave := color.NRGBA{R: 31, G: 42, B: 68, A: 255}
	for x := 155; x < 360; x++ {
		y := 278 + int(35*math.Sin(float64(x-155)/18))
		for delta := -4; delta <= 4; delta++ {
			if y+delta >= 0 && y+delta < size {
				canvas.SetNRGBA(x, y+delta, wave)
			}
		}
	}
	writePNG(filepath.Join("resources", "icon.png"), canvas)

	tray := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{A: 255}
	draw.Draw(tray, image.Rect(5, 4, 27, 7), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	draw.Draw(tray, image.Rect(5, 25, 27, 28), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	draw.Draw(tray, image.Rect(5, 7, 8, 25), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	draw.Draw(tray, image.Rect(24, 7, 27, 25), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	for x := 10; x < 23; x++ {
		y := 16 + int(4*float64(x-10)/13)
		draw.Draw(tray, image.Rect(x, y, x+2, y+2), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	}
	writePNG(filepath.Join("resources", "tray-template.png"), tray)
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

func fillRounded(target *image.NRGBA, rectangle image.Rectangle, radius int, fill color.NRGBA) {
	for y := rectangle.Min.Y; y < rectangle.Max.Y; y++ {
		for x := rectangle.Min.X; x < rectangle.Max.X; x++ {
			centerX := min(max(x, rectangle.Min.X+radius), rectangle.Max.X-radius-1)
			centerY := min(max(y, rectangle.Min.Y+radius), rectangle.Max.Y-radius-1)
			deltaX := x - centerX
			deltaY := y - centerY
			if deltaX*deltaX+deltaY*deltaY <= radius*radius {
				target.SetNRGBA(x, y, fill)
			}
		}
	}
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}
