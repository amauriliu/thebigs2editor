package codec

import (
	"encoding/binary"
	"fmt"
)

// Constantes de container BigFile.
const (
	BigMagic    = 0x01020304
	BCTHeader   = 48
	BC3Bytes    = 65536
	PhotoTexels = 256 * 256
)

// ContainerEntry é uma entrada pronta para montar um BigFile.
type ContainerEntry struct {
	Name       string
	Raw        []byte
	FileFormat uint32
	Mips       uint32
}

// AlignUp arredonda value para cima no múltiplo de alignment (potência de 2).
func AlignUp(value, alignment int) int {
	return (value + alignment - 1) &^ (alignment - 1)
}

func validAlignment(alignment int) bool {
	switch alignment {
	case 4, 8, 16, 32, 64, 128, 256, 512, 1024, 2048:
		return true
	}
	return false
}

// InferContainerAlignment devolve o maior alinhamento (16, 8 ou 4) que
// reproduz o layout original exato. extra é o alinhamento inicial conhecido
// (0 quando desconhecido).
func InferContainerAlignment(offsetsSizes [][2]int, extra int) int {
	if len(offsetsSizes) == 0 {
		return 4
	}
	candidates := make([]int, 0, 4)
	if extra == 8 || extra == 16 || extra == 32 || extra == 64 || extra == 128 ||
		extra == 256 || extra == 512 || extra == 1024 || extra == 2048 {
		candidates = append(candidates, extra)
	}
	candidates = append(candidates, 16, 8, 4)
	if len(offsetsSizes) == 1 {
		off0 := offsetsSizes[0][0]
		for _, alignment := range candidates {
			if off0%alignment == 0 {
				return alignment
			}
		}
		return 4
	}
	for _, alignment := range candidates {
		ok := true
		for _, pair := range offsetsSizes {
			if pair[0]%alignment != 0 {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		gapsOK := true
		for i := 0; i+1 < len(offsetsSizes); i++ {
			off, size := offsetsSizes[i][0], offsetsSizes[i][1]
			nextOff := offsetsSizes[i+1][0]
			if AlignUp(off+size, alignment) != nextOff {
				gapsOK = false
				break
			}
		}
		if gapsOK {
			return alignment
		}
	}
	return 4
}

// InferStartAlignment devolve o alinhamento do primeiro offset de dados.
// ok é false quando o offset original não é reproduzível.
func InferStartAlignment(headerDataStart, firstOffset int) (int, bool) {
	if firstOffset < headerDataStart || firstOffset%4 != 0 {
		return 0, false
	}
	for _, alignment := range []int{2048, 1024, 512, 256, 128, 64, 32, 16, 8, 4} {
		if AlignUp(headerDataStart, alignment) == firstOffset {
			return alignment, true
		}
	}
	return 0, false
}

// BuildContainer monta um contêiner BigFile com layout alinhado.
// startAlignment <= 0 significa "usar alignment".
func BuildContainer(magic uint32, entries []ContainerEntry, alignment, startAlignment int) ([]byte, error) {
	if !validAlignment(alignment) {
		return nil, dbErr("Alinhamento de contêiner inválido: %d.", alignment)
	}
	if startAlignment <= 0 {
		startAlignment = alignment
	}
	if !validAlignment(startAlignment) {
		return nil, dbErr("Alinhamento inicial inválido: %d.", startAlignment)
	}
	count := len(entries)
	if count <= 0 || count > 10000 {
		return nil, dbErr("Quantidade de entradas fora do esperado: %d.", count)
	}
	nameTable := 24 + count*20
	nameLen := 0
	for _, entry := range entries {
		nameLen += len(entry.Name) + 1
	}
	headerDataStart := nameTable + nameLen
	dataStart := AlignUp(headerDataStart, startAlignment)
	if dataStart%alignment != 0 {
		return nil, dbErr("Alinhamento inicial %d incompatível com o de gaps %d.",
			startAlignment, alignment)
	}
	table := make([]byte, 0, count*20)
	names := make([]byte, 0, nameLen)
	blobs := make([]byte, 0, dataStart)
	nameOffset := nameTable
	for index, entry := range entries {
		offset := dataStart + len(blobs)
		if offset%4 != 0 {
			return nil, dbErr("data_offset não múltiplo de 4 ao montar entrada %d (%q).",
				index, entry.Name)
		}
		var row [20]byte
		binary.LittleEndian.PutUint32(row[0:], uint32(nameOffset))
		binary.LittleEndian.PutUint32(row[4:], uint32(len(entry.Raw)))
		binary.LittleEndian.PutUint32(row[8:], uint32(offset))
		binary.LittleEndian.PutUint32(row[12:], entry.FileFormat)
		binary.LittleEndian.PutUint32(row[16:], entry.Mips)
		table = append(table, row[:]...)
		names = append(names, entry.Name...)
		names = append(names, 0)
		nameOffset += len(entry.Name) + 1
		blobs = append(blobs, entry.Raw...)
		if index < count-1 {
			pad := AlignUp(len(blobs), alignment) - len(blobs)
			blobs = append(blobs, make([]byte, pad)...)
		}
	}
	fileSize := dataStart + len(blobs)
	header := make([]byte, 24)
	binary.LittleEndian.PutUint32(header[0:], magic)
	binary.LittleEndian.PutUint32(header[4:], uint32(headerDataStart))
	binary.LittleEndian.PutUint32(header[8:], uint32(fileSize))
	binary.LittleEndian.PutUint32(header[12:], uint32(count))
	binary.LittleEndian.PutUint32(header[16:], 24)
	binary.LittleEndian.PutUint32(header[20:], uint32(nameTable))
	namesPad := dataStart - headerDataStart
	candidate := make([]byte, 0, fileSize)
	candidate = append(candidate, header...)
	candidate = append(candidate, table...)
	candidate = append(candidate, names...)
	candidate = append(candidate, make([]byte, namesPad)...)
	candidate = append(candidate, blobs...)
	if len(candidate) != fileSize {
		return nil, dbErr("Falha interna ao montar o contêiner BigFile.")
	}
	return candidate, nil
}

// TiledOffset replica a fórmula do swizzle Xenos (GetTiledOffset2D).
func TiledOffset(x, y, pitchAligned, bpbLog2 int) int {
	outerBlocks := (((y >> 5) * (pitchAligned >> 5)) + (x >> 5)) << 6
	innerBlocks := (((y >> 1) & 0b111) << 3) | (x & 0b111)
	oib := (outerBlocks | innerBlocks) << bpbLog2
	bank := (y >> 4) & 1
	pipe := ((x >> 3) & 0b11) ^ (((y >> 3) & 1) << 1)
	return ((y & 1) << 4) |
		(pipe << 6) |
		(bank << 11) |
		(oib & 0xF) |
		(((oib >> 4) & 1) << 5) |
		(((oib >> 5) & 0b111) << 8) |
		((oib >> 8) << 12)
}

// TiledLevelSpan devolve o tamanho do nível 0 segundo o swizzle real.
func TiledLevelSpan(width, height, blockLog2 int) int {
	blocksX := width >> 2
	blocksY := height >> 2
	blockSize := 1 << blockLog2
	span := blocksX * blocksY * blockSize
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			end := TiledOffset(bx, by, blocksX, blockLog2) + blockSize
			if end > span {
				span = end
			}
		}
	}
	return span
}

