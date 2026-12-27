package services

import (
	"archive/zip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thebigs2editor/internal/codec"
)

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func findOrigin(t *testing.T, items []OriginInfo, id string) OriginInfo {
	t.Helper()
	for _, it := range items {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("origem %q não encontrada", id)
	return OriginInfo{}
}

func TestOriginsIndividualOverridePrecedenceAndClear(t *testing.T) {
	t.Setenv("TB2_MONITORED_CONFIG", filepath.Join(t.TempDir(), "monitored.json"))
	t.Setenv("TB2_SETTINGS_CONFIG", filepath.Join(t.TempDir(), "settings.json"))
	dir, svc := setupTempGame(t)

	defaultPlayersPath := filepath.Join(dir, "database", "players.bcd")
	playersRaw, err := os.ReadFile(defaultPlayersPath)
	if err != nil {
		t.Fatal(err)
	}

	altModels := t.TempDir()
	altTeam := t.TempDir()
	writeTestFile(t, filepath.Join(altModels, "createplayer.tex"), []byte("alt-create"))
	writeTestFile(t, filepath.Join(altModels, "nike.tex"), []byte("alt-nike"))
	writeTestFile(t, filepath.Join(altTeam, "team.tex"), []byte("alt-team"))

	if err := svc.SetOriginDir("models_players", altModels); err != nil {
		t.Fatalf("SetOriginDir models_players: %v", err)
	}
	if err := svc.SetOriginDir("models_players_team", altTeam); err != nil {
		t.Fatalf("SetOriginDir models_players_team: %v", err)
	}

	// Precedência pelo caminho relativo mais específico.
	if got, want := svc.dataPath(dir, "models/players/team.tex"), filepath.Join(altTeam, "team.tex"); got != want {
		t.Fatalf("team.tex efetivo = %q, esperado %q", got, want)
	}
	if got, want := svc.dataPath(dir, "models/players/nike.tex"), filepath.Join(altModels, "nike.tex"); got != want {
		t.Fatalf("nike.tex efetivo = %q, esperado %q", got, want)
	}
	if got, want := svc.dataPath(dir, "models/players/createplayer.tex"), filepath.Join(altModels, "createplayer.tex"); got != want {
		t.Fatalf("createplayer.tex efetivo = %q, esperado %q", got, want)
	}

	items, err := svc.Origins()
	if err != nil {
		t.Fatalf("Origins: %v", err)
	}
	mp := findOrigin(t, items, "models_players")
	if !mp.Custom || mp.Inherited {
		t.Fatalf("models_players deveria ser personalizada direta: %+v", mp)
	}
	if mp.EffectivePath != altModels || !mp.Exists {
		t.Fatalf("models_players efetivo/inexistente inesperado: %+v", mp)
	}
	if mp.Files != 2 {
		t.Fatalf("models_players deveria ter 2 arquivos, tem %d", mp.Files)
	}
	team := findOrigin(t, items, "models_players_team")
	if !team.Custom || team.EffectivePath != filepath.Join(altTeam, "team.tex") || !team.Exists {
		t.Fatalf("models_players_team inesperada: %+v", team)
	}
	create := findOrigin(t, items, "models_players_create")
	if create.Custom || !create.Inherited {
		t.Fatalf("createplayer.tex deveria ser herdada da origem models/players: %+v", create)
	}
	if create.EffectivePath != filepath.Join(altModels, "createplayer.tex") {
		t.Fatalf("createplayer.tex efetivo inesperado: %+v", create)
	}
	db := findOrigin(t, items, "db_players")
	if db.Custom || db.Inherited {
		t.Fatalf("db_players não deveria ser personalizada: %+v", db)
	}
	if db.EffectivePath != defaultPlayersPath || !db.Exists || db.SHA256 != codec.Sha256Hex(playersRaw) {
		t.Fatalf("db_players padrão inesperada: %+v", db)
	}

	// Cache de origens deve ser invalidado ao salvar uma nova origem individual.
	altDB := t.TempDir()
	writeTestFile(t, filepath.Join(altDB, "players.bcd"), playersRaw)
	if err := svc.SetOriginDir("db_players", altDB); err != nil {
		t.Fatalf("SetOriginDir db_players: %v", err)
	}
	if got, want := svc.dataPath(dir, "database/players.bcd"), filepath.Join(altDB, "players.bcd"); got != want {
		t.Fatalf("players.bcd efetivo após override = %q, esperado %q", got, want)
	}
	items, err = svc.Origins()
	if err != nil {
		t.Fatal(err)
	}
	if db = findOrigin(t, items, "db_players"); !db.Custom {
		t.Fatalf("db_players deveria estar personalizada após novo SetOriginDir: %+v", db)
	}

	// ClearOriginDir volta apenas o item escolhido ao padrão.
	if err := svc.ClearOriginDir("db_players"); err != nil {
		t.Fatalf("ClearOriginDir: %v", err)
	}
	if got, want := svc.dataPath(dir, "database/players.bcd"), defaultPlayersPath; got != want {
		t.Fatalf("players.bcd efetivo após limpar = %q, esperado %q", got, want)
	}
	if got, want := svc.dataPath(dir, "models/players/nike.tex"), filepath.Join(altModels, "nike.tex"); got != want {
		t.Fatalf("models_players não deveria ter sido limpa: %q", got)
	}

	// ClearAllOriginDirs remove todos os overrides do dataDir atual.
	if err := svc.ClearAllOriginDirs(); err != nil {
		t.Fatalf("ClearAllOriginDirs: %v", err)
	}
	if got, want := svc.dataPath(dir, "models/players/nike.tex"), filepath.Join(dir, "models", "players", "nike.tex"); got != want {
		t.Fatalf("models_players efetivo após limpar todas = %q, esperado %q", got, want)
	}
	items, err = svc.Origins()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Custom {
			t.Fatalf("item ainda personalizado após ClearAllOriginDirs: %+v", it)
		}
	}
	// Arquivos do jogo nunca foram alterados.
	after, err := os.ReadFile(defaultPlayersPath)
	if err != nil || codec.Sha256Hex(after) != codec.Sha256Hex(playersRaw) {
		t.Fatalf("players.bcd do jogo foi alterado ao mexer em origens")
	}

	// Erros de validação.
	if err := svc.SetOriginDir("id_inexistente", altModels); err == nil {
		t.Fatal("item desconhecido deveria falhar")
	}
	if err := svc.SetOriginDir("models_players", filepath.Join(altModels, "nike.tex")); err == nil {
		t.Fatal("arquivo em vez de pasta deveria falhar")
	}
	if err := svc.SetOriginDir("models_players", filepath.Join(altModels, "nao_existe")); err == nil {
		t.Fatal("pasta inexistente deveria falhar")
	}
	if err := svc.ClearOriginDir("id_inexistente"); err == nil {
		t.Fatal("ClearOriginDir desconhecido deveria falhar")
	}
	if _, err := svc.OpenOriginFolder("id_inexistente"); err == nil {
		t.Fatal("OpenOriginFolder desconhecido deveria falhar")
	}
	if _, err := svc.PickOriginDir("id_inexistente"); err == nil {
		t.Fatal("PickOriginDir desconhecido deveria falhar")
	}
}

