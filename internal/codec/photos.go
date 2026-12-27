package codec

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"sort"
	"strconv"
)

// Constantes do arquivo photos.big e das fotos 2D (256x256 DXT5/BC3).
// BigMagic, BCTHeader, BC3Bytes e PhotoTexels vêm de assets.go.
const (
	PhotoWidth     = 256
	PhotoHeight    = 256
	PhotoTexBytes  = BCTHeader + BC3Bytes
	PhotoEntryFmt  = 4
	PhotoEntryMips = 1
)

// PhotoName devolve o nome de entrada da foto do jogador (photNNNN.bct).
func PhotoName(playerID int) (string, error) {
	if playerID < 0 || playerID > 0xFFFF {
		return "", dbErr("ID de jogador inválido para foto: %d.", playerID)
	}
	return fmt.Sprintf("phot%04d.bct", playerID), nil
}

// PhotoEntry é uma entrada do contêiner photos.big.
type PhotoEntry struct {
	Name           string `json:"name"`
	NameOffset     int    `json:"name_offset"`
	CompressedSize int    `json:"compressed_size"`
	DataOffset     int    `json:"data_offset"`
	FileFormat     uint32 `json:"file_format"`
	Mips           uint32 `json:"mips"`
}

// PhotoArchive é o contêiner photos.big carregado em memória.
type PhotoArchive struct {
	Data    []byte
	Entries []PhotoEntry
	byName  map[string]int
}

// LoadPhotoArchive lê e valida photos.big do disco.
func LoadPhotoArchive(path string) (*PhotoArchive, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler o arquivo de fotos: %v", err)
	}
	return ParsePhotoArchive(data)
}

// ParsePhotoArchive valida e carrega um contêiner photos.big em memória.
func ParsePhotoArchive(data []byte) (*PhotoArchive, error) {
	if len(data) < 24 {
		return nil, dbErr("Arquivo de fotos curto demais.")
	}
	magic := binary.LittleEndian.Uint32(data[0:])
	dataStart := binary.LittleEndian.Uint32(data[4:])
	fileSize := binary.LittleEndian.Uint32(data[8:])
	count := binary.LittleEndian.Uint32(data[12:])
	headerSize := binary.LittleEndian.Uint32(data[16:])
	nameTable := binary.LittleEndian.Uint32(data[20:])
	if magic != BigMagic {
		return nil, dbErr("Assinatura BigFile não reconhecida.")
	}
	if count == 0 || count > 5000 {
		return nil, dbErr("Quantidade de fotos fora do esperado: %d.", count)
	}
	if headerSize != 24 || int(nameTable) != 24+int(count)*20 {
		return nil, dbErr("Tabela de nomes do arquivo de fotos fora do layout validado.")
	}
	if int(dataStart) > len(data) || int(fileSize) != len(data) {
		return nil, dbErr("Tamanho declarado do arquivo de fotos não confere.")
	}
	entries := make([]PhotoEntry, 0, count)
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
		endRel := -1
		for i := nameOffset; i < len(data); i++ {
			if data[i] == 0 {
				endRel = i
				break
			}
		}
		if endRel < 0 {
			return nil, dbErr("Nome sem terminador na entrada %d.", index)
		}
		rawName := data[nameOffset:endRel]
		for _, ch := range rawName {
			if ch > 0x7f {
				return nil, dbErr("Nome de foto não ASCII na entrada %d.", index)
			}
		}
		name := string(rawName)
		if len(name) < 4 || name[len(name)-4:] != ".bct" {
			return nil, dbErr("Entrada de foto inesperada: %q.", name)
		}
		if dataOffset+compressedSize > len(data) || compressedSize < 4 {
			return nil, dbErr("Dados fora do arquivo na entrada %q.", name)
		}
		if dataOffset%4 != 0 {
			return nil, dbErr("data_offset não múltiplo de 4 na entrada %q (%d); layout fora do estoque do jogo.",
				name, dataOffset)
		}
		entries = append(entries, PhotoEntry{
			Name:           name,
			NameOffset:     nameOffset,
			CompressedSize: compressedSize,
			DataOffset:     dataOffset,
			FileFormat:     fileFormat,
			Mips:           mips,
		})
	}
	archive := &PhotoArchive{Data: data, Entries: entries, byName: make(map[string]int, len(entries))}
	for i, entry := range entries {
		if _, exists := archive.byName[entry.Name]; exists {
			return nil, dbErr("O arquivo contém nomes de foto repetidos.")
		}
		archive.byName[entry.Name] = i
	}
	return archive, nil
}

func (a *PhotoArchive) entry(playerID int) (PhotoEntry, error) {
	name, err := PhotoName(playerID)
	if err != nil {
		return PhotoEntry{}, err
	}
	index, ok := a.byName[name]
	if !ok {
		return PhotoEntry{}, dbErr("A foto %s não existe neste arquivo.", name)
	}
	return a.Entries[index], nil
}