// Swap16 troca cada par de bytes.
func Swap16(data []byte) ([]byte, error) {
	if len(data)%2 != 0 {
		return nil, dbErr("Troca de pares exige quantidade par de bytes.")
	}
	out := make([]byte, len(data))
	copy(out, data)
	for i := 0; i+1 < len(out); i += 2 {
		out[i], out[i+1] = out[i+1], out[i]
	}
	return out, nil
}

func expand565(value uint16) (int, int, int) {
	r := int((value >> 11) & 0x1F)
	g := int((value >> 5) & 0x3F)
	b := int(value & 0x1F)
	return (r << 3) | (r >> 2), (g << 2) | (g >> 4), (b << 3) | (b >> 2)
}

func pack565(r, g, b int) uint16 {
	return uint16(((r >> 3) << 11) | ((g >> 2) << 5) | (b >> 3))
}

// DecodeBC3Block decodifica um bloco BC3 de 16 bytes em 16 pixels RGBA.
func DecodeBC3Block(block []byte) ([16][4]uint8, error) {
	var out [16][4]uint8
	if len(block) != 16 {
		return out, dbErr("Bloco BC3 incompleto.")
	}
	a0, a1 := int(block[0]), int(block[1])
	alphaBits := uint64(0)
	for i := 0; i < 6; i++ {
		alphaBits |= uint64(block[2+i]) << (8 * i)
	}
	alphas := [8]int{}
	alphas[0], alphas[1] = a0, a1
	if a0 > a1 {
		for i := 1; i <= 6; i++ {
			alphas[i+1] = ((7-i)*a0 + i*a1) / 7
		}
	} else {
		for i := 1; i <= 4; i++ {
			alphas[i+1] = ((5-i)*a0 + i*a1) / 5
		}
		alphas[6], alphas[7] = 0, 255
	}
	c0 := binary.LittleEndian.Uint16(block[8:])
	c1 := binary.LittleEndian.Uint16(block[10:])
	r0, g0, b0 := expand565(c0)
	r1, g1, b1 := expand565(c1)
	var colors [4][3]int
	colors[0] = [3]int{r0, g0, b0}
	colors[1] = [3]int{r1, g1, b1}
	if c0 > c1 {
		colors[2] = [3]int{(2*r0 + r1) / 3, (2*g0 + g1) / 3, (2*b0 + b1) / 3}
		colors[3] = [3]int{(r0 + 2*r1) / 3, (g0 + 2*g1) / 3, (b0 + 2*b1) / 3}
	} else {
		colors[2] = [3]int{(r0 + r1) / 2, (g0 + g1) / 2, (b0 + b1) / 2}
		colors[3] = [3]int{0, 0, 0}
	}
	colorBits := binary.LittleEndian.Uint32(block[12:])
	for i := 0; i < 16; i++ {
		colorIndex := int((colorBits >> (2 * i)) & 3)
		alphaIndex := int((alphaBits >> (3 * i)) & 7)
		out[i] = [4]uint8{
			uint8(colors[colorIndex][0]),
			uint8(colors[colorIndex][1]),
			uint8(colors[colorIndex][2]),
			uint8(alphas[alphaIndex]),
		}
	}
	return out, nil
}

