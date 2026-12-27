package codec

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Constantes do container .tex de heads e do BCT (BC1/DXT1).
const (
	TexMagic      = 0x01020304
	TexHeaderSize = 48
)

// TexEntry é uma entrada do contêiner .tex de heads (BigFile com .bct).
type TexEntry struct {
	Name           string `json:"name"`
	CompressedSize int    `json:"compressed_size"`
	DataOffset     int    `json:"data_offset"`
	FileFormat     uint32 `json:"file_format"`
	Mips           uint32 `json:"mips"`
}

// ParseHeadTex parseia o contêiner .tex de heads (BigFile 0x01020304).
func ParseHeadTex(data []byte) ([]TexEntry, error) {
	if len(data) < 24 {
		return nil, dbErr("Arquivo .tex curto demais.")
	}
	magic := binary.LittleEndian.Uint32(data[0:])
	_ = binary.LittleEndian.Uint32(data[4:]) // data_start (fim bruto dos nomes)
	fileSize := binary.LittleEndian.Uint32(data[8:])
	count := binary.LittleEndian.Uint32(data[12:])
	headerSize := binary.LittleEndian.Uint32(data[16:])
	nameTable := binary.LittleEndian.Uint32(data[20:])
	if magic != TexMagic {
		return nil, dbErr("Assinatura BigFile não reconhecida em .tex: %#010x.", magic)
	}
	if count == 0 || count > 64 {
		return nil, dbErr("Quantidade de entradas .tex fora do esperado: %d.", count)
	}
	if headerSize != 24 || int(nameTable) != 24+int(count)*20 {
		return nil, dbErr("Tabela de nomes do .tex fora do layout validado.")
	}
	if int(fileSize) != len(data) {
		return nil, dbErr("Tamanho declarado do .tex não confere com o arquivo.")
	}
	entries := make([]TexEntry, 0, count)
	for index := 0; index < int(count); index++ {
		base := 24 + index*20
		nameOffset := int(binary.LittleEndian.Uint32(data[base:]))
		compressedSize := int(binary.LittleEndian.Uint32(data[base+4:]))
		dataOffset := int(binary.LittleEndian.Uint32(data[base+8:]))
		fileFormat := binary.LittleEndian.Uint32(data[base+12:])
		mips := binary.LittleEndian.Uint32(data[base+16:])
		if nameOffset < 0 || nameOffset >= len(data) {
			return nil, dbErr("Offset de nome inválido na entrada %d.", index)
		}
		endRel := bytes.IndexByte(data[nameOffset:], 0)
		if endRel < 0 {
			return nil, dbErr("Nome sem terminador na entrada %d.", index)
		}
		rawName := data[nameOffset : nameOffset+endRel]
		for _, ch := range rawName {
			if ch > 0x7f {
				return nil, dbErr("Nome .tex não ASCII na entrada %d.", index)
			}
		}
		name := string(rawName)
		if dataOffset+compressedSize > len(data) || compressedSize < 4 {
			return nil, dbErr("Dados fora do arquivo na entrada %q.", name)
		}
		entries = append(entries, TexEntry{
			Name:           name,
			CompressedSize: compressedSize,
			DataOffset:     dataOffset,
			FileFormat:     fileFormat,
			Mips:           mips,
		})
	}
	return entries, nil
}

// LoadTexEntry descompacta (zlib) uma entrada do .tex e devolve o BCT completo.
func LoadTexEntry(data []byte, entry TexEntry) ([]byte, error) {
	blob := data[entry.DataOffset : entry.DataOffset+entry.CompressedSize]
	var stream []byte
	expected := -1
	if hasZlibSignature(blob, 0) {
		stream = blob
	} else {
		if len(blob) < 4 {
			return nil, dbErr("Entrada %q curta demais para prefixo de tamanho.", entry.Name)
		}
		expected = int(binary.BigEndian.Uint32(blob[0:4]))
		stream = blob[4:]
	}
	tex, err := zlibDecompress(stream)
	if err != nil {
		return nil, dbErr("Entrada %q não pôde ser descompactada: %v", entry.Name, err)
	}
	if expected >= 0 && len(tex) != expected {
		return nil, dbErr("Tamanho descompactado divergente em %q (%s != %s).",
			entry.Name, commaInt(len(tex)), commaInt(expected))
	}
	return tex, nil
}

// TexEntryUsesPrefix informa se o blob comprimido da entrada usa o prefixo
// big-endian de tamanho descompactado (">I") antes do fluxo zlib.
func TexEntryUsesPrefix(data []byte, entry TexEntry) bool {
	if entry.DataOffset < 0 || entry.CompressedSize <= 0 || entry.DataOffset+entry.CompressedSize > len(data) {
		return false
	}
	return !hasZlibSignature(data[entry.DataOffset:entry.DataOffset+entry.CompressedSize], 0)
}

