package codec

import (
	"encoding/binary"
	"strings"
)

// Constantes de teams.bcd.
const (
	TeamsTableOffset = 15
	TeamsRecordSize  = 476
	TeamsCount       = 45
)

// Constantes de uniforms.bcd.
const (
	UniformsTableOffset = 15
	UniformsRecordSize  = 145
	UniformsCount       = 146
)

// Team é um registro de teams.bcd (45 registros de 476 bytes).
type Team struct {
	Index        int      `json:"index"`
	City         string   `json:"city"`
	Name         string   `json:"name"`
	Abbr1        string   `json:"abbr1"`
	Abbr2        string   `json:"abbr2"`
	League       uint32   `json:"league"`
	Division     uint32   `json:"division"`
	ColorIndices []uint32 `json:"color_indices"`
}

// FullName devolve cidade + nome sem o acento circunflexo final.
func (t Team) FullName() string { return t.City + " " + strings.TrimRight(t.Name, "^") }

// Abbr devolve a abreviação em maiúsculas.
func (t Team) Abbr() string {
	return strings.ToUpper(strings.TrimRight(t.Abbr1, "\x00"))
}

// LeagueName devolve AL/NL.
func (t Team) LeagueName() string {
	switch t.League {
	case 0:
		return "AL"
	case 1:
		return "NL"
	default:
		return "?" + itoa(int(t.League))
	}
}

