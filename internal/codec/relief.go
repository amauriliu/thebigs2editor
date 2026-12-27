package codec

import (
	"math"
	"sort"
)

// Porte de codec/relief.py: limpeza automática de relevo/brilho antigo (_sm/_nm)
// ao trocar texturas de cor (_cm) dos uniformes em campo (models/players/*.tex).
//
// Os filtros reproduzem o Pillow (ImageFilter.GaussianBlur, MinFilter/MaxFilter
// e resize NEAREST) para que a saída em Go seja idêntica à do editor Python:
// GaussianBlur usa 3 passagens de box blur em aritmética fixa de 8 bits e os
// filtros de rank usam vizinhança com coordenadas presas à borda.

// Pares de camadas de kit (arquivos .bct dentro de models/players/*.tex).
var KitSpecularPairs = map[string]string{
	"generic_shirt_cm.bct": "generic_shirt_sm.bct",
	"generic_cap_cm.bct":   "generic_cap_sm.bct",
}

// KitReliefPairs mapeia cada camada de cor para as camadas de relevo que
// guardam o logo antigo.
var KitReliefPairs = map[string][]string{
	"generic_shirt_cm.bct": {
		"generic_shirt_sm.bct",
		"skinny_shirt_nm.bct",
		"stocky_shirt_nm.bct",
	},
	"generic_cap_cm.bct": {
		"generic_cap_sm.bct",
		"generic_cap_nm.bct",
	},
}

// --- Filtros compatíveis com o Pillow -------------------------------------

// gaussianBlurRadius espelha _gaussian_blur_radius (BoxBlur.c) em float32.
func gaussianBlurRadius(radius float32, passes int) float32 {
	sigma2 := radius * radius / float32(passes)
	// 12.0 * sigma2 + 1.0 é calculado em double e atribuído a float em C.
	lVal := float32(math.Sqrt(float64(12.0*float64(sigma2) + 1.0)))
	l := float32(math.Floor((float64(lVal) - 1.0) / 2.0))
	a := (2*l + 1) * (l*(l+1) - 3*sigma2)
	a /= 6 * (sigma2 - (l+1)*(l+1))
	return l + a
}

// lineBoxBlur8 é a transcrição de ImagingLineBoxBlur8 (BoxBlur.c) para uma
// linha de um canal de 8 bits.
func lineBoxBlur8(out, in []byte, lastx, radius, edgeA, edgeB int, ww, fw uint32) {
	var acc, bulk uint32
	acc = uint32(in[0]) * uint32(radius+1)
	for x := 0; x < edgeA-1; x++ {
		acc += uint32(in[x])
	}
	acc += uint32(in[lastx]) * uint32(radius-edgeA+1)

	save := func(x int) {
		out[x] = byte((bulk + (1 << 23)) >> 24)
	}
	addFar := func(left, right int) {
		bulk = acc*ww + (uint32(in[left])+uint32(in[right]))*fw
	}
	move := func(sub, add int) {
		acc += uint32(in[add]) - uint32(in[sub])
	}

	if edgeA <= edgeB {
		for x := 0; x < edgeA; x++ {
			move(0, x+radius)
			addFar(0, x+radius+1)
			save(x)
		}
		for x := edgeA; x < edgeB; x++ {
			move(x-radius-1, x+radius)
			addFar(x-radius-1, x+radius+1)
			save(x)
		}
		for x := edgeB; x <= lastx; x++ {
			move(x-radius-1, lastx)
			addFar(x-radius-1, lastx)
			save(x)
		}
	} else {
		for x := 0; x < edgeB; x++ {
			move(0, x+radius)
			addFar(0, x+radius+1)
			save(x)
		}
		for x := edgeB; x < edgeA; x++ {
			move(0, lastx)
			addFar(0, lastx)
			save(x)
		}
		for x := edgeA; x <= lastx; x++ {
			move(x-radius-1, lastx)
			addFar(x-radius-1, lastx)
			save(x)
		}
	}
}