// FindTexEntry localiza uma entrada aceitando a variação de nomes real:
// "head_cm" (fmt 2) e "head_cm.bct" (fmt 0) são a mesma textura.
func FindTexEntry(entries []TexEntry, entryName string) (TexEntry, bool) {
	wanted := strings.ToLower(entryName)
	for _, entry := range entries {
		if strings.ToLower(entry.Name) == wanted {
			return entry, true
		}
	}
	wantedStem := wanted
	if strings.HasSuffix(wantedStem, ".bct") {
		wantedStem = wantedStem[:len(wantedStem)-4]
	}
	for _, entry := range entries {
		name := strings.ToLower(entry.Name)
		stem := name
		if strings.HasSuffix(stem, ".bct") {
			stem = stem[:len(stem)-4]
		}
		if stem == wantedStem {
			return entry, true
		}
	}
	return TexEntry{}, false
}

func decodeHeadBC1Block(block []byte) [16][4]uint8 {
	c0 := binary.LittleEndian.Uint16(block[0:2])
	c1 := binary.LittleEndian.Uint16(block[2:4])
	indices := binary.LittleEndian.Uint32(block[4:8])
	expand := func(value uint16) [4]int {
		return [4]int{
			int((value>>11)&0x1F) * 255 / 31,
			int((value>>5)&0x3F) * 255 / 63,
			int(value&0x1F) * 255 / 31,
			255,
		}
	}
	var palette [4][4]int
	palette[0] = expand(c0)
	palette[1] = expand(c1)
	if c0 > c1 {
		for i := 0; i < 3; i++ {
			palette[2][i] = (2*palette[0][i] + palette[1][i]) / 3
			palette[3][i] = (palette[0][i] + 2*palette[1][i]) / 3
		}
		palette[2][3] = 255
		palette[3][3] = 255
	} else {
		for i := 0; i < 3; i++ {
			palette[2][i] = (palette[0][i] + palette[1][i]) / 2
		}
		palette[2][3] = 255
		// índice 3 = preto transparente
	}
	var out [16][4]uint8
	for i := 0; i < 16; i++ {
		index := (indices >> (2 * i)) & 3
		for c := 0; c < 4; c++ {
			out[i][c] = uint8(palette[index][c])
		}
	}
	return out
}

// DecodeHeadBCT decodifica um BCT de head (formatos 0 e 2) em RGBA.
// Só o nível 0 (mip base) é decodificado; a cadeia de mips é ignorada.
func DecodeHeadBCT(tex []byte) ([]byte, int, int, error) {
	if len(tex) < TexHeaderSize+8 {
		return nil, 0, 0, dbErr("BCT de head truncado.")
	}
	fmtID := tex[3]
	width := int(binary.BigEndian.Uint16(tex[4:6]))
	height := int(binary.BigEndian.Uint16(tex[6:8]))
	if !(width > 0 && width <= 8192 && height > 0 && height <= 8192) {
		return nil, 0, 0, dbErr("Cabeçalho BCT inválido: %dx%d", width, height)
	}
	if fmtID != 0 && fmtID != 2 {
		return nil, 0, 0, dbErr(
			"Formato BCT de head não suportado: %d (%dx%d). Suportados: 0 (BC1 linear + swap16) e 2 (BC1 tiled + swap16).",
			fmtID, width, height)
	}
	if width%4 != 0 || height%4 != 0 {
		return nil, 0, 0, dbErr("Dimensões BCT não múltiplas de 4: %dx%d", width, height)
	}
	payload := tex[TexHeaderSize:]
	blocksX, blocksY := width/4, height/4
	needed := blocksX * blocksY * 8
	if len(payload) < needed {
		return nil, 0, 0, dbErr("Dados BC1 truncados: %s < %s", commaInt(len(payload)), commaInt(needed))
	}
	data, err := Swap16(payload[:needed])
	if err != nil {
		return nil, 0, 0, err
	}
	if fmtID == 2 {
		linear := make([]byte, needed)
		for by := 0; by < blocksY; by++ {
			for bx := 0; bx < blocksX; bx++ {
				src := TiledOffset(bx, by, blocksX, 3)
				dst := (by*blocksX + bx) * 8
				if src+8 > needed || dst+8 > needed {
					return nil, 0, 0, dbErr("Swizzle Xbox 360 fora do intervalo em %dx%d.", width, height)
				}
				copy(linear[dst:dst+8], data[src:src+8])
			}
		}
		data = linear
	}
	output := make([]byte, width*height*4)
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			offset := (by*blocksX + bx) * 8
			pixels := decodeHeadBC1Block(data[offset : offset+8])
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					x, y := bx*4+px, by*4+py
					if x < width && y < height {
						dest := (y*width + x) * 4
						pixel := pixels[py*4+px]
						copy(output[dest:dest+4], pixel[:])
					}
				}
			}
		}
	}
	return output, width, height, nil
}