func TestBundleExportInspectValidateAndImport(t *testing.T) {
	requireGameClosedForTest(t)
	t.Setenv("TB2_MONITORED_CONFIG", filepath.Join(t.TempDir(), "monitored.json"))
	t.Setenv("TB2_SETTINGS_CONFIG", filepath.Join(t.TempDir(), "settings.json"))
	dir, svc := setupTempGame(t)

	outDir := t.TempDir()
	dest := filepath.Join(outDir, "pack.tb2pack")
	res, err := svc.ExportBundleTo(dest, []string{"database"})
	if err != nil {
		t.Fatalf("ExportBundleTo: %v", err)
	}
	if res.FileCount != len(goldenFiles) || res.Size <= 0 || len(res.Categories) != 1 || res.Categories[0].ID != "database" {
		t.Fatalf("resultado de exportação inesperado: %+v", res)
	}
	if len(res.Manifest.Files) != len(goldenFiles) {
		t.Fatalf("manifesto com %d arquivos, esperado %d", len(res.Manifest.Files), len(goldenFiles))
	}

	inspect, err := svc.InspectBundle(dest)
	if err != nil {
		t.Fatalf("InspectBundle: %v", err)
	}
	if inspect.Format != bundleFormat || inspect.Version != bundleVersion || inspect.FileCount != len(goldenFiles) {
		t.Fatalf("inspeção inesperada: %+v", inspect)
	}
	if len(inspect.Categories) != 1 || inspect.Categories[0].Files != len(goldenFiles) || inspect.TotalSize <= 0 {
		t.Fatalf("categorias da inspeção inesperadas: %+v", inspect.Categories)
	}

	vals, ok, err := svc.ValidateBundle(dest)
	if err != nil {
		t.Fatalf("ValidateBundle: %v", err)
	}
	if !ok || len(vals) != len(goldenFiles) {
		t.Fatalf("validação do pacote exportado falhou: ok=%v vals=%+v", ok, vals)
	}
	for _, v := range vals {
		if !v.OK || v.Error != "" {
			t.Fatalf("arquivo do pacote deveria validar: %+v", v)
		}
	}

	// Destino dentro de game/data é proibido, bem como categorias inválidas/vazias.
	if _, err := svc.ExportBundleTo(filepath.Join(dir, "database", "x.tb2pack"), []string{"database"}); err == nil {
		t.Fatal("exportar para dentro de game/data deveria falhar")
	}
	if _, err := svc.ExportBundleTo(filepath.Join(outDir, "vazio.tb2pack"), nil); err == nil {
		t.Fatal("exportar sem categorias deveria falhar")
	}
	if _, err := svc.ExportBundleTo(filepath.Join(outDir, "x.tb2pack"), []string{"desconhecida"}); err == nil {
		t.Fatal("categoria desconhecida deveria falhar")
	}
	if _, err := svc.InspectBundle(filepath.Join(outDir, "nao_existe.tb2pack")); err == nil {
		t.Fatal("inspecionar pacote inexistente deveria falhar")
	}

	// O pacote restaura o players.bcd alterado; arquivos idênticos não geram backup.
	playersPath := filepath.Join(dir, "database", "players.bcd")
	goldenRaw, err := os.ReadFile(playersPath)
	if err != nil {
		t.Fatal(err)
	}
	modified := append([]byte(nil), goldenRaw...)
	modified[len(modified)-1] ^= 0x5A
	writeTestFile(t, playersPath, modified)

	imported, err := svc.ImportBundle(dest, []string{"database"})
	if err != nil {
		t.Fatalf("ImportBundle: %v", err)
	}
	if len(imported.Imported) != len(goldenFiles) || imported.Bytes <= 0 {
		t.Fatalf("resultado de importação inesperado: %+v", imported)
	}
	if len(imported.Backups) != 1 {
		t.Fatalf("esperava 1 backup (só players.bcd mudou), veio %d: %+v", len(imported.Backups), imported.Backups)
	}
	restored, err := os.ReadFile(playersPath)
	if err != nil || codec.Sha256Hex(restored) != codec.Sha256Hex(goldenRaw) {
		t.Fatalf("players.bcd não foi restaurado pelo pacote")
	}
	backupRaw, err := os.ReadFile(imported.Backups[0])
	if err != nil || codec.Sha256Hex(backupRaw) != codec.Sha256Hex(modified) {
		t.Fatalf("backup do players.bcd não contém o conteúdo anterior: %v", err)
	}

	// Importar de novo o mesmo pacote não cria backups nem muda arquivos.
	again, err := svc.ImportBundle(dest, []string{"database"})
	if err != nil {
		t.Fatalf("segunda importação: %v", err)
	}
	if len(again.Backups) != 0 || len(again.Imported) != len(goldenFiles) {
		t.Fatalf("segunda importação deveria ser idempotente sem backups: %+v", again)
	}

	// Categoria desconhecida na importação falha antes de gravar.
	if _, err := svc.ImportBundle(dest, []string{"nope"}); err == nil {
		t.Fatal("importar categoria desconhecida deveria falhar")
	}
}

