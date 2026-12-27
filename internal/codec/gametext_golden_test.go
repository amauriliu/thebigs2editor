package codec

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type goldenGameText struct {
	Globstr struct {
		Count           int            `json:"count"`
		Size            int            `json:"size"`
		SHA256          string         `json:"sha256"`
		First           []GlobalString `json:"first"`
		Last            []GlobalString `json:"last"`
		Edit            GlobalString   `json:"edit"`
		CandidateSize   int            `json:"candidate_size"`
		CandidateSHA256 string         `json:"candidate_sha256"`
		TailHex         string         `json:"tail_hex"`
	} `json:"globstr"`
	Music struct {
		Count  int          `json:"count"`
		Size   int          `json:"size"`
		SHA256 string       `json:"sha256"`
		Tracks []MusicTrack `json:"tracks"`
		Edit   struct {
			MID    int               `json:"mid"`
			Fields map[string]string `json:"fields"`
		} `json:"edit"`
		CandidateSize   int    `json:"candidate_size"`
		CandidateSHA256 string `json:"candidate_sha256"`
	} `json:"music"`
	Ditty struct {
		Count           int          `json:"count"`
		Size            int          `json:"size"`
		SHA256          string       `json:"sha256"`
		Entries         []DittyEntry `json:"entries"`
		Edit            DittyEntry   `json:"edit"`
		CandidateSize   int          `json:"candidate_size"`
		CandidateSHA256 string       `json:"candidate_sha256"`
	} `json:"ditty"`
	Textio struct {
		ExportSHA256   string `json:"export_sha256"`
		ExportChars    int    `json:"export_chars"`
		ExportLines    int    `json:"export_lines"`
		GlobstrEntries int    `json:"globstr_entries"`
		MusicEntries   int    `json:"music_entries"`
		DittyEntries   int    `json:"ditty_entries"`
	} `json:"textio"`
}

func loadGoldenGameText(t *testing.T) (goldenGameText, string, string, string) {
	t.Helper()
	base := filepath.Join("..", "..", "golden")
	raw, err := os.ReadFile(filepath.Join(base, "gametext.json"))
	skipIfGoldenMissing(t, err)
	var g goldenGameText
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("parse gametext.json: %v", err)
	}
	globPath := filepath.Join(base, "data", "frontend", "globstr.bcs")
	musicPath := filepath.Join(base, "data", "audio", "music.txt")
	dittyPath := filepath.Join(base, "data", "audio", "ditty.txt")
	return g, globPath, musicPath, dittyPath
}