// LoadHeadTexture abre um headXXXX.tex e decodifica uma entrada (padrão head_cm.bct).
func LoadHeadTexture(data []byte, entryName string) ([]byte, int, int, error) {
	entries, err := ParseHeadTex(data)
	if err != nil {
		return nil, 0, 0, err
	}
	entry, ok := FindTexEntry(entries, entryName)
	if !ok {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name
		}
		return nil, 0, 0, dbErr("Entrada %q não existe; disponíveis: %s", entryName, strings.Join(names, ", "))
	}
	tex, err := LoadTexEntry(data, entry)
	if err != nil {
		return nil, 0, 0, err
	}
	return DecodeHeadBCT(tex)
}

// ---------------------------------------------------------------------------
// Encoder de texturas de head (roundtrip BC1 + swap16, formatos 0 e 2)
// ---------------------------------------------------------------------------

func quantizeHead565(r, g, b int) uint16 {
	return uint16((((r*31 + 127) / 255) << 11) |
		(((g*63 + 127) / 255) << 5) |
		((b*31 + 127) / 255))
}

func expandHead565(value uint16) [3]int {
	return [3]int{
		int((value>>11)&0x1F) * 255 / 31,
		int((value>>5)&0x3F) * 255 / 63,
		int(value&0x1F) * 255 / 31,
	}
}

// encodeHeadBC1Block codifica 16 pixels RGBA em um bloco DXT1/BC1 de 8 bytes
// (endpoints = caixa envolvente quantizada em 565, c0 > c1, 4 cores opacas).
func encodeHeadBC1Block(pixels [16][4]uint8) []byte {
	rMin, rMax := int(pixels[0][0]), int(pixels[0][0])
	gMin, gMax := int(pixels[0][1]), int(pixels[0][1])
	bMin, bMax := int(pixels[0][2]), int(pixels[0][2])
	for i := 1; i < 16; i++ {
		r, g, b := int(pixels[i][0]), int(pixels[i][1]), int(pixels[i][2])
		if r < rMin {
			rMin = r
		}
		if r > rMax {
			rMax = r
		}
		if g < gMin {
			gMin = g
		}
		if g > gMax {
			gMax = g
		}
		if b < bMin {
			bMin = b
		}
		if b > bMax {
			bMax = b
		}
	}
	c0 := quantizeHead565(rMax, gMax, bMax)
	c1 := quantizeHead565(rMin, gMin, bMin)
	if c0 < c1 {
		c0, c1 = c1, c0
	}
	if c0 == c1 {
		if c0 > 0 {
			c1 = c0 - 1
		} else {
			c0 = 1
		}
	}
	p0 := expandHead565(c0)
	p1 := expandHead565(c1)
	var palette [4][3]int
	palette[0] = p0
	palette[1] = p1
	for i := 0; i < 3; i++ {
		palette[2][i] = (2*p0[i] + p1[i]) / 3
		palette[3][i] = (p0[i] + 2*p1[i]) / 3
	}
	indices := uint32(0)
	for index, pixel := range pixels {
		r, g, b := int(pixel[0]), int(pixel[1]), int(pixel[2])
		best := 0
		bestDist := sq(palette[0][0]-r) + sq(palette[0][1]-g) + sq(palette[0][2]-b)
		for k := 1; k < 4; k++ {
			dist := sq(palette[k][0]-r) + sq(palette[k][1]-g) + sq(palette[k][2]-b)
			if dist < bestDist {
				bestDist = dist
				best = k
			}
		}
		indices |= uint32(best) << (2 * index)
	}
	out := make([]byte, 8)
	binary.LittleEndian.PutUint16(out[0:], c0)
	binary.LittleEndian.PutUint16(out[2:], c1)
	binary.LittleEndian.PutUint32(out[4:], indices)
	return out
}

func tileHeadBC1Blocks(linear []byte, blocksX, blocksY int) ([]byte, error) {
	needed := blocksX * blocksY * 8
	if len(linear) != needed {
		return nil, dbErr("BC1 linear com %s bytes; esperado %s.",
			commaInt(len(linear)), commaInt(needed))
	}
	output := make([]byte, needed)
	seen := make(map[int]bool, blocksX*blocksY)
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			dst := TiledOffset(bx, by, blocksX, 3)
			if dst+8 > needed || seen[dst] {
				return nil, dbErr("Swizzle Xbox 360 inválido para %dx%d blocos (offset %d no bloco %d,%d). Use keep_mips ou dims >= 256.",
					blocksX, blocksY, dst, bx, by)
			}
			seen[dst] = true
			src := (by*blocksX + bx) * 8
			copy(output[dst:dst+8], linear[src:src+8])
		}
	}
	return output, nil
}

