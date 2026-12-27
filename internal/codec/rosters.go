package codec

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Constantes do layout de rosters.bcd.
const (
	RosterBlockSize   = 1304
	RosterPlayerStart = 9   // início das 18 vagas ativas (4 bytes cada)
	RosterPlayerEnd   = 189 // fim da área de elenco (ativas + extras)
	RosterActiveSlots = 18
	RosterExtraStart  = 81 // início das 27 vagas extras
	RosterExtraSlots  = 27
	RosterPresetStart = 189 // início das 4 escalações padrão (112 bytes cada)
	RosterPresetEnd   = 637 // fim das 4 escalações padrão

	RosterPresetSize     = 112
	RosterPresetCount    = 4
	RosterPresetNameSize = 32
	RosterPresetListSize = 10

	RosterTeamBlockCount = 30
	RosterBlockCount     = 45

	// RosterLegendBlockName é o rótulo do bloco 44 (lendas), que não tem
	// registro de time preenchido em teams.bcd.
	RosterLegendBlockName = "Lendas (elenco extra)"
)

// RosterTeamNames são os 30 times MLB na ordem dos blocos de rosters.bcd.
var RosterTeamNames = []string{
	"Arizona Diamondbacks", "Atlanta Braves", "Baltimore Orioles", "Boston Red Sox",
	"Chicago Cubs", "Chicago White Sox", "Cincinnati Reds", "Cleveland Guardians",
	"Colorado Rockies", "Detroit Tigers", "Houston Astros", "Kansas City Royals",
	"Los Angeles Angels", "Los Angeles Dodgers", "Miami Marlins", "Milwaukee Brewers",
	"Minnesota Twins", "New York Mets", "New York Yankees", "Athletics",
	"Philadelphia Phillies", "Pittsburgh Pirates", "San Diego Padres", "San Francisco Giants",
	"Seattle Mariners", "St. Louis Cardinals", "Tampa Bay Rays", "Texas Rangers",
	"Toronto Blue Jays", "Washington Nationals",
}

// AllStarRosterNames são os dois blocos All-Star conhecidos.
var AllStarRosterNames = []string{"All-Star AL", "All-Star NL"}

// UnassignedTeam é o rótulo para jogadores fora dos 30 elencos MLB.
const UnassignedTeam = "Fora dos 30 elencos MLB"

func teamIndex(name string) int {
	for i, n := range RosterTeamNames {
		if n == name {
			return i
		}
	}
	return -1
}

// ParseRosterAssignments lê os vínculos de equipe nos 30 blocos MLB e nos
// dois blocos All-Star conhecidos, devolvendo o time principal de cada
// jogador e todas as associações (incluindo All-Star).
func ParseRosterAssignments(playersData, rosterData []byte) (map[int]string, map[int]map[string]bool, error) {
	players, err := ParseDatabase(playersData)
	if err != nil {
		return nil, nil, err
	}
	requiredSize := (len(RosterTeamNames)+len(AllStarRosterNames)-1)*RosterBlockSize + RosterPlayerEnd
	if len(rosterData) < requiredSize {
		return nil, nil, dbErr("rosters.bcd é curto demais para os elencos conhecidos (%d bytes).", len(rosterData))
	}
	playerIDToIndex := make(map[int]int, len(players))
	for _, player := range players {
		base := PlayersTableOffset + player.Index*PlayerRecordSize
		firstID := int(binary.BigEndian.Uint16(playersData[base+3 : base+5]))
		secondID := int(binary.BigEndian.Uint16(playersData[base+5 : base+7]))
		if _, dup := playerIDToIndex[firstID]; firstID != secondID || dup {
			return nil, nil, dbErr("ID interno inconsistente ou repetido no registro %d.", player.Index)
		}
		playerIDToIndex[firstID] = player.Index
	}
	primary := make(map[int]string)
	memberships := make(map[int]map[string]bool)
	blockNames := make([]string, 0, len(RosterTeamNames)+len(AllStarRosterNames))
	blockNames = append(blockNames, RosterTeamNames...)
	blockNames = append(blockNames, AllStarRosterNames...)
	for blockIndex, teamName := range blockNames {
		start := blockIndex*RosterBlockSize + RosterPlayerStart
		end := blockIndex*RosterBlockSize + RosterPlayerEnd
		members := map[int]bool{}
		for offset := start; offset < end; offset += 2 {
			pid := int(binary.BigEndian.Uint16(rosterData[offset : offset+2]))
			if index, ok := playerIDToIndex[pid]; ok {
				members[index] = true
			}
		}
		if len(members) != 18 {
			return nil, nil, dbErr("Bloco %d (%s) não contém exatamente 18 jogadores reconhecidos.", blockIndex, teamName)
		}
		for index := range members {
			if memberships[index] == nil {
				memberships[index] = map[string]bool{}
			}
			memberships[index][teamName] = true
			if blockIndex < len(RosterTeamNames) {
				if _, dup := primary[index]; dup {
					return nil, nil, dbErr("Jogador do registro %d aparece em mais de um elenco MLB.", index)
				}
				primary[index] = teamName
			}
		}
	}
	return primary, memberships, nil
}

