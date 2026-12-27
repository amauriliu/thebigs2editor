package codec

import (
	"encoding/binary"
	"fmt"
)

// Constantes validadas do layout de players.bcd.
const (
	PlayersTableOffset = 432778
	PlayerRecordSize   = 214
	PlayerRecordCount  = 705
	PlayerNameOffset   = 8
)

// FieldOffsets são os offsets relativos ao registro de campos básicos.
var FieldOffsets = map[string]int{
	"number":   7,
	"position": 40,
	"role":     41,
	"bats":     42,
	"throws":   43,
	// Pitch types (slot de lance do arremessador; 0 = slot vazio).
	"pitch_type_1":   48,
	"pitch_type_2":   49,
	"pitch_type_3":   50,
	"perk":           142,
	"power":          151,
	"contact":        152,
	"glove":          153,
	"arm":            154,
	"speed":          155,
	"pitch_velocity": 156,
	"pitch_control":  157,
	"pitch_curve":    158,
	"pitch_offspeed": 159,
	"skin_tone":      161,
}

// AppearanceOffsets cobre os campos de aparência/equipamento (160–213).
var AppearanceOffsets = map[string]int{
	"face": 160, "skin_tone": 161, "eye_color": 162,
	"hair_style": 163, "hair_color": 164,
	"eyebrow_style": 165, "eyebrow_color": 166,
	"facial_hair_1": 167, "facial_hair_color_1": 168,
	"facial_hair_2": 169, "facial_hair_color_2": 170,
	"facial_hair_3": 171, "facial_hair_color_3": 172,
	"facial_hair_4": 173, "facial_hair_color_4": 174,
	"body_type": 175, "body_scale": 176,
	"helmet_style": 177,
	"left_wrist":   178, "left_wrist_color": 179,
	"right_wrist": 180, "right_wrist_color": 181,
	"sleeve_left": 182, "sleeve_right": 183, "sleeve_visibility": 184,
	"elbow_pad": 185, "elbow_pad_color": 186,
	"batting_glove": 187, "batting_glove_color": 188,
	"turtleneck": 189, "shin_guard": 190,
	"shoe_type": 191, "shoe_color": 192, "high_socks": 193,
	"bat_graphic": 194, "fielding_glove": 195, "pine_tar": 196,
	"eye_black": 197, "shades_mode": 198, "shades_type": 199,
	"shades_color": 200, "necklace": 201, "necklace_color": 202,
	"tattoo_left": 203, "tattoo_right": 204,
	"ditty": 205, "hr_celebration": 206, "hrbb_celebration": 207,
	"batter_walkup": 208,
	"reserved_209":  209, "reserved_210": 210, "reserved_211": 211,
	"reserved_212": 212, "reserved_213": 213,
}

// AppearanceRange é a faixa inclusiva permitida para um campo de aparência.
type AppearanceRange struct{ Low, High int }

// AppearanceRanges foram calibradas para cobrir o banco original e o template
// pregen_cps.txt (ver tests/test_codec.py no editor Python).
var AppearanceRanges = map[string]AppearanceRange{
	"face": {0, 17}, "skin_tone": {0, 15}, "eye_color": {0, 15},
	"hair_style": {0, 31}, "hair_color": {0, 15},
	"eyebrow_style": {0, 15}, "eyebrow_color": {0, 15},
	"facial_hair_1": {0, 66}, "facial_hair_color_1": {0, 66},
	"facial_hair_2": {0, 30}, "facial_hair_color_2": {0, 15},
	"facial_hair_3": {0, 30}, "facial_hair_color_3": {0, 15},
	"facial_hair_4": {0, 30}, "facial_hair_color_4": {0, 15},
	"body_type": {0, 7}, "body_scale": {0, 7},
	"helmet_style": {0, 15},
	"left_wrist":   {0, 15}, "left_wrist_color": {0, 15},
	"right_wrist": {0, 15}, "right_wrist_color": {0, 30},
	"sleeve_left": {0, 30}, "sleeve_right": {0, 30},
	"sleeve_visibility": {0, 30},
	"elbow_pad":         {0, 15}, "elbow_pad_color": {0, 15},
	"batting_glove": {0, 15}, "batting_glove_color": {0, 15},
	"turtleneck": {0, 51}, "shin_guard": {0, 51},
	"shoe_type": {0, 15}, "shoe_color": {0, 15}, "high_socks": {0, 3},
	"bat_graphic": {0, 63}, "fielding_glove": {0, 47},
	"pine_tar": {0, 3}, "eye_black": {0, 5},
	"shades_mode": {0, 9}, "shades_type": {0, 15}, "shades_color": {0, 15},
	"necklace": {0, 15}, "necklace_color": {0, 15},
	"tattoo_left": {0, 66}, "tattoo_right": {0, 66},
	"ditty": {0, 255}, "hr_celebration": {0, 15},
	"hrbb_celebration": {0, 15}, "batter_walkup": {0, 255},
	"reserved_209": {0, 255}, "reserved_210": {0, 255},
	"reserved_211": {0, 255}, "reserved_212": {0, 255},
	"reserved_213": {0, 255},
}