// encodeHeadLinearBC1 codifica RGBA em blocos BC1 de 8 bytes em ordem linear
// (sem swizzle e sem swap16). É a base dos níveis 0..8 dos dois formatos.
func encodeHeadLinearBC1(rgba []byte, width, height int) []byte {
	blocksX, blocksY := width/4, height/4
	linear := make([]byte, blocksX*blocksY*8)
	blockIndex := 0
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			var pixels [16][4]uint8
			pi := 0
			for py := 0; py < 4; py++ {
				row := ((by*4+py)*width + bx*4) * 4
				for px := 0; px < 4; px++ {
					start := row + px*4
					copy(pixels[pi][:], rgba[start:start+4])
					pi++
				}
			}
			copy(linear[blockIndex*8:blockIndex*8+8], encodeHeadBC1Block(pixels))
			blockIndex++
		}
	}
	return linear
}

// headTiledLevelSpan devolve o maior offset+8 do swizzle fmt 2 para o nível.
// Em níveis pequenos o swizzle ultrapassa o tamanho nominal w*h/2.
func headTiledLevelSpan(width, height int) int {
	blocksX, blocksY := width/4, height/4
	span := 0
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			end := TiledOffset(bx, by, blocksX, 3) + 8
			if end > span {
				span = end
			}
		}
	}
	return span
}

// encodeHeadTiledLevel codifica um nível fmt 2 com o swizzle real dos heads
// (pitch_aligned = blocos por linha, bpb_log2 = 3) e swap16 em todo o span.
func encodeHeadTiledLevel(rgba []byte, width, height int) ([]byte, error) {
	blocksX, blocksY := width/4, height/4
	linear := encodeHeadLinearBC1(rgba, width, height)
	tiled := make([]byte, headTiledLevelSpan(width, height))
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			dst := TiledOffset(bx, by, blocksX, 3)
			src := (by*blocksX + bx) * 8
			copy(tiled[dst:dst+8], linear[src:src+8])
		}
	}
	return Swap16(tiled)
}

// encodeHeadPitchedLevel codifica um nível fmt 0 com as linhas de blocos
// espaçadas por pitch bytes (o padding entre linhas fica zerado). O retorno
// tem tamanho pitch*(linhas-1)+bytesPorLinha, já com swap16 por linha.
func encodeHeadPitchedLevel(rgba []byte, width, height, pitch int) ([]byte, error) {
	blocksX, blocksY := width/4, height/4
	rowBytes := blocksX * 8
	if pitch < rowBytes {
		return nil, dbErr("Pitch %d menor que a linha BC1 (%d bytes) em %dx%d.", pitch, rowBytes, width, height)
	}
	linear := encodeHeadLinearBC1(rgba, width, height)
	out := make([]byte, (blocksY-1)*pitch+rowBytes)
	for by := 0; by < blocksY; by++ {
		row, err := Swap16(linear[by*rowBytes : (by+1)*rowBytes])
		if err != nil {
			return nil, err
		}
		copy(out[by*pitch:by*pitch+rowBytes], row)
	}
	return out, nil
}

func encodeHeadLevel0(rgba []byte, width, height int, fmtID byte) ([]byte, error) {
	linear := encodeHeadLinearBC1(rgba, width, height)
	if fmtID == 2 {
		tiled, err := tileHeadBC1Blocks(linear, width/4, height/4)
		if err != nil {
			return nil, err
		}
		return Swap16(tiled)
	}
	return Swap16(linear)
}

func downSampleHeadBox(rgba []byte, width, height int) []byte {
	halfW, halfH := width/2, height/2
	out := make([]byte, halfW*halfH*4)
	for y := 0; y < halfH; y++ {
		for x := 0; x < halfW; x++ {
			var total [4]int
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					src := ((y*2+dy)*width + x*2 + dx) * 4
					for ch := 0; ch < 4; ch++ {
						total[ch] += int(rgba[src+ch])
					}
				}
			}
			dst := (y*halfW + x) * 4
			for ch := 0; ch < 4; ch++ {
				out[dst+ch] = byte((total[ch] + 2) / 4)
			}
		}
	}
	return out
}

// headStockMipSlot descreve um nível 1..8 da cadeia stock 1024×1024.
// pitch > 0: fmt 0 com linhas espaçadas por pitch bytes; pitch == 0: fmt 2
// tiled com o swizzle real (pitch_aligned = blocos por linha).
type headStockMipSlot struct {
	width  int
	offset int
	pitch  int
}

var headStockMipSlots = map[byte][]headStockMipSlot{
	2: {
		{512, 524288, 0},
		{256, 655360, 0},
		{128, 688128, 0},
		{64, 696320, 0},
		{32, 704512, 0},
		{16, 712960, 0},
		{8, 712736, 0},
		{4, 712712, 0},
	},
	0: {
		{512, 524288, 1024},
		{256, 655360, 512},
		{128, 688128, 256},
		{64, 696320, 256},
		{32, 704512, 256},
		{16, 712736, 256},
		{8, 712720, 256},
		{4, 712712, 8},
	},
}