// GetTeamRoster devolve [(player_index, vaga)] com os 18 jogadores únicos do
// time. As vagas 0–17 são as ativas; 18–44 são as extras (27).
func GetTeamRoster(playersData, rosterData []byte, teamName string, includeEmpty bool) ([][2]int, error) {
	blockIndex := teamIndex(teamName)
	if blockIndex < 0 {
		return nil, dbErr("Time não encontrado: %s", teamName)
	}
	return GetRosterBlock(playersData, rosterData, blockIndex, includeEmpty)
}

// GetRosterBlock devolve [(player_index, vaga)] de qualquer um dos 45 blocos
// de rosters.bcd (0–29 MLB, 30–43 extras/outras ligas, 44 lendas), sem alterar
// os nomes canônicos dos 30 times MLB usados pelo golden.
func GetRosterBlock(playersData, rosterData []byte, blockIndex int, includeEmpty bool) ([][2]int, error) {
	if blockIndex < 0 || blockIndex >= RosterBlockCount {
		return nil, dbErr("Bloco de elenco inválido: %d", blockIndex)
	}
	players, err := ParseDatabase(playersData)
	if err != nil {
		return nil, err
	}
	pidToIndex := make(map[int]int, len(players))
	for _, player := range players {
		base := PlayersTableOffset + player.Index*PlayerRecordSize
		pidToIndex[int(binary.BigEndian.Uint16(playersData[base+3:base+5]))] = player.Index
	}
	block := blockIndex * RosterBlockSize
	if len(rosterData) < block+RosterPlayerEnd {
		return nil, dbErr("rosters.bcd curto demais para o bloco %d.", blockIndex)
	}
	result := make([][2]int, 0, RosterActiveSlots+RosterExtraSlots)
	seen := map[int]bool{}
	addSlot := func(relativeOffset, slotNumber int) {
		pos := block + relativeOffset
		pid := int(binary.BigEndian.Uint16(rosterData[pos : pos+2]))
		index, ok := pidToIndex[pid]
		if !ok {
			if includeEmpty {
				result = append(result, [2]int{-1, slotNumber})
			}
			return
		}
		if !seen[index] {
			result = append(result, [2]int{index, slotNumber})
			seen[index] = true
		}
	}
	for slot := 0; slot < RosterActiveSlots; slot++ {
		addSlot(RosterPlayerStart+slot*4+2, slot)
	}
	for slot := 0; slot < RosterExtraSlots; slot++ {
		addSlot(RosterExtraStart+slot*4+2, RosterActiveSlots+slot)
	}
	return result, nil
}

