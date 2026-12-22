package main

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"

	"github.com/kbinani/screenshot"
)

func capturePNG() ([]byte, error) {
	n := screenshot.NumActiveDisplays()
	if n <= 0 {
		return nil, errors.New("没有可用的显示器")
	}
	bounds := screenshot.GetDisplayBounds(0)
	for i := 1; i < n; i++ {
		bounds = bounds.Union(screenshot.GetDisplayBounds(i))
	}
	if bounds.Empty() {
		return nil, errors.New("截图区域为空")
	}
	img, err := screenshot.CaptureRect(bounds)
	if err != nil {
		return nil, err
	}
	return encodePNG(img)
}

func captureToFile(path string) error {
	buf, err := capturePNG()
	if err != nil {
		return err
	}
	return osWriteShot(path, buf)
}

func cropPNG(src []byte, x, y, w, h int) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, errors.New("截图数据无效")
	}
	if w > 0 && h > 0 {
		rect := image.Rect(x, y, x+w, y+h).Intersect(img.Bounds())
		if rect.Empty() {
			return nil, errors.New("选区无效")
		}
		dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		draw.Draw(dst, dst.Bounds(), img, rect.Min, draw.Src)
		img = dst
	}
	return encodePNG(img)
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