// gaussianBlurPlaneL aplica ImageFilter.GaussianBlur(radius) do Pillow numa
// imagem modo "L" (1 byte por pixel).
func gaussianBlurPlaneL(src []byte, w, h int, radius float64) []byte {
	if w <= 0 || h <= 0 || len(src) < w*h {
		return append([]byte(nil), src...)
	}
	fr := gaussianBlurRadius(float32(radius), 3)
	rad := int(fr)
	ww := uint32(float32(1<<24) / (fr*2 + 1))
	fw := (uint32(1<<24) - uint32(rad*2+1)*ww) / 2

	edgeA := rad + 1
	if edgeA > w {
		edgeA = w
	}
	edgeB := w - rad - 1
	if edgeB < 0 {
		edgeB = 0
	}
	cur := make([]byte, w*h)
	copy(cur, src[:w*h])
	next := make([]byte, w*h)
	for pass := 0; pass < 3; pass++ {
		for y := 0; y < h; y++ {
			off := y * w
			lineBoxBlur8(next[off:off+w], cur[off:off+w], w-1, rad, edgeA, edgeB, ww, fw)
		}
		cur, next = next, cur
	}

	vEdgeA := rad + 1
	if vEdgeA > h {
		vEdgeA = h
	}
	vEdgeB := h - rad - 1
	if vEdgeB < 0 {
		vEdgeB = 0
	}
	colIn := make([]byte, h)
	colOut := make([]byte, h)
	for pass := 0; pass < 3; pass++ {
		for x := 0; x < w; x++ {
			for y := 0; y < h; y++ {
				colIn[y] = cur[y*w+x]
			}
			lineBoxBlur8(colOut, colIn, h-1, rad, vEdgeA, vEdgeB, ww, fw)
			for y := 0; y < h; y++ {
				next[y*w+x] = colOut[y]
			}
		}
		cur, next = next, cur
	}
	return cur
}

// gaussianBlurRGB aplica GaussianBlur do Pillow numa imagem RGB (3 bytes/pixel).
func gaussianBlurRGB(src []byte, w, h int, radius float64) []byte {
	if w <= 0 || h <= 0 || len(src) < w*h*3 {
		return append([]byte(nil), src...)
	}
	n := w * h
	out := make([]byte, n*3)
	plane := make([]byte, n)
	for c := 0; c < 3; c++ {
		for i := 0; i < n; i++ {
			plane[i] = src[i*3+c]
		}
		blurred := gaussianBlurPlaneL(plane, w, h, radius)
		for i := 0; i < n; i++ {
			out[i*3+c] = blurred[i]
		}
	}
	return out
}

// rankFilterPlaneL aplica MinFilter(size) ou MaxFilter(size) do Pillow numa
// imagem "L": vizinhança quadrada com coordenadas presas à borda.
func rankFilterPlaneL(src []byte, w, h, size int, wantMax bool) []byte {
	if size < 1 {
		size = 1
	}
	if size%2 == 0 {
		size++
	}
	r := (size - 1) / 2
	out := make([]byte, w*h)
	if r == 0 || w == 0 || h == 0 {
		copy(out, src[:w*h])
		return out
	}
	tmp := make([]byte, w*h)
	clamp := func(v, n int) int {
		if v < 0 {
			return 0
		}
		if v >= n {
			return n - 1
		}
		return v
	}
	better := func(a, b byte) bool {
		if wantMax {
			return b > a
		}
		return b < a
	}
	// Horizontal.
	for y := 0; y < h; y++ {
		off := y * w
		for x := 0; x < w; x++ {
			best := src[off+clamp(x-r, w)]
			for dx := -r + 1; dx <= r; dx++ {
				v := src[off+clamp(x+dx, w)]
				if better(best, v) {
					best = v
				}
			}
			tmp[off+x] = best
		}
	}
	// Vertical.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			best := tmp[clamp(y-r, h)*w+x]
			for dy := -r + 1; dy <= r; dy++ {
				v := tmp[clamp(y+dy, h)*w+x]
				if better(best, v) {
					best = v
				}
			}
			out[y*w+x] = best
		}
	}
	return out
}

// nearestMaskResize reproduz Image.resize((nw, nh), Image.NEAREST) do Pillow
// para máscaras booleanas representadas como 0/255 em "L".
func nearestMaskResize(src []byte, w, h, nw, nh int) []byte {
	out := make([]byte, nw*nh)
	if w <= 0 || h <= 0 || nw <= 0 || nh <= 0 {
		return out
	}
	for y := 0; y < nh; y++ {
		sy := int(math.Floor((float64(y) + 0.5) * float64(h) / float64(nh)))
		if sy >= h {
			sy = h - 1
		}
		if sy < 0 {
			sy = 0
		}
		for x := 0; x < nw; x++ {
			sx := int(math.Floor((float64(x) + 0.5) * float64(w) / float64(nw)))
			if sx >= w {
				sx = w - 1
			}
			if sx < 0 {
				sx = 0
			}
			out[y*nw+x] = src[sy*w+sx]
		}
	}
	return out
}

