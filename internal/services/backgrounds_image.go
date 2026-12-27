package services

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
)

// decodeImageRGBA decodifica PNG/JPEG/GIF/BMP para RGBA não pré-multiplicado.
func decodeImageRGBA(data []byte) ([]byte, int, int, error) {
	if len(data) >= 2 && data[0] == 'B' && data[1] == 'M' {
		return decodeBMP(data)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("imagem inválida (%v): envie PNG, JPG, GIF ou BMP", err)
	}
	_ = format
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, fmt.Errorf("imagem sem dimensões válidas")
	}
	if nrgba, ok := img.(*image.NRGBA); ok && bounds.Min.X == 0 && bounds.Min.Y == 0 && nrgba.Stride == w*4 {
		out := make([]byte, w*h*4)
		copy(out, nrgba.Pix[:w*h*4])
		return out, w, h, nil
	}
	out := make([]byte, w*h*4)
	idx := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			out[idx] = c.R
			out[idx+1] = c.G
			out[idx+2] = c.B
			out[idx+3] = c.A
			idx += 4
		}
	}
	return out, w, h, nil
}

// decodeBMP aceita BMP não comprimido de 24/32 bits (BI_RGB).
func decodeBMP(data []byte) ([]byte, int, int, error) {
	if len(data) < 54 || data[0] != 'B' || data[1] != 'M' {
		return nil, 0, 0, fmt.Errorf("BMP inválido")
	}
	pixelOffset := int(binary.LittleEndian.Uint32(data[10:14]))
	w := int(int32(binary.LittleEndian.Uint32(data[18:22])))
	hSigned := int(int32(binary.LittleEndian.Uint32(data[22:26])))
	bpp := int(binary.LittleEndian.Uint16(data[28:30]))
	compression := binary.LittleEndian.Uint32(data[30:34])
	if w <= 0 || hSigned == 0 {
		return nil, 0, 0, fmt.Errorf("BMP sem dimensões válidas")
	}
	if bpp != 24 && bpp != 32 {
		return nil, 0, 0, fmt.Errorf("BMP com %d bits não suportado (use 24 ou 32)", bpp)
	}
	if compression != 0 {
		return nil, 0, 0, fmt.Errorf("BMP comprimido não suportado")
	}
	topDown := hSigned < 0
	h := hSigned
	if h < 0 {
		h = -h
	}
	rowSize := ((w*bpp + 31) / 32) * 4
	if pixelOffset < 0 || pixelOffset+rowSize*h > len(data) {
		return nil, 0, 0, fmt.Errorf("BMP truncado")
	}
	out := make([]byte, w*h*4)
	bytesPerPixel := bpp / 8
	for y := 0; y < h; y++ {
		srcY := y
		if !topDown {
			srcY = h - 1 - y
		}
		row := data[pixelOffset+srcY*rowSize:]
		dst := out[y*w*4:]
		for x := 0; x < w; x++ {
			src := row[x*bytesPerPixel:]
			dst[x*4] = src[2]
			dst[x*4+1] = src[1]
			dst[x*4+2] = src[0]
			if bytesPerPixel == 4 {
				dst[x*4+3] = src[3]
			} else {
				dst[x*4+3] = 255
			}
		}
	}
	return out, w, h, nil
}