// AppearanceTab agrupa campos de aparência em uma aba, preservando a ordem.
type AppearanceTab struct {
	Name   string
	Fields []string
}

// AppearanceTabs espelha APPEARANCE_TABS do Python.
var AppearanceTabs = []AppearanceTab{
	{"Rosto", []string{"face", "skin_tone", "eye_color", "hair_style", "hair_color", "eyebrow_style", "eyebrow_color"}},
	{"Barba", []string{"facial_hair_1", "facial_hair_color_1", "facial_hair_2", "facial_hair_color_2", "facial_hair_3", "facial_hair_color_3", "facial_hair_4", "facial_hair_color_4"}},
	{"Corpo", []string{"body_type", "body_scale"}},
	{"Capacete e pulsos", []string{"helmet_style", "left_wrist", "left_wrist_color", "right_wrist", "right_wrist_color"}},
	{"Mangas", []string{"sleeve_left", "sleeve_right", "sleeve_visibility", "elbow_pad", "elbow_pad_color"}},
	{"Material", []string{"bat_graphic", "fielding_glove", "batting_glove", "batting_glove_color", "pine_tar", "shoe_type", "shoe_color", "high_socks", "shin_guard", "turtleneck"}},
	{"Acessórios", []string{"eye_black", "shades_mode", "shades_type", "shades_color", "necklace", "necklace_color"}},
	{"Tatuagens", []string{"tattoo_left", "tattoo_right", "ditty", "hr_celebration", "hrbb_celebration", "batter_walkup"}},
}

// PositionNames, RoleNames, HandNames e ThrowNames são os rótulos do jogo.
var PositionNames = map[int]string{
	0: "Arremessador", 1: "Receptor (C)", 2: "Primeira base (1B)",
	3: "Segunda base (2B)", 4: "Terceira base (3B)", 5: "Interbases (SS)",
	6: "Campo esquerdo (LF)", 7: "Campo central (CF)", 8: "Campo direito (RF)",
	9: "Batedor designado (DH)",
}

var RoleNames = map[int]string{0: "Rebatedor", 1: "Titular (SP)", 2: "Relevista (RP)", 3: "Fechador (CP)"}
var HandNames = map[int]string{0: "Canhoto", 1: "Destro", 2: "Ambidestro"}
var ThrowNames = map[int]string{0: "Canhoto", 1: "Destro"}

// StatNames mapeia campos de habilidade para rótulos.
var StatNames = map[string]string{
	"power": "Força", "contact": "Contato", "glove": "Luva",
	"arm": "Braço", "speed": "Velocidade",
	"pitch_velocity": "Velocidade do arremesso",
	"pitch_control":  "Controle do arremesso",
	"pitch_curve":    "Curva",
	"pitch_offspeed": "Arremesso lento (off-speed)",
	"pitch_type_1":   "Lance 1 (tipo)",
	"pitch_type_2":   "Lance 2 (tipo)",
	"pitch_type_3":   "Lance 3 (tipo)",
}