// --- Máscara de mudança e limpeza de relevo --------------------------------

func rgbaToRGBPlane(rgba []byte, n int) []byte {
	rgb := make([]byte, n*3)
	for i := 0; i < n; i++ {
		rgb[i*3] = rgba[i*4]
		rgb[i*3+1] = rgba[i*4+1]
		rgb[i*3+2] = rgba[i*4+2]
	}
	return rgb
}

// ComputeLogoChangeMask devolve a máscara (H×W, linha a linha) das regiões
// onde o logo/arte do *_cm mudou entre oldRGBA e newRGBA.
func ComputeLogoChangeMask(oldRGBA, newRGBA []byte, width, height int) ([]bool, error) {
	if width <= 0 || height <= 0 {
		return nil, dbErr("dimensões inválidas para a máscara de relevo: %dx%d", width, height)
	}
	n := width * height
	if len(oldRGBA) < n*4 || len(newRGBA) < n*4 {
		return nil, dbErr("RGBA com tamanho inesperado para a máscara de relevo %dx%d", width, height)
	}
	oldRGB := rgbaToRGBPlane(oldRGBA, n)
	newRGB := rgbaToRGBPlane(newRGBA, n)
	mask := make([]bool, n)
	changed := 0
	for i := 0; i < n; i++ {
		off := i * 3
		sum := 0
		for c := 0; c < 3; c++ {
			d := int(newRGB[off+c]) - int(oldRGB[off+c])
			if d < 0 {
				d = -d
			}
			sum += d
		}
		// mean(|diff|) > 22.0  <=>  soma > 66 (inteiros).
		if sum > 66 {
			mask[i] = true
			changed++
		}
	}
	// Se mais de 25% da textura mudou (ex.: troca da cor base inteira),
	// usa diferença passa-alta para isolar logos/bordas.
	if float64(changed) > 0.25*float64(n) {
		oldBlur := gaussianBlurRGB(oldRGB, width, height, 12)
		newBlur := gaussianBlurRGB(newRGB, width, height, 12)
		changed = 0
		for i := 0; i < n; i++ {
			off := i * 3
			sum := 0
			for c := 0; c < 3; c++ {
				hpNew := int(newRGB[off+c]) - int(newBlur[off+c])
				hpOld := int(oldRGB[off+c]) - int(oldBlur[off+c])
				d := hpNew - hpOld
				if d < 0 {
					d = -d
				}
				sum += d
			}
			// mean(|diff|) > 28.0  <=>  soma > 84.
			if sum > 84 {
				mask[i] = true
				changed++
			} else {
				mask[i] = false
			}
		}
	}

	// Imagem L 0/255 -> MinFilter(5) -> MaxFilter(5) -> MaxFilter(15) > 127.
	img := make([]byte, n)
	for i, v := range mask {
		if v {
			img[i] = 255
		}
	}
	opened := rankFilterPlaneL(img, width, height, 5, false)
	opened = rankFilterPlaneL(opened, width, height, 5, true)
	dilated := rankFilterPlaneL(opened, width, height, 15, true)
	out := make([]bool, n)
	for i, v := range dilated {
		out[i] = v > 127
	}
	return out, nil
}

func medianRGB(rgb []float32, valid []bool) [3]float32 {
	values := [3][]float32{{}, {}, {}}
	for i, ok := range valid {
		if !ok {
			continue
		}
		off := i * 3
		values[0] = append(values[0], rgb[off])
		values[1] = append(values[1], rgb[off+1])
		values[2] = append(values[2], rgb[off+2])
	}
	if len(values[0]) == 0 {
		return [3]float32{0.0, 255.0, 255.0}
	}
	var out [3]float32
	for c := 0; c < 3; c++ {
		vals := values[c]
		sort.Slice(vals, func(i, j int) bool { return vals[i] < vals[j] })
		m := len(vals)
		if m%2 == 1 {
			out[c] = vals[m/2]
		} else {
			out[c] = (vals[m/2-1] + vals[m/2]) / 2
		}
	}
	return out
}