// DivisionName devolve o nome da divisão em português.
func (t Team) DivisionName() string {
	switch t.Division {
	case 0:
		return "Leste"
	case 1:
		return "Central"
	case 2:
		return "Oeste"
	default:
		return "?" + itoa(int(t.Division))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// decodeASCIIReplace replica bytes.decode('ascii', 'replace').
func decodeASCIIReplace(raw []byte) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, c := range raw {
		if c < 128 {
			b.WriteByte(c)
		} else {
			b.WriteString("\uFFFD")
		}
	}
	return b.String()
}

func cString(raw []byte) string {
	idx := 0
	for idx < len(raw) && raw[idx] != 0 {
		idx++
	}
	return decodeASCIIReplace(raw[:idx])
}

// ParseTeams lê os 45 registros de teams.bcd.
func ParseTeams(data []byte) ([]Team, error) {
	minNeeded := TeamsTableOffset + TeamsRecordSize
	if len(data) < minNeeded {
		return nil, dbErr("teams.bcd muito curto (%d < %d)", len(data), minNeeded)
	}
	teams := make([]Team, 0, TeamsCount)
	for i := 0; i < TeamsCount; i++ {
		base := TeamsTableOffset + i*TeamsRecordSize
		rec := make([]byte, TeamsRecordSize)
		end := base + TeamsRecordSize
		if end > len(data) {
			end = len(data)
		}
		if base < len(data) {
			copy(rec, data[base:end])
		}
		colors := make([]uint32, 40)
		for j := range colors {
			colors[j] = binary.BigEndian.Uint32(rec[240+j*4 : 244+j*4])
		}
		teams = append(teams, Team{
			Index:        i,
			City:         cString(rec[0:32]),
			Name:         cString(rec[32:64]),
			Abbr1:        cString(rec[64:68]),
			Abbr2:        cString(rec[68:72]),
			League:       binary.BigEndian.Uint32(rec[80:84]),
			Division:     binary.BigEndian.Uint32(rec[84:88]),
			ColorIndices: colors,
		})
	}
	return teams, nil
}

// writeFixedStr grava string ASCII null-padded em campo de largura fixa.
func writeFixedStr(result []byte, base, rel, width int, value string) error {
	raw := []byte(value)
	for _, b := range raw {
		if b >= 128 {
			return dbErr("valor contém caractere não ASCII")
		}
	}
	if len(raw) > width-1 {
		raw = raw[:width-1]
	}
	start := base + rel
	if start < 0 || start+width > len(result) {
		return dbErr("campo fora dos limites do arquivo")
	}
	copy(result[start:start+len(raw)], raw)
	for i := start + len(raw); i < start+width; i++ {
		result[i] = 0
	}
	return nil
}

func toIntSlice(value any) ([]int, bool) {
	switch v := value.(type) {
	case []any:
		out := make([]int, len(v))
		for i, item := range v {
			n, err := toInt(item)
			if err != nil {
				return nil, false
			}
			out[i] = n
		}
		return out, true
	case []int:
		return v, true
	case []int64:
		out := make([]int, len(v))
		for i, item := range v {
			out[i] = int(item)
		}
		return out, true
	case []uint32:
		out := make([]int, len(v))
		for i, item := range v {
			out[i] = int(item)
		}
		return out, true
	case []float64:
		out := make([]int, len(v))
		for i, item := range v {
			out[i] = int(item)
		}
		return out, true
	default:
		return nil, false
	}
}

func toStringSlice(value any) ([]string, bool) {
	switch v := value.(type) {
	case []any:
		out := make([]string, len(v))
		for i, item := range v {
			if s, ok := item.(string); ok {
				out[i] = s
			} else {
				out[i] = goString(item)
			}
		}
		return out, true
	case []string:
		return v, true
	default:
		return nil, false
	}
}

// ApplyTeamEdits aplica edições de time preservando todos os outros bytes.
func ApplyTeamEdits(original []byte, edits map[int]map[string]any) ([]byte, error) {
	if _, err := ParseTeams(original); err != nil {
		return nil, err
	}
	result := make([]byte, len(original))
	copy(result, original)
	for index, fields := range edits {
		if index < 0 || index >= TeamsCount {
			return nil, dbErr("Team index inválido: %d", index)
		}
		base := TeamsTableOffset + index*TeamsRecordSize
		for key, value := range fields {
			switch key {
			case "city", "name", "abbr1", "abbr2":
				rel, width := 0, 32
				switch key {
				case "name":
					rel = 32
				case "abbr1":
					rel, width = 64, 4
				case "abbr2":
					rel, width = 68, 4
				}
				if err := writeFixedStr(result, base, rel, width, goString(value)); err != nil {
					return nil, err
				}
			case "league", "division":
				n, err := toInt(value)
				if err != nil {
					return nil, dbErr("Valor inválido para %s", key)
				}
				rel := 80
				if key == "division" {
					rel = 84
				}
				if base+rel+4 > len(result) {
					return nil, dbErr("campo %s fora dos limites do arquivo", key)
				}
				binary.BigEndian.PutUint32(result[base+rel:base+rel+4], uint32(n))
			case "color_indices":
				values, ok := toIntSlice(value)
				if !ok || len(values) != 40 {
					return nil, dbErr("color_indices deve ser lista/tupla de 40 inteiros")
				}
				if base+400 > len(result) {
					return nil, dbErr("color_indices fora dos limites do arquivo")
				}
				for j, n := range values {
					binary.BigEndian.PutUint32(result[base+240+j*4:base+244+j*4], uint32(n))
				}
			default:
				return nil, dbErr("Campo de time desconhecido: %s", key)
			}
		}
	}
	return result, nil
}

// Uniform é um registro de uniforms.bcd.
type Uniform struct {
	Index       int      `json:"index"`
	TypeName    string   `json:"type_name"`
	TextureName string   `json:"texture_name"`
	TextureRef  string   `json:"texture_ref"`
	Style       string   `json:"style"`
	Colors      []string `json:"colors"`
	PatternData []uint32 `json:"pattern_data"`
}

// TeamAbbr devolve o identificador sintético do time (4 uniformes por time).
func (u Uniform) TeamAbbr() string { return "team_" + itoa(u.Index/4) }

// ParseUniforms lê os 146 registros de uniforms.bcd.
func ParseUniforms(data []byte) ([]Uniform, error) {
	minNeeded := UniformsTableOffset + UniformsRecordSize
	if len(data) < minNeeded {
		return nil, dbErr("uniforms.bcd muito curto (%d < %d)", len(data), minNeeded)
	}
	uniforms := make([]Uniform, 0, UniformsCount)
	for i := 0; i < UniformsCount; i++ {
		base := UniformsTableOffset + i*UniformsRecordSize
		rec := make([]byte, UniformsRecordSize)
		end := base + UniformsRecordSize
		if end > len(data) {
			end = len(data)
		}
		if base < len(data) {
			copy(rec, data[base:end])
		}
		colors := make([]string, 6)
		for c := 0; c < 6; c++ {
			off := 48 + c*8
			colors[c] = cString(rec[off : off+8])
		}
		pattern := make([]uint32, 12)
		for j := range pattern {
			pattern[j] = binary.LittleEndian.Uint32(rec[96+j*4 : 100+j*4])
		}
		uniforms = append(uniforms, Uniform{
			Index:       i,
			TypeName:    cString(rec[0:10]),
			TextureName: cString(rec[10:20]),
			TextureRef:  cString(rec[20:30]),
			Style:       cString(rec[30:38]),
			Colors:      colors,
			PatternData: pattern,
		})
	}
	return uniforms, nil
}

// ApplyUniformEdits aplica edições de uniforme preservando o resto.
func ApplyUniformEdits(original []byte, edits map[int]map[string]any) ([]byte, error) {
	if _, err := ParseUniforms(original); err != nil {
		return nil, err
	}
	result := make([]byte, len(original))
	copy(result, original)
	for index, fields := range edits {
		if index < 0 || index >= UniformsCount {
			return nil, dbErr("Uniform index inválido: %d", index)
		}
		base := UniformsTableOffset + index*UniformsRecordSize
		for key, value := range fields {
			switch key {
			case "type_name", "texture_name", "texture_ref", "style":
				rel, width := 0, 10
				switch key {
				case "texture_name":
					rel = 10
				case "texture_ref":
					rel = 20
				case "style":
					rel, width = 30, 8
				}
				if err := writeFixedStr(result, base, rel, width, goString(value)); err != nil {
					return nil, err
				}
			case "colors":
				colors, ok := toStringSlice(value)
				if !ok || len(colors) != 6 {
					return nil, dbErr("colors deve ser lista de 6 strings")
				}
				for i, color := range colors {
					raw := []byte(color)
					for _, b := range raw {
						if b >= 128 {
							return nil, dbErr("cor contém caractere não ASCII")
						}
					}
					if len(raw) > 7 {
						raw = raw[:7]
					}
					if base+48+i*8+len(raw) > len(result) {
						return nil, dbErr("cores fora dos limites do arquivo")
					}
					copy(result[base+48+i*8:base+48+i*8+len(raw)], raw)
				}
			case "pattern_data":
				values, ok := toIntSlice(value)
				if !ok || len(values) != 12 {
					return nil, dbErr("pattern_data deve ser lista de 12 inteiros")
				}
				if base+144 > len(result) {
					return nil, dbErr("pattern_data fora dos limites do arquivo")
				}
				for j, n := range values {
					binary.LittleEndian.PutUint32(result[base+96+j*4:base+100+j*4], uint32(n))
				}
			default:
				return nil, dbErr("Campo de uniforme desconhecido: %s", key)
			}
		}
	}
	return result, nil
}

// Stadium é um nome de estádio encontrado em stadiums.bcd.
type Stadium struct {
	Offset int    `json:"offset"`
	Name   string `json:"name"`
}

var stadiumKeywords = []string{"park", "field", "stadium", "dome", "coliseum", "league", "game", "mini"}

// ParseStadiums extrai nomes de estádios de stadiums.bcd (heurística do Python).
func ParseStadiums(data []byte) []Stadium {
	stadiums := make([]Stadium, 0)
	start := -1
	flush := func(end int) {
		if start < 0 || end-start < 4 {
			start = -1
			return
		}
		name := decodeLatin1(data[start:end])
		lower := strings.ToLower(name)
		matched := false
		for _, kw := range stadiumKeywords {
			if strings.Contains(lower, kw) {
				matched = true
				break
			}
		}
		if matched {
			clean := strings.TrimSpace(strings.TrimRight(name, "^"))
			if len(clean) > 3 {
				stadiums = append(stadiums, Stadium{Offset: start, Name: clean})
			}
		}
		start = -1
	}
	for i, b := range data {
		if b >= 0x20 && b <= 0x7E {
			if start < 0 {
				start = i
			}
		} else {
			flush(i)
		}
	}
	flush(len(data))
	return stadiums
}

func decodeLatin1(raw []byte) string {
	runes := make([]rune, len(raw))
	for i, b := range raw {
		runes[i] = rune(b)
	}
	return string(runes)
}