// RosterBlockName devolve o nome exibido para um bloco 0..44. Os 30 primeiros
// usam os nomes canônicos MLB; 30–43 usam o registro atual de teams.bcd; 44
// (lendas) usa RosterLegendBlockName quando o time 44 está vazio.
func RosterBlockName(block int, teams []Team) string {
	if block >= 0 && block < len(RosterTeamNames) {
		return RosterTeamNames[block]
	}
	if block >= len(RosterTeamNames) && block < RosterBlockCount {
		if block < len(teams) {
			if name := strings.TrimSpace(teams[block].FullName()); name != "" {
				return name
			}
		}
		if block == RosterBlockCount-1 {
			return RosterLegendBlockName
		}
		return fmt.Sprintf("Time %d", block)
	}
	return ""
}

// RosterBlockGroup agrupa os blocos para a interface: "mlb" (0–29),
// "extras" (30–43) e "legends" (44).
func RosterBlockGroup(block int) string {
	switch {
	case block >= 0 && block < RosterTeamBlockCount:
		return "mlb"
	case block >= RosterTeamBlockCount && block < RosterBlockCount-1:
		return "extras"
	case block == RosterBlockCount-1:
		return "legends"
	default:
		return ""
	}
}

// RosterPreset é uma das 4 escalações padrão (112 bytes) de um bloco.
// Lineup (arr0) = [arremessador inicial, rebatedores...]; nos presets NODH a
// décima posição é 0 (o arremessador rebate e aparece em BattingOrder[9]).
// BattingOrder (arr1) = [0, rebatedores na ordem 1–9] (NODH: 8 rebatedores +
// arremessador inicial na 9ª posição).
type RosterPreset struct {
	Index        int    `json:"index"`
	Name         string `json:"name"`
	Lineup       []int  `json:"lineup"`
	BattingOrder []int  `json:"battingOrder"`
}

// ParseRosterPresets lê as 4 escalações padrão de um bloco de rosters.bcd.
func ParseRosterPresets(rosterData []byte, blockIndex int) ([]RosterPreset, error) {
	if blockIndex < 0 || blockIndex >= RosterBlockCount {
		return nil, dbErr("Bloco de elenco inválido: %d", blockIndex)
	}
	base := blockIndex*RosterBlockSize + RosterPresetStart
	if len(rosterData) < base+RosterPresetCount*RosterPresetSize {
		return nil, dbErr("rosters.bcd curto demais para as escalações do bloco %d.", blockIndex)
	}
	out := make([]RosterPreset, 0, RosterPresetCount)
	for p := 0; p < RosterPresetCount; p++ {
		off := base + p*RosterPresetSize
		rawName := rosterData[off : off+RosterPresetNameSize]
		end := 0
		for end < len(rawName) && rawName[end] != 0 {
			end++
		}
		preset := RosterPreset{
			Index:        p,
			Name:         decodeASCIIReplace(rawName[:end]),
			Lineup:       make([]int, RosterPresetListSize),
			BattingOrder: make([]int, RosterPresetListSize),
		}
		for i := 0; i < RosterPresetListSize; i++ {
			preset.Lineup[i] = int(binary.BigEndian.Uint32(rosterData[off+32+i*4 : off+36+i*4]))
			preset.BattingOrder[i] = int(binary.BigEndian.Uint32(rosterData[off+72+i*4 : off+76+i*4]))
		}
		out = append(out, preset)
	}
	return out, nil
}

// RosterPresetEdit substitui as listas de PIDs de uma escalação padrão,
// mantendo o nome original e todos os outros bytes do bloco intactos.
type RosterPresetEdit struct {
	Block        int   `json:"block"`
	Preset       int   `json:"preset"`
	Lineup       []int `json:"lineup"`
	BattingOrder []int `json:"battingOrder"`
}

func validatePresetIdentity(ids []int, label string) error {
	if len(ids) != RosterPresetListSize {
		return dbErr("%s deve ter exatamente %d posições.", label, RosterPresetListSize)
	}
	seen := map[int]bool{}
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if id < 0 || id > 0xFFFFFFFF {
			return dbErr("%s contém PID inválido (%d).", label, id)
		}
		if seen[id] {
			return dbErr("%s contém o jogador %d repetido.", label, id)
		}
		seen[id] = true
	}
	return nil
}

