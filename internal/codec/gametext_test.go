package codec

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func makeGlobstrFixture(t *testing.T, entries []GlobalString, tail []byte) []byte {
	t.Helper()
	tableEnd := 4 + len(entries)*8
	candidate := make([]byte, 0, tableEnd+64)
	candidate = binary.LittleEndian.AppendUint32(candidate, uint32(len(entries)))
	for _, entry := range entries {
		candidate = binary.LittleEndian.AppendUint32(candidate, uint32(entry.Key))
	}
	offset := tableEnd
	encoded := make([][]byte, len(entries))
	for i, entry := range entries {
		raw, err := encodeGameText(entry.Text, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		encoded[i] = raw
		candidate = binary.LittleEndian.AppendUint32(candidate, uint32(offset))
		offset += len(raw) + 1
	}
	for _, raw := range encoded {
		candidate = append(candidate, raw...)
		candidate = append(candidate, 0)
	}
	return append(candidate, tail...)
}

const musicFixture = "2\r\n" +
	"{\r\n" +
	"  mid = 1\r\n" +
	"  name = First Song\r\n" +
	"  artist = Artist A\r\n" +
	"  album = Album A\r\n" +
	"  flags = 0\r\n" +
	"}\r\n" +
	"{\r\n" +
	"  mid = 2\r\n" +
	"  name = Second Song\r\n" +
	"  artist = Artist B\r\n" +
	"  album = Album B\r\n" +
	"  flags = 1\r\n" +
	"}\r\n"

const dittyFixture = "2\r\n" +
	"{\r\n" +
	"  did = 10\r\n" +
	"  text = First walk-up\r\n" +
	"}\r\n" +
	"{\r\n" +
	"  did = 20\r\n" +
	"  text = Second walk-up\r\n" +
	"}\r\n"

func TestGlobalStringsRoundTripAndEdits(t *testing.T) {
	original := makeGlobstrFixture(t, []GlobalString{{1, "Hello"}, {2, "Mundo é"}, {3, "Third"}}, []byte("TAIL"))
	parsed, err := ParseGlobalStrings(original)
	if err != nil {
		t.Fatalf("ParseGlobalStrings: %v", err)
	}
	if parsed.Len() != 3 {
		t.Fatalf("esperado 3 textos, veio %d", parsed.Len())
	}
	if text, ok := parsed.TextFor(2); !ok || text != "Mundo é" {
		t.Fatalf("texto 2 = %q, %v", text, ok)
	}
	unchanged, err := parsed.WithEdits(nil)
	if err != nil || !bytes.Equal(unchanged, original) {
		t.Fatalf("WithEdits(nil) mudou os bytes: %v", err)
	}

	candidate, err := parsed.WithEdits(map[int]string{2: "Um texto bem maior do que antes"})
	if err != nil {
		t.Fatalf("WithEdits: %v", err)
	}
	changed, err := ParseGlobalStrings(candidate)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if text, _ := changed.TextFor(2); text != "Um texto bem maior do que antes" {
		t.Fatalf("texto 2 após edição = %q", text)
	}
	if text, _ := changed.TextFor(1); text != "Hello" {
		t.Fatalf("texto 1 = %q", text)
	}
	if !bytes.Equal(changed.Tail, []byte("TAIL")) {
		t.Fatalf("cauda perdida: %q", changed.Tail)
	}
	if len(candidate) <= len(original) || !bytes.HasSuffix(candidate, []byte("TAIL")) {
		t.Fatalf("candidato inesperado (%d bytes)", len(candidate))
	}
}

func TestGlobalStringsRejectsUnsupportedCharacters(t *testing.T) {
	parsed, err := ParseGlobalStrings(makeGlobstrFixture(t, []GlobalString{{1, "OK"}}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsed.WithEdits(map[int]string{1: "日本語"}); err == nil {
		t.Fatal("esperado erro para caractere fora do Windows-1252")
	}
	if _, err := parsed.WithEdits(map[int]string{1: "NUL\x00aqui"}); err == nil {
		t.Fatal("esperado erro para NUL")
	}
	if _, err := parsed.WithEdits(map[int]string{999: "x"}); err == nil {
		t.Fatal("esperado erro para ID desconhecido")
	}
}

func TestMusicManifestRoundTripAndEdits(t *testing.T) {
	parsed, err := ParseMusicManifest([]byte(musicFixture))
	if err != nil {
		t.Fatalf("ParseMusicManifest: %v", err)
	}
	if len(parsed.Tracks) != 2 || parsed.Tracks[0].MID != 1 || parsed.Tracks[0].Name != "First Song" {
		t.Fatalf("faixas inesperadas: %+v", parsed.Tracks)
	}
	unchanged, err := parsed.Render(nil)
	if err != nil || string(unchanged) != musicFixture {
		t.Fatalf("Render(nil) mudou os bytes: %v", err)
	}

	candidate, err := parsed.Render(map[int]map[string]string{
		1: {"name": "A Much Longer Song Name", "artist": "New Artist"},
		2: {"album": "Changed Album"},
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	changed, err := ParseMusicManifest(candidate)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if changed.Tracks[0].Name != "A Much Longer Song Name" || changed.Tracks[0].Artist != "New Artist" {
		t.Fatalf("faixa 1 inesperada: %+v", changed.Tracks[0])
	}
	if changed.Tracks[1].Album != "Changed Album" {
		t.Fatalf("álbum 2 inesperado: %+v", changed.Tracks[1])
	}
	if changed.Tracks[0].Flags != "0" {
		t.Fatalf("flags 1 mudou: %+v", changed.Tracks[0])
	}
	if !bytes.Contains(candidate, []byte("\r\n")) {
		t.Fatal("quebras CRLF não preservadas")
	}

	if _, err := parsed.Render(map[int]map[string]string{1: {"flags": "9"}}); err == nil {
		t.Fatal("esperado erro para campo não editável")
	}
	if _, err := parsed.Render(map[int]map[string]string{999: {"name": "Nope"}}); err == nil {
		t.Fatal("esperado erro para música inexistente")
	}
}

func TestDittyManifestRoundTripAndEdits(t *testing.T) {
	parsed, err := ParseDittyManifest([]byte(dittyFixture))
	if err != nil {
		t.Fatalf("ParseDittyManifest: %v", err)
	}
	if len(parsed.Entries) != 2 || parsed.Entries[0].DID != 10 {
		t.Fatalf("entradas inesperadas: %+v", parsed.Entries)
	}
	unchanged, err := parsed.Render(nil)
	if err != nil || string(unchanged) != dittyFixture {
		t.Fatalf("Render(nil) mudou os bytes: %v", err)
	}

	candidate, err := parsed.Render(map[int]string{10: "A much longer walk-up text", 20: "Short"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	changed, err := ParseDittyManifest(candidate)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if changed.Lookup()[10] != "A much longer walk-up text" || changed.Lookup()[20] != "Short" {
		t.Fatalf("textos inesperados: %+v", changed.Lookup())
	}
	if _, err := parsed.Render(map[int]string{10: "line one\nline two"}); err == nil {
		t.Fatal("esperado erro para quebra de linha")
	}
}

func TestWriteTextAtomicCreatesVerifiedBackup(t *testing.T) {
	original := makeGlobstrFixture(t, []GlobalString{{7, "Original"}}, nil)
	parsed, err := ParseGlobalStrings(original)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := parsed.WithEdits(map[int]string{7: "Edited text that is longer"})
	if err != nil {
		t.Fatal(err)
	}
	oldHash := Sha256Hex(original)
	dir := t.TempDir()
	path := filepath.Join(dir, "globstr.bcs")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	backup, err := WriteTextAtomic(path, oldHash, candidate, func(data []byte) error {
		_, err := ParseGlobalStrings(data)
		return err
	})
	if err != nil {
		t.Fatalf("WriteTextAtomic: %v", err)
	}
	written, _ := os.ReadFile(path)
	if !bytes.Equal(written, candidate) {
		t.Fatal("arquivo gravado difere do candidato")
	}
	backupData, _ := os.ReadFile(backup)
	if !bytes.Equal(backupData, original) {
		t.Fatal("backup difere do original")
	}
	if filepath.Base(backup) == "globstr.bcs" || !bytes.Contains([]byte(filepath.Base(backup)), []byte(".bak_editor_")) {
		t.Fatalf("nome de backup inesperado: %s", backup)
	}
	loaded, err := LoadGlobalStrings(path)
	if err != nil || loaded.Strings[0] != "Edited text that is longer" {
		t.Fatalf("recarga: %v / %+v", err, loaded)
	}

	if _, err := WriteTextAtomic(path, oldHash, candidate, nil); err == nil {
		t.Fatal("esperado erro para hash desatualizado")
	}
	if _, err := WriteTextAtomic(path, Sha256Hex(candidate), []byte("not a globstr file"), func(data []byte) error {
		_, err := ParseGlobalStrings(data)
		return err
	}); err == nil {
		t.Fatal("esperado erro para candidato inválido")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(after, candidate) {
		t.Fatal("arquivo mudou após tentativas inválidas")
	}
}

func TestTextExportParseAndDiffs(t *testing.T) {
	globals, err := ParseGlobalStrings(makeGlobstrFixture(t, []GlobalString{
		{100, "Play Ball!"}, {101, "Home Run %1!"}, {102, "Tab\there"},
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	music, err := ParseMusicManifest([]byte("2\n{\nmid = 1\nname = Boom\nartist = The Bat\nalbum = Walkups\nflags = 0\n}\n" +
		"{\nmid = 2\nname = Thunder\nartist = The Arm\nalbum = Warmups\nflags = 0\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	ditty, err := ParseDittyManifest([]byte("2\n{\ndid = 7\ntext = Let's go!\n}\n{\ndid = 9\ntext = Charge!\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	content := BuildGameTextExport(globals, music, ditty, "")
	for _, want := range []string{"[globstr]", "[music]", "[ditty]", "100\tPlay Ball!"} {
		if !bytes.Contains([]byte(content), []byte(want)) {
			t.Fatalf("exportação sem %q:\n%s", want, content)
		}
	}
	parsed, err := ParseGameTextExport(content)
	if err != nil {
		t.Fatalf("ParseGameTextExport: %v", err)
	}
	if got := parsed[TextSectionGlobstr][100]; len(got) != 1 || got[0] != "Play Ball!" {
		t.Fatalf("globstr 100 = %v", got)
	}
	if got := parsed[TextSectionGlobstr][102]; len(got) != 1 || got[0] != "Tab\there" {
		t.Fatalf("globstr 102 = %v", got)
	}
	if got := parsed[TextSectionMusic][1]; len(got) != 3 || got[0] != "Boom" || got[2] != "Walkups" {
		t.Fatalf("music 1 = %v", got)
	}
	if got := parsed[TextSectionDitty][7]; len(got) != 1 || got[0] != "Let's go!" {
		t.Fatalf("ditty 7 = %v", got)
	}

	altered := content
	altered = replaceOnce(altered, "100\tPlay Ball!", "100\tPlay Ball Traduzido!")
	altered = replaceOnce(altered, "1\tBoom\tThe Bat", "1\tTrovão\tThe Bat")
	altered = replaceOnce(altered, "7\tLet's go!", "7\tVamos lá!")
	parsed, err = ParseGameTextExport(altered)
	if err != nil {
		t.Fatal(err)
	}
	gEdits, err := DiffGlobstr(globals, parsed[TextSectionGlobstr])
	if err != nil || len(gEdits) != 1 || gEdits[100] != "Play Ball Traduzido!" {
		t.Fatalf("diff globstr = %v, %v", gEdits, err)
	}
	mEdits, err := DiffMusic(music, parsed[TextSectionMusic])
	if err != nil || len(mEdits) != 1 || mEdits[1]["name"] != "Trovão" {
		t.Fatalf("diff music = %v, %v", mEdits, err)
	}
	dEdits, err := DiffDitty(ditty, parsed[TextSectionDitty])
	if err != nil || len(dEdits) != 1 || dEdits[7] != "Vamos lá!" {
		t.Fatalf("diff ditty = %v, %v", dEdits, err)
	}
}

func TestTextExportRejectsInvalidInput(t *testing.T) {
	cases := []string{
		"[invented]\n1\tx\n",
		"1\tx\n",
		"[globstr]\n1\ta\n1\tb\n",
		"[globstr]\n1 sem tab\n",
	}
	for _, content := range cases {
		if _, err := ParseGameTextExport(content); err == nil {
			t.Fatalf("esperado erro para %q", content)
		}
	}
	globals, _ := ParseGlobalStrings(makeGlobstrFixture(t, []GlobalString{{100, "Play Ball!"}}, nil))
	if _, err := DiffGlobstr(globals, map[int][]string{9999: {"x"}}); err == nil {
		t.Fatal("esperado erro para ID inexistente")
	}
	if _, err := DiffGlobstr(globals, map[int][]string{100: {"a", "b"}}); err == nil {
		t.Fatal("esperado erro para campos demais")
	}
	music, _ := ParseMusicManifest([]byte(musicFixture))
	if _, err := DiffMusic(music, map[int][]string{999: {"a", "b", "c"}}); err == nil {
		t.Fatal("esperado erro para música inexistente")
	}
	ditty, _ := ParseDittyManifest([]byte(dittyFixture))
	if _, err := DiffDitty(ditty, map[int][]string{999: {"x"}}); err == nil {
		t.Fatal("esperado erro para walk-up inexistente")
	}
}

func replaceOnce(text, old, new string) string {
	index := bytes.Index([]byte(text), []byte(old))
	if index < 0 {
		return text
	}
	return text[:index] + new + text[index+len(old):]
}
