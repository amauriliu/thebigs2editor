package codec

import (
	"encoding/binary"
	"io"
	"os"
)

// BinkInfo descreve o cabeçalho de um vídeo Bink (.bik).
type BinkInfo struct {
	Valid     bool   `json:"valid"`
	Signature string `json:"signature"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Frames    int    `json:"frames"`
	Size      int64  `json:"size"`
	Reason    string `json:"reason"`
}

func latin1String(raw []byte) string {
	runes := make([]rune, len(raw))
	for i, b := range raw {
		runes[i] = rune(b)
	}
	return string(runes)
}

// IsBinkHeader diz se os primeiros bytes têm assinatura Bink 1 (BIK*) ou 2 (KB2*).
func IsBinkHeader(head []byte) bool {
	if len(head) < 4 {
		return false
	}
	return string(head[:3]) == "BIK" || string(head[:3]) == "KB2"
}

// BikInfoFromHead interpreta o cabeçalho Bink (largura/altura/quadros) com validação.
func BikInfoFromHead(head []byte, size int64) BinkInfo {
	signature := latin1String(head[:min(len(head), 4)])
	invalidReason := func(reason string) BinkInfo {
		return BinkInfo{Valid: false, Signature: signature, Size: size, Reason: reason}
	}
	if len(head) < 4 || !IsBinkHeader(head) {
		return invalidReason("assinatura Bink ausente (esperado BIK… ou KB2…)")
	}
	if size < 32 {
		return invalidReason("arquivo curto demais para ser um vídeo Bink")
	}
	info := BinkInfo{Valid: true, Signature: signature, Size: size}
	if len(head) >= 28 && string(head[:3]) == "BIK" {
		info.Frames = int(binary.LittleEndian.Uint32(head[8:12]))
		width := binary.LittleEndian.Uint32(head[20:24])
		height := binary.LittleEndian.Uint32(head[24:28])
		if width > 0 && width <= 16384 && height > 0 && height <= 16384 {
			info.Width = int(width)
			info.Height = int(height)
		}
	}
	return info
}

// ReadBikInfo lê os metadados de um arquivo .bik sem carregar o vídeo na RAM.
func ReadBikInfo(path string) (BinkInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return BinkInfo{}, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return BinkInfo{}, err
	}
	head := make([]byte, 48)
	n, err := io.ReadFull(file, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return BinkInfo{}, err
	}
	return BikInfoFromHead(head[:n], stat.Size()), nil
}

// ValidateBikFile devolve os metadados ou erro se o arquivo não for um Bink válido.
func ValidateBikFile(path string) (BinkInfo, error) {
	info, err := ReadBikInfo(path)
	if err != nil {
		return info, err
	}
	if !info.Valid {
		return info, dbErr("Arquivo não é um vídeo Bink válido: %s", info.Reason)
	}
	return info, nil
}

// ValidateBikBytes valida um Bink em memória.
func ValidateBikBytes(data []byte) (BinkInfo, error) {
	head := data
	if len(head) > 48 {
		head = head[:48]
	}
	info := BikInfoFromHead(head, int64(len(data)))
	if !info.Valid {
		return info, dbErr("Arquivo não é um vídeo Bink válido: %s", info.Reason)
	}
	return info, nil
}