func samePositiveSet(a, b []int) bool {
	counts := map[int]int{}
	for _, v := range a {
		if v != 0 {
			counts[v]++
		}
	}
	for _, v := range b {
		if v != 0 {
			counts[v]--
		}
	}
	for _, n := range counts {
		if n != 0 {
			return false
		}
	}
	return true
}

// ApplyRosterPresetEdits valida e aplica edições nas escalações padrão de
// rosters.bcd (blocos 0–44, 4 presets por bloco). Regras dos dados originais:
//   - Lineup[0] é um SP (papel 1) do elenco do bloco;
//   - presets 0/1 (DH): Lineup[1..9] são 9 rebatedores e BattingOrder[1..9] é
//     uma permutação deles, com BattingOrder[0] = 0;
//   - presets 2/3 (sem DH): Lineup[9] = 0, Lineup[1..8] são 8 rebatedores,
//     BattingOrder[1..8] é uma permutação deles e BattingOrder[9] = Lineup[0].
//
// Apenas os 80 bytes de PIDs (20 × u32 BE) de cada preset editado mudam; o
// nome de 32 bytes e os demais bytes do arquivo são preservados.
func ApplyRosterPresetEdits(playersData, rosterData []byte, edits []RosterPresetEdit) ([]byte, error) {
	if len(edits) == 0 {
		return nil, dbErr("Nenhuma alteração de escalação para salvar.")
	}
	players, err := ParseDatabase(playersData)
	if err != nil {
		return nil, err
	}
	if len(rosterData) < RosterBlockCount*RosterBlockSize {
		return nil, dbErr("rosters.bcd é curto demais para os 45 blocos (%d bytes).", len(rosterData))
	}
	if _, _, err := ParseRosterAssignments(playersData, rosterData); err != nil {
		return nil, err
	}
	playerByPID := make(map[int]Player, len(players))
	for _, player := range players {
		base := PlayersTableOffset + player.Index*PlayerRecordSize
		pid := int(binary.BigEndian.Uint16(playersData[base+3 : base+5]))
		playerByPID[pid] = player
	}

	result := make([]byte, len(rosterData))
	copy(result, rosterData)
	seenEdits := map[[2]int]bool{}
	for _, edit := range edits {
		if edit.Block < 0 || edit.Block >= RosterBlockCount {
			return nil, dbErr("Bloco de elenco inválido: %d", edit.Block)
		}
		if edit.Preset < 0 || edit.Preset >= RosterPresetCount {
			return nil, dbErr("Escalação padrão inválida: %d (use 0–3).", edit.Preset)
		}
		key := [2]int{edit.Block, edit.Preset}
		if seenEdits[key] {
			return nil, dbErr("A escalação %d do bloco %d aparece mais de uma vez nas alterações.", edit.Preset, edit.Block)
		}
		seenEdits[key] = true

		presets, err := ParseRosterPresets(rosterData, edit.Block)
		if err != nil {
			return nil, err
		}
		original := presets[edit.Preset]
		presetLabel := original.Name
		if strings.TrimSpace(presetLabel) == "" {
			presetLabel = fmt.Sprintf("preset %d", edit.Preset)
		}
		where := fmt.Sprintf("%s (bloco %d)", presetLabel, edit.Block)

		if err := validatePresetIdentity(edit.Lineup, "Titulares de "+where); err != nil {
			return nil, err
		}
		if err := validatePresetIdentity(edit.BattingOrder, "Ordem de rebatida de "+where); err != nil {
			return nil, err
		}

		// Jogadores precisam existir no players.bcd e pertencer ao elenco do bloco.
		blockStart := edit.Block * RosterBlockSize
		blockMembers := map[int]bool{}
		for slot := 0; slot < RosterActiveSlots+RosterExtraSlots; slot++ {
			off := blockStart + RosterPlayerStart + slot*4
			pid := int(binary.BigEndian.Uint32(rosterData[off : off+4]))
			if _, ok := playerByPID[pid]; ok {
				blockMembers[pid] = true
			}
		}
		checkPID := func(pid int, field string) error {
			if pid == 0 {
				return nil
			}
			if _, ok := playerByPID[pid]; !ok {
				return dbErr("%s: jogador %d não existe no players.bcd.", field, pid)
			}
			if !blockMembers[pid] {
				return dbErr("%s: jogador %d não pertence ao elenco deste bloco.", field, pid)
			}
			return nil
		}
		for i, pid := range edit.Lineup {
			if err := checkPID(pid, fmt.Sprintf("Titulares de %s, posição %d", where, i)); err != nil {
				return nil, err
			}
		}
		for i, pid := range edit.BattingOrder {
			if err := checkPID(pid, fmt.Sprintf("Ordem de rebatida de %s, posição %d", where, i)); err != nil {
				return nil, err
			}
		}

		sp := edit.Lineup[0]
		if sp == 0 || playerByPID[sp].Role != 1 {
			return nil, dbErr("%s: a primeira posição dos titulares precisa ser um arremessador inicial (SP) do elenco.", where)
		}
		isDH := edit.Preset == 0 || edit.Preset == 1
		if isDH {
			for i := 1; i < RosterPresetListSize; i++ {
				if edit.Lineup[i] == 0 {
					return nil, dbErr("%s: escalação com DH precisa de 9 rebatedores nos titulares (posição %d está vazia).", where, i)
				}
			}
			if edit.BattingOrder[0] != 0 {
				return nil, dbErr("%s: a posição 0 da ordem de rebatida deve ser 0.", where)
			}
			for i := 1; i < RosterPresetListSize; i++ {
				if edit.BattingOrder[i] == 0 {
					return nil, dbErr("%s: a ordem de rebatida (com DH) precisa de 9 rebatedores (posição %d está vazia).", where, i)
				}
			}
			if !samePositiveSet(edit.Lineup[1:], edit.BattingOrder[1:]) {
				return nil, dbErr("%s: a ordem de rebatida precisa usar os mesmos 9 rebatedores dos titulares.", where)
			}
		} else {
			if edit.Lineup[9] != 0 {
				return nil, dbErr("%s: escalação sem DH deve deixar a posição 9 dos titulares vazia (0).", where)
			}
			for i := 1; i < 9; i++ {
				if edit.Lineup[i] == 0 {
					return nil, dbErr("%s: escalação sem DH precisa de 8 rebatedores nos titulares (posição %d está vazia).", where, i)
				}
			}
			if edit.BattingOrder[0] != 0 {
				return nil, dbErr("%s: a posição 0 da ordem de rebatida deve ser 0.", where)
			}
			for i := 1; i < 9; i++ {
				if edit.BattingOrder[i] == 0 {
					return nil, dbErr("%s: a ordem de rebatida (sem DH) precisa de 8 rebatedores (posição %d está vazia).", where, i)
				}
			}
			if !samePositiveSet(edit.Lineup[1:9], edit.BattingOrder[1:9]) {
				return nil, dbErr("%s: a ordem de rebatida precisa usar os mesmos 8 rebatedores dos titulares.", where)
			}
			if edit.BattingOrder[9] != sp {
				return nil, dbErr("%s: na escalação sem DH o arremessador inicial deve rebater na 9ª posição (índice 9).", where)
			}
		}
		// O arremessador inicial não pode aparecer como rebatedor nos titulares.
		for i := 1; i < RosterPresetListSize; i++ {
			if edit.Lineup[i] == sp {
				return nil, dbErr("%s: o arremessador inicial não pode aparecer duas vezes nos titulares.", where)
			}
		}

		off := blockStart + RosterPresetStart + edit.Preset*RosterPresetSize
		for i := 0; i < RosterPresetListSize; i++ {
			binary.BigEndian.PutUint32(result[off+32+i*4:off+36+i*4], uint32(edit.Lineup[i]))
			binary.BigEndian.PutUint32(result[off+72+i*4:off+76+i*4], uint32(edit.BattingOrder[i]))
		}
	}
	if _, _, err := ParseRosterAssignments(playersData, result); err != nil {
		return nil, err
	}
	return result, nil
}