// Has informa se a foto do jogador existe neste arquivo.
func (a *PhotoArchive) Has(playerID int) bool {
	name, err := PhotoName(playerID)
	if err != nil {
		return false
	}
	_, ok := a.byName[name]
	return ok
}

// Raw devolve os bytes comprimidos originais da entrada da foto.
func (a *PhotoArchive) Raw(playerID int) ([]byte, error) {
	entry, err := a.entry(playerID)
	if err != nil {
		return nil, err
	}
	return a.Data[entry.DataOffset : entry.DataOffset+entry.CompressedSize], nil
}

// Tex descompacta e devolve o BCT completo (48 + 65536) da foto.
func (a *PhotoArchive) Tex(playerID int) ([]byte, error) {
	raw, err := a.Raw(playerID)
	if err != nil {
		return nil, err
	}
	name, _ := PhotoName(playerID)
	if len(raw) < 4 {
		return nil, dbErr("A foto %s não pôde ser descomprimida.", name)
	}
	expected := int(binary.BigEndian.Uint32(raw[0:4]))
	tex, err := zlibDecompress(raw[4:])
	if err != nil {
		return nil, dbErr("A foto %s não pôde ser descomprimida.", name)
	}
	if len(tex) != expected {
		return nil, dbErr("Tamanho descomprimido divergente em %s (%s != %s).",
			name, commaInt(len(tex)), commaInt(expected))
	}
	if len(tex) != PhotoTexBytes {
		return nil, dbErr("%s tem %s bytes; o editor só valida 256x256 DXT5.",
			name, commaInt(len(tex)))
	}
	return tex, nil
}

// Decode devolve o RGBA 256x256 (262.144 bytes) da foto.
func (a *PhotoArchive) Decode(playerID int) ([]byte, error) {
	tex, err := a.Tex(playerID)
	if err != nil {
		return nil, err
	}
	return DecodePhotoBCT(tex)
}

// Header devolve os 48 bytes de cabeçalho BCT da foto.
func (a *PhotoArchive) Header(playerID int) ([]byte, error) {
	tex, err := a.Tex(playerID)
	if err != nil {
		return nil, err
	}
	return tex[:BCTHeader], nil
}

func (a *PhotoArchive) firstEntryPID() int {
	if len(a.Entries) == 0 {
		return 0
	}
	name := a.Entries[0].Name
	if len(name) < 8 {
		return 0
	}
	value, err := strconv.Atoi(name[4:8])
	if err != nil {
		return 0
	}
	return value
}

// tilePhotoBC3 aplica o swizzle Xbox 360 da foto (BC3 64x64 blocos, 16 B).
func tilePhotoBC3(data []byte) ([]byte, error) {
	if len(data) != BC3Bytes {
		return nil, dbErr("Tiling BC3 espera 65.536 bytes.")
	}
	output := make([]byte, len(data))
	for by := 0; by < 64; by++ {
		for bx := 0; bx < 64; bx++ {
			source := (by*64 + bx) * 16
			destination := TiledOffset(bx, by, 64, 4)
			copy(output[destination:destination+16], data[source:source+16])
		}
	}
	return output, nil
}

// untilePhotoBC3 reverte o swizzle Xbox 360 da foto.
func untilePhotoBC3(data []byte) ([]byte, error) {
	if len(data) != BC3Bytes {
		return nil, dbErr("Untiling BC3 espera 65.536 bytes.")
	}
	output := make([]byte, len(data))
	for by := 0; by < 64; by++ {
		for bx := 0; bx < 64; bx++ {
			source := TiledOffset(bx, by, 64, 4)
			destination := (by*64 + bx) * 16
			copy(output[destination:destination+16], data[source:source+16])
		}
	}
	return output, nil
}

// DecodePhotoBCT decodifica um BCT completo 256x256 DXT5 em RGBA.
func DecodePhotoBCT(tex []byte) ([]byte, error) {
	if len(tex) != PhotoTexBytes {
		return nil, dbErr("BCT com %s bytes; esperado %s para 256x256 DXT5.",
			commaInt(len(tex)), commaInt(PhotoTexBytes))
	}
	tiled, err := Swap16(tex[BCTHeader:])
	if err != nil {
		return nil, err
	}
	linear, err := untilePhotoBC3(tiled)
	if err != nil {
		return nil, err
	}
	return DecodeBC3(linear)
}

// EncodePhotoBCT codifica RGBA 256x256 em BCT usando o cabeçalho de 48 bytes.
func EncodePhotoBCT(rgba, header []byte) ([]byte, error) {
	if len(header) != BCTHeader {
		return nil, dbErr("Cabeçalho BCT precisa ter 48 bytes.")
	}
	linear, err := EncodeBC3(rgba)
	if err != nil {
		return nil, err
	}
	tiled, err := tilePhotoBC3(linear)
	if err != nil {
		return nil, err
	}
	swapped, err := Swap16(tiled)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, BCTHeader+len(swapped))
	out = append(out, header...)
	out = append(out, swapped...)
	return out, nil
}

