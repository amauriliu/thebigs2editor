package codec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteAtomicPlayersBackupAndVerify(t *testing.T) {
	raw := readGoldenBytes(t, "players.bcd")
	dir := t.TempDir()
	path := filepath.Join(dir, "players.bcd")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	originalHash := Sha256Hex(raw)
	candidate, err := ApplyPlayerEdits(raw, PlayerEdits{0: {"first_name": "Teste", "power": 6}})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := WritePlayersAtomic(path, originalHash, candidate)
	if err != nil {
		t.Fatalf("WritePlayersAtomic: %v", err)
	}
	if !strings.Contains(filepath.Base(backup), "players.bcd.bak_editor_") {
		t.Fatalf("nome de backup inesperado: %s", backup)
	}
	backupData, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if Sha256Hex(backupData) != originalHash {
		t.Fatal("backup não é idêntico ao original")
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if Sha256Hex(written) != Sha256Hex(candidate) {
		t.Fatal("arquivo gravado difere do candidato")
	}
	players, err := ParseDatabase(written)
	if err != nil {
		t.Fatal(err)
	}
	if players[0].FirstName != "Teste" || players[0].Power != 6 {
		t.Fatalf("edição não persistiu: %+v", players[0])
	}
	// Hash esperado desatualizado: não pode gravar nem criar outro backup.
	if _, err := WritePlayersAtomic(path, originalHash, candidate); err == nil {
		t.Fatal("hash desatualizado deveria falhar")
	}
	// Tamanho diferente: recusado antes do backup.
	if _, err := WritePlayersAtomic(path, Sha256Hex(written), candidate[:len(candidate)-1]); err == nil {
		t.Fatal("mudança de tamanho deveria falhar")
	}
	// Candidato inválido: rejeitado pelo validador.
	bad := append([]byte(nil), candidate...)
	bad[PlayersTableOffset+7] = 200 // número > 99 no registro 0
	if _, err := WritePlayersAtomic(path, Sha256Hex(written), bad); err == nil {
		t.Fatal("candidato inválido deveria falhar")
	}
	// Nenhum backup extra foi criado pelas tentativas malsucedidas.
	matches, _ := filepath.Glob(filepath.Join(dir, "players.bcd.bak_editor_*"))
	if len(matches) != 1 {
		t.Fatalf("esperava 1 backup, encontrei %d: %v", len(matches), matches)
	}
	// Nenhum temporário sobrou.
	tmps, _ := filepath.Glob(filepath.Join(dir, ".players.bcd.*.tmp"))
	if len(tmps) != 0 {
		t.Fatalf("sobraram temporários: %v", tmps)
	}
}

func TestCatalogsEmbed(t *testing.T) {
	c := ParsedCatalogs()
	if len(c.BoostNames) == 0 || len(c.PitchNames) != 13 {
		t.Fatalf("catálogos embutidos inesperados: boosts=%d pitches=%d", len(c.BoostNames), len(c.PitchNames))
	}
	if v, ok := ValueFromLabel("Fastball  [1]"); !ok || v != 1 {
		t.Fatalf("ValueFromLabel = %d, %v", v, ok)
	}
	if _, ok := ValueFromLabel("sem numero"); ok {
		t.Fatal("rótulo sem número deveria falhar")
	}
	if opts := OptionsFor("face", 99); len(opts) == 0 {
		t.Fatal("OptionsFor vazio")
	}
	if opts := BoostOptions(0); len(opts) == 0 {
		t.Fatal("BoostOptions vazio")
	}
	if opts := PitchOptions(7); len(opts) != 13 {
		t.Fatalf("PitchOptions retornou %d opções", len(opts))
	}
	if m := ParsedCatalogs().Mirrored["turtleneck"]; m != "shin_guard" {
		t.Fatalf("espelhamento inesperado: %q", m)
	}
}
