package services

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"thebigs2editor/internal/codec"
)

const kitCleA = "models/players/cle_a.tex"
const kitCleH = "models/players/cle_h.tex"

func setupKitGame(t *testing.T) (string, *EditorService) {
	t.Helper()
	dir, svc := setupTempGame(t)
	players := filepath.Join(dir, "models", "players")
	if err := os.MkdirAll(players, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cle_a.tex", "cle_h.tex"} {
		raw, err := os.ReadFile(goldenPath("data", "models", "players", name))
		skipIfGoldenMissing(t, err)
		if err := os.WriteFile(filepath.Join(players, name), raw, 0o644); err != nil {
			t.Fatalf("copiar %s: %v", name, err)
		}
	}
	return dir, svc
}

func findKitUniform(t *testing.T, cat KitCatalog, abbr, rel string) KitUniformOption {
	t.Helper()
	for _, team := range cat.Teams {
		if team.Abbr != abbr {
			continue
		}
		for _, u := range team.Uniforms {
			if u.Rel == rel {
				return u
			}
		}
	}
	t.Fatalf("uniforme %s do time %s não encontrado no catálogo", rel, abbr)
	return KitUniformOption{}
}

func pngDimensions(t *testing.T, data []byte) (int, int) {
	t.Helper()
	if len(data) < 24 || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("prévia não é um PNG válido")
	}
	w := int(binary.BigEndian.Uint32(data[16:20]))
	h := int(binary.BigEndian.Uint32(data[20:24]))
	return w, h
}

func writeTestPNG(t *testing.T, rgba []byte, w, h int) string {
	t.Helper()
	data, err := encodePNG(rgba, w, h)
	if err != nil {
		t.Fatalf("encodePNG: %v", err)
	}
	path := filepath.Join(t.TempDir(), "kit.png")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("gravar PNG: %v", err)
	}
	return path
}

func TestKitCatalogAndArchive(t *testing.T) {
	_, svc := setupKitGame(t)
	cat, err := svc.KitCatalog()
	if err != nil {
		t.Fatalf("KitCatalog: %v", err)
	}
	if len(cat.Teams) != 45 {
		t.Fatalf("times = %d, esperado 45", len(cat.Teams))
	}
	if cat.DefaultTeam != 0 {
		t.Fatalf("defaultTeam = %d, esperado 0", cat.DefaultTeam)
	}
	if len(cat.Notes) != 16 {
		t.Fatalf("notas = %d, esperado 16", len(cat.Notes))
	}
	if len(cat.BrandLayers) != 9 {
		t.Fatalf("camadas de marca = %d, esperado 9", len(cat.BrandLayers))
	}
	for _, team := range cat.Teams {
		if len(team.Uniforms) > 4 {
			t.Fatalf("time %s com %d uniformes", team.Label, len(team.Uniforms))
		}
		seen := map[string]bool{}
		for _, u := range team.Uniforms {
			if seen[u.Ref] {
				t.Fatalf("time %s repetiu ref %s", team.Abbr, u.Ref)
			}
			seen[u.Ref] = true
			if !strings.HasPrefix(u.Rel, "models/players/") || !strings.HasSuffix(u.Rel, ".tex") {
				t.Fatalf("rel inválido: %s", u.Rel)
			}
			if u.Label == "" {
				t.Fatalf("rótulo vazio para %s", u.Rel)
			}
		}
	}
	u := findKitUniform(t, cat, "CLE", kitCleA)
	if !u.Exists {
		t.Fatalf("cle_a.tex deveria existir na cópia de teste")
	}
	if u.Label != "Away — cle_a" && u.Label != "Home — cle_a" && !strings.Contains(u.Label, "cle_a") {
		t.Fatalf("rótulo inesperado: %q", u.Label)
	}
	if len(cat.Pending) != 0 {
		t.Fatalf("pendências iniciais: %d", len(cat.Pending))
	}

	info, err := svc.KitArchive(kitCleA)
	if err != nil {
		t.Fatalf("KitArchive: %v", err)
	}
	if !info.Exists || info.Error != "" {
		t.Fatalf("KitArchive falhou: %+v", info)
	}
	if info.EntryCount != 16 || len(info.Entries) != 16 {
		t.Fatalf("camadas = %d, esperado 16", info.EntryCount)
	}
	byName := map[string]KitLayerInfo{}
	for _, layer := range info.Entries {
		byName[layer.Name] = layer
		if !layer.Safe {
			t.Fatalf("camada %s deveria ser segura: %s", layer.Name, layer.Reason)
		}
		if layer.Width <= 0 || layer.Height <= 0 {
			t.Fatalf("camada %s sem dimensões: %+v", layer.Name, layer)
		}
		if layer.Note == "" {
			t.Fatalf("camada %s sem nota", layer.Name)
		}
	}
	if _, ok := byName["generic_shirt_cm.bct"]; !ok {
		t.Fatalf("camada generic_shirt_cm.bct ausente")
	}

	missing, err := svc.KitArchive("models/players/nao_existe.tex")
	if err != nil {
		t.Fatalf("KitArchive ausente: %v", err)
	}
	if missing.Exists || missing.Error == "" {
		t.Fatalf("esperava aviso de arquivo ausente: %+v", missing)
	}
	for _, bad := range []string{
		"models/players/../cle_a.tex",
		"models/players/cle_a.tex.bak_editor_20260101",
		"models/players/cle_a.tex/extra",
		"models/players/",
		"frontend/cle_a.tex",
	} {
		if _, err := svc.KitArchive(bad); err == nil {
			t.Fatalf("rel inválido aceito: %q", bad)
		}
	}
}

