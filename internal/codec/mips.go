package codec

import (
	"bytes"
	"encoding/binary"
	"sort"
	"strconv"
)

// Limites de diff médio usados na localização/regeneração de mips.
const (
	DefaultMaxDiff     = 15.0
	DefaultRebuildDiff = 25.0
)

// DownsampleBox reduz 2x por média 2x2 (box filter), como o mip seguinte.
func DownsampleBox(rgba []byte, width, height int) ([]byte, int, int) {
	nw := width / 2
	if nw < 1 {
		nw = 1
	}
	nh := height / 2
	if nh < 1 {
		nh = 1
	}
	out := make([]byte, nw*nh*4)
	for y := 0; y < nh; y++ {
		y0 := 2 * y
		y1 := 2*y + 1
		if y1 > height-1 {
			y1 = height - 1
		}
		for x := 0; x < nw; x++ {
			x0 := 2 * x
			x1 := 2*x + 1
			if x1 > width-1 {
				x1 = width - 1
			}
			acc := [4]int{}
			n := 0
			for _, yy := range [2]int{y0, y1} {
				base := (yy * width) * 4
				for _, xx := range [2]int{x0, x1} {
					off := base + xx*4
					for c := 0; c < 4; c++ {
						acc[c] += int(rgba[off+c])
					}
					n++
				}
			}
			dst := (y*nw + x) * 4
			for c := 0; c < 4; c++ {
				out[dst+c] = byte(acc[c] / n)
			}
		}
	}
	return out, nw, nh
}

// MeanDiff devolve a diferença média absoluta por byte, só RGB (alfa ignorado).
func MeanDiff(a, b []byte) (float64, error) {
	if len(a) != len(b) {
		return 0, dbErr("Buffers de tamanhos diferentes no diff de mip")
	}
	total := int64(0)
	count := int64(0)
	for i := 0; i+3 < len(a); i += 4 {
		for c := 0; c < 3; c++ {
			d := int(a[i+c]) - int(b[i+c])
			if d < 0 {
				d = -d
			}
			total += int64(d)
			count++
		}
	}
	if count == 0 {
		count = 1
	}
	return float64(total) / float64(count), nil
}

// DecodeLevel decodifica um nível BC1/BC3/BC5/CTX1 para RGBA.
func DecodeLevel(data []byte, width, height, format, gpuFmt int) ([]byte, bool) {
	if gpuFmt == GPUFmtBC5 {
		return DecodeBC5Level(data, width, height)
	}
	if gpuFmt == GPUFmtCTX1 {
		return DecodeCTX1Level(data, width, height)
	}
	if width < 4 || height < 4 || width%4 != 0 || height%4 != 0 {
		return nil, false
	}
	bx, by := width/4, height/4
	bsize := 8
	blog := 3
	if format == 0x06 {
		bsize = 16
		blog = 4
	}
	need := bx * by * bsize
	span := TiledLevelSpan(width, height, blog)
	end := span
	if len(data) < end {
		end = len(data)
	}
	src, err := Swap16(data[:end])
	if err != nil {
		return nil, false
	}
	linear := make([]byte, need)
	for y := 0; y < by; y++ {
		for x := 0; x < bx; x++ {
			s := TiledOffset(x, y, bx, blog)
			if s+bsize > len(src) {
				return nil, false
			}
			d := (y*bx + x) * bsize
			copy(linear[d:d+bsize], src[s:s+bsize])
		}
	}
	return decodeLinearBlocks(linear, bx, by, format == 0x06, width, height), true
}

func decodeLinearBlocks(linear []byte, blocksX, blocksY int, bc3 bool, width, height int) []byte {
	out := make([]byte, width*height*4)
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			var pixels [16][4]uint8
			if bc3 {
				off := (by*blocksX + bx) * 16
				block := linear[off : off+16]
				pixels = decodeBC1Block(block[8:16], true)
				alphas := decodeBC4Block(block[0:8])
				for i := 0; i < 16; i++ {
					pixels[i][3] = alphas[i]
				}
			} else {
				off := (by*blocksX + bx) * 8
				pixels = decodeBC1Block(linear[off:off+8], false)
			}
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					dest := ((by*4+py)*width + bx*4 + px) * 4
					pixel := pixels[py*4+px]
					copy(out[dest:dest+4], pixel[:])
				}
			}
		}
	}
	return out
}