// buildHeadMipChainStock1024 gera o payload stock de 720.896 B (header BCT
// externo de 48 B) para heads 1024×1024, reproduzindo o layout dos 747 .tex
// reais: níveis 1..3 contíguos, níveis 4..8 em três regiões de 8.192 B.
// No fmt 2, L4/L5/L6 são tiled (spans 6.144/1.856/576); L6/L7/L8 ficam em
// +256/+32/+8 da terceira região. No fmt 0, L4..L7 usam linhas com pitch 256
// (L8 com pitch 8) e L6/L7/L8 se entrelaçam em +32/+16/+8 — por isso só as
// linhas úteis são gravadas, sem tocar nos vãos de uns nos outros.
func buildHeadMipChainStock1024(rgba []byte, fmtID byte) ([]byte, error) {
	slots, ok := headStockMipSlots[fmtID]
	if !ok {
		return nil, dbErr("Formato BCT não suportado para a cadeia stock: %d.", fmtID)
	}
	out := make([]byte, 720896)
	level0, err := encodeHeadLevel0(rgba, 1024, 1024, fmtID)
	if err != nil {
		return nil, err
	}
	copy(out[:524288], level0)
	current, width, height := rgba, 1024, 1024
	for _, slot := range slots {
		next := downSampleHeadBox(current, width, height)
		width, height = width/2, height/2
		if width != slot.width || height != slot.width {
			return nil, dbErr("Nível %dx%d não corresponde ao slot stock %dx%d.", width, height, slot.width, slot.width)
		}
		if fmtID == 2 {
			level, err := encodeHeadTiledLevel(next, width, height)
			if err != nil {
				return nil, err
			}
			if slot.offset+len(level) > len(out) {
				return nil, dbErr("Nível fmt 2 %dx%d não cabe no payload stock.", width, height)
			}
			copy(out[slot.offset:slot.offset+len(level)], level)
		} else {
			level, err := encodeHeadPitchedLevel(next, width, height, slot.pitch)
			if err != nil {
				return nil, err
			}
			rowBytes := (width / 4) * 8
			rows := height / 4
			for row := 0; row < rows; row++ {
				dst := slot.offset + row*slot.pitch
				if dst+rowBytes > len(out) {
					return nil, dbErr("Nível fmt 0 %dx%d não cabe no payload stock.", width, height)
				}
				copy(out[dst:dst+rowBytes], level[row*slot.pitch:row*slot.pitch+rowBytes])
			}
		}
		current = next
	}
	return out, nil
}

func buildHeadMipChain(rgba []byte, width, height int, fmtID byte) ([]byte, error) {
	if width == 1024 && height == 1024 {
		return buildHeadMipChainStock1024(rgba, fmtID)
	}
	var parts []byte
	current, w, h := rgba, width, height
	for w >= 2 {
		var level []byte
		if w < 4 {
			var pixels [16][4]uint8
			var first [4]uint8
			copy(first[:], current[0:4])
			for i := range pixels {
				pixels[i] = first
			}
			swapped, err := Swap16(encodeHeadBC1Block(pixels))
			if err != nil {
				return nil, err
			}
			level = swapped
		} else {
			blocksX := w / 4
			blocksY := h / 4
			linear := make([]byte, blocksX*blocksY*8)
			blockIndex := 0
			for by := 0; by < blocksY; by++ {
				for bx := 0; bx < blocksX; bx++ {
					var pixels [16][4]uint8
					pi := 0
					for py := 0; py < 4; py++ {
						row := ((by*4+py)*w + bx*4) * 4
						for px := 0; px < 4; px++ {
							start := row + px*4
							copy(pixels[pi][:], current[start:start+4])
							pi++
						}
					}
					copy(linear[blockIndex*8:blockIndex*8+8], encodeHeadBC1Block(pixels))
					blockIndex++
				}
			}
			payload := linear
			if fmtID == 2 {
				if tiled, err := tileHeadBC1Blocks(linear, blocksX, blocksY); err == nil {
					payload = tiled
				}
			}
			swapped, err := Swap16(payload)
			if err != nil {
				return nil, err
			}
			level = swapped
		}
		if len(level) < 4096 {
			padded := make([]byte, 4096)
			copy(padded, level)
			level = padded
		}
		parts = append(parts, level...)
		if w == 2 {
			break
		}
		current = downSampleHeadBox(current, w, h)
		w, h = w/2, h/2
	}
	return parts, nil
}