func TestKitPreviewHTTP(t *testing.T) {
	_, svc := setupKitGame(t)
	handler := WrapAssetsHandler(svc, nil)
	q := url.Values{}
	q.Set("rel", kitCleA)
	q.Set("entry", "generic_shirt_cm.bct")
	q.Set("w", "96")
	req := httptest.NewRequest(http.MethodGet, "/api/kits/preview?"+q.Encode(), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, corpo=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content-type = %q", ct)
	}
	pngData := rec.Body.Bytes()
	w, h := pngDimensions(t, pngData)
	if w != 96 || h != 96 {
		t.Fatalf("prévia %dx%d, esperado 96x96", w, h)
	}

	// Sem largura: tamanho original.
	full, err := svc.KitPreview(kitCleA, "generic_shirt_cm.bct", 0)
	if err != nil {
		t.Fatalf("KitPreview: %v", err)
	}
	fw, fh := pngDimensions(t, full)
	arch, err := svc.cachedArchive(mustResolve(t, svc), kitCleA)
	if err != nil {
		t.Fatal(err)
	}
	tw, th, _, err := arch.TextureInfo("generic_shirt_cm.bct")
	if err != nil {
		t.Fatal(err)
	}
	if fw != tw || fh != th {
		t.Fatalf("prévia original %dx%d, esperado %dx%d", fw, fh, tw, th)
	}

	for _, target := range []string{
		"/api/kits/preview?rel=" + url.QueryEscape(kitCleA),
		"/api/kits/preview?entry=generic_shirt_cm.bct",
		"/api/kits/preview?rel=" + url.QueryEscape(kitCleA) + "&entry=generic_shirt_cm.bct&w=abc",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, esperado 400", target, rec.Code)
		}
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/kits/preview?rel="+url.QueryEscape(kitCleA)+"&entry=nao_existe.bct", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("entrada inexistente: status = %d, esperado 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/kits/preview", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: status = %d, esperado 405", rec.Code)
	}
}

func mustResolve(t *testing.T, svc *EditorService) string {
	t.Helper()
	dir, err := svc.resolve()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	return dir
}