// RosterSwap troca um jogador do time A por um do time B.
type RosterSwap struct {
	PlayerA int    `json:"player_a"`
	TeamA   string `json:"team_a"`
	TeamB   string `json:"team_b"`
	PlayerB int    `json:"player_b"`
}

func printableRanges(block []byte) [][2]int {
	ranges := make([][2]int, 0)
	start := -1
	for i, b := range block {
		if b >= 0x20 && b <= 0x7E {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			if i-start >= 4 {
				ranges = append(ranges, [2]int{start, i})
			}
			start = -1
		}
	}
	if start >= 0 && len(block)-start >= 4 {
		ranges = append(ranges, [2]int{start, len(block)})
	}
	return ranges
}

func swapPIDInBlock(result []byte, blockIndex, oldPID, newPID int) {
	start := blockIndex * RosterBlockSize
	block := result[start : start+RosterBlockSize]
	nameRanges := printableRanges(block)
	insideName := func(offset int) bool {
		for _, r := range nameRanges {
			if r[0] <= offset && offset < r[1] {
				return true
			}
		}
		return false
	}
	for relative := RosterPlayerStart; relative < RosterPresetEnd; relative += 2 {
		if relative%4 != 3 {
			continue
		}
		if insideName(relative) || insideName(relative+1) {
			continue
		}
		current := int(binary.BigEndian.Uint16(block[relative : relative+2]))
		if current == oldPID {
			binary.BigEndian.PutUint16(block[relative:relative+2], uint16(newPID))
		}
	}
}