func TestBundleCategoriesOriginsAndSubsetImport(t *testing.T) {
	requireGameClosedForTest(t)
	t.Setenv("TB2_MONITORED_CONFIG", filepath.Join(t.TempDir(), "monitored.json"))
	t.Setenv("TB2_SETTINGS_CONFIG", filepath.Join(t.TempDir(), "settings.json"))
	dir, svc := setupTempGame(t)

	// Origens individuais: kits vêm de outra pasta.
	altKits := t.TempDir()
	writeTestFile(t, filepath.Join(altKits, "nike.tex"), []byte("kit-nike"))
	writeTestFile(t, filepath.Join(altKits, "sub", "adidas.tex"), []byte("kit-adidas"))
	writeTestFile(t, filepath.Join(altKits, "ignorar.bin"), []byte("nao entra"))
	if err := svc.SetOriginDir("models_players", altKits); err != nil {
		t.Fatalf("SetOriginDir: %v", err)
	}

	cats, err := svc.BundleCategories()
	if err != nil {
		t.Fatalf("BundleCategories: %v", err)
	}
	var kits *BundleCategory
	for i := range cats {
		if cats[i].ID == "kits" {
			kits = &cats[i]
		}
	}
	if kits == nil || kits.Files != 2 {
		t.Fatalf("categoria kits deveria contar 2 .tex da origem individual: %+v", cats)
	}

	dest := filepath.Join(t.TempDir(), "mix.tb2pack")
	res, err := svc.ExportBundleTo(dest, []string{"database", "kits"})
	if err != nil {
		t.Fatalf("ExportBundleTo mix: %v", err)
	}
	if res.FileCount != len(goldenFiles)+2 {
		t.Fatalf("pacote mix deveria ter %d arquivos, tem %d", len(goldenFiles)+2, res.FileCount)
	}
	inspect, err := svc.InspectBundle(dest)
	if err != nil {
		t.Fatalf("InspectBundle: %v", err)
	}
	seenKit := map[string]bool{}
	for _, f := range inspect.Files {
		if strings.HasPrefix(f.Path, "models/players/") {
			seenKit[f.Path] = true
		}
	}
	if !seenKit["models/players/nike.tex"] || !seenKit["models/players/sub/adidas.tex"] {
		t.Fatalf("arquivos de kits da origem individual ausentes no pacote: %+v", seenKit)
	}

	// Importa só kits: o banco de dados alterado no jogo deve permanecer intacto.
	playersPath := filepath.Join(dir, "database", "players.bcd")
	modified := []byte("banco alterado de proposito")
	writeTestFile(t, playersPath, modified)
	if err := svc.ClearAllOriginDirs(); err != nil {
		t.Fatalf("ClearAllOriginDirs: %v", err)
	}
	imported, err := svc.ImportBundle(dest, []string{"kits"})
	if err != nil {
		t.Fatalf("ImportBundle kits: %v", err)
	}
	if len(imported.Imported) != 2 || len(imported.Categories) != 1 || imported.Categories[0] != "kits" {
		t.Fatalf("importação parcial inesperada: %+v", imported)
	}
	still, err := os.ReadFile(playersPath)
	if err != nil || string(still) != string(modified) {
		t.Fatalf("players.bcd não poderia mudar ao importar só kits")
	}
	gotNike, err := os.ReadFile(filepath.Join(dir, "models", "players", "nike.tex"))
	if err != nil || string(gotNike) != "kit-nike" {
		t.Fatalf("kit nike.tex não foi importado corretamente: %q %v", string(gotNike), err)
	}
	gotSub, err := os.ReadFile(filepath.Join(dir, "models", "players", "sub", "adidas.tex"))
	if err != nil || string(gotSub) != "kit-adidas" {
		t.Fatalf("kit sub/adidas.tex não foi importado corretamente: %q %v", string(gotSub), err)
	}
}