// PhotoReplacement é uma foto RGBA a substituir/inserir.
type PhotoReplacement struct {
	PID  int
	RGBA []byte
}

func (a *PhotoArchive) encodeEntryTex(playerID int, rgba []byte) ([]byte, error) {
	var header []byte
	if a.Has(playerID) {
		tex, err := a.Tex(playerID)
		if err != nil {
			return nil, err
		}
		header = append([]byte(nil), tex[:BCTHeader]...)
	} else {
		donorTex, err := a.Tex(a.firstEntryPID())
		if err != nil {
			return nil, err
		}
		header = append([]byte(nil), donorTex[:BCTHeader]...)
		// O campo 12..15 é um identificador; mantém o doador e troca por CRC do ID.
		crc := crc32.ChecksumIEEE([]byte(fmt.Sprintf("Bigs2Editor-%d", playerID)))
		binary.BigEndian.PutUint32(header[12:16], crc)
	}
	return EncodePhotoBCT(rgba, header)
}

// BuildWithPhotos substitui/insere fotos RGBA. Novas fotos entram no fim em
// ordem crescente de PID (ordem determinística). Entradas não substituídas
// preservam os bytes comprimidos originais.
func BuildWithPhotos(a *PhotoArchive, replacements map[int][]byte) ([]byte, error) {
	if len(replacements) == 0 {
		return a.Data, nil
	}
	pids := make([]int, 0, len(replacements))
	for pid := range replacements {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	ordered := make([]PhotoReplacement, 0, len(pids))
	for _, pid := range pids {
		ordered = append(ordered, PhotoReplacement{PID: pid, RGBA: replacements[pid]})
	}
	return BuildWithPhotosOrdered(a, ordered)
}

// BuildWithPhotosOrdered é a versão que preserva a ordem de inserção das
// fotos novas (equivalente ao dict Python).
func BuildWithPhotosOrdered(a *PhotoArchive, replacements []PhotoReplacement) ([]byte, error) {
	if len(replacements) == 0 {
		return a.Data, nil
	}
	changed := make(map[string][]byte, len(replacements))
	newOrder := make([]string, 0, len(replacements))
	for _, rep := range replacements {
		name, err := PhotoName(rep.PID)
		if err != nil {
			return nil, err
		}
		if len(rep.RGBA) != PhotoTexels*4 {
			return nil, dbErr("Foto de %s não tem 256x256 RGBA.", name)
		}
		tex, err := a.encodeEntryTex(rep.PID, rep.RGBA)
		if err != nil {
			return nil, err
		}
		compressed, err := zlibCompressLevel9(tex)
		if err != nil {
			return nil, dbErr("Falha ao comprimir %s: %v", name, err)
		}
		raw := make([]byte, 4+len(compressed))
		binary.BigEndian.PutUint32(raw[0:4], uint32(len(tex)))
		copy(raw[4:], compressed)
		if _, existed := changed[name]; !existed {
			newOrder = append(newOrder, name)
		}
		changed[name] = raw
	}

	// Mantém a ordem original; novas fotos entram no fim.
	ordered := make([]ContainerEntry, 0, len(a.Entries)+len(newOrder))
	existing := make(map[string]bool, len(a.Entries))
	for _, entry := range a.Entries {
		existing[entry.Name] = true
		if raw, ok := changed[entry.Name]; ok {
			ordered = append(ordered, ContainerEntry{
				Name:       entry.Name,
				Raw:        raw,
				FileFormat: entry.FileFormat,
				Mips:       entry.Mips,
			})
		} else {
			ordered = append(ordered, ContainerEntry{
				Name:       entry.Name,
				Raw:        a.Data[entry.DataOffset : entry.DataOffset+entry.CompressedSize],
				FileFormat: entry.FileFormat,
				Mips:       entry.Mips,
			})
		}
	}
	for _, name := range newOrder {
		if existing[name] {
			continue
		}
		existing[name] = true
		ordered = append(ordered, ContainerEntry{
			Name:       name,
			Raw:        changed[name],
			FileFormat: PhotoEntryFmt,
			Mips:       PhotoEntryMips,
		})
	}

	headerDataStart := int(binary.LittleEndian.Uint32(a.Data[4:8]))
	startAlignment, ok := InferStartAlignment(headerDataStart, a.Entries[0].DataOffset)
	if !ok {
		startAlignment = 0
	}
	pairs := make([][2]int, len(a.Entries))
	for i, entry := range a.Entries {
		pairs[i] = [2]int{entry.DataOffset, entry.CompressedSize}
	}
	alignment := InferContainerAlignment(pairs, startAlignment)
	return BuildContainer(BigMagic, ordered, alignment, startAlignment)
}