// EncodeHeadBCT codifica RGBA como BCT de head (formatos 0 e 2).
// keepMips == nil gera a cadeia completa: para 1024×1024 usa o layout stock
// (payload de 720.896 B, mips 1..8 regenerados a partir do RGBA); para outras
// dimensões mantém a cadeia legada com níveis pequenos alinhados a 4096.
// keepMips não-nil preserva a cadeia original byte a byte e só re-codifica o
// nível 0 (compatibilidade e testes diferenciais).
func EncodeHeadBCT(rgba, header, keepMips []byte) ([]byte, error) {
	if len(header) != TexHeaderSize {
		return nil, dbErr("Cabeçalho BCT precisa ter 48 bytes.")
	}
	fmtID := header[3]
	if fmtID != 0 && fmtID != 2 {
		return nil, dbErr("Formato BCT não suportado para encode: %d (use 0 ou 2).", fmtID)
	}
	width := int(binary.BigEndian.Uint16(header[4:6]))
	height := int(binary.BigEndian.Uint16(header[6:8]))
	if !(width > 0 && width <= 8192 && height > 0 && height <= 8192) || width%4 != 0 || height%4 != 0 {
		return nil, dbErr("Cabeçalho BCT inválido: %dx%d", width, height)
	}
	if len(rgba) != width*height*4 {
		return nil, dbErr("RGBA com %s bytes; esperado %s para %dx%d.",
			commaInt(len(rgba)), commaInt(width*height*4), width, height)
	}
	level0, err := encodeHeadLevel0(rgba, width, height, fmtID)
	if err != nil {
		return nil, err
	}
	needed := len(level0)
	var payload []byte
	if keepMips != nil {
		if len(keepMips) < needed {
			return nil, dbErr("Payload original curto para o nível 0: %s < %s.",
				commaInt(len(keepMips)), commaInt(needed))
		}
		payload = make([]byte, 0, needed+len(keepMips)-needed)
		payload = append(payload, level0...)
		payload = append(payload, keepMips[needed:]...)
	} else {
		chain, err := buildHeadMipChain(rgba, width, height, fmtID)
		if err != nil {
			return nil, err
		}
		payload = make([]byte, 0, needed+maxInt(0, len(chain)-needed))
		payload = append(payload, level0...)
		if len(chain) > needed {
			payload = append(payload, chain[needed:]...)
		}
	}
	out := make([]byte, 0, TexHeaderSize+len(payload))
	out = append(out, header...)
	out = append(out, payload...)
	return out, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func zlibCompressLevel(data []byte, level int) ([]byte, error) {
	var buf bytes.Buffer
	w, err := zlib.NewWriterLevel(&buf, level)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RepackHeadTex remonta o container .tex substituindo entradas (nome → BCT novo).
// Entradas não listadas são copiadas byte a byte; o estilo de compressão
// (zlib direto ou prefixo ">I") é preservado do original. alignment <= 0
// infere o alinhamento dos gaps do arquivo original.
func RepackHeadTex(data []byte, updates map[string][]byte, alignment int) ([]byte, error) {
	entries, err := ParseHeadTex(data)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(entries))
	for _, e := range entries {
		known[e.Name] = true
	}
	var missing []string
	for name := range updates {
		if !known[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, dbErr("Entradas inexistentes no .tex: %v", missing)
	}
	ordered := make([]ContainerEntry, 0, len(entries))
	for _, entry := range entries {
		original := data[entry.DataOffset : entry.DataOffset+entry.CompressedSize]
		blob := original
		if bct, ok := updates[entry.Name]; ok {
			compressed, err := zlibCompressLevel(bct, zlib.DefaultCompression)
			if err != nil {
				return nil, dbErr("Falha ao comprimir entrada %q: %v", entry.Name, err)
			}
			usesPrefix := !hasZlibSignature(original, 0)
			if usesPrefix {
				prefixed := make([]byte, 4+len(compressed))
				binary.BigEndian.PutUint32(prefixed[0:4], uint32(len(bct)))
				copy(prefixed[4:], compressed)
				blob = prefixed
			} else {
				blob = compressed
			}
		}
		ordered = append(ordered, ContainerEntry{
			Name:       entry.Name,
			Raw:        blob,
			FileFormat: entry.FileFormat,
			Mips:       entry.Mips,
		})
	}
	headerDataStart := int(binary.LittleEndian.Uint32(data[4:8]))
	startAlignment, ok := InferStartAlignment(headerDataStart, entries[0].DataOffset)
	if !ok {
		startAlignment = 0
	}
	if alignment <= 0 {
		pairs := make([][2]int, len(entries))
		for i, e := range entries {
			pairs[i] = [2]int{e.DataOffset, e.CompressedSize}
		}
		alignment = InferContainerAlignment(pairs, startAlignment)
	}
	candidate, err := BuildContainer(TexMagic, ordered, alignment, startAlignment)
	if err != nil {
		return nil, err
	}
	if _, err := ParseHeadTex(candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// ValidateHeadTexCandidate confere estrutura + decode do candidato contra o
// RGBA de referência (limite generoso pois o BC1 é lossy).
func ValidateHeadTexCandidate(candidate []byte, entryName string, referenceRGBA []byte, limit int) error {
	entries, err := ParseHeadTex(candidate)
	if err != nil {
		return err
	}
	entry, ok := FindTexEntry(entries, entryName)
	if !ok {
		return dbErr("Entrada %q sumiu do candidato.", entryName)
	}
	tex, err := LoadTexEntry(candidate, entry)
	if err != nil {
		return err
	}
	decoded, width, height, err := DecodeHeadBCT(tex)
	if err != nil {
		return err
	}
	if len(referenceRGBA) != width*height*4 {
		return dbErr("Dimensões do candidato divergem do alvo.")
	}
	worst := 0
	for i := range decoded {
		diff := int(decoded[i]) - int(referenceRGBA[i])
		if diff < 0 {
			diff = -diff
		}
		if diff > worst {
			worst = diff
		}
	}
	if worst > limit {
		return dbErr("Roundtrip BC1 reprovado: maior diferença de canal = %d > %d.", worst, limit)
	}
	return nil
}

// SaveHeadTexture grava um headXXXX.tex com a textura RGBA substituída.
// O nível 0 e a cadeia de mips 1024×1024 são regenerados (sem herdar a arte
// antiga do doador); as demais entradas do container ficam byte a byte.
// Devolve o caminho do backup criado. expectedHash vazio desativa a conferência
// de hash (equivalente a expected_hash=None no Python).
func SaveHeadTexture(path string, rgba []byte, entryName, expectedHash string) (string, error) {
	data, err := ReadFile(path)
	if err != nil {
		return "", err
	}
	currentHash := Sha256Hex(data)
	if expectedHash != "" && currentHash != expectedHash {
		return "", dbErr("O arquivo mudou desde que foi aberto. Reabra-o para não sobrescrever alterações mais recentes.")
	}
	entries, err := ParseHeadTex(data)
	if err != nil {
		return "", err
	}
	entry, ok := FindTexEntry(entries, entryName)
	if !ok {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name
		}
		return "", dbErr("Entrada %q não existe em %s; disponíveis: %s",
			entryName, filepath.Base(path), strings.Join(names, ", "))
	}
	originalBCT, err := LoadTexEntry(data, entry)
	if err != nil {
		return "", err
	}
	header := originalBCT[:TexHeaderSize]
	newBCT, err := EncodeHeadBCT(rgba, header, nil)
	if err != nil {
		return "", err
	}
	candidate, err := RepackHeadTex(data, map[string][]byte{entry.Name: newBCT}, 0)
	if err != nil {
		return "", err
	}
	if err := ValidateHeadTexCandidate(candidate, entry.Name, rgba, 128); err != nil {
		return "", err
	}
	return WriteFileAtomic(path, currentHash, candidate, nil)
}

// ---------------------------------------------------------------------------
// filetbl.txt, mapeamento de jogadores e pasta de heads
// ---------------------------------------------------------------------------

// HeadEntry descreve um head encontrado no filetbl.txt.
type HeadEntry struct {
	PID         int      `json:"pid"`
	HeadFile    string   `json:"head_file"`
	TextureFile string   `json:"texture_file"`
	LodFiles    []string `json:"lod_files"`
}

// FileTblEntry é uma linha do filetbl.txt.
type FileTblEntry struct {
	Index    int    `json:"index"`
	Filename string `json:"filename"`
	Flags    int    `json:"flags"`
	Size     int    `json:"size"`
	Offset   int    `json:"offset"`
}

// ParseFileTbl parseia filetbl.txt (formato "caminho/arquivo.ext,ID" por linha,
// aceitando também o formato antigo de 5 colunas).
func ParseFileTbl(data []byte) []FileTblEntry {
	text := strings.ToValidUTF8(string(data), "\uFFFD")
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	entries := make([]FileTblEntry, 0)
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		if idx := strings.LastIndex(line, ","); idx >= 0 {
			name := strings.TrimSpace(line[:idx])
			rawID := strings.TrimSpace(line[idx+1:])
			value, err := strconv.Atoi(rawID)
			if err == nil {
				entries = append(entries, FileTblEntry{Index: value, Filename: name})
			}
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 5 {
			index, err1 := strconv.Atoi(parts[0])
			flags, err2 := strconv.Atoi(parts[2])
			size, err3 := strconv.Atoi(parts[3])
			offset, err4 := strconv.Atoi(parts[4])
			if err1 == nil && err2 == nil && err3 == nil && err4 == nil {
				entries = append(entries, FileTblEntry{
					Index:    index,
					Filename: parts[1],
					Flags:    flags,
					Size:     size,
					Offset:   offset,
				})
			}
		}
	}
	return entries
}

// ParseFileTblFile lê e parseia um filetbl.txt do disco.
func ParseFileTblFile(path string) ([]FileTblEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler o filetbl.txt: %v", err)
	}
	return ParseFileTbl(data), nil
}

// FindHeadEntries extrai entradas headXXXX.big do filetbl.
func FindHeadEntries(entries []FileTblEntry) map[int]HeadEntry {
	heads := make(map[int]HeadEntry)
	for _, entry := range entries {
		name := strings.ReplaceAll(entry.Filename, "\\", "/")
		if slash := strings.LastIndex(name, "/"); slash >= 0 {
			name = name[slash+1:]
		}
		base := strings.ToLower(name)
		if !strings.HasPrefix(base, "head") || !strings.HasSuffix(base, ".big") {
			continue
		}
		pidStr := base[4:8]
		pid, err := strconv.ParseInt(pidStr, 16, 32)
		if err != nil {
			continue
		}
		heads[int(pid)] = HeadEntry{
			PID:         int(pid),
			HeadFile:    "head" + pidStr + ".big",
			TextureFile: "head" + pidStr + ".tex",
			LodFiles:    []string{},
		}
	}
	return heads
}

// PlayerHeadInfo é o mapeamento de um jogador para seu head 3D.
type PlayerHeadInfo struct {
	PlayerIndex int    `json:"player_index"`
	PID         int    `json:"pid"`
	Name        string `json:"name"`
	HasHead     bool   `json:"has_head"`
	HeadFile    string `json:"head_file"`
	TextureFile string `json:"texture_file"`
}

// BuildPlayerHeadMapping monta índice do jogador → info de head.
func BuildPlayerHeadMapping(players []Player, filetbl []FileTblEntry) map[int]PlayerHeadInfo {
	heads := FindHeadEntries(filetbl)
	mapping := make(map[int]PlayerHeadInfo, len(players))
	for _, p := range players {
		headInfo, ok := heads[p.PID]
		info := PlayerHeadInfo{
			PlayerIndex: p.Index,
			PID:         p.PID,
			Name:        p.FullName(),
			HasHead:     ok,
		}
		if ok {
			info.HeadFile = headInfo.HeadFile
			info.TextureFile = headInfo.TextureFile
		}
		mapping[p.Index] = info
	}
	return mapping
}

// HeadPair aponta os arquivos de um head disponível na pasta heads/.
type HeadPair struct {
	PID     int    `json:"pid"`
	BigPath string `json:"big_path"`
	TexPath string `json:"tex_path"`
}

// ScanHeadsFolder varre a pasta heads/ por arquivos head*.big e a textura
// correspondente (.tex, .tga ou .bct, nesta ordem).
func ScanHeadsFolder(headsDir string) (map[int]HeadPair, error) {
	matches, err := filepath.Glob(filepath.Join(headsDir, "head*.big"))
	if err != nil {
		return nil, dbErr("Não foi possível varrer a pasta de heads: %v", err)
	}
	heads := make(map[int]HeadPair)
	for _, bigPath := range matches {
		base := filepath.Base(bigPath)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		pidStr := ""
		if len(stem) > 4 {
			end := len(stem)
			if end > 8 {
				end = 8
			}
			pidStr = stem[4:end]
		}
		pid, err := strconv.ParseInt(pidStr, 16, 32)
		if err != nil {
			continue
		}
		texPath := ""
		for _, suffix := range []string{".tex", ".tga", ".bct"} {
			candidate := filepath.Join(headsDir, "head"+pidStr+suffix)
			if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
				texPath = candidate
				break
			}
		}
		heads[int(pid)] = HeadPair{PID: int(pid), BigPath: bigPath, TexPath: texPath}
	}
	return heads, nil
}

// BuildHeadSwapInstructions gera o texto manual de troca de heads 3D.
func BuildHeadSwapInstructions(swaps [][2]int) string {
	lines := []string{
		"# Instruções para troca de heads 3D",
		"# 1. Copie os arquivos headXXXX.big na pasta heads/",
		"# 2. Edite filetbl.txt para registrar novos arquivos",
		"# 3. Atualize o PID no players.bcd se necessário",
		"",
	}
	for _, swap := range swaps {
		srcHex := fmt.Sprintf("%04x", swap[0])
		tgtHex := fmt.Sprintf("%04x", swap[1])
		lines = append(lines,
			fmt.Sprintf("# Trocar head de PID %d (0x%s) para usar head de PID %d (0x%s)",
				swap[1], tgtHex, swap[0], srcHex),
			fmt.Sprintf("copy heads\\head%s.big heads\\head%s.big", srcHex, tgtHex),
			fmt.Sprintf("copy heads\\head%s.tex heads\\head%s.tex  # se existir", srcHex, tgtHex),
			fmt.Sprintf("# Em filetbl.txt, adicione/atualize entradas para head%s.big e head%s.tex", tgtHex, tgtHex),
			"",
		)
	}
	return strings.Join(lines, "\n")
}