func writeRawBundleFile(t *testing.T, dest string, manifest BundleManifest, files map[string][]byte) {
	t.Helper()
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create("files/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	w, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func makeBundleFileInfo(path, category string, data []byte) bundleFileInfo {
	return bundleFileInfo{Path: path, Category: category, Size: int64(len(data)), SHA256: codec.Sha256Hex(data)}
}

func TestBundleRejectsTamperedHashInvalidFormatAndTraversal(t *testing.T) {
	requireGameClosedForTest(t)
	t.Setenv("TB2_MONITORED_CONFIG", filepath.Join(t.TempDir(), "monitored.json"))
	t.Setenv("TB2_SETTINGS_CONFIG", filepath.Join(t.TempDir(), "settings.json"))
	dir, svc := setupTempGame(t)

	playersPath := filepath.Join(dir, "database", "players.bcd")
	original, err := os.ReadFile(playersPath)
	if err != nil {
		t.Fatal(err)
	}
	originalSHA := codec.Sha256Hex(original)
	outDir := t.TempDir()

	// 1) Manifesto com hash errado (conteúdo do ZIP não confere com o manifesto).
	dest := filepath.Join(outDir, "db.tb2pack")
	if _, err := svc.ExportBundleTo(dest, []string{"database"}); err != nil {
		t.Fatalf("export base: %v", err)
	}
	tampered := filepath.Join(outDir, "tampered.tb2pack")
	rewriteZipEntry(t, dest, tampered, "files/database/players.bcd", func(b []byte) []byte {
		out := append([]byte(nil), b...)
		out[len(out)-1] ^= 0xFF
		return out
	})
	vals, ok, err := svc.ValidateBundle(tampered)
	if err != nil {
		t.Fatalf("ValidateBundle tampered: %v", err)
	}
	if ok {
		t.Fatalf("pacote adulterado deveria ser inválido: %+v", vals)
	}
	foundHashErr := false
	for _, v := range vals {
		if !v.OK && strings.Contains(v.Error, "SHA-256") {
			foundHashErr = true
		}
	}
	if !foundHashErr {
		t.Fatalf("validação deveria apontar SHA-256 divergente: %+v", vals)
	}
	if _, err := svc.ImportBundle(tampered, []string{"database"}); err == nil {
		t.Fatal("importar pacote adulterado deveria falhar")
	}
	after, _ := os.ReadFile(playersPath)
	if codec.Sha256Hex(after) != originalSHA {
		t.Fatal("players.bcd foi alterado por pacote inválido")
	}

	// 2) Hash coerente, mas conteúdo .bcd com formato inválido.
	badData := []byte("isto nao e um players.bcd valido")
	badBundle := filepath.Join(outDir, "badformat.tb2pack")
	writeRawBundleFile(t, badBundle, BundleManifest{
		Format: bundleFormat, Version: bundleVersion, CreatedAt: "2026-01-01T00:00:00Z", Source: "teste",
		Files: []bundleFileInfo{makeBundleFileInfo("database/players.bcd", "database", badData)},
	}, map[string][]byte{"database/players.bcd": badData})
	vals, ok, err = svc.ValidateBundle(badBundle)
	if err != nil {
		t.Fatalf("ValidateBundle badformat: %v", err)
	}
	if ok || len(vals) != 1 || vals[0].OK || !strings.Contains(vals[0].Error, "formato inválido") {
		t.Fatalf("formato inválido deveria ser recusado: ok=%v vals=%+v", ok, vals)
	}
	if _, err := svc.ImportBundle(badBundle, []string{"database"}); err == nil {
		t.Fatal("importar pacote com formato inválido deveria falhar")
	}
	after, _ = os.ReadFile(playersPath)
	if codec.Sha256Hex(after) != originalSHA {
		t.Fatal("players.bcd foi alterado por pacote com formato inválido")
	}

	// 3) Path traversal no manifesto é recusado na inspeção.
	traversal := filepath.Join(outDir, "traversal.tb2pack")
	evil := []byte("evil")
	writeRawBundleFile(t, traversal, BundleManifest{
		Format: bundleFormat, Version: bundleVersion, CreatedAt: "2026-01-01T00:00:00Z", Source: "teste",
		Files: []bundleFileInfo{makeBundleFileInfo("../evil.txt", "kits", evil)},
	}, map[string][]byte{"../evil.txt": evil})
	if _, err := svc.InspectBundle(traversal); err == nil {
		t.Fatal("caminho ../evil.txt deveria ser recusado")
	}
	if _, err := svc.ImportBundle(traversal, []string{"kits"}); err == nil {
		t.Fatal("importar pacote com path traversal deveria falhar")
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "evil.txt")); err == nil {
		t.Fatal("path traversal criou arquivo fora de game/data")
	}

	// 4) Manifesto com categoria desconhecida e entrada ausente.
	unknownCat := filepath.Join(outDir, "unknowncat.tb2pack")
	writeRawBundleFile(t, unknownCat, BundleManifest{
		Format: bundleFormat, Version: bundleVersion, CreatedAt: "2026-01-01T00:00:00Z", Source: "teste",
		Files: []bundleFileInfo{makeBundleFileInfo("models/players/x.tex", "categoria_x", evil)},
	}, map[string][]byte{"models/players/x.tex": evil})
	if _, err := svc.InspectBundle(unknownCat); err == nil {
		t.Fatal("categoria desconhecida no manifesto deveria falhar")
	}
	missingEntry := filepath.Join(outDir, "missingentry.tb2pack")
	writeRawBundleFile(t, missingEntry, BundleManifest{
		Format: bundleFormat, Version: bundleVersion, CreatedAt: "2026-01-01T00:00:00Z", Source: "teste",
		Files: []bundleFileInfo{makeBundleFileInfo("models/players/sumiu.tex", "kits", evil)},
	}, nil)
	if _, err := svc.InspectBundle(missingEntry); err == nil {
		t.Fatal("entrada ausente no ZIP deveria falhar")
	}

	// 5) Manifesto com formato/versão errados.
	badFormat := filepath.Join(outDir, "badformatmanifest.tb2pack")
	writeRawBundleFile(t, badFormat, BundleManifest{
		Format: "outro-formato", Version: bundleVersion,
		Files: []bundleFileInfo{makeBundleFileInfo("models/players/x.tex", "kits", evil)},
	}, map[string][]byte{"models/players/x.tex": evil})
	if _, err := svc.InspectBundle(badFormat); err == nil {
		t.Fatal("formato de pacote desconhecido deveria falhar")
	}
}