// encodePNG codifica RGBA (não pré-multiplicado) em PNG.
func encodePNG(rgba []byte, width, height int) ([]byte, error) {
	if width <= 0 || height <= 0 || len(rgba) != width*height*4 {
		return nil, fmt.Errorf("RGBA com tamanho inesperado para PNG %dx%d", width, height)
	}
	img := &image.NRGBA{Pix: rgba, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type lanczosTap struct {
	idx int
	w   float32
}

func lanczos3(x float64) float64 {
	if x == 0 {
		return 1
	}
	ax := math.Abs(x)
	if ax >= 3 {
		return 0
	}
	px := math.Pi * x
	return 3 * math.Sin(px) * math.Sin(px/3) / (px * px)
}

func lanczosWeights(srcN, dstN int) [][]lanczosTap {
	scale := float64(srcN) / float64(dstN)
	// Abaixo de 1 (upscale) o filtro não é esticado, como no Pillow.
	filterScale := scale
	if filterScale < 1 {
		filterScale = 1
	}
	support := 3.0 * filterScale
	weights := make([][]lanczosTap, dstN)
	for x := 0; x < dstN; x++ {
		center := (float64(x)+0.5)*scale - 0.5
		lo := int(math.Ceil(center - support))
		hi := int(math.Floor(center + support))
		sum := 0.0
		taps := make([]lanczosTap, 0, hi-lo+1)
		for i := lo; i <= hi; i++ {
			w := lanczos3((float64(i) - center) / filterScale)
			if w == 0 {
				continue
			}
			idx := i
			if idx < 0 {
				idx = 0
			} else if idx >= srcN {
				idx = srcN - 1
			}
			taps = append(taps, lanczosTap{idx: idx, w: float32(w)})
			sum += w
		}
		if sum == 0 {
			idx := int(math.Round(center))
			if idx < 0 {
				idx = 0
			} else if idx >= srcN {
				idx = srcN - 1
			}
			taps = append(taps, lanczosTap{idx: idx, w: 1})
			sum = 1
		}
		inv := float32(1 / sum)
		for i := range taps {
			taps[i].w *= inv
		}
		weights[x] = taps
	}
	return weights
}

// resizeRGBA redimensiona com Lanczos3 separável, preservando os canais como
// RGBA não pré-multiplicado.
func resizeRGBA(src []byte, sw, sh, dw, dh int) []byte {
	if sw <= 0 || sh <= 0 || len(src) != sw*sh*4 {
		return src
	}
	if dw <= 0 || dh <= 0 {
		return src
	}
	if sw == dw && sh == dh {
		out := make([]byte, len(src))
		copy(out, src)
		return out
	}
	// Horizontal: sw x sh -> dw x sh (float32, 4 canais).
	hWeights := lanczosWeights(sw, dw)
	tmp := make([]float32, dw*sh*4)
	for y := 0; y < sh; y++ {
		srcRow := src[y*sw*4:]
		dstRow := tmp[y*dw*4:]
		for x := 0; x < dw; x++ {
			var r, g, b, a float32
			for _, t := range hWeights[x] {
				off := t.idx * 4
				w := t.w
				r += float32(srcRow[off]) * w
				g += float32(srcRow[off+1]) * w
				b += float32(srcRow[off+2]) * w
				a += float32(srcRow[off+3]) * w
			}
			outOff := x * 4
			dstRow[outOff] = r
			dstRow[outOff+1] = g
			dstRow[outOff+2] = b
			dstRow[outOff+3] = a
		}
	}
	// Vertical: dw x sh -> dw x dh.
	vWeights := lanczosWeights(sh, dh)
	out := make([]byte, dw*dh*4)
	for y := 0; y < dh; y++ {
		dstRow := out[y*dw*4:]
		for x := 0; x < dw; x++ {
			var r, g, b, a float32
			for _, t := range vWeights[y] {
				off := (t.idx*dw + x) * 4
				w := t.w
				r += tmp[off] * w
				g += tmp[off+1] * w
				b += tmp[off+2] * w
				a += tmp[off+3] * w
			}
			off := x * 4
			dstRow[off] = clampByte(r)
			dstRow[off+1] = clampByte(g)
			dstRow[off+2] = clampByte(b)
			dstRow[off+3] = clampByte(a)
		}
	}
	return out
}

func clampByte(v float32) byte {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(math.Round(float64(v)))
}

// scaleFit calcula dimensões de saída mantendo a proporção, com altura par
// quando evenHeight é true (exigência de codecs de vídeo).
func scaleFit(sw, sh, dw, dh int, even bool) (int, int) {
	if sw <= 0 || sh <= 0 {
		return dw, dh
	}
	if dw <= 0 && dh <= 0 {
		dw, dh = sw, sh
	}
	if dw <= 0 {
		dw = int(math.Round(float64(sw) * float64(dh) / float64(sh)))
	}
	if dh <= 0 {
		dh = int(math.Round(float64(sh) * float64(dw) / float64(sw)))
	}
	if even {
		if dh > 1 && dh%2 != 0 {
			dh--
		}
		if dw > 1 && dw%2 != 0 {
			dw--
		}
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	return dw, dh
}
