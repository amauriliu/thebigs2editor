package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"thebigs2editor/internal/codec"
)

var goldenFiles = []string{"players.bcd", "teams.bcd", "uniforms.bcd", "rosters.bcd", "stadiums.bcd"}

func goldenPath(parts ...string) string {
	all := append([]string{"..", "..", "golden"}, parts...)
	return filepath.Join(all...)
}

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

func setupTempGame(t *testing.T) (string, *EditorService) {
	t.Helper()
	dir := t.TempDir()
	db := filepath.Join(dir, "database")
	if err := os.MkdirAll(db, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range goldenFiles {
		restoreFile(t, dir, name)
	}
	svc := NewEditorService()
	if err := svc.SetDataDir(dir); err != nil {
		t.Fatalf("SetDataDir: %v", err)
	}
	return dir, svc
}

func restoreFile(t *testing.T, dir, name string) {
	t.Helper()
	raw, err := os.ReadFile(goldenPath("data", name))
	skipIfGoldenMissing(t, err)
	if err := os.WriteFile(filepath.Join(dir, "database", name), raw, 0o644); err != nil {
		t.Fatalf("restaurar %s: %v", name, err)
	}
}

func readJSONFile(t *testing.T, name string, out any) {
	t.Helper()
	raw, err := os.ReadFile(goldenPath(name))
	skipIfGoldenMissing(t, err)
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("json golden %s: %v", name, err)
	}
}