func TestGoldenGameTextGlobstr(t *testing.T) {
	g, globPath, _, _ := loadGoldenGameText(t)
	raw, err := os.ReadFile(globPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != g.Globstr.Size || Sha256Hex(raw) != g.Globstr.SHA256 {
		t.Fatalf("globstr golden divergente: %d bytes, sha %s", len(raw), Sha256Hex(raw))
	}
	parsed, err := ParseGlobalStrings(raw)
	if err != nil {
		t.Fatalf("ParseGlobalStrings: %v", err)
	}
	if parsed.Len() != g.Globstr.Count {
		t.Fatalf("contagem = %d, esperado %d", parsed.Len(), g.Globstr.Count)
	}
	items := parsed.Items()
	for _, want := range g.Globstr.First {
		got, ok := parsed.TextFor(want.Key)
		if !ok || got != want.Text {
			t.Fatalf("chave %d = %q (%v), esperado %q", want.Key, got, ok, want.Text)
		}
	}
	for _, want := range g.Globstr.Last {
		got, ok := parsed.TextFor(want.Key)
		if !ok || got != want.Text {
			t.Fatalf("chave %d = %q (%v), esperado %q", want.Key, got, ok, want.Text)
		}
	}
	if len(items) == 0 || items[0].Key != g.Globstr.First[0].Key {
		t.Fatalf("ordem das entradas divergente")
	}
	unchanged, err := parsed.WithEdits(map[int]string{})
	if err != nil || string(unchanged) != string(raw) {
		t.Fatalf("WithEdits vazio alterou o arquivo: %v", err)
	}
	candidate, err := parsed.WithEdits(map[int]string{g.Globstr.Edit.Key: g.Globstr.Edit.Text})
	if err != nil {
		t.Fatalf("WithEdits: %v", err)
	}
	if len(candidate) != g.Globstr.CandidateSize {
		t.Fatalf("tamanho do candidato = %d, esperado %d", len(candidate), g.Globstr.CandidateSize)
	}
	if Sha256Hex(candidate) != g.Globstr.CandidateSHA256 {
		t.Fatalf("sha do candidato = %s, esperado %s", Sha256Hex(candidate), g.Globstr.CandidateSHA256)
	}
	changed, err := ParseGlobalStrings(candidate)
	if err != nil {
		t.Fatalf("reparse do candidato: %v", err)
	}
	if got, _ := changed.TextFor(g.Globstr.Edit.Key); got != g.Globstr.Edit.Text {
		t.Fatalf("texto editado = %q", got)
	}
	wantTail, _ := hex.DecodeString(g.Globstr.TailHex)
	if string(changed.Tail) != string(wantTail) {
		t.Fatalf("cauda divergente: %x != %x", changed.Tail, wantTail)
	}
}

func TestGoldenGameTextMusicAndDitty(t *testing.T) {
	g, _, musicPath, dittyPath := loadGoldenGameText(t)
	musicRaw, err := os.ReadFile(musicPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(musicRaw) != g.Music.Size || Sha256Hex(musicRaw) != g.Music.SHA256 {
		t.Fatalf("music.txt golden divergente: %d bytes, sha %s", len(musicRaw), Sha256Hex(musicRaw))
	}
	music, err := ParseMusicManifest(musicRaw)
	if err != nil {
		t.Fatalf("ParseMusicManifest: %v", err)
	}
	if len(music.Tracks) != g.Music.Count {
		t.Fatalf("músicas = %d, esperado %d", len(music.Tracks), g.Music.Count)
	}
	for i, want := range g.Music.Tracks {
		if got := music.Tracks[i]; got != want {
			t.Fatalf("música %d = %+v, esperado %+v", i, got, want)
		}
	}
	if unchanged, err := music.Render(map[int]map[string]string{}); err != nil || string(unchanged) != string(musicRaw) {
		t.Fatalf("Render vazio alterou music.txt: %v", err)
	}
	mCandidate, err := music.Render(map[int]map[string]string{g.Music.Edit.MID: g.Music.Edit.Fields})
	if err != nil {
		t.Fatalf("Render music: %v", err)
	}
	if len(mCandidate) != g.Music.CandidateSize || Sha256Hex(mCandidate) != g.Music.CandidateSHA256 {
		t.Fatalf("candidato music divergente: %d bytes sha %s", len(mCandidate), Sha256Hex(mCandidate))
	}

	dittyRaw, err := os.ReadFile(dittyPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(dittyRaw) != g.Ditty.Size || Sha256Hex(dittyRaw) != g.Ditty.SHA256 {
		t.Fatalf("ditty.txt golden divergente: %d bytes, sha %s", len(dittyRaw), Sha256Hex(dittyRaw))
	}
	ditty, err := ParseDittyManifest(dittyRaw)
	if err != nil {
		t.Fatalf("ParseDittyManifest: %v", err)
	}
	if len(ditty.Entries) != g.Ditty.Count {
		t.Fatalf("walk-ups = %d, esperado %d", len(ditty.Entries), g.Ditty.Count)
	}
	for i, want := range g.Ditty.Entries {
		if got := ditty.Entries[i]; got != want {
			t.Fatalf("walk-up %d = %+v, esperado %+v", i, got, want)
		}
	}
	if unchanged, err := ditty.Render(map[int]string{}); err != nil || string(unchanged) != string(dittyRaw) {
		t.Fatalf("Render vazio alterou ditty.txt: %v", err)
	}
	dCandidate, err := ditty.Render(map[int]string{g.Ditty.Edit.DID: g.Ditty.Edit.Text})
	if err != nil {
		t.Fatalf("Render ditty: %v", err)
	}
	if len(dCandidate) != g.Ditty.CandidateSize || Sha256Hex(dCandidate) != g.Ditty.CandidateSHA256 {
		t.Fatalf("candidato ditty divergente: %d bytes sha %s", len(dCandidate), Sha256Hex(dCandidate))
	}
}

func TestGoldenGameTextTextio(t *testing.T) {
	g, globPath, musicPath, dittyPath := loadGoldenGameText(t)
	globals, err := LoadGlobalStrings(globPath)
	if err != nil {
		t.Fatal(err)
	}
	music, err := LoadMusicManifest(musicPath)
	if err != nil {
		t.Fatal(err)
	}
	ditty, err := LoadDittyManifest(dittyPath)
	if err != nil {
		t.Fatal(err)
	}
	export := BuildGameTextExport(globals, music, ditty, "")
	if Sha256Hex([]byte(export)) != g.Textio.ExportSHA256 {
		t.Fatalf("sha da exportação = %s, esperado %s", Sha256Hex([]byte(export)), g.Textio.ExportSHA256)
	}
	if len([]rune(export)) != g.Textio.ExportChars {
		t.Fatalf("caracteres da exportação = %d, esperado %d", len([]rune(export)), g.Textio.ExportChars)
	}
	parsed, err := ParseGameTextExport(export)
	if err != nil {
		t.Fatalf("ParseGameTextExport: %v", err)
	}
	if len(parsed[TextSectionGlobstr]) != g.Textio.GlobstrEntries ||
		len(parsed[TextSectionMusic]) != g.Textio.MusicEntries ||
		len(parsed[TextSectionDitty]) != g.Textio.DittyEntries {
		t.Fatalf("contagens parseadas divergentes: %d/%d/%d", len(parsed[TextSectionGlobstr]),
			len(parsed[TextSectionMusic]), len(parsed[TextSectionDitty]))
	}
	gEdits, err := DiffGlobstr(globals, parsed[TextSectionGlobstr])
	if err != nil || len(gEdits) != 0 {
		t.Fatalf("diff globstr sem mudanças = %v, %v", gEdits, err)
	}
	mEdits, err := DiffMusic(music, parsed[TextSectionMusic])
	if err != nil || len(mEdits) != 0 {
		t.Fatalf("diff music sem mudanças = %v, %v", mEdits, err)
	}
	dEdits, err := DiffDitty(ditty, parsed[TextSectionDitty])
	if err != nil || len(dEdits) != 0 {
		t.Fatalf("diff ditty sem mudanças = %v, %v", dEdits, err)
	}
}