// Player é um registro de players.bcd (campos com os mesmos nomes do codec Python).
type Player struct {
	Index         int    `json:"index"`
	PID           int    `json:"pid"`
	FirstName     string `json:"first_name"`
	LastName      string `json:"last_name"`
	Number        int    `json:"number"`
	Position      int    `json:"position"`
	Role          int    `json:"role"`
	Bats          int    `json:"bats"`
	Throws        int    `json:"throws"`
	PerkID        int    `json:"perk_id"`
	Power         int    `json:"power"`
	Contact       int    `json:"contact"`
	Glove         int    `json:"glove"`
	Arm           int    `json:"arm"`
	Speed         int    `json:"speed"`
	PitchVelocity int    `json:"pitch_velocity"`
	PitchControl  int    `json:"pitch_control"`
	PitchCurve    int    `json:"pitch_curve"`
	PitchOffspeed int    `json:"pitch_offspeed"`
	SkinTone      int    `json:"skin_tone"`
	PitchType1    int    `json:"pitch_type_1"`
	PitchType2    int    `json:"pitch_type_2"`
	PitchType3    int    `json:"pitch_type_3"`

	Face              int `json:"face"`
	EyeColor          int `json:"eye_color"`
	HairStyle         int `json:"hair_style"`
	HairColor         int `json:"hair_color"`
	EyebrowStyle      int `json:"eyebrow_style"`
	EyebrowColor      int `json:"eyebrow_color"`
	FacialHair1       int `json:"facial_hair_1"`
	FacialHairColor1  int `json:"facial_hair_color_1"`
	FacialHair2       int `json:"facial_hair_2"`
	FacialHairColor2  int `json:"facial_hair_color_2"`
	FacialHair3       int `json:"facial_hair_3"`
	FacialHairColor3  int `json:"facial_hair_color_3"`
	FacialHair4       int `json:"facial_hair_4"`
	FacialHairColor4  int `json:"facial_hair_color_4"`
	BodyType          int `json:"body_type"`
	BodyScale         int `json:"body_scale"`
	HelmetStyle       int `json:"helmet_style"`
	LeftWrist         int `json:"left_wrist"`
	LeftWristColor    int `json:"left_wrist_color"`
	RightWrist        int `json:"right_wrist"`
	RightWristColor   int `json:"right_wrist_color"`
	SleeveLeft        int `json:"sleeve_left"`
	SleeveRight       int `json:"sleeve_right"`
	SleeveVisibility  int `json:"sleeve_visibility"`
	ElbowPad          int `json:"elbow_pad"`
	ElbowPadColor     int `json:"elbow_pad_color"`
	BattingGlove      int `json:"batting_glove"`
	BattingGloveColor int `json:"batting_glove_color"`
	Turtleneck        int `json:"turtleneck"`
	ShinGuard         int `json:"shin_guard"`
	ShoeType          int `json:"shoe_type"`
	ShoeColor         int `json:"shoe_color"`
	HighSocks         int `json:"high_socks"`
	BatGraphic        int `json:"bat_graphic"`
	FieldingGlove     int `json:"fielding_glove"`
	PineTar           int `json:"pine_tar"`
	EyeBlack          int `json:"eye_black"`
	ShadesMode        int `json:"shades_mode"`
	ShadesType        int `json:"shades_type"`
	ShadesColor       int `json:"shades_color"`
	Necklace          int `json:"necklace"`
	NecklaceColor     int `json:"necklace_color"`
	TattooLeft        int `json:"tattoo_left"`
	TattooRight       int `json:"tattoo_right"`
	Ditty             int `json:"ditty"`
	HRCelebration     int `json:"hr_celebration"`
	HRBBCelebration   int `json:"hrbb_celebration"`
	BatterWalkup      int `json:"batter_walkup"`
	Reserved209       int `json:"reserved_209"`
	Reserved210       int `json:"reserved_210"`
	Reserved211       int `json:"reserved_211"`
	Reserved212       int `json:"reserved_212"`
	Reserved213       int `json:"reserved_213"`
}