func requireGameClosedForTest(t *testing.T) {
	t.Helper()
	running, known := GameRunning()
	if known && running {
		t.Skip("thebigs2.exe está em execução; teste de gravação ignorado")
	}
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestServiceStatusAndReads(t *testing.T) {
	_, svc := setupTempGame(t)

	st, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Found || st.Players != 705 || st.Teams != 45 || st.Uniforms != 146 || st.Unassigned != 165 {
		t.Fatalf("status inesperado: %+v", st)
	}
	if len(st.Files) != len(goldenFiles) {
		t.Fatalf("arquivos monitorados = %d, esperado %d", len(st.Files), len(goldenFiles))
	}

	players, err := svc.Players()
	if err != nil || len(players) != 705 {
		t.Fatalf("Players: len=%d err=%v", len(players), err)
	}
	if players[0].FirstName == "" || players[0].LastName == "" {
		t.Fatalf("jogador 0 inesperado: %+v", players[0])
	}
	teams, err := svc.Teams()
	if err != nil || len(teams) != 45 {
		t.Fatalf("Teams: len=%d err=%v", len(teams), err)
	}
	uniforms, err := svc.Uniforms()
	if err != nil || len(uniforms) != 146 {
		t.Fatalf("Uniforms: len=%d err=%v", len(uniforms), err)
	}
	rosters, err := svc.Rosters()
	if err != nil || len(rosters) != codec.RosterBlockCount {
		t.Fatalf("Rosters: len=%d err=%v", len(rosters), err)
	}
	for i, r := range rosters {
		if r.Block != i {
			t.Fatalf("elenco %d com bloco %d", i, r.Block)
		}
		if len(r.Entries) != 18 {
			t.Fatalf("elenco %d (%s) com %d jogadores, esperado 18", i, r.Team, len(r.Entries))
		}
		if len(r.Presets) != codec.RosterPresetCount {
			t.Fatalf("elenco %d (%s) com %d escalações padrão", i, r.Team, len(r.Presets))
		}
		if i < len(codec.RosterTeamNames) && r.Team != codec.RosterTeamNames[i] {
			t.Fatalf("elenco %d = %q, esperado %q", i, r.Team, codec.RosterTeamNames[i])
		}
		if r.Group == "" {
			t.Fatalf("elenco %d sem grupo", i)
		}
	}
	if rosters[44].Team != codec.RosterLegendBlockName {
		t.Fatalf("elenco 44 = %q", rosters[44].Team)
	}
	primary, err := svc.PrimaryTeams()
	if err != nil || len(primary) != 540 {
		t.Fatalf("PrimaryTeams: len=%d err=%v", len(primary), err)
	}

	meta, err := svc.FormMeta()
	if err != nil {
		t.Fatalf("FormMeta: %v", err)
	}
	if len(meta.Positions) != 10 || len(meta.Roles) != 4 || len(meta.Hands) != 3 || len(meta.Throws) != 2 {
		t.Fatalf("catálogos básicos inesperados: pos=%d roles=%d hands=%d throws=%d",
			len(meta.Positions), len(meta.Roles), len(meta.Hands), len(meta.Throws))
	}
	if len(meta.Pitches) != 13 || len(meta.Perks) != 80 {
		t.Fatalf("catálogos de arremesso/perk inesperados: pitches=%d perks=%d", len(meta.Pitches), len(meta.Perks))
	}
	if len(meta.Appearance) == 0 || meta.Mirrored["turtleneck"] != "shin_guard" {
		t.Fatalf("metadados de aparência inesperados: %d campos, mirrored=%v", len(meta.Appearance), meta.Mirrored)
	}
	for _, f := range meta.Appearance {
		if f.Key == "" || f.Label == "" || f.Tab == "" || f.High < f.Low {
			t.Fatalf("campo de aparência inválido: %+v", f)
		}
	}
}

func TestServiceSavePlayersMatchesGolden(t *testing.T) {
	requireGameClosedForTest(t)
	dir, svc := setupTempGame(t)

	var golden struct {
		SourceSHA256 string `json:"source_sha256"`
		EditCases    []struct {
			Name           string                                `json:"name"`
			Edits          map[string]map[string]json.RawMessage `json:"edits"`
			ExpectedSHA256 string                                `json:"expected_sha256"`
			ExpectedLength int                                   `json:"expected_len"`
		} `json:"edit_cases"`
	}
	readJSONFile(t, "players.json", &golden)

	for _, tc := range golden.EditCases {
		t.Run(tc.Name, func(t *testing.T) {
			restoreFile(t, dir, "players.bcd")
			edits := make([]PlayerEdit, 0, len(tc.Edits))
			for _, key := range sortedKeysFromPlayerEdits(tc.Edits) {
				index, err := strconv.Atoi(key)
				if err != nil {
					t.Fatalf("índice inválido %q", key)
				}
				fields := map[string]any{}
				for field, raw := range tc.Edits[key] {
					var v any
					if err := json.Unmarshal(raw, &v); err != nil {
						t.Fatalf("campo %s: %v", field, err)
					}
					fields[field] = v
				}
				edits = append(edits, PlayerEdit{Index: index, Fields: fields})
			}
			result, err := svc.SavePlayers(edits)
			if err != nil {
				t.Fatalf("SavePlayers: %v", err)
			}
			if result.SHA256 != tc.ExpectedSHA256 {
				t.Fatalf("sha=%s esperado=%s", result.SHA256, tc.ExpectedSHA256)
			}
			if tc.ExpectedLength > 0 && result.Size != tc.ExpectedLength {
				t.Fatalf("tamanho=%d esperado=%d", result.Size, tc.ExpectedLength)
			}
			assertBackupAndDisk(t, dir, "players.bcd", result, tc.ExpectedSHA256, golden.SourceSHA256)
		})
	}
}

func sortedKeysFromPlayerEdits(m map[string]map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func assertBackupAndDisk(t *testing.T, dir string, file string, result SaveResult, expectedSHA string, originalSHA string) {
	t.Helper()
	backupRaw, err := os.ReadFile(result.Backup)
	if err != nil {
		t.Fatalf("backup não encontrado em %s: %v", result.Backup, err)
	}
	if originalSHA != "" && codec.Sha256Hex(backupRaw) != originalSHA {
		t.Fatalf("backup não contém o original: %s", codec.Sha256Hex(backupRaw))
	}
	diskRaw, err := os.ReadFile(filepath.Join(dir, "database", file))
	if err != nil {
		t.Fatal(err)
	}
	if codec.Sha256Hex(diskRaw) != expectedSHA || codec.Sha256Hex(diskRaw) != result.SHA256 {
		t.Fatalf("arquivo em disco com sha inesperado: %s", codec.Sha256Hex(diskRaw))
	}
}

func TestServiceSaveTeamsMatchesGolden(t *testing.T) {
	requireGameClosedForTest(t)
	dir, svc := setupTempGame(t)

	var golden struct {
		SourceSHA256 string `json:"source_sha256"`
		EditCases    []struct {
			Name           string                                `json:"name"`
			Edits          map[string]map[string]json.RawMessage `json:"edits"`
			ExpectedSHA256 string                                `json:"expected_sha256"`
		} `json:"edit_cases"`
	}
	readJSONFile(t, "teams.json", &golden)

	for _, tc := range golden.EditCases {
		t.Run(tc.Name, func(t *testing.T) {
			restoreFile(t, dir, "teams.bcd")
			edits := make([]TeamEdit, 0, len(tc.Edits))
			for key, rawFields := range tc.Edits {
				index, err := strconv.Atoi(key)
				if err != nil {
					t.Fatalf("índice inválido %q", key)
				}
				fields := map[string]any{}
				for field, raw := range rawFields {
					var v any
					if err := json.Unmarshal(raw, &v); err != nil {
						t.Fatalf("campo %s: %v", field, err)
					}
					fields[field] = v
				}
				edits = append(edits, TeamEdit{Index: index, Fields: fields})
			}
			result, err := svc.SaveTeams(edits)
			if err != nil {
				t.Fatalf("SaveTeams: %v", err)
			}
			if result.SHA256 != tc.ExpectedSHA256 {
				t.Fatalf("sha=%s esperado=%s", result.SHA256, tc.ExpectedSHA256)
			}
			assertBackupAndDisk(t, dir, "teams.bcd", result, tc.ExpectedSHA256, golden.SourceSHA256)
		})
	}
}

func TestServiceSaveUniformsMatchesGolden(t *testing.T) {
	requireGameClosedForTest(t)
	dir, svc := setupTempGame(t)

	var golden struct {
		SourceSHA256 string `json:"source_sha256"`
		EditCases    []struct {
			Name           string                                `json:"name"`
			Edits          map[string]map[string]json.RawMessage `json:"edits"`
			ExpectedSHA256 string                                `json:"expected_sha256"`
		} `json:"edit_cases"`
	}
	readJSONFile(t, "uniforms.json", &golden)

	for _, tc := range golden.EditCases {
		t.Run(tc.Name, func(t *testing.T) {
			restoreFile(t, dir, "uniforms.bcd")
			edits := make([]UniformEdit, 0, len(tc.Edits))
			for key, rawFields := range tc.Edits {
				index, err := strconv.Atoi(key)
				if err != nil {
					t.Fatalf("índice inválido %q", key)
				}
				fields := map[string]any{}
				for field, raw := range rawFields {
					var v any
					if err := json.Unmarshal(raw, &v); err != nil {
						t.Fatalf("campo %s: %v", field, err)
					}
					fields[field] = v
				}
				edits = append(edits, UniformEdit{Index: index, Fields: fields})
			}
			result, err := svc.SaveUniforms(edits)
			if err != nil {
				t.Fatalf("SaveUniforms: %v", err)
			}
			if result.SHA256 != tc.ExpectedSHA256 {
				t.Fatalf("sha=%s esperado=%s", result.SHA256, tc.ExpectedSHA256)
			}
			assertBackupAndDisk(t, dir, "uniforms.bcd", result, tc.ExpectedSHA256, golden.SourceSHA256)
		})
	}
}

func TestServiceSaveRosterSwapsMatchesGolden(t *testing.T) {
	requireGameClosedForTest(t)
	dir, svc := setupTempGame(t)

	var golden struct {
		RostersSHA256 string `json:"rosters_sha256"`
		SwapCase      struct {
			Swaps          [][]json.RawMessage `json:"swaps"`
			ExpectedSHA256 string              `json:"expected_sha256"`
			PrimaryAfter   map[string]string   `json:"primary_after"`
		} `json:"swap_case"`
	}
	readJSONFile(t, "rosters.json", &golden)

	swaps := make([]SwapEdit, 0, len(golden.SwapCase.Swaps))
	for _, item := range golden.SwapCase.Swaps {
		if len(item) != 4 {
			t.Fatalf("swap inesperado: %d itens", len(item))
		}
		var playerA, playerB int
		var teamA, teamB string
		if err := json.Unmarshal(item[0], &playerA); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(item[1], &teamA); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(item[2], &teamB); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(item[3], &playerB); err != nil {
			t.Fatal(err)
		}
		swaps = append(swaps, SwapEdit{PlayerA: playerA, TeamA: teamA, TeamB: teamB, PlayerB: playerB})
	}

	restoreFile(t, dir, "rosters.bcd")
	result, err := svc.SaveRosterSwaps(swaps)
	if err != nil {
		t.Fatalf("SaveRosterSwaps: %v", err)
	}
	if result.SHA256 != golden.SwapCase.ExpectedSHA256 {
		t.Fatalf("sha=%s esperado=%s", result.SHA256, golden.SwapCase.ExpectedSHA256)
	}
	assertBackupAndDisk(t, dir, "rosters.bcd", result, golden.SwapCase.ExpectedSHA256, golden.RostersSHA256)

	after, err := svc.PrimaryTeams()
	if err != nil {
		t.Fatalf("PrimaryTeams após troca: %v", err)
	}
	got := map[string]string{}
	for _, pt := range after {
		got[strconv.Itoa(pt.Index)] = pt.Team
	}
	for idx, team := range golden.SwapCase.PrimaryAfter {
		if got[idx] != team {
			t.Fatalf("jogador %s: time %q, esperado %q", idx, got[idx], team)
		}
	}
}

func TestServiceRejectsInvalidEditAndPreservesFile(t *testing.T) {
	requireGameClosedForTest(t)
	dir, svc := setupTempGame(t)

	before, err := os.ReadFile(filepath.Join(dir, "database", "players.bcd"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SavePlayers([]PlayerEdit{{Index: 0, Fields: map[string]any{"power": 99}}})
	if err == nil {
		t.Fatal("esperava erro para power fora da faixa")
	}
	if _, err := svc.SavePlayers(nil); err == nil {
		t.Fatal("esperava erro para lista vazia")
	}
	after, err := os.ReadFile(filepath.Join(dir, "database", "players.bcd"))
	if err != nil {
		t.Fatal(err)
	}
	if codec.Sha256Hex(before) != codec.Sha256Hex(after) {
		t.Fatal("arquivo foi alterado após edição inválida")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "database", "players.bak_editor_*"))
	if len(matches) != 0 {
		t.Fatalf("backup criado para edição inválida: %v", matches)
	}
}