func TestKitImportReliefRepairFlow(t *testing.T) {
	dir, svc := setupKitGame(t)
	rel := kitCleA
	path := filepath.Join(dir, filepath.FromSlash(rel))
	origRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	origHash := codec.Sha256Hex(origRaw)

	arch, err := svc.cachedArchive(dir, rel)
	if err != nil {
		t.Fatal(err)
	}
	oldCm, wCm, hCm, err := arch.DecodeTexture("generic_shirt_cm.bct")
	if err != nil {
		t.Fatal(err)
	}
	oldSm, wSm, hSm, err := arch.DecodeTexture("generic_shirt_sm.bct")
	if err != nil {
		t.Fatal(err)
	}
	oldSkinny, _, _, err := arch.DecodeTexture("skinny_shirt_nm.bct")
	if err != nil {
		t.Fatal(err)
	}
	oldStocky, _, _, err := arch.DecodeTexture("stocky_shirt_nm.bct")
	if err != nil {
		t.Fatal(err)
	}
	smPreviewBefore, err := svc.KitPreview(rel, "generic_shirt_sm.bct", 0)
	if err != nil {
		t.Fatal(err)
	}
	cmPreviewBefore, err := svc.KitPreview(rel, "generic_shirt_cm.bct", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Novo cm: inverte o bit alto de R/G/B numa área grande (garante diff alto).
	newCm := append([]byte(nil), oldCm...)
	x0, y0 := wCm/3, hCm/3
	side := wCm / 6
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			px := ((y0+y)*wCm + (x0 + x)) * 4
			newCm[px] ^= 0x80
			newCm[px+1] ^= 0x80
			newCm[px+2] ^= 0x80
		}
	}
	pngPath := writeTestPNG(t, newCm, wCm, hCm)

	// Sem redimensionar um PNG do mesmo tamanho.
	res, err := svc.ImportKitPNG(rel, "generic_shirt_cm.bct", pngPath, false)
	if err != nil {
		t.Fatalf("ImportKitPNG: %v", err)
	}
	if res.Resized {
		t.Fatalf("não deveria ter redimensionado")
	}
	wantCleaned := []string{"generic_shirt_sm.bct", "skinny_shirt_nm.bct", "stocky_shirt_nm.bct"}
	if len(res.Cleaned) != 3 {
		t.Fatalf("relevo limpo em %v, esperado %v", res.Cleaned, wantCleaned)
	}
	if len(res.Staged) != 4 {
		t.Fatalf("staged = %v, esperado 4 camadas", res.Staged)
	}
	if res.Width != wCm || res.Height != hCm {
		t.Fatalf("dimensões = %dx%d", res.Width, res.Height)
	}

	info, err := svc.KitArchive(rel)
	if err != nil {
		t.Fatal(err)
	}
	if info.PendingCount != 4 || info.RepairCount != 0 {
		t.Fatalf("pendências: %d trocas, %d reparos", info.PendingCount, info.RepairCount)
	}
	layerByName := map[string]KitLayerInfo{}
	for _, layer := range info.Entries {
		layerByName[layer.Name] = layer
	}
	for _, name := range append([]string{"generic_shirt_cm.bct"}, wantCleaned...) {
		if !layerByName[name].Pending {
			t.Fatalf("%s deveria estar pendente", name)
		}
	}
	if layerByName["generic_cap_cm.bct"].Pending {
		t.Fatalf("generic_cap_cm.bct não deveria estar pendente")
	}

	// O relevo pendente deve ser exatamente CleanSpecularRelief aplicado ao cm antigo.
	wantSm, pctSm, err := codec.CleanSpecularRelief(oldCm, newCm, wCm, hCm, oldSm, wSm, hSm)
	if err != nil {
		t.Fatalf("CleanSpecularRelief: %v", err)
	}
	if pctSm <= 0 {
		t.Fatalf("pct de limpeza do sm = %v", pctSm)
	}
	pendingSm, ok := svc.kitPendingFor(rel, "generic_shirt_sm.bct")
	if !ok {
		t.Fatalf("sm pendente ausente")
	}
	if !bytes.Equal(pendingSm.RGBA, wantSm) {
		t.Fatalf("RGBA do sm pendente difere de CleanSpecularRelief")
	}
	pendingCm, ok := svc.kitPendingFor(rel, "generic_shirt_cm.bct")
	if !ok || !bytes.Equal(pendingCm.RGBA, newCm) {
		t.Fatalf("RGBA do cm pendente difere do PNG importado")
	}
	smPreviewAfter, err := svc.KitPreview(rel, "generic_shirt_sm.bct", 0)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(smPreviewBefore, smPreviewAfter) {
		t.Fatalf("prévia do sm não mudou após a limpeza de relevo")
	}
	cmPreviewAfter, err := svc.KitPreview(rel, "generic_shirt_cm.bct", 0)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(cmPreviewBefore, cmPreviewAfter) {
		t.Fatalf("prévia do cm pendente ainda é a antiga")
	}

	// KitCleanRelief recalcula a limpeza a partir do cm pendente.
	clean, err := svc.KitCleanRelief(rel)
	if err != nil {
		t.Fatalf("KitCleanRelief: %v", err)
	}
	if len(clean.Cleaned) != 3 {
		t.Fatalf("KitCleanRelief = %v", clean.Cleaned)
	}

	// Descarte de uma camada e reimportação para restaurar.
	removed, err := svc.DiscardKitPending(rel, "generic_shirt_sm.bct")
	if err != nil || !removed {
		t.Fatalf("DiscardKitPending: removed=%v err=%v", removed, err)
	}
	info, _ = svc.KitArchive(rel)
	if info.PendingCount != 3 {
		t.Fatalf("pendências após descartar sm = %d, esperado 3", info.PendingCount)
	}
	if _, err := svc.ImportKitPNG(rel, "generic_shirt_cm.bct", pngPath, false); err != nil {
		t.Fatalf("reimportar: %v", err)
	}

	// Hash divergente: não grava nada.
	info, _ = svc.KitArchive(rel)
	if _, err := svc.SaveKits(KitSaveRequest{Archives: []KitArchiveSave{{Rel: rel, SHA256: strings.Repeat("0", 64)}}}); err == nil || !strings.Contains(err.Error(), "mudou desde que foi aberto") {
		t.Fatalf("hash divergente: err=%v", err)
	}
	if raw, _ := os.ReadFile(path); codec.Sha256Hex(raw) != origHash {
		t.Fatalf("arquivo mudou após save recusado")
	}

	// Salvar de verdade.
	deleteNames := append([]string{"generic_shirt_cm.bct"}, wantCleaned...)
	sort.Strings(deleteNames)
	pendingAll := map[string][]byte{}
	for _, name := range deleteNames {
		p, ok := svc.kitPendingFor(rel, name)
		if !ok {
			t.Fatalf("pendência ausente para %s antes do save", name)
		}
		pendingAll[name] = p.RGBA
	}
	expectedReplacements := make([]codec.TextureReplacement, 0, len(deleteNames))
	for _, name := range deleteNames {
		expectedReplacements = append(expectedReplacements, codec.TextureReplacement{Name: name, RGBA: pendingAll[name]})
	}
	expectedData, _, err := arch.BuildWithReplacementsAndMips(expectedReplacements)
	if err != nil {
		t.Fatalf("BuildWithReplacementsAndMips esperado: %v", err)
	}
	sv, err := svc.SaveKits(KitSaveRequest{Archives: []KitArchiveSave{{Rel: rel, SHA256: info.SHA256}}})
	if err != nil {
		t.Fatalf("SaveKits: %v", err)
	}
	if sv.Count != 4 || len(sv.Archives) != 1 {
		t.Fatalf("resultado do save: %+v", sv)
	}
	saved := sv.Archives[0]
	if len(saved.Saved) != 4 || len(saved.Repaired) != 0 {
		t.Fatalf("saved=%v repaired=%v", saved.Saved, saved.Repaired)
	}
	if len(saved.Report) == 0 {
		t.Fatalf("relatório de mips vazio")
	}
	if saved.SHA256 == origHash {
		t.Fatalf("arquivo salvo não mudou")
	}
	if !strings.Contains(filepath.Base(saved.Backup), ".bak_editor_") {
		t.Fatalf("backup inesperado: %s", saved.Backup)
	}
	backupRaw, err := os.ReadFile(saved.Backup)
	if err != nil {
		t.Fatalf("ler backup: %v", err)
	}
	if codec.Sha256Hex(backupRaw) != origHash {
		t.Fatalf("backup não preserva o conteúdo original")
	}
	newRaw, _ := os.ReadFile(path)
	if len(newRaw) != saved.Size || codec.Sha256Hex(newRaw) != saved.SHA256 {
		t.Fatalf("arquivo salvo diverge do resultado")
	}
	if !bytes.Equal(newRaw, expectedData) || saved.SHA256 != codec.Sha256Hex(expectedData) {
		t.Fatalf("arquivo salvo difere de BuildWithReplacementsAndMips direto")
	}

	// Pendências limpas e cache atualizado.
	info, _ = svc.KitArchive(rel)
	if info.PendingCount != 0 || info.RepairCount != 0 || info.SHA256 != saved.SHA256 {
		t.Fatalf("pós-save: %+v", info)
	}
	cat, _ := svc.KitCatalog()
	if len(cat.Pending) != 0 {
		t.Fatalf("catálogo ainda mostra pendências: %+v", cat.Pending)
	}

	// Conteúdo salvo: camadas codificadas (BC3/BC5 é lossy), então conferimos
	// que decodificam perto do RGBA pendente e que mudaram; mips presentes.
	savedArch, err := codec.LoadBackground(path)
	if err != nil {
		t.Fatalf("LoadBackground salvo: %v", err)
	}
	gotCm, _, _, err := savedArch.DecodeTexture("generic_shirt_cm.bct")
	if err != nil {
		t.Fatalf("decodificar cm salvo: %v", err)
	}
	if bytes.Equal(gotCm, oldCm) {
		t.Fatalf("cm salvo ainda é o antigo")
	}
	if diff, err := codec.MeanDiff(pendingAll["generic_shirt_cm.bct"], gotCm); err != nil || diff > 20 {
		t.Fatalf("cm salvo difere demais do pendente (diff=%v err=%v)", diff, err)
	}
	gotSm, _, _, err := savedArch.DecodeTexture("generic_shirt_sm.bct")
	if err != nil {
		t.Fatalf("decodificar sm salvo: %v", err)
	}
	if bytes.Equal(gotSm, oldSm) {
		t.Fatalf("sm salvo ainda é o antigo")
	}
	if diff, err := codec.MeanDiff(pendingAll["generic_shirt_sm.bct"], gotSm); err != nil || diff > 20 {
		t.Fatalf("sm salvo difere demais do relevo limpo (diff=%v err=%v)", diff, err)
	}
	if !bytes.Equal(pendingAll["generic_shirt_sm.bct"], wantSm) {
		t.Fatalf("sm pendente difere de wantSm")
	}
	for _, name := range wantCleaned[1:] {
		got, _, _, err := savedArch.DecodeTexture(name)
		if err != nil {
			t.Fatalf("decodificar %s: %v", name, err)
		}
		old := oldSkinny
		if name == "stocky_shirt_nm.bct" {
			old = oldStocky
		}
		if bytes.Equal(got, old) {
			t.Fatalf("%s não mudou após a limpeza de relevo", name)
		}
		if diff, err := codec.MeanDiff(pendingAll[name], got); err != nil || diff > 20 {
			t.Fatalf("%s salvo difere demais do pendente (diff=%v err=%v)", name, diff, err)
		}
	}
	mm, err := savedArch.FindMipLevels("generic_shirt_cm.bct", &codec.MipReference{RGBA: gotCm, Width: wCm, Height: hCm}, 0, 8)
	if err != nil {
		t.Fatalf("FindMipLevels cm: %v", err)
	}
	if len(mm.Levels) == 0 {
		t.Fatalf("mips do cm não foram regenerados")
	}

	// Reparo de arte à distância usando o backup criado acima.
	rep, err := svc.KitScheduleMipRepair(rel)
	if err != nil {
		t.Fatalf("KitScheduleMipRepair: %v", err)
	}
	if rep.Count != 9 || len(rep.Names) != 9 {
		t.Fatalf("reparo agendou %v", rep.Names)
	}
	info, _ = svc.KitArchive(rel)
	if info.RepairCount != 9 || info.PendingCount != 0 {
		t.Fatalf("após agendar reparo: %+v", info)
	}
	cat, _ = svc.KitCatalog()
	if len(cat.Pending) != 9 {
		t.Fatalf("catálogo deveria mostrar 9 reparos: %d", len(cat.Pending))
	}
	sv2, err := svc.SaveKits(KitSaveRequest{Archives: []KitArchiveSave{{Rel: rel, SHA256: info.SHA256}}})
	if err != nil {
		t.Fatalf("SaveKits reparo: %v", err)
	}
	if len(sv2.Archives) != 1 || len(sv2.Archives[0].Repaired) != 9 || len(sv2.Archives[0].Saved) != 0 {
		t.Fatalf("resultado do reparo: %+v", sv2.Archives)
	}
	info, _ = svc.KitArchive(rel)
	if info.RepairCount != 0 || info.PendingCount != 0 {
		t.Fatalf("após reparo: %+v", info)
	}
	afterRepair, err := codec.LoadBackground(path)
	if err != nil {
		t.Fatalf("LoadBackground pós-reparo: %v", err)
	}
	for _, layer := range afterRepair.Entries {
		if _, _, _, err := afterRepair.DecodeTexture(layer.Name); err != nil {
			t.Fatalf("camada %s inválida após reparo: %v", layer.Name, err)
		}
	}
	backups := kitBackupNames(path)
	if len(backups) != 2 {
		t.Fatalf("backups = %v, esperado 2", backups)
	}
}