// FullName devolve "Nome Sobrenome" ignorando partes vazias.
func (p Player) FullName() string {
	switch {
	case p.FirstName == "":
		return p.LastName
	case p.LastName == "":
		return p.FirstName
	default:
		return p.FirstName + " " + p.LastName
	}
}

// IsPitcher informa se o jogador é arremessador (posição 0 ou papel != rebatedor).
func (p Player) IsPitcher() bool { return p.Position == 0 || p.Role != 0 }

// API devolve o apelido editável de PerkID (offset 142).
func (p Player) Perk() int { return p.PerkID }

// RatingAverage devolve a média das cinco notas de rebatida/defesa.
func (p Player) RatingAverage() float64 {
	return float64(p.Power+p.Contact+p.Glove+p.Arm+p.Speed) / 5
}

// StarRating é a média arredondada limitada entre 1 e 6.
func (p Player) StarRating() int {
	v := int(p.RatingAverage() + 0.5)
	if v < 1 {
		return 1
	}
	if v > 6 {
		return 6
	}
	return v
}

// AppearanceValue lê um campo de aparência pelo nome.
func (p *Player) AppearanceValue(name string) (int, bool) {
	var target *int
	switch name {
	case "face":
		target = &p.Face
	case "skin_tone":
		target = &p.SkinTone
	case "eye_color":
		target = &p.EyeColor
	case "hair_style":
		target = &p.HairStyle
	case "hair_color":
		target = &p.HairColor
	case "eyebrow_style":
		target = &p.EyebrowStyle
	case "eyebrow_color":
		target = &p.EyebrowColor
	case "facial_hair_1":
		target = &p.FacialHair1
	case "facial_hair_color_1":
		target = &p.FacialHairColor1
	case "facial_hair_2":
		target = &p.FacialHair2
	case "facial_hair_color_2":
		target = &p.FacialHairColor2
	case "facial_hair_3":
		target = &p.FacialHair3
	case "facial_hair_color_3":
		target = &p.FacialHairColor3
	case "facial_hair_4":
		target = &p.FacialHair4
	case "facial_hair_color_4":
		target = &p.FacialHairColor4
	case "body_type":
		target = &p.BodyType
	case "body_scale":
		target = &p.BodyScale
	case "helmet_style":
		target = &p.HelmetStyle
	case "left_wrist":
		target = &p.LeftWrist
	case "left_wrist_color":
		target = &p.LeftWristColor
	case "right_wrist":
		target = &p.RightWrist
	case "right_wrist_color":
		target = &p.RightWristColor
	case "sleeve_left":
		target = &p.SleeveLeft
	case "sleeve_right":
		target = &p.SleeveRight
	case "sleeve_visibility":
		target = &p.SleeveVisibility
	case "elbow_pad":
		target = &p.ElbowPad
	case "elbow_pad_color":
		target = &p.ElbowPadColor
	case "batting_glove":
		target = &p.BattingGlove
	case "batting_glove_color":
		target = &p.BattingGloveColor
	case "turtleneck":
		target = &p.Turtleneck
	case "shin_guard":
		target = &p.ShinGuard
	case "shoe_type":
		target = &p.ShoeType
	case "shoe_color":
		target = &p.ShoeColor
	case "high_socks":
		target = &p.HighSocks
	case "bat_graphic":
		target = &p.BatGraphic
	case "fielding_glove":
		target = &p.FieldingGlove
	case "pine_tar":
		target = &p.PineTar
	case "eye_black":
		target = &p.EyeBlack
	case "shades_mode":
		target = &p.ShadesMode
	case "shades_type":
		target = &p.ShadesType
	case "shades_color":
		target = &p.ShadesColor
	case "necklace":
		target = &p.Necklace
	case "necklace_color":
		target = &p.NecklaceColor
	case "tattoo_left":
		target = &p.TattooLeft
	case "tattoo_right":
		target = &p.TattooRight
	case "ditty":
		target = &p.Ditty
	case "hr_celebration":
		target = &p.HRCelebration
	case "hrbb_celebration":
		target = &p.HRBBCelebration
	case "batter_walkup":
		target = &p.BatterWalkup
	case "reserved_209":
		target = &p.Reserved209
	case "reserved_210":
		target = &p.Reserved210
	case "reserved_211":
		target = &p.Reserved211
	case "reserved_212":
		target = &p.Reserved212
	case "reserved_213":
		target = &p.Reserved213
	default:
		return 0, false
	}
	return *target, true
}