// MipLevel é um nível de mip localizado no payload.
type MipLevel struct {
	Level  int
	Offset int
	Width  int
	Height int
	Diff   float64
}

// NominalSize devolve o tamanho nominal do nível.
func (l MipLevel) NominalSize(blockSize int) int {
	return (l.Width / 4) * (l.Height / 4) * blockSize
}

// MipMap é o mapa dos níveis de uma textura: nível 0 + níveis localizados.
type MipMap struct {
	Name        string
	Width       int
	Height      int
	Fmt         int
	PayloadSize int
	Levels      []MipLevel
	BlockSize   int
}

// BaseSize devolve o tamanho nominal do nível 0.
func (m *MipMap) BaseSize() int {
	return (m.Width / 4) * (m.Height / 4) * m.BlockSize
}

// MipReference é uma imagem RGBA de referência para localizar mips.
type MipReference struct {
	RGBA   []byte
	Width  int
	Height int
}

// FindMipLevels localiza os níveis de mip de name no payload descomprimido.
func (a *BackgroundArchive) FindMipLevels(name string, reference *MipReference, maxDiff float64, maxLevels int) (*MipMap, error) {
	if maxDiff <= 0 {
		maxDiff = DefaultMaxDiff
	}
	if maxLevels <= 0 {
		maxLevels = 12
	}
	if len(a.Entries) > 0 {
		if _, ok := a.byName[name]; !ok {
			return nil, dbErr("Textura inexistente: %s", name)
		}
	}
	tex, err := a.GetTexture(name)
	if err != nil {
		return nil, err
	}
	if len(tex) < BCTHeader+8 {
		return nil, dbErr("Textura BCT truncada: %s", name)
	}
	format := int(tex[3])
	gpuFmt := int(tex[8])
	width := int(binary.BigEndian.Uint16(tex[4:6]))
	height := int(binary.BigEndian.Uint16(tex[6:8]))
	payload := tex[BCTHeader:]
	blockSize := 0
	if format == 0x06 || (format == 0x02 && gpuFmt == GPUFmtBC5) {
		blockSize = 16
	} else if format == 0x02 && (gpuFmt == GPUFmtCTX1 || len(payload) < width*height*4) {
		blockSize = 8
	} else {
		return nil, dbErr("%s: formato %d sem cadeia BC1/BC3/BC5/CTX1", name, format)
	}
	var refRgba []byte
	var refW, refH int
	if reference == nil {
		decoded, w, h, err := a.DecodeTexture(name)
		if err != nil {
			return nil, err
		}
		refRgba, refW, refH = decoded, w, h
	} else {
		refRgba, refW, refH = reference.RGBA, reference.Width, reference.Height
	}
	levels := make([]MipLevel, 0)
	tailStart := (width / 4) * (height / 4) * blockSize
	prevOffset := 0
	prevSize := tailStart
	for level := 1; level <= maxLevels; level++ {
		refRgba, refW, refH = DownsampleBox(refRgba, refW, refH)
		if refW < 4 || refH < 4 {
			break
		}
		nominal := (refW / 4) * (refH / 4) * blockSize
		predicted := prevOffset + max(prevSize, 4096)
		small := refW*refH <= 16384
		step := 4096
		start := predicted
		if predicted > len(payload) {
			start = len(payload)
		}
		if small {
			step = 256
			start = tailStart
		}
		// Itera candidatos: previsto primeiro (se na faixa), depois varredura.
		seen := make(map[int]bool)
		candidates := make([]int, 0, 16)
		if predicted >= start && predicted < len(payload) {
			seen[predicted] = true
			candidates = append(candidates, predicted)
		}
		for off := start; off < len(payload); off += step {
			if !seen[off] {
				seen[off] = true
				candidates = append(candidates, off)
			}
		}
		hasBest := false
		var bestDiff float64
		bestCand := 0
		for _, cand := range candidates {
			if cand+nominal > len(payload) {
				continue
			}
			dec, ok := DecodeLevel(payload[cand:], refW, refH, format, gpuFmt)
			if !ok {
				continue
			}
			diff, _ := MeanDiff(dec, refRgba)
			if !hasBest || diff < bestDiff {
				hasBest = true
				bestDiff = diff
				bestCand = cand
			}
			if cand == predicted && diff <= maxDiff {
				break
			}
			if diff <= 3.0 {
				break
			}
		}
		if !hasBest || bestDiff > maxDiff {
			break
		}
		levels = append(levels, MipLevel{
			Level: level, Offset: bestCand, Width: refW, Height: refH, Diff: bestDiff,
		})
		prevOffset, prevSize = bestCand, nominal
	}
	return &MipMap{
		Name: name, Width: width, Height: height, Fmt: format,
		PayloadSize: len(payload), Levels: levels, BlockSize: blockSize,
	}, nil
}