// EncodeBC3Block codifica 16 pixels RGBA num bloco BC3 de 16 bytes.
func EncodeBC3Block(pixels [][4]uint8) ([]byte, error) {
	if len(pixels) != 16 {
		return nil, dbErr("Um bloco BC3 precisa de exatamente 16 pixels.")
	}
	alphas := [16]int{}
	for i, pixel := range pixels {
		a := int(pixel[3])
		if a < 0 {
			a = 0
		} else if a > 255 {
			a = 255
		}
		alphas[i] = a
	}
	a0, a1 := alphas[0], alphas[0]
	for _, a := range alphas {
		if a > a0 {
			a0 = a
		}
		if a < a1 {
			a1 = a
		}
	}
	if a0 == a1 {
		a1 = a0 - 1
		if a1 < 0 {
			a1 = 0
		}
	}
	alphaValues := [8]int{a0, a1}
	for i := 1; i <= 6; i++ {
		alphaValues[i+1] = ((7-i)*a0 + i*a1) / 7
	}
	alphaBits := uint64(0)
	for i, alpha := range alphas {
		index := 0
		best := absInt(alphaValues[0] - alpha)
		for j := 1; j < 8; j++ {
			if d := absInt(alphaValues[j] - alpha); d < best {
				best = d
				index = j
			}
		}
		alphaBits |= uint64(index) << (3 * i)
	}
	reds := [16]int{}
	greens := [16]int{}
	blues := [16]int{}
	for i, pixel := range pixels {
		reds[i] = int(pixel[0])
		greens[i] = int(pixel[1])
		blues[i] = int(pixel[2])
	}
	r0, g0, b0 := reds[0], greens[0], blues[0]
	r1, g1, b1 := reds[0], greens[0], blues[0]
	for i := 1; i < 16; i++ {
		if reds[i] > r0 {
			r0 = reds[i]
		}
		if greens[i] > g0 {
			g0 = greens[i]
		}
		if blues[i] > b0 {
			b0 = blues[i]
		}
		if reds[i] < r1 {
			r1 = reds[i]
		}
		if greens[i] < g1 {
			g1 = greens[i]
		}
		if blues[i] < b1 {
			b1 = blues[i]
		}
	}
	c0, c1 := pack565(r0, g0, b0), pack565(r1, g1, b1)
	if c0 < c1 {
		c0, c1 = c1, c0
		r0, g0, b0, r1, g1, b1 = r1, g1, b1, r0, g0, b0
	}
	if c0 == c1 {
		if c1 > 0 {
			c1--
		}
	}
	colors := [4][3]int{
		{r0, g0, b0},
		{r1, g1, b1},
		{(2*r0 + r1) / 3, (2*g0 + g1) / 3, (2*b0 + b1) / 3},
		{(r0 + 2*r1) / 3, (g0 + 2*g1) / 3, (b0 + 2*b1) / 3},
	}
	colorBits := uint32(0)
	for i, pixel := range pixels {
		red, green, blue := int(pixel[0]), int(pixel[1]), int(pixel[2])
		index := 0
		best := sq(colors[0][0]-red) + sq(colors[0][1]-green) + sq(colors[0][2]-blue)
		for j := 1; j < 4; j++ {
			d := sq(colors[j][0]-red) + sq(colors[j][1]-green) + sq(colors[j][2]-blue)
			if d < best {
				best = d
				index = j
			}
		}
		colorBits |= uint32(index) << (2 * i)
	}
	out := make([]byte, 16)
	out[0], out[1] = uint8(a0), uint8(a1)
	for i := 0; i < 6; i++ {
		out[2+i] = byte((alphaBits >> (8 * i)) & 0xFF)
	}
	binary.LittleEndian.PutUint16(out[8:], c0)
	binary.LittleEndian.PutUint16(out[10:], c1)
	binary.LittleEndian.PutUint32(out[12:], colorBits)
	return out, nil
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sq(v int) int { return v * v }

// DecodeBC3 decodifica BC3 linear (256x256) para RGBA.
func DecodeBC3(data []byte) ([]byte, error) {
	if len(data) != BC3Bytes {
		return nil, dbErr("Textura BC3 com %s bytes; esperado %s.",
			commaInt(len(data)), commaInt(BC3Bytes))
	}
	output := make([]byte, PhotoTexels*4)
	blocksX := 256 / 4
	blocksY := 256 / 4
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			index := by*blocksX + bx
			pixels, err := DecodeBC3Block(data[index*16 : index*16+16])
			if err != nil {
				return nil, err
			}
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					pixel := pixels[py*4+px]
					dest := ((by*4+py)*256 + bx*4 + px) * 4
					copy(output[dest:dest+4], pixel[:])
				}
			}
		}
	}
	return output, nil
}

