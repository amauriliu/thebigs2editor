package codec

import (
	"encoding/binary"
	"testing"
)

func TestRosterBlocksAndPresetsGolden(t *testing.T) {
	playersRaw := readGoldenBytes(t, "players.bcd")
	rostersRaw := readGoldenBytes(t, "rosters.bcd")
	players, err := ParseDatabase(playersRaw)
	if err != nil {
		t.Fatalf("ParseDatabase: %v", err)
	}
	roleByPID := map[int]int{}
	for _, p := range players {
		base := PlayersTableOffset + p.Index*PlayerRecordSize
		pid := int(uint16(playersRaw[base+3])<<8 | uint16(playersRaw[base+4]))
		roleByPID[pid] = p.Role
	}
	wantNames := []string{"DH/LHP Default", "DH/RHP Default", "NODH/LHP Default", "NODH/RHP Default"}

	for block := 0; block < RosterBlockCount; block++ {
		rows, err := GetRosterBlock(playersRaw, rostersRaw, block, false)
		if err != nil {
			t.Fatalf("bloco %d: GetRosterBlock: %v", block, err)
		}
		if len(rows) != 18 {
			t.Fatalf("bloco %d: %d jogadores, esperado 18", block, len(rows))
		}
		presets, err := ParseRosterPresets(rostersRaw, block)
		if err != nil {
			t.Fatalf("bloco %d: ParseRosterPresets: %v", block, err)
		}
		if len(presets) != RosterPresetCount {
			t.Fatalf("bloco %d: %d presets", block, len(presets))
		}
		for i, preset := range presets {
			if preset.Name != wantNames[i] {
				t.Fatalf("bloco %d preset %d: nome %q, esperado %q", block, i, preset.Name, wantNames[i])
			}
			if len(preset.Lineup) != 10 || len(preset.BattingOrder) != 10 {
				t.Fatalf("bloco %d preset %d: listas de tamanho inesperado", block, i)
			}
			if roleByPID[preset.Lineup[0]] != 1 {
				t.Fatalf("bloco %d preset %d: Lineup[0]=%d não é SP", block, i, preset.Lineup[0])
			}
		}
	}

	// O bloco 3 tem DH/LHP != DH/RHP; o bloco 42 preserva a anomalia conhecida.
	b3, err := ParseRosterPresets(rostersRaw, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !sameInts(b3[0].Lineup, b3[1].Lineup) {
		t.Fatalf("bloco 3: Lineup deveria ser igual entre LHP e RHP")
	}
	if sameInts(b3[0].BattingOrder, b3[1].BattingOrder) {
		t.Fatalf("bloco 3: BattingOrder deveria diferir entre LHP e RHP")
	}
	b42, err := ParseRosterPresets(rostersRaw, 42)
	if err != nil {
		t.Fatal(err)
	}
	if b42[2].Lineup[9] != 0 || b42[2].BattingOrder[6] != 0 {
		t.Fatalf("bloco 42 preset 2: anomalia original mudou (lineup[9]=%d order[6]=%d)", b42[2].Lineup[9], b42[2].BattingOrder[6])
	}
	if b42[3].Lineup[9] != 0 || b42[3].BattingOrder[6] == 0 {
		t.Fatalf("bloco 42 preset 3: esperado padrão NODH válido")
	}

	// Edição válida: permuta rebatedores no preset DH do bloco 0 e a ordem no NODH.
	p0, _ := ParseRosterPresets(rostersRaw, 0)
	dhEdit := RosterPresetEdit{
		Block:        0,
		Preset:       0,
		Lineup:       append([]int(nil), p0[0].Lineup...),
		BattingOrder: append([]int(nil), p0[0].BattingOrder...),
	}
	dhEdit.Lineup[1], dhEdit.Lineup[2] = dhEdit.Lineup[2], dhEdit.Lineup[1]
	dhEdit.BattingOrder[1], dhEdit.BattingOrder[2] = dhEdit.BattingOrder[2], dhEdit.BattingOrder[1]

	nodhEdit := RosterPresetEdit{
		Block:        0,
		Preset:       2,
		Lineup:       append([]int(nil), p0[2].Lineup...),
		BattingOrder: append([]int(nil), p0[2].BattingOrder...),
	}
	nodhEdit.BattingOrder[1], nodhEdit.BattingOrder[8] = nodhEdit.BattingOrder[8], nodhEdit.BattingOrder[1]

	edited, err := ApplyRosterPresetEdits(playersRaw, rostersRaw, []RosterPresetEdit{dhEdit, nodhEdit})
	if err != nil {
		t.Fatalf("ApplyRosterPresetEdits: %v", err)
	}
	if len(edited) != len(rostersRaw) {
		t.Fatalf("tamanho mudou: %d", len(edited))
	}
	// Fora das duas áreas de PIDs editadas, tudo deve ser byte-idêntico.
	allowed := func(off int) bool {
		for _, e := range []RosterPresetEdit{dhEdit, nodhEdit} {
			base := e.Block*RosterBlockSize + RosterPresetStart + e.Preset*RosterPresetSize
			if off >= base+32 && off < base+112 {
				return true
			}
		}
		return false
	}
	for i := range rostersRaw {
		if !allowed(i) && rostersRaw[i] != edited[i] {
			t.Fatalf("byte %d fora dos presets editados mudou", i)
		}
	}
	// Nomes preservados.
	e0, _ := ParseRosterPresets(edited, 0)
	for i := range wantNames {
		if e0[i].Name != wantNames[i] {
			t.Fatalf("nome do preset %d mudou: %q", i, e0[i].Name)
		}
	}
	if !sameInts(e0[0].Lineup, dhEdit.Lineup) || !sameInts(e0[0].BattingOrder, dhEdit.BattingOrder) {
		t.Fatalf("preset DH não foi gravado como esperado: %+v", e0[0])
	}
	if !sameInts(e0[2].BattingOrder, nodhEdit.BattingOrder) || !sameInts(e0[2].Lineup, nodhEdit.Lineup) {
		t.Fatalf("preset NODH não foi gravado como esperado: %+v", e0[2])
	}
	// Presets não editados e a anomalia do bloco 42 intactos.
	e1, _ := ParseRosterPresets(edited, 0)
	if !sameInts(e1[1].Lineup, p0[1].Lineup) || !sameInts(e1[1].BattingOrder, p0[1].BattingOrder) {
		t.Fatalf("preset 1 do bloco 0 foi alterado sem pedido")
	}
	e42, _ := ParseRosterPresets(edited, 42)
	if !sameInts(e42[2].Lineup, b42[2].Lineup) || !sameInts(e42[2].BattingOrder, b42[2].BattingOrder) {
		t.Fatalf("anomalia do bloco 42 foi alterada sem pedido")
	}
	if _, _, err := ParseRosterAssignments(playersRaw, edited); err != nil {
		t.Fatalf("atribuições quebraram após editar presets: %v", err)
	}

	// Corrigir a anomalia do bloco 42 preset 2 (ordem[6] vazia = 0) deve ser aceito.
	missing := 0
	for _, pid := range b42[2].Lineup[1:9] {
		if !containsInt(b42[2].BattingOrder[1:9], pid) {
			missing = pid
		}
	}
	if missing == 0 {
		t.Fatal("não encontrei o rebatedor ausente na ordem do bloco 42 preset 2")
	}
	fix := RosterPresetEdit{
		Block:        42,
		Preset:       2,
		Lineup:       append([]int(nil), b42[2].Lineup...),
		BattingOrder: append([]int(nil), b42[2].BattingOrder...),
	}
	fix.BattingOrder[6] = missing
	fixed, err := ApplyRosterPresetEdits(playersRaw, rostersRaw, []RosterPresetEdit{fix})
	if err != nil {
		t.Fatalf("corrigir anomalia do bloco 42: %v", err)
	}
	f42, _ := ParseRosterPresets(fixed, 42)
	if f42[2].Lineup[9] != 0 || !samePositiveSet(f42[2].Lineup[1:9], f42[2].BattingOrder[1:9]) || f42[2].BattingOrder[9] != f42[2].Lineup[0] {
		t.Fatalf("correção do bloco 42 inválida: %+v", f42[2])
	}

	// Edição válida no bloco 44 (lendas).
	p44, _ := ParseRosterPresets(rostersRaw, 44)
	l44 := RosterPresetEdit{
		Block:        44,
		Preset:       3,
		Lineup:       append([]int(nil), p44[3].Lineup...),
		BattingOrder: append([]int(nil), p44[3].BattingOrder...),
	}
	l44.BattingOrder[1], l44.BattingOrder[2] = l44.BattingOrder[2], l44.BattingOrder[1]
	if _, err := ApplyRosterPresetEdits(playersRaw, rostersRaw, []RosterPresetEdit{l44}); err != nil {
		t.Fatalf("editar bloco 44: %v", err)
	}

	// Validações negativas.
	batterPID := 0
	for _, pid := range p0[0].Lineup[1:] {
		if roleByPID[pid] == 0 {
			batterPID = pid
			break
		}
	}
	if batterPID == 0 {
		t.Fatal("não encontrei rebatedor no bloco 0")
	}
	// Escolhe um rebatedor do bloco 1 que não pertença ao bloco 0.
	block0Members := map[int]bool{}
	for slot := 0; slot < RosterActiveSlots+RosterExtraSlots; slot++ {
		off := RosterPlayerStart + slot*4
		block0Members[int(binary.BigEndian.Uint32(rostersRaw[off:off+4]))] = true
	}
	otherTeamPID := 0
	for slot := 0; slot < RosterActiveSlots+RosterExtraSlots && otherTeamPID == 0; slot++ {
		off := RosterBlockSize + RosterPlayerStart + slot*4
		pid := int(binary.BigEndian.Uint32(rostersRaw[off : off+4]))
		if pid != 0 && !block0Members[pid] && roleByPID[pid] == 0 {
			otherTeamPID = pid
		}
	}
	if otherTeamPID == 0 {
		t.Fatal("não encontrei rebatedor de outro bloco")
	}
	baseEdit := func() RosterPresetEdit {
		return RosterPresetEdit{
			Block:        0,
			Preset:       0,
			Lineup:       append([]int(nil), p0[0].Lineup...),
			BattingOrder: append([]int(nil), p0[0].BattingOrder...),
		}
	}
	cases := []struct {
		name  string
		build func() RosterPresetEdit
	}{
		{"sp não é arremessador", func() RosterPresetEdit {
			e := baseEdit()
			e.Lineup[0] = batterPID
			return e
		}},
		{"ordem diferente dos titulares", func() RosterPresetEdit {
			e := baseEdit()
			e.BattingOrder[1] = e.Lineup[0]
			return e
		}},
		{"jogador repetido", func() RosterPresetEdit {
			e := baseEdit()
			e.Lineup[2] = e.Lineup[1]
			return e
		}},
		{"jogador de outro elenco", func() RosterPresetEdit {
			e := baseEdit()
			e.Lineup[1] = otherTeamPID
			// mantém a ordem com o PID antigo para falhar antes na pertença
			return e
		}},
		{"NODH com lineup[9] preenchido", func() RosterPresetEdit {
			e := RosterPresetEdit{
				Block:        0,
				Preset:       2,
				Lineup:       append([]int(nil), p0[2].Lineup...),
				BattingOrder: append([]int(nil), p0[2].BattingOrder...),
			}
			e.Lineup[9] = batterPID
			return e
		}},
		{"ordem[0] não é zero", func() RosterPresetEdit {
			e := baseEdit()
			e.BattingOrder[0] = e.Lineup[1]
			return e
		}},
		{"tamanho errado", func() RosterPresetEdit {
			e := baseEdit()
			e.Lineup = e.Lineup[:9]
			return e
		}},
		{"bloco inválido", func() RosterPresetEdit {
			e := baseEdit()
			e.Block = 45
			return e
		}},
		{"preset inválido", func() RosterPresetEdit {
			e := baseEdit()
			e.Preset = 4
			return e
		}},
	}
	for _, tc := range cases {
		if out, err := ApplyRosterPresetEdits(playersRaw, rostersRaw, []RosterPresetEdit{tc.build()}); err == nil {
			t.Fatalf("%s: esperava erro, obtive %d bytes", tc.name, len(out))
		}
	}
	if _, err := ApplyRosterPresetEdits(playersRaw, rostersRaw, []RosterPresetEdit{baseEdit(), baseEdit()}); err == nil {
		t.Fatal("edição duplicada deveria falhar")
	}
	if _, err := ApplyRosterPresetEdits(playersRaw, rostersRaw, nil); err == nil {
		t.Fatal("lista vazia deveria falhar")
	}
	if _, err := GetRosterBlock(playersRaw, rostersRaw, -1, false); err == nil {
		t.Fatal("bloco -1 deveria falhar")
	}
	if _, err := ParseRosterPresets(rostersRaw, 45); err == nil {
		t.Fatal("ParseRosterPresets(45) deveria falhar")
	}
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestRosterBlockLabels(t *testing.T) {
	teamsRaw := readGoldenBytes(t, "teams.bcd")
	teams, err := ParseTeams(teamsRaw)
	if err != nil {
		t.Fatal(err)
	}
	if got := RosterBlockName(0, teams); got != "Arizona Diamondbacks" {
		t.Fatalf("bloco 0 = %q", got)
	}
	if got := RosterBlockName(44, teams); got != RosterLegendBlockName {
		t.Fatalf("bloco 44 = %q", got)
	}
	if got := RosterBlockGroup(0); got != "mlb" {
		t.Fatalf("grupo 0 = %q", got)
	}
	if got := RosterBlockGroup(30); got != "extras" {
		t.Fatalf("grupo 30 = %q", got)
	}
	if got := RosterBlockGroup(44); got != "legends" {
		t.Fatalf("grupo 44 = %q", got)
	}
}