func TestKitImportResizeAndClearPending(t *testing.T) {
	dir, svc := setupKitGame(t)
	rel := kitCleA
	arch, err := svc.cachedArchive(dir, rel)
	if err != nil {
		t.Fatal(err)
	}
	entry := "generic_pants_cm.bct"
	tw, th, _, err := arch.TextureInfo(entry)
	if err != nil {
		t.Fatal(err)
	}
	sw, sh := 64, 64
	if tw == sw && th == sh {
		sw, sh = 32, 32
	}
	small := make([]byte, sw*sh*4)
	for i := 0; i < sw*sh; i++ {
		small[i*4] = 12
		small[i*4+1] = 200
		small[i*4+2] = 90
		small[i*4+3] = 255
	}
	pngPath := writeTestPNG(t, small, sw, sh)
	if _, err := svc.ImportKitPNG(rel, entry, pngPath, false); err == nil || !strings.Contains(err.Error(), "Confirme o redimensionamento") {
		t.Fatalf("sem resize deveria falhar com pedido de confirmação: %v", err)
	}
	if info, _ := svc.KitArchive(rel); info.PendingCount != 0 {
		t.Fatalf("import recusado deixou pendência")
	}
	res, err := svc.ImportKitPNG(rel, entry, pngPath, true)
	if err != nil {
		t.Fatalf("ImportKitPNG resize: %v", err)
	}
	if !res.Resized || res.Width != tw || res.Height != th {
		t.Fatalf("resultado resize: %+v (alvo %dx%d)", res, tw, th)
	}
	if len(res.Cleaned) != 0 {
		t.Fatalf("pants_cm não tem par de relevo: %v", res.Cleaned)
	}
	pending, ok := svc.kitPendingFor(rel, entry)
	if !ok || len(pending.RGBA) != tw*th*4 {
		t.Fatalf("pendência ausente ou com tamanho errado")
	}
	// Cor sólida permanece sólida após Lanczos.
	for i := 0; i < tw*th; i++ {
		px := pending.RGBA[i*4 : i*4+4]
		if px[0] != 12 || px[1] != 200 || px[2] != 90 || px[3] != 255 {
			t.Fatalf("pixel %d após resize = %v, esperado [12 200 90 255]", i, px)
		}
	}
	if removed, err := svc.DiscardKitPending(rel, entry); err != nil || !removed {
		t.Fatalf("DiscardKitPending: %v %v", removed, err)
	}
	if removed, _ := svc.DiscardKitPending(rel, entry); removed {
		t.Fatalf("descartar de novo deveria devolver false")
	}
	if _, err := svc.ImportKitPNG(rel, entry, pngPath, true); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ClearKitPending(rel); err != nil || n != 1 {
		t.Fatalf("ClearKitPending(rel) = %d, %v", n, err)
	}
	if n, err := svc.ClearKitPending(""); err != nil || n != 0 {
		t.Fatalf("ClearKitPending(vazio) = %d, %v", n, err)
	}
	if ok, _ := svc.DiscardKitPending(rel, "generic_pants_cm.bct"); ok {
		t.Fatalf("deveria estar limpo")
	}
	// Entrada inexistente e rel inválido.
	if _, err := svc.ImportKitPNG(rel, "nao_existe.bct", pngPath, true); err == nil {
		t.Fatalf("entrada inexistente aceita")
	}
	if _, err := svc.ImportKitPNG("models/players/../x.tex", entry, pngPath, true); err == nil {
		t.Fatalf("rel inválido aceito")
	}
}

