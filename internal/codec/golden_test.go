package codec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

const goldenDir = "../../golden"

// skipIfGoldenMissing ignora o teste quando o corpus dourado não está presente
// (o repositório público não inclui dados extraídos do jogo).
func skipIfGoldenMissing(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if os.IsNotExist(err) {
		t.Skipf("corpus dourado não incluído no repositório (%v); consulte golden/README.md", err)
	}
	t.Fatalf("ler corpus dourado: %v", err)
}

func readGoldenBytes(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(goldenDir, "data", name))
	skipIfGoldenMissing(t, err)
	return data
}

func readGoldenJSON(t *testing.T, name string, target any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(goldenDir, name))
	skipIfGoldenMissing(t, err)
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("decodificar golden/%s: %v", name, err)
	}
}

func toAny(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func equalJSON(got, want any) bool {
	// normaliza números inteiros (float64) e listas nulas
	return reflect.DeepEqual(got, want)
}

func TestGoldenPlayers(t *testing.T) {
	raw := readGoldenBytes(t, "players.bcd")
	var g struct {
		SourceSHA256 string           `json:"source_sha256"`
		Parsed       []map[string]any `json:"parsed"`
		EditCases    []struct {
			Name           string                    `json:"name"`
			Edits          map[string]map[string]any `json:"edits"`
			ExpectedSHA256 string                    `json:"expected_sha256"`
			ExpectedLen    int                       `json:"expected_len"`
		} `json:"edit_cases"`
	}
	readGoldenJSON(t, "players.json", &g)
	if got := Sha256Hex(raw); got != g.SourceSHA256 {
		t.Fatalf("sha do players.bcd divergente: %s != %s", got, g.SourceSHA256)
	}
	players, err := ParseDatabase(raw)
	if err != nil {
		t.Fatalf("ParseDatabase: %v", err)
	}
	if len(players) != len(g.Parsed) {
		t.Fatalf("total de jogadores %d != %d", len(players), len(g.Parsed))
	}
	for i, p := range players {
		m, ok := toAny(t, p).(map[string]any)
		if !ok {
			t.Fatalf("jogador %d não virou objeto", i)
		}
		m["full_name"] = p.FullName()
		m["is_pitcher"] = p.IsPitcher()
		if !equalJSON(m, g.Parsed[i]) {
			t.Fatalf("jogador %d divergente:\n got=%v\nwant=%v", i, m, g.Parsed[i])
		}
	}
	for _, c := range g.EditCases {
		edits := PlayerEdits{}
		for idx, fields := range c.Edits {
			n := 0
			for _, ch := range idx {
				n = n*10 + int(ch-'0')
			}
			edits[n] = fields
		}
		got, err := ApplyPlayerEdits(raw, edits)
		if err != nil {
			t.Fatalf("caso %s: %v", c.Name, err)
		}
		if len(got) != c.ExpectedLen {
			t.Fatalf("caso %s: tamanho %d != %d", c.Name, len(got), c.ExpectedLen)
		}
		if hash := Sha256Hex(got); hash != c.ExpectedSHA256 {
			t.Fatalf("caso %s: sha %s != %s", c.Name, hash, c.ExpectedSHA256)
		}
	}
}

func TestGoldenPlayersRejectsInvalid(t *testing.T) {
	raw := readGoldenBytes(t, "players.bcd")
	cases := []struct {
		name  string
		edits PlayerEdits
	}{
		{"campo desconhecido", PlayerEdits{0: {"nao_existe": 1}}},
		{"força acima do limite", PlayerEdits{0: {"power": 7}}},
		{"força abaixo do limite", PlayerEdits{0: {"power": 0}}},
		{"skin acima", PlayerEdits{0: {"skin_tone": 16}}},
		{"perk acima", PlayerEdits{0: {"perk": 80}}},
		{"índice inválido", PlayerEdits{705: {"number": 1}}},
		{"índice negativo", PlayerEdits{-1: {"number": 1}}},
		{"nome com acento", PlayerEdits{0: {"first_name": "José"}}},
		{"nome longo", PlayerEdits{0: {"first_name": "ABCDEFGHIJKLMNOP"}}},
		{"aparencia acima", PlayerEdits{0: {"face": 18}}},
	}
	for _, c := range cases {
		if _, err := ApplyPlayerEdits(raw, c.edits); err == nil {
			t.Errorf("caso %q deveria falhar", c.name)
		}
	}
	if _, err := ParseDatabase(raw[:1000]); err == nil {
		t.Error("banco curto deveria falhar")
	}
}

func TestGoldenTeams(t *testing.T) {
	raw := readGoldenBytes(t, "teams.bcd")
	var g struct {
		SourceSHA256 string           `json:"source_sha256"`
		Parsed       []map[string]any `json:"parsed"`
		EditCases    []struct {
			Name           string                    `json:"name"`
			Edits          map[string]map[string]any `json:"edits"`
			ExpectedSHA256 string                    `json:"expected_sha256"`
		} `json:"edit_cases"`
	}
	readGoldenJSON(t, "teams.json", &g)
	if got := Sha256Hex(raw); got != g.SourceSHA256 {
		t.Fatalf("sha do teams.bcd divergente: %s != %s", got, g.SourceSHA256)
	}
	teams, err := ParseTeams(raw)
	if err != nil {
		t.Fatalf("ParseTeams: %v", err)
	}
	if len(teams) != len(g.Parsed) {
		t.Fatalf("total de times %d != %d", len(teams), len(g.Parsed))
	}
	for i, team := range teams {
		m := toAny(t, team).(map[string]any)
		m["full_name"] = team.FullName()
		m["abbr"] = team.Abbr()
		m["league_name"] = team.LeagueName()
		m["division_name"] = team.DivisionName()
		if !equalJSON(m, g.Parsed[i]) {
			t.Fatalf("time %d divergente:\n got=%v\nwant=%v", i, m, g.Parsed[i])
		}
	}
	for _, c := range g.EditCases {
		edits := map[int]map[string]any{}
		for idx, fields := range c.Edits {
			n := 0
			for _, ch := range idx {
				n = n*10 + int(ch-'0')
			}
			edits[n] = fields
		}
		got, err := ApplyTeamEdits(raw, edits)
		if err != nil {
			t.Fatalf("caso %s: %v", c.Name, err)
		}
		if hash := Sha256Hex(got); hash != c.ExpectedSHA256 {
			t.Fatalf("caso %s: sha %s != %s", c.Name, hash, c.ExpectedSHA256)
		}
	}
}

func TestGoldenUniforms(t *testing.T) {
	raw := readGoldenBytes(t, "uniforms.bcd")
	var g struct {
		SourceSHA256 string           `json:"source_sha256"`
		Parsed       []map[string]any `json:"parsed"`
		EditCases    []struct {
			Name           string                    `json:"name"`
			Edits          map[string]map[string]any `json:"edits"`
			ExpectedSHA256 string                    `json:"expected_sha256"`
		} `json:"edit_cases"`
	}
	readGoldenJSON(t, "uniforms.json", &g)
	if got := Sha256Hex(raw); got != g.SourceSHA256 {
		t.Fatalf("sha do uniforms.bcd divergente: %s != %s", got, g.SourceSHA256)
	}
	uniforms, err := ParseUniforms(raw)
	if err != nil {
		t.Fatalf("ParseUniforms: %v", err)
	}
	if len(uniforms) != len(g.Parsed) {
		t.Fatalf("total de uniformes %d != %d", len(uniforms), len(g.Parsed))
	}
	for i, u := range uniforms {
		m := toAny(t, u).(map[string]any)
		m["team_abbr"] = u.TeamAbbr()
		if !equalJSON(m, g.Parsed[i]) {
			t.Fatalf("uniforme %d divergente:\n got=%v\nwant=%v", i, m, g.Parsed[i])
		}
	}
	for _, c := range g.EditCases {
		edits := map[int]map[string]any{}
		for idx, fields := range c.Edits {
			n := 0
			for _, ch := range idx {
				n = n*10 + int(ch-'0')
			}
			edits[n] = fields
		}
		got, err := ApplyUniformEdits(raw, edits)
		if err != nil {
			t.Fatalf("caso %s: %v", c.Name, err)
		}
		if hash := Sha256Hex(got); hash != c.ExpectedSHA256 {
			t.Fatalf("caso %s: sha %s != %s", c.Name, hash, c.ExpectedSHA256)
		}
	}
}

func TestGoldenRosters(t *testing.T) {
	playersRaw := readGoldenBytes(t, "players.bcd")
	rostersRaw := readGoldenBytes(t, "rosters.bcd")
	var g struct {
		PlayersSHA256 string              `json:"players_sha256"`
		RostersSHA256 string              `json:"rosters_sha256"`
		PrimaryTeam   map[string]string   `json:"primary_team"`
		Memberships   map[string][]string `json:"memberships"`
		TeamRosters   map[string][][]int  `json:"team_rosters"`
		SwapCase      struct {
			Swaps          [][]any           `json:"swaps"`
			ExpectedSHA256 string            `json:"expected_sha256"`
			PrimaryAfter   map[string]string `json:"primary_after"`
		} `json:"swap_case"`
	}
	readGoldenJSON(t, "rosters.json", &g)
	if Sha256Hex(playersRaw) != g.PlayersSHA256 || Sha256Hex(rostersRaw) != g.RostersSHA256 {
		t.Fatal("hashes dos arquivos de roster divergentes")
	}
	primary, memberships, err := ParseRosterAssignments(playersRaw, rostersRaw)
	if err != nil {
		t.Fatalf("ParseRosterAssignments: %v", err)
	}
	if len(primary) != len(g.PrimaryTeam) {
		t.Fatalf("primary: %d != %d", len(primary), len(g.PrimaryTeam))
	}
	for idx, team := range g.PrimaryTeam {
		n := atoiTest(idx)
		if primary[n] != team {
			t.Fatalf("time principal do índice %d: %q != %q", n, primary[n], team)
		}
	}
	if len(memberships) != len(g.Memberships) {
		t.Fatalf("memberships: %d != %d", len(memberships), len(g.Memberships))
	}
	for idx, want := range g.Memberships {
		n := atoiTest(idx)
		got := make([]string, 0, len(memberships[n]))
		for team := range memberships[n] {
			got = append(got, team)
		}
		sort.Strings(got)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("memberships[%d]: %v != %v", n, got, want)
		}
	}
	for _, name := range RosterTeamNames {
		got, err := GetTeamRoster(playersRaw, rostersRaw, name, false)
		if err != nil {
			t.Fatalf("GetTeamRoster(%s): %v", name, err)
		}
		want := g.TeamRosters[name]
		if len(got) != len(want) {
			t.Fatalf("elenco %s: %d != %d", name, len(got), len(want))
		}
		for i := range got {
			if got[i][0] != want[i][0] || got[i][1] != want[i][1] {
				t.Fatalf("elenco %s slot %d: %v != %v", name, i, got[i], want[i])
			}
		}
	}
	// Troca do corpus dourado.
	swaps := make([]RosterSwap, 0, len(g.SwapCase.Swaps))
	for _, raw := range g.SwapCase.Swaps {
		swaps = append(swaps, RosterSwap{
			PlayerA: int(raw[0].(float64)),
			TeamA:   raw[1].(string),
			TeamB:   raw[2].(string),
			PlayerB: int(raw[3].(float64)),
		})
	}
	swapped, err := ApplyRosterEdits(playersRaw, rostersRaw, swaps)
	if err != nil {
		t.Fatalf("ApplyRosterEdits: %v", err)
	}
	if hash := Sha256Hex(swapped); hash != g.SwapCase.ExpectedSHA256 {
		t.Fatalf("sha da troca %s != %s", hash, g.SwapCase.ExpectedSHA256)
	}
	primaryAfter, _, err := ParseRosterAssignments(playersRaw, swapped)
	if err != nil {
		t.Fatalf("ParseRosterAssignments após troca: %v", err)
	}
	if len(primaryAfter) != len(g.SwapCase.PrimaryAfter) {
		t.Fatalf("primary após troca: %d != %d", len(primaryAfter), len(g.SwapCase.PrimaryAfter))
	}
	for idx, team := range g.SwapCase.PrimaryAfter {
		if primaryAfter[atoiTest(idx)] != team {
			t.Fatalf("time principal após troca do índice %s: %q != %q", idx, primaryAfter[atoiTest(idx)], team)
		}
	}
	// Troca inválida: mesmo time.
	if _, err := ApplyRosterEdits(playersRaw, rostersRaw, []RosterSwap{
		{PlayerA: swaps[0].PlayerA, TeamA: swaps[0].TeamA, TeamB: swaps[0].TeamA, PlayerB: swaps[0].PlayerA},
	}); err == nil {
		t.Fatal("troca no mesmo time deveria falhar")
	}
	// Troca inválida: jogador de destino não pertence ao time informado.
	if _, err := ApplyRosterEdits(playersRaw, rostersRaw, []RosterSwap{
		{PlayerA: swaps[0].PlayerA, TeamA: swaps[0].TeamA, TeamB: swaps[0].TeamB, PlayerB: swaps[0].PlayerA},
	}); err == nil {
		t.Fatal("jogador de outro time deveria ser rejeitado")
	}
	// Troca inválida: dois swaps usando o mesmo jogador.
	if _, err := ApplyRosterEdits(playersRaw, rostersRaw, []RosterSwap{swaps[0], swaps[0]}); err == nil {
		t.Fatal("jogador repetido em duas trocas deveria falhar")
	}
}

func atoiTest(s string) int {
	n := 0
	for _, ch := range s {
		n = n*10 + int(ch-'0')
	}
	return n
}

func TestGoldenStadiums(t *testing.T) {
	raw := readGoldenBytes(t, "stadiums.bcd")
	var g struct {
		SourceSHA256 string    `json:"source_sha256"`
		Stadiums     []Stadium `json:"stadiums"`
	}
	readGoldenJSON(t, "stadiums.json", &g)
	if Sha256Hex(raw) != g.SourceSHA256 {
		t.Fatal("sha do stadiums.bcd divergente")
	}
	got := ParseStadiums(raw)
	if len(got) != len(g.Stadiums) {
		t.Fatalf("estádios: %d != %d", len(got), len(g.Stadiums))
	}
	for i := range got {
		if got[i] != g.Stadiums[i] {
			t.Fatalf("estádio %d: %v != %v", i, got[i], g.Stadiums[i])
		}
	}
}