func rewriteZipEntry(t *testing.T, src, dst, name string, mutate func([]byte) []byte) {
	t.Helper()
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, entry := range zr.File {
		fh := entry.FileHeader
		w, err := zw.CreateHeader(&fh)
		if err != nil {
			t.Fatal(err)
		}
		rc, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if entry.Name == name {
			raw = mutate(raw)
		}
		if _, err := w.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsDefaultsPersistAndValidation(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "settings.json")
	t.Setenv("TB2_SETTINGS_CONFIG", cfg)
	t.Setenv("TB2_MONITORED_CONFIG", filepath.Join(t.TempDir(), "monitored.json"))
	svc := NewEditorService()

	got, err := svc.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings sem arquivo: %v", err)
	}
	if got.StartPage != "home" || got.Language != "pt-BR" || !got.ConfirmDiscard || !got.ConfirmImport || got.ShowFullHash {
		t.Fatalf("padrões inesperados: %+v", got)
	}

	want := Settings{StartPage: "tools", Language: "ja", ConfirmDiscard: false, ConfirmImport: false, ShowFullHash: true}
	saved, err := svc.SaveSettings(want)
	if err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if saved != want {
		t.Fatalf("SaveSettings retornou %+v, esperado %+v", saved, want)
	}
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatalf("settings.json não foi criado: %v", err)
	}
	for _, needle := range []string{`"startPage": "tools"`, `"language": "ja"`, `"confirmDiscard": false`, `"confirmImport": false`, `"showFullHash": true`} {
		if !strings.Contains(string(raw), needle) {
			t.Fatalf("settings.json sem %q:\n%s", needle, raw)
		}
	}
	// Outra instância lê o que foi persistido.
	got, err = NewEditorService().GetSettings()
	if err != nil || got != want {
		t.Fatalf("GetSettings após salvar = %+v err=%v", got, err)
	}

	// Página inicial desconhecida cai para "home"; idioma desconhecido cai para pt-BR.
	invalid := Settings{StartPage: "pagina_inexistente", Language: "klingon", ConfirmDiscard: true, ConfirmImport: true, ShowFullHash: false}
	saved, err = svc.SaveSettings(invalid)
	if err != nil {
		t.Fatalf("SaveSettings inválido: %v", err)
	}
	if saved.StartPage != "home" || saved.Language != "pt-BR" {
		t.Fatalf("StartPage/Language inválidos deveriam virar home/pt-BR: %+v", saved)
	}
	got, err = svc.GetSettings()
	if err != nil || got.StartPage != "home" || got.Language != "pt-BR" {
		t.Fatalf("GetSettings após página/idioma inválidos = %+v err=%v", got, err)
	}

	// Aliases de idioma (ex.: pt_BR do editor Python, EN, es-ES) são normalizados.
	for in, expected := range map[string]string{"pt_BR": "pt-BR", "PT-br": "pt-BR", "EN": "en", "es-ES": "es", "ja-JP": "ja", "": "pt-BR"} {
		if out := normalizeLanguage(in); out != expected {
			t.Fatalf("normalizeLanguage(%q) = %q, esperado %q", in, out, expected)
		}
	}
	// settings.json antigo sem "language" continua válido e assume pt-BR.
	if err := os.WriteFile(cfg, []byte("{\n  \"startPage\": \"teams\",\n  \"confirmDiscard\": true\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = svc.GetSettings()
	if err != nil || got.StartPage != "teams" || got.Language != "pt-BR" {
		t.Fatalf("settings.json antigo deveria assumir pt-BR: %+v err=%v", got, err)
	}

	// Arquivo corrompido devolve padrões + erro; salvar repara.
	if err := os.WriteFile(cfg, []byte("{corrompido"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = svc.GetSettings()
	if err == nil {
		t.Fatal("GetSettings em JSON corrompido deveria retornar erro")
	}
	if got != (Settings{StartPage: "home", Language: "pt-BR", ConfirmDiscard: true, ConfirmImport: true, ShowFullHash: false}) {
		t.Fatalf("padrões após JSON corrompido inesperados: %+v", got)
	}
	if _, err := svc.SaveSettings(want); err != nil {
		t.Fatalf("SaveSettings deveria reparar arquivo corrompido: %v", err)
	}
	got, err = svc.GetSettings()
	if err != nil || got != want {
		t.Fatalf("GetSettings após reparo = %+v err=%v", got, err)
	}

	// Arquivo vazio devolve padrões sem erro.
	if err := os.WriteFile(cfg, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = svc.GetSettings()
	if err != nil || got.StartPage != "home" || got.Language != "pt-BR" || !got.ConfirmDiscard {
		t.Fatalf("arquivo vazio deveria devolver padrões sem erro: %+v err=%v", got, err)
	}
}

func TestValidateDataAndTools(t *testing.T) {
	t.Setenv("TB2_MONITORED_CONFIG", filepath.Join(t.TempDir(), "monitored.json"))
	t.Setenv("TB2_SETTINGS_CONFIG", filepath.Join(t.TempDir(), "settings.json"))
	dir, svc := setupTempGame(t)

	items, err := svc.ValidateData()
	if err != nil {
		t.Fatalf("ValidateData: %v", err)
	}
	byName := map[string]ValidationItem{}
	for _, it := range items {
		byName[it.Name] = it
	}
	for _, name := range []string{"Jogadores", "Times", "Uniformes", "Elencos e escalações", "Estádios", "Registros de jogadores"} {
		it, ok := byName[name]
		if !ok {
			t.Fatalf("ValidateData sem o item %q", name)
		}
		if it.Status != "ok" {
			t.Fatalf("item %q deveria estar ok: %+v", name, it)
		}
	}
	if !strings.Contains(byName["Registros de jogadores"].Detail, "705 jogadores legíveis") {
		t.Fatalf("detalhe de jogadores inesperado: %q", byName["Registros de jogadores"].Detail)
	}
	if strings.TrimSpace(byName["Jogadores"].Detail) == "" || !strings.Contains(byName["Jogadores"].Detail, "SHA-256") {
		t.Fatalf("detalhe de Jogadores deveria trazer SHA-256: %q", byName["Jogadores"].Detail)
	}
	// Sem textos/pastas no temp, itens ausentes viram erro/aviso (não panic).
	if it := byName["Textos do jogo"]; it.Status != "error" {
		t.Fatalf("globstr.bcs ausente deveria ser erro: %+v", it)
	}
	if it := byName["Heads 3D"]; it.Status != "warn" {
		t.Fatalf("pasta heads ausente deveria ser aviso: %+v", it)
	}
	if _, ok := byName["Origens individuais"]; ok {
		t.Fatal("sem origens individuais, o item não deveria aparecer")
	}

	// Origem individual: validação lê o arquivo efetivo e lista a origem ativa.
	altPlayers := t.TempDir()
	playersRaw, err := os.ReadFile(filepath.Join(dir, "database", "players.bcd"))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(altPlayers, "players.bcd"), playersRaw)
	if err := svc.SetOriginDir("db_players", altPlayers); err != nil {
		t.Fatalf("SetOriginDir db_players: %v", err)
	}
	items, err = svc.ValidateData()
	if err != nil {
		t.Fatalf("ValidateData com origem: %v", err)
	}
	byName = map[string]ValidationItem{}
	for _, it := range items {
		byName[it.Name] = it
	}
	orig, ok := byName["Origens individuais"]
	if !ok || orig.Status != "ok" || !strings.Contains(orig.Detail, "1 origem") {
		t.Fatalf("item de origens individuais inesperado: %+v", orig)
	}
	if byName["Jogadores"].Path != filepath.Join(altPlayers, "players.bcd") || byName["Jogadores"].Status != "ok" {
		t.Fatalf("validação deveria ler o players.bcd da origem individual: %+v", byName["Jogadores"])
	}

	// Origem individual apontando para pasta sem players.bcd -> erro de validação.
	empty := t.TempDir()
	if err := svc.SetOriginDir("db_players", empty); err != nil {
		t.Fatalf("SetOriginDir vazio: %v", err)
	}
	items, err = svc.ValidateData()
	if err != nil {
		t.Fatalf("ValidateData origem vazia: %v", err)
	}
	for _, it := range items {
		byName[it.Name] = it
	}
	if byName["Jogadores"].Status != "error" {
		t.Fatalf("players.bcd ausente na origem individual deveria ser erro: %+v", byName["Jogadores"])
	}
	if byName["Elencos e escalações"].Status != "error" {
		t.Fatalf("elenco sem players.bcd deveria ser erro: %+v", byName["Elencos e escalações"])
	}

	// openFolder/openOriginFolder: erros seguros sem abrir o Explorer.
	if err := openFolder(""); err == nil {
		t.Fatal("openFolder vazio deveria falhar")
	}
	if err := openFolder(filepath.Join(t.TempDir(), "nao_existe")); err == nil {
		t.Fatal("openFolder inexistente deveria falhar")
	}
	regular := filepath.Join(t.TempDir(), "arquivo.txt")
	writeTestFile(t, regular, []byte("x"))
	if err := openFolder(regular); err == nil {
		t.Fatal("openFolder em arquivo deveria falhar")
	}
	if _, err := svc.OpenOriginFolder("id_inexistente"); err == nil {
		t.Fatal("OpenOriginFolder desconhecido deveria falhar")
	}
}