func TestKitImportMissingSourceAndBadPNG(t *testing.T) {
	dir, svc := setupKitGame(t)
	rel := kitCleA
	if _, err := svc.ImportKitPNG(rel, "generic_pants_cm.bct", "", false); err == nil {
		t.Fatalf("caminho vazio aceito")
	}
	if _, err := svc.ImportKitPNG(rel, "generic_pants_cm.bct", filepath.Join(dir, "sumiu.png"), false); err == nil {
		t.Fatalf("arquivo ausente aceito")
	}
	bad := filepath.Join(t.TempDir(), "bad.png")
	_ = os.WriteFile(bad, []byte("isto nao e png"), 0o644)
	if _, err := svc.ImportKitPNG(rel, "generic_pants_cm.bct", bad, false); err == nil {
		t.Fatalf("PNG inválido aceito")
	}
}

func TestKitRepairWithoutBackupFails(t *testing.T) {
	dir, svc := setupKitGame(t)
	rel := kitCleH
	path := filepath.Join(dir, filepath.FromSlash(rel))
	origRaw, _ := os.ReadFile(path)
	origHash := codec.Sha256Hex(origRaw)
	rep, err := svc.KitScheduleMipRepair(rel)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Count != 9 {
		t.Fatalf("cle_h: reparo agendou %v", rep.Names)
	}
	info, _ := svc.KitArchive(rel)
	if _, err := svc.SaveKits(KitSaveRequest{Archives: []KitArchiveSave{{Rel: rel, SHA256: info.SHA256}}}); err == nil || !strings.Contains(err.Error(), "não encontrei backup compatível para reparar a arte à distância") {
		t.Fatalf("sem backup: err=%v", err)
	}
	if raw, _ := os.ReadFile(path); codec.Sha256Hex(raw) != origHash {
		t.Fatalf("arquivo mudou após falha de reparo")
	}
	if info, _ := svc.KitArchive(rel); info.RepairCount != 9 {
		t.Fatalf("pendência de reparo deveria permanecer: %+v", info)
	}
	if matches, _ := filepath.Glob(path + ".bak_editor_*"); len(matches) != 0 {
		t.Fatalf("backup criado apesar da falha: %v", matches)
	}
	// Salvar sem nada pendente / rel inválido.
	if _, err := svc.SaveKits(KitSaveRequest{}); err == nil {
		t.Fatalf("save vazio aceito")
	}
	if _, err := svc.SaveKits(KitSaveRequest{Archives: []KitArchiveSave{{Rel: rel}}}); err == nil || !strings.Contains(err.Error(), "recarregue o uniforme") {
		t.Fatalf("sem hash: err=%v", err)
	}
	if _, err := svc.SaveKits(KitSaveRequest{Archives: []KitArchiveSave{{Rel: "models/players/../evil.tex", SHA256: info.SHA256}}}); err == nil {
		t.Fatalf("rel inválido aceito no save")
	}
}

func TestKitCleanReliefNoBackupNoChange(t *testing.T) {
	_, svc := setupKitGame(t)
	rel := kitCleA
	// Sem troca pendente e sem backup, o cm atual comparado consigo mesmo não
	// detecta diferença: a limpeza não deve agendar nada.
	clean, err := svc.KitCleanRelief(rel)
	if err != nil {
		t.Fatalf("KitCleanRelief: %v", err)
	}
	if len(clean.Cleaned) != 0 {
		t.Fatalf("limpeza sem diferença agendou %v", clean.Cleaned)
	}
	if info, _ := svc.KitArchive(rel); info.PendingCount != 0 || info.RepairCount != 0 {
		t.Fatalf("pendências inesperadas: %+v", info)
	}
}