func readName(data []byte, offset int, label string) (string, error) {
	if offset < 0 || offset >= len(data) {
		return "", dbErr("%s fora dos limites no offset %d.", label, offset)
	}
	end := offset + 16
	if end > len(data) {
		end = len(data)
	}
	raw := data[offset:end]
	// Corta no primeiro NUL.
	n := 0
	for n < len(raw) && raw[n] != 0 {
		n++
	}
	for _, b := range raw[:n] {
		if b < 32 || b > 126 {
			return "", dbErr("%s contém caractere não suportado no offset %d.", label, offset)
		}
	}
	return string(raw[:n]), nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// ParseDatabase valida e lê os 705 registros de players.bcd.
func ParseDatabase(data []byte) ([]Player, error) {
	expectedMin := PlayersTableOffset + PlayerRecordCount*PlayerRecordSize
	if len(data) < expectedMin {
		return nil, dbErr("Arquivo muito curto para o layout conhecido (%d bytes; mínimo %d). Não vou tentar adivinhar outro formato.", len(data), expectedMin)
	}
	players := make([]Player, 0, PlayerRecordCount)
	value := func(base int, key string) int { return int(data[base+FieldOffsets[key]]) }
	appValue := func(base int, key string) int { return int(data[base+AppearanceOffsets[key]]) }
	for index := 0; index < PlayerRecordCount; index++ {
		base := PlayersTableOffset + index*PlayerRecordSize
		first, err := readName(data, base+PlayerNameOffset, "Nome")
		if err != nil {
			return nil, err
		}
		last, err := readName(data, base+PlayerNameOffset+16, "Sobrenome")
		if err != nil {
			return nil, err
		}
		if first == "" && last == "" {
			return nil, dbErr("Registro sem nome no ID %d; arquivo não reconhecido com segurança.", index)
		}
		if (first != "" && !isASCIIAlpha(first[0])) || (last != "" && !isASCIIAlpha(last[0])) {
			return nil, dbErr("Nome inválido no registro %d; o arquivo pode ser de outra versão.", index)
		}
		p := Player{
			Index:             index,
			PID:               int(binary.BigEndian.Uint16(data[base+3 : base+5])),
			FirstName:         first,
			LastName:          last,
			Number:            value(base, "number"),
			Position:          value(base, "position"),
			Role:              value(base, "role"),
			Bats:              value(base, "bats"),
			Throws:            value(base, "throws"),
			PerkID:            value(base, "perk"),
			Power:             value(base, "power"),
			Contact:           value(base, "contact"),
			Glove:             value(base, "glove"),
			Arm:               value(base, "arm"),
			Speed:             value(base, "speed"),
			PitchVelocity:     value(base, "pitch_velocity"),
			PitchControl:      value(base, "pitch_control"),
			PitchCurve:        value(base, "pitch_curve"),
			PitchOffspeed:     value(base, "pitch_offspeed"),
			SkinTone:          value(base, "skin_tone"),
			PitchType1:        value(base, "pitch_type_1"),
			PitchType2:        value(base, "pitch_type_2"),
			PitchType3:        value(base, "pitch_type_3"),
			Face:              appValue(base, "face"),
			EyeColor:          appValue(base, "eye_color"),
			HairStyle:         appValue(base, "hair_style"),
			HairColor:         appValue(base, "hair_color"),
			EyebrowStyle:      appValue(base, "eyebrow_style"),
			EyebrowColor:      appValue(base, "eyebrow_color"),
			FacialHair1:       appValue(base, "facial_hair_1"),
			FacialHairColor1:  appValue(base, "facial_hair_color_1"),
			FacialHair2:       appValue(base, "facial_hair_2"),
			FacialHairColor2:  appValue(base, "facial_hair_color_2"),
			FacialHair3:       appValue(base, "facial_hair_3"),
			FacialHairColor3:  appValue(base, "facial_hair_color_3"),
			FacialHair4:       appValue(base, "facial_hair_4"),
			FacialHairColor4:  appValue(base, "facial_hair_color_4"),
			BodyType:          appValue(base, "body_type"),
			BodyScale:         appValue(base, "body_scale"),
			HelmetStyle:       appValue(base, "helmet_style"),
			LeftWrist:         appValue(base, "left_wrist"),
			LeftWristColor:    appValue(base, "left_wrist_color"),
			RightWrist:        appValue(base, "right_wrist"),
			RightWristColor:   appValue(base, "right_wrist_color"),
			SleeveLeft:        appValue(base, "sleeve_left"),
			SleeveRight:       appValue(base, "sleeve_right"),
			SleeveVisibility:  appValue(base, "sleeve_visibility"),
			ElbowPad:          appValue(base, "elbow_pad"),
			ElbowPadColor:     appValue(base, "elbow_pad_color"),
			BattingGlove:      appValue(base, "batting_glove"),
			BattingGloveColor: appValue(base, "batting_glove_color"),
			Turtleneck:        appValue(base, "turtleneck"),
			ShinGuard:         appValue(base, "shin_guard"),
			ShoeType:          appValue(base, "shoe_type"),
			ShoeColor:         appValue(base, "shoe_color"),
			HighSocks:         appValue(base, "high_socks"),
			BatGraphic:        appValue(base, "bat_graphic"),
			FieldingGlove:     appValue(base, "fielding_glove"),
			PineTar:           appValue(base, "pine_tar"),
			EyeBlack:          appValue(base, "eye_black"),
			ShadesMode:        appValue(base, "shades_mode"),
			ShadesType:        appValue(base, "shades_type"),
			ShadesColor:       appValue(base, "shades_color"),
			Necklace:          appValue(base, "necklace"),
			NecklaceColor:     appValue(base, "necklace_color"),
			TattooLeft:        appValue(base, "tattoo_left"),
			TattooRight:       appValue(base, "tattoo_right"),
			Ditty:             appValue(base, "ditty"),
			HRCelebration:     appValue(base, "hr_celebration"),
			HRBBCelebration:   appValue(base, "hrbb_celebration"),
			BatterWalkup:      appValue(base, "batter_walkup"),
			Reserved209:       appValue(base, "reserved_209"),
			Reserved210:       appValue(base, "reserved_210"),
			Reserved211:       appValue(base, "reserved_211"),
			Reserved212:       appValue(base, "reserved_212"),
			Reserved213:       appValue(base, "reserved_213"),
		}
		if p.Number > 99 || p.Position > 9 || p.Role < 0 || p.Role > 3 {
			return nil, dbErr("Campos fora da faixa esperada no registro %d; arquivo não reconhecido com segurança.", index)
		}
		if _, ok := HandNames[p.Bats]; !ok {
			return nil, dbErr("Mão dominante fora da faixa esperada no registro %d.", index)
		}
		if _, ok := ThrowNames[p.Throws]; !ok {
			return nil, dbErr("Mão dominante fora da faixa esperada no registro %d.", index)
		}
		for _, v := range []int{p.Power, p.Contact, p.Glove, p.Arm, p.Speed} {
			if v < 1 || v > 6 {
				return nil, dbErr("Atributos fora da escala 1–6 no registro %d.", index)
			}
		}
		for _, v := range []int{p.PitchVelocity, p.PitchControl, p.PitchCurve, p.PitchOffspeed} {
			if v < 0 || v > 6 {
				return nil, dbErr("Notas de arremesso fora da faixa 0–6 no registro %d.", index)
			}
		}
		if p.SkinTone > 15 {
			return nil, dbErr("Tom de pele fora da faixa validada 0–15 no registro %d.", index)
		}
		for _, v := range []int{p.PitchType1, p.PitchType2, p.PitchType3} {
			if v < 0 || v > 15 {
				return nil, dbErr("Pitch types fora da faixa validada 0–15 no registro %d.", index)
			}
		}
		players = append(players, p)
	}
	return players, nil
}

// encodeName replica _encode_name: ASCII, até 15 bytes, padded com NUL até 16.
func encodeName(value, label string) ([]byte, error) {
	trimmed := trimSpace(value)
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] >= 128 {
			return nil, dbErr("%s deve usar caracteres ASCII sem acentos.", label)
		}
	}
	if len(trimmed) > 15 {
		return nil, dbErr("%s aceita no máximo 15 bytes/caracteres.", label)
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 32 || trimmed[i] > 126 {
			return nil, dbErr("%s contém caractere não suportado.", label)
		}
	}
	out := make([]byte, 16)
	copy(out, trimmed)
	return out, nil
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r' || s[start] == '\v' || s[start] == '\f') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r' || s[end-1] == '\v' || s[end-1] == '\f') {
		end--
	}
	return s[start:end]
}