// EncodeBC3 codifica RGBA 256x256 em BC3 linear.
func EncodeBC3(rgba []byte) ([]byte, error) {
	if len(rgba) != PhotoTexels*4 {
		return nil, dbErr("Imagem RGBA com %s bytes; esperado %s.",
			commaInt(len(rgba)), commaInt(PhotoTexels*4))
	}
	output := make([]byte, BC3Bytes)
	blocksX := 256 / 4
	blocksY := 256 / 4
	offset := 0
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			pixels := make([][4]uint8, 0, 16)
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					source := ((by*4+py)*256 + bx*4 + px) * 4
					pixels = append(pixels, [4]uint8{
						rgba[source], rgba[source+1], rgba[source+2], rgba[source+3],
					})
				}
			}
			block, err := EncodeBC3Block(pixels)
			if err != nil {
				return nil, err
			}
			copy(output[offset:offset+16], block)
			offset += 16
		}
	}
	return output, nil
}

// commaInt formata inteiro com separador de milhar, como "{:,}" do Python.
func commaInt(value int) string {
	if value < 0 {
		return "-" + commaInt(-value)
	}
	text := fmt.Sprintf("%d", value)
	if len(text) <= 3 {
		return text
	}
	out := make([]byte, 0, len(text)+len(text)/3)
	first := len(text) % 3
	if first > 0 {
		out = append(out, text[:first]...)
	}
	for i := first; i < len(text); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, text[i:i+3]...)
	}
	return string(out)
}