type mipRef struct {
	rgba   []byte
	width  int
	height int
}

type encodedLevel struct {
	lvl MipLevel
	enc []byte
	ref mipRef
}

// RebuildMipChain regrava os níveis localizados a partir da arte nova do nível 0.
func (a *BackgroundArchive) RebuildMipChain(name string, mipMap *MipMap, newRgba []byte, newW, newH int, maxDiff float64) ([]byte, []string, error) {
	if maxDiff <= 0 {
		maxDiff = DefaultRebuildDiff
	}
	tex, err := a.GetTexture(name)
	if err != nil {
		return nil, nil, err
	}
	if len(tex) < BCTHeader+8 {
		return nil, nil, dbErr("Textura BCT truncada: %s", name)
	}
	format := int(tex[3])
	gpuFmt := int(tex[8])
	payload := tex[BCTHeader:]
	newPayload := make([]byte, len(payload))
	copy(newPayload, payload)
	if newRgba == nil {
		decoded, w, h, err := a.DecodeTexture(name)
		if err != nil {
			return nil, nil, err
		}
		newRgba, newW, newH = decoded, w, h
	}
	refs := make(map[int]mipRef)
	lastLevel := 0
	if len(mipMap.Levels) > 0 {
		lastLevel = mipMap.Levels[len(mipMap.Levels)-1].Level
		for _, lvl := range mipMap.Levels {
			if lvl.Level > lastLevel {
				lastLevel = lvl.Level
			}
		}
	}
	curRgba, curW, curH := newRgba, newW, newH
	for level := 1; level <= lastLevel; level++ {
		curRgba, curW, curH = DownsampleBox(curRgba, curW, curH)
		refs[level] = mipRef{rgba: curRgba, width: curW, height: curH}
	}
	report := make([]string, 0)
	ordered := append([]MipLevel(nil), mipMap.Levels...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Offset < ordered[j].Offset })

	encodedLevels := make([]encodedLevel, 0, len(ordered))
	for _, lvl := range ordered {
		ref, ok := refs[lvl.Level]
		if !ok {
			continue
		}
		oldSlot := payload[lvl.Offset:]
		var encoded []byte
		var err error
		if format == 0x06 {
			encoded, err = a.encodeBC3Tiled(ref.rgba, ref.width, ref.height, oldSlot)
		} else if gpuFmt == GPUFmtBC5 {
			encoded, err = EncodeBC5Tiled(ref.rgba, ref.width, ref.height, oldSlot)
		} else if gpuFmt == GPUFmtCTX1 {
			encoded, err = EncodeCTX1Tiled(ref.rgba, ref.width, ref.height, oldSlot)
		} else {
			encoded, err = a.encodeDXT1Tiled(ref.rgba, ref.width, ref.height, oldSlot)
		}
		if err != nil {
			return nil, nil, err
		}
		encodedLevels = append(encodedLevels, encodedLevel{lvl: lvl, enc: encoded, ref: ref})
	}

	// Resolve overlaps: níveis maiores (mais pixels) têm prioridade.
	sort.SliceStable(encodedLevels, func(i, j int) bool {
		return encodedLevels[i].lvl.Width*encodedLevels[i].lvl.Height >
			encodedLevels[j].lvl.Width*encodedLevels[j].lvl.Height
	})
	accepted := make([]encodedLevel, 0, len(encodedLevels))
	for _, item := range encodedLevels {
		start := item.lvl.Offset
		end := start + len(item.enc)
		overlap := false
		for _, other := range accepted {
			oStart := other.lvl.Offset
			oEnd := oStart + len(other.enc)
			if start < oEnd && oStart < end {
				overlap = true
				break
			}
		}
		if overlap {
			report = append(report, "  L"+itoa(item.lvl.Level)+" "+itoa(item.lvl.Width)+"x"+
				itoa(item.lvl.Height)+" @"+commaInt(item.lvl.Offset)+
				": span cai dentro de outro nível — DESCARTADO (provável falso positivo)")
			continue
		}
		accepted = append(accepted, item)
	}
	sort.SliceStable(accepted, func(i, j int) bool { return accepted[i].lvl.Offset < accepted[j].lvl.Offset })

	spans := make([][2]int, 0, len(accepted))
	for idx, item := range accepted {
		lvl := item.lvl
		ref := item.ref
		nextOffset := len(payload)
		if idx+1 < len(accepted) {
			nextOffset = accepted[idx+1].lvl.Offset
		}
		if lvl.Offset+len(item.enc) > nextOffset {
			report = append(report, "  L"+itoa(lvl.Level)+" "+itoa(ref.width)+"x"+itoa(ref.height)+
				" @"+commaInt(lvl.Offset)+": span "+commaInt(len(item.enc))+
				" invadiria o próximo nível (@"+commaInt(nextOffset)+") — MANTIDO original")
			continue
		}
		copy(newPayload[lvl.Offset:], item.enc)
		spans = append(spans, [2]int{lvl.Offset, lvl.Offset + len(item.enc)})
		dec, ok := DecodeLevel(newPayload[lvl.Offset:], ref.width, ref.height, format, gpuFmt)
		if !ok {
			return nil, nil, dbErr("%s: falha ao reler L%d gravado", name, lvl.Level)
		}
		diff, _ := MeanDiff(dec, ref.rgba)
		status := "OK"
		if diff > maxDiff {
			status = "ALTO"
		}
		report = append(report, "  L"+itoa(lvl.Level)+" "+itoa(ref.width)+"x"+itoa(ref.height)+
			" @"+commaInt(lvl.Offset)+": span="+commaInt(len(item.enc))+
			" diff="+formatFloat2(diff)+" ["+status+"]")
		if diff > maxDiff {
			return nil, nil, dbErr("%s: L%d regenerado com diff %s > %s",
				name, lvl.Level, formatFloat2(diff), formatFloat2(maxDiff))
		}
	}

	// Nada fora dos spans pode mudar.
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	cursor := 0
	for _, span := range spans {
		start, end := span[0], span[1]
		if !bytes.Equal(payload[cursor:start], newPayload[cursor:start]) {
			return nil, nil, dbErr("%s: região %s..%s fora dos spans mudou",
				name, commaInt(cursor), commaInt(start))
		}
		cursor = end
	}
	if !bytes.Equal(payload[cursor:], newPayload[cursor:]) {
		return nil, nil, dbErr("%s: cauda após %s fora dos spans mudou", name, commaInt(cursor))
	}
	newTex := make([]byte, 0, BCTHeader+len(newPayload))
	newTex = append(newTex, tex[:BCTHeader]...)
	newTex = append(newTex, newPayload...)
	return newTex, report, nil
}

func formatFloat2(v float64) string {
	return formatFloat(v, 2)
}

func formatFloat(v float64, digits int) string {
	return strconv.FormatFloat(v, 'f', digits, 64)
}