// PlayerEdits é o mapa registro -> campo -> valor para ApplyPlayerEdits.
type PlayerEdits map[int]map[string]any

// ApplyPlayerEdits aplica apenas campos documentados, preservando o resto
// byte a byte. Valida o original antes e o candidato depois.
func ApplyPlayerEdits(original []byte, edits PlayerEdits) ([]byte, error) {
	if _, err := ParseDatabase(original); err != nil {
		return nil, err
	}
	type bounds struct{ low, high int }
	allowed := map[string]bounds{
		"number": {0, 99}, "position": {0, 9}, "role": {0, 3},
		"bats": {0, 2}, "throws": {0, 1}, "perk": {0, 79},
		"power": {1, 6}, "contact": {1, 6}, "glove": {1, 6},
		"arm": {1, 6}, "speed": {1, 6},
		"pitch_velocity": {0, 6}, "pitch_control": {0, 6},
		"pitch_curve": {0, 6}, "pitch_offspeed": {0, 6},
		"pitch_type_1": {0, 15}, "pitch_type_2": {0, 15}, "pitch_type_3": {0, 15},
		"skin_tone": {0, 15},
	}
	for key, r := range AppearanceRanges {
		allowed[key] = bounds{r.Low, r.High}
	}
	result := make([]byte, len(original))
	copy(result, original)
	for index, fields := range edits {
		if index < 0 || index >= PlayerRecordCount {
			return nil, dbErr("ID de registro inválido: %d.", index)
		}
		base := PlayersTableOffset + index*PlayerRecordSize
		if value, ok := fields["first_name"]; ok {
			encoded, err := encodeName(goString(value), "Nome")
			if err != nil {
				return nil, err
			}
			copy(result[base+PlayerNameOffset:base+PlayerNameOffset+16], encoded)
		}
		if value, ok := fields["last_name"]; ok {
			encoded, err := encodeName(goString(value), "Sobrenome")
			if err != nil {
				return nil, err
			}
			copy(result[base+PlayerNameOffset+16:base+PlayerNameOffset+32], encoded)
		}
		for key, value := range fields {
			if key == "first_name" || key == "last_name" || key == "photo_rgba" {
				continue
			}
			limit, ok := allowed[key]
			if !ok {
				return nil, dbErr("Campo ainda não editável: %s.", key)
			}
			numeric, err := toInt(value)
			if err != nil {
				return nil, dbErr("Valor inválido para %s.", key)
			}
			if numeric < limit.low || numeric > limit.high {
				return nil, dbErr("%s deve estar entre %d e %d.", key, limit.low, limit.high)
			}
			if offset, ok := FieldOffsets[key]; ok {
				result[base+offset] = byte(numeric)
			} else if offset, ok := AppearanceOffsets[key]; ok {
				result[base+offset] = byte(numeric)
			} else {
				return nil, dbErr("Offset desconhecido para %s.", key)
			}
		}
	}
	candidate := result
	if _, err := ParseDatabase(candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// WritePlayersAtomic valida e grava players.bcd com backup verificado.
func WritePlayersAtomic(source, expectedHash string, candidate []byte) (string, error) {
	return WriteAtomic(source, expectedHash, candidate, func(b []byte) error {
		_, err := ParseDatabase(b)
		return err
	})
}

var _ = fmt.Sprintf