// CleanSpecularRelief neutraliza o relevo antigo no *_sm/*_nm apenas nas
// áreas alteradas do *_cm, devolvendo (novo RGBA, percentual limpo).
func CleanSpecularRelief(oldRGBA, newRGBA []byte, wCm, hCm int, smRGBA []byte, wSm, hSm int) ([]byte, float64, error) {
	sameDims := wSm == wCm && hSm == hCm
	if !sameDims && (wSm <= 0 || hSm <= 0) {
		return nil, 0, dbErr("dimensões inválidas do especular: %dx%d", wSm, hSm)
	}
	if len(smRGBA) < wSm*hSm*4 {
		return nil, 0, dbErr("RGBA com tamanho inesperado para o especular %dx%d", wSm, hSm)
	}
	mask, err := ComputeLogoChangeMask(oldRGBA, newRGBA, wCm, hCm)
	if err != nil {
		return nil, 0, err
	}
	nMask := wCm * hCm
	if !sameDims {
		img := make([]byte, nMask)
		for i, v := range mask {
			if v {
				img[i] = 255
			}
		}
		resized := nearestMaskResize(img, wCm, hCm, wSm, hSm)
		mask = make([]bool, len(resized))
		for i, v := range resized {
			mask[i] = v > 127
		}
		nMask = len(mask)
	}
	maskCount := 0
	for _, v := range mask {
		if v {
			maskCount++
		}
	}
	pct := float64(maskCount) / float64(nMask) * 100.0
	if pct < 0.05 {
		out := make([]byte, len(smRGBA))
		copy(out, smRGBA)
		return out, 0.0, nil
	}

	n := wSm * hSm
	sm := make([]byte, len(smRGBA))
	copy(sm, smRGBA)
	// RGB original em plano float32 (H×W×3 intercalado) e validade (~mask).
	rgb := make([]float32, n*3)
	validPlane := make([]byte, n)
	validBool := make([]bool, n)
	for i := 0; i < n; i++ {
		rgb[i*3] = float32(sm[i*4])
		rgb[i*3+1] = float32(sm[i*4+1])
		rgb[i*3+2] = float32(sm[i*4+2])
		if !mask[i] {
			validPlane[i] = 255
			validBool[i] = true
		}
	}
	// num[c] = GaussianBlur(20) de L(clip(rgb[c]*valid, 0, 255) como uint8).
	num := make([]float32, n*3)
	chanPlane := make([]byte, n)
	for c := 0; c < 3; c++ {
		for i := 0; i < n; i++ {
			if !mask[i] {
				v := rgb[i*3+c]
				if v < 0 {
					v = 0
				}
				if v > 255 {
					v = 255
				}
				chanPlane[i] = byte(v)
			} else {
				chanPlane[i] = 0
			}
		}
		blurred := gaussianBlurPlaneL(chanPlane, wSm, hSm, 20)
		for i := 0; i < n; i++ {
			num[i*3+c] = float32(blurred[i])
		}
	}
	wtBlur := gaussianBlurPlaneL(validPlane, wSm, hSm, 20)
	wt := make([]float32, n)
	for i := 0; i < n; i++ {
		wt[i] = float32(wtBlur[i]) / 255.0
	}
	filled := make([]float32, n*3)
	for i := 0; i < n; i++ {
		den := wt[i]
		if den < 1e-4 {
			den = 1e-4
		}
		for c := 0; c < 3; c++ {
			filled[i*3+c] = num[i*3+c] / den
		}
	}
	fallback := medianRGB(rgb, validBool)
	for i := 0; i < n; i++ {
		if wt[i] < 0.02 {
			filled[i*3] = fallback[0]
			filled[i*3+1] = fallback[1]
			filled[i*3+2] = fallback[2]
		}
	}

	// alpha_img = GaussianBlur(2) de L(mask*255); blend = alpha/255; dentro da
	// máscara mínimo 0.85; fora da máscara 0.
	maskPlane := make([]byte, n)
	for i, v := range mask {
		if v {
			maskPlane[i] = 255
		}
	}
	alphaBlur := gaussianBlurPlaneL(maskPlane, wSm, hSm, 2)
	for i := 0; i < n; i++ {
		var blend float32
		if mask[i] {
			blend = float32(alphaBlur[i]) / 255.0
			if blend < 0.85 {
				blend = 0.85
			}
		}
		for c := 0; c < 3; c++ {
			orig := rgb[i*3+c]
			out := orig*(1.0-blend) + filled[i*3+c]*blend
			// np.round do numpy arredonda empates para o par (bancário).
			rounded := math.RoundToEven(float64(out))
			if rounded < 0 {
				rounded = 0
			}
			if rounded > 255 {
				rounded = 255
			}
			sm[i*4+c] = byte(rounded)
		}
	}
	return sm[:n*4], pct, nil
}