// ApplyRosterEdits troca jogadores entre times mantendo exatamente 18 por
// elenco, atualizando vagas ativas, extras e escalações padrão dos blocos.
func ApplyRosterEdits(playersData, rosterData []byte, swaps []RosterSwap) ([]byte, error) {
	players, err := ParseDatabase(playersData)
	if err != nil {
		return nil, err
	}
	indexToPID := make(map[int]int, len(players))
	for _, player := range players {
		base := PlayersTableOffset + player.Index*PlayerRecordSize
		indexToPID[player.Index] = int(binary.BigEndian.Uint16(playersData[base+3 : base+5]))
	}
	_, memberships, err := ParseRosterAssignments(playersData, rosterData)
	if err != nil {
		return nil, err
	}
	usedPlayers := map[int]bool{}
	normalized := make([]RosterSwap, 0, len(swaps))
	for _, item := range swaps {
		if teamIndex(item.TeamA) < 0 || teamIndex(item.TeamB) < 0 {
			return nil, dbErr("Time inválido: %s -> %s", item.TeamA, item.TeamB)
		}
		if item.TeamA == item.TeamB {
			return nil, dbErr("Origem e destino não podem ser o mesmo time.")
		}
		if _, ok := indexToPID[item.PlayerA]; !ok {
			return nil, dbErr("Jogador não encontrado no players.bcd.")
		}
		if _, ok := indexToPID[item.PlayerB]; !ok {
			return nil, dbErr("Jogador não encontrado no players.bcd.")
		}
		if !memberships[item.PlayerA][item.TeamA] {
			return nil, dbErr("O jogador de origem não pertence a %s.", item.TeamA)
		}
		if !memberships[item.PlayerB][item.TeamB] {
			return nil, dbErr("O jogador de destino não pertence a %s.", item.TeamB)
		}
		if usedPlayers[item.PlayerA] || usedPlayers[item.PlayerB] {
			return nil, dbErr("Um jogador aparece em mais de uma troca agendada.")
		}
		usedPlayers[item.PlayerA] = true
		usedPlayers[item.PlayerB] = true
		normalized = append(normalized, item)
	}
	result := make([]byte, len(rosterData))
	copy(result, rosterData)
	for _, item := range normalized {
		pidA := indexToPID[item.PlayerA]
		pidB := indexToPID[item.PlayerB]
		swapPIDInBlock(result, teamIndex(item.TeamA), pidA, pidB)
		swapPIDInBlock(result, teamIndex(item.TeamB), pidB, pidA)
	}
	if _, _, err := ParseRosterAssignments(playersData, result); err != nil {
		return nil, err
	}
	return result, nil
}
