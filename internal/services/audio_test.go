package services

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thebigs2editor/internal/codec"
)

var audioGoldenBanks = []string{
	"music.big", "ditties.big", "annoname.big", "paname.big", "announce.big", "pa.big",
}

func setupAudioTemp(t *testing.T) (string, *EditorService) {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"database", "frontend", "audio"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	copyGolden := func(goldenRel, destRel string) {
		raw, err := os.ReadFile(goldenPath(strings.Split(filepath.ToSlash(goldenRel), "/")...))
		skipIfGoldenMissing(t, err)
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(destRel)), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyGolden("data/players.bcd", "database/players.bcd")
	for _, name := range audioGoldenBanks {
		copyGolden("data/audio/banks/"+name, "audio/"+name)
	}
	copyGolden("data/audio/scenegraph.txt", "audio/scenegraph.txt")
	copyGolden("data/audio/emitters.txt", "audio/emitters.txt")
	copyGolden("data/audio/music.txt", "audio/music.txt")
	copyGolden("data/audio/ditty.txt", "audio/ditty.txt")
	svc := NewEditorService()
	if err := svc.SetDataDir(dir); err != nil {
		t.Fatalf("SetDataDir: %v", err)
	}
	return dir, svc
}

func audioBankByKey(t *testing.T, catalog AudioCatalog, key string) AudioBankCatalog {
	t.Helper()
	for _, bank := range catalog.Banks {
		if bank.Key == key {
			return bank
		}
	}
	t.Fatalf("banco %q não apareceu no catálogo", key)
	return AudioBankCatalog{}
}

func audioEntryByName(t *testing.T, bank AudioBankCatalog, name string) AudioEntryInfo {
	t.Helper()
	for _, entry := range bank.Entries {
		if entry.Name == name {
			return entry
		}
	}
	t.Fatalf("faixa %q não apareceu em %s", name, bank.File)
	return AudioEntryInfo{}
}

func TestAudioCatalogSyntheticBanks(t *testing.T) {
	_, svc := setupAudioTemp(t)
	catalog, err := svc.AudioCatalog()
	if err != nil {
		t.Fatalf("AudioCatalog: %v", err)
	}
	if len(catalog.Banks) != 6 {
		t.Fatalf("bancos = %d, esperado 6", len(catalog.Banks))
	}
	wantCounts := map[string]int{
		"music": 3, "ditties": 2, "annoname": 3, "paname": 1, "announce": 1, "pa": 1,
	}
	for _, spec := range audioBankSpecs {
		bank := audioBankByKey(t, catalog, spec.Key)
		if bank.Error != "" {
			t.Fatalf("%s: erro inesperado: %s", spec.File, bank.Error)
		}
		if bank.EntryCount != wantCounts[spec.Key] {
			t.Fatalf("%s: %d entradas, esperado %d", spec.File, bank.EntryCount, wantCounts[spec.Key])
		}
		if bank.SHA256 == "" || bank.Size == 0 {
			t.Fatalf("%s: hash/tamanho ausentes", spec.File)
		}
		if len(bank.Entries) != wantCounts[spec.Key] {
			t.Fatalf("%s: %d entradas na lista, esperado %d", spec.File, len(bank.Entries), wantCounts[spec.Key])
		}
	}
	if catalog.ScenegraphBlocks < 1000 || catalog.ScenegraphProps < 10_000 {
		t.Fatalf("scenegraph: %d blocos / %d props", catalog.ScenegraphBlocks, catalog.ScenegraphProps)
	}
	if catalog.EmitterBlocks == 0 || catalog.EmitterProps == 0 {
		t.Fatalf("emitters: %d blocos / %d props", catalog.EmitterBlocks, catalog.EmitterProps)
	}

	annoname := audioBankByKey(t, catalog, "annoname")
	if annoname.DefaultChannels != 1 {
		t.Fatalf("annoname: canais padrão = %d, esperado 1", annoname.DefaultChannels)
	}
	wav := audioEntryByName(t, annoname, "90000.wav")
	if wav.SampleRate != 44100 || wav.Channels != 2 {
		t.Fatalf("90000.wav: %d Hz / %d canais, esperado 44100/2", wav.SampleRate, wav.Channels)
	}
	if wav.IsXMA {
		t.Fatal("90000.wav não deveria ser marcado como XMA")
	}
	music := audioBankByKey(t, catalog, "music")
	first := audioEntryByName(t, music, "23536.xma")
	if !first.IsXMA || first.ID != 23536 {
		t.Fatalf("23536.xma: IsXMA=%v ID=%d", first.IsXMA, first.ID)
	}
	if first.SampleRate != codec.XMASampleRate || first.Channels != 2 {
		t.Fatalf("23536.xma: %d Hz / %d canais", first.SampleRate, first.Channels)
	}
}

func writeAudioTempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAudioPendingAndSave(t *testing.T) {
	dir, svc := setupAudioTemp(t)
	catalog, err := svc.AudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	music := audioBankByKey(t, catalog, "music")
	replacement := make([]byte, 2048)
	for i := range replacement {
		replacement[i] = byte(i*13 + 7)
	}
	source := writeAudioTempFile(t, "novo.xma", replacement)

	spec, _ := audioBankSpecByKey("music")
	result, err := svc.stageAudioXMA(spec, "23536.xma", source)
	if err != nil {
		t.Fatalf("stageAudioXMA: %v", err)
	}
	if result.Size != 2048 || result.Warning != "" {
		t.Fatalf("resultado da importação: %+v", result)
	}

	afterPick, err := svc.AudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	pendingEntry := audioEntryByName(t, audioBankByKey(t, afterPick, "music"), "23536.xma")
	if !pendingEntry.Pending || pendingEntry.PendingSize != 2048 {
		t.Fatalf("pendência não apareceu no catálogo: %+v", pendingEntry)
	}

	saved, err := svc.SaveAudioBanks(AudioSaveRequest{Banks: []AudioBankSave{
		{Bank: "music", SHA256: music.SHA256, Entries: []string{"23536.xma"}},
	}})
	if err != nil {
		t.Fatalf("SaveAudioBanks: %v", err)
	}
	if saved.Count != 1 || len(saved.Banks) != 1 {
		t.Fatalf("resultado do salvamento: %+v", saved)
	}
	if saved.Banks[0].Backup == "" {
		t.Fatal("backup não foi informado")
	}
	if st, err := os.Stat(saved.Banks[0].Backup); err != nil || st.Size() == 0 {
		t.Fatalf("backup inválido: %v", err)
	}

	bankPath := filepath.Join(dir, "audio", "music.big")
	archive, err := codec.LoadAudio(bankPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := archive.GetRaw("23536.xma")
	if !ok || !bytes.Equal(raw, replacement) {
		t.Fatal("faixa gravada não corresponde ao .xma importado")
	}
	if codec.Sha256Hex(archive.Data) == music.SHA256 {
		t.Fatal("hash do banco não mudou depois de salvar")
	}

	afterSave, err := svc.AudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	cleared := audioEntryByName(t, audioBankByKey(t, afterSave, "music"), "23536.xma")
	if cleared.Pending {
		t.Fatal("pendência continuou depois de salvar")
	}
	if cleared.Size != 2048 {
		t.Fatalf("tamanho salvo = %d, esperado 2048", cleared.Size)
	}
	if pending := svc.audioPendingSnapshot("music"); len(pending) != 0 {
		t.Fatalf("pendências restantes: %d", len(pending))
	}
}

func TestAudioImportRejectionsAndWarnings(t *testing.T) {
	_, svc := setupAudioTemp(t)
	spec, _ := audioBankSpecByKey("music")

	if _, err := svc.stageAudioXMA(spec, "naoexiste.xma", writeAudioTempFile(t, "x.xma", make([]byte, 2048))); err == nil {
		t.Fatal("faixa inexistente deveria falhar")
	}
	if _, err := svc.stageAudioXMA(spec, "23536.xma", writeAudioTempFile(t, "audio.wav", make([]byte, 2048))); err == nil {
		t.Fatal("extensão .wav deveria ser recusada")
	}
	riff := append([]byte("RIFF"), make([]byte, 2044)...)
	if _, err := svc.stageAudioXMA(spec, "23536.xma", writeAudioTempFile(t, "riff.xma", riff)); err == nil {
		t.Fatal("conteúdo RIFF deveria ser recusado")
	}
	if _, err := svc.stageAudioXMA(spec, "23536.xma", writeAudioTempFile(t, "curto.xma", make([]byte, 100))); err == nil {
		t.Fatal("XMA menor que 2048 bytes deveria ser recusado")
	}

	result, err := svc.stageAudioXMA(spec, "23536.xma", writeAudioTempFile(t, "solto.xma", make([]byte, 3000)))
	if err != nil {
		t.Fatalf("tamanho fora do padrão deveria apenas avisar: %v", err)
	}
	if result.Warning == "" {
		t.Fatal("faltou o aviso de tamanho não múltiplo de 2048")
	}
	if discarded, err := svc.DiscardAudioPending("music", "23536.xma"); err != nil || !discarded {
		t.Fatalf("DiscardAudioPending = %v, %v", discarded, err)
	}
	if _, err := svc.DiscardAudioPending("music", "23536.xma"); err != nil {
		t.Fatalf("descartar pendência já removida: %v", err)
	}
	if _, err := svc.DiscardAudioPending("banco", "x.xma"); err == nil {
		t.Fatal("banco inválido deveria falhar")
	}

	if _, err := svc.stageAudioXMA(spec, "23536.xma", writeAudioTempFile(t, "ok.xma", make([]byte, 2048))); err != nil {
		t.Fatal(err)
	}
	if count, err := svc.ClearAudioPending(""); err != nil || count != 1 {
		t.Fatalf("ClearAudioPending = %d, %v", count, err)
	}
	if count, err := svc.ClearAudioPending("music"); err != nil || count != 0 {
		t.Fatalf("ClearAudioPending vazio = %d, %v", count, err)
	}
	if _, err := svc.ClearAudioPending("banco"); err == nil {
		t.Fatal("ClearAudioPending com banco inválido deveria falhar")
	}
}

func TestAudioSaveRejectsStaleHash(t *testing.T) {
	dir, svc := setupAudioTemp(t)
	catalog, err := svc.AudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	music := audioBankByKey(t, catalog, "music")
	spec, _ := audioBankSpecByKey("music")
	if _, err := svc.stageAudioXMA(spec, "23536.xma", writeAudioTempFile(t, "ok.xma", make([]byte, 2048))); err != nil {
		t.Fatal(err)
	}
	_, err = svc.SaveAudioBanks(AudioSaveRequest{Banks: []AudioBankSave{
		{Bank: "music", SHA256: strings.Repeat("0", 64), Entries: []string{"23536.xma"}},
	}})
	if err == nil || !strings.Contains(err.Error(), "mudou desde que foi aberto") {
		t.Fatalf("hash desatualizado deveria ser recusado: %v", err)
	}
	raw, readErr := os.ReadFile(filepath.Join(dir, "audio", "music.big"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if codec.Sha256Hex(raw) != music.SHA256 {
		t.Fatal("banco foi alterado mesmo com hash desatualizado")
	}
	if _, err := svc.SaveAudioBanks(AudioSaveRequest{}); err == nil {
		t.Fatal("salvar sem bancos deveria falhar")
	}
	if _, err := svc.SaveAudioBanks(AudioSaveRequest{Banks: []AudioBankSave{{Bank: "banco"}}}); err == nil {
		t.Fatal("banco inválido deveria falhar")
	}
}

func TestAudioReferencesService(t *testing.T) {
	_, svc := setupAudioTemp(t)
	refs, err := svc.AudioReferences("reaction.big")
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) == 0 {
		t.Fatal("nenhuma referência encontrada para reaction.big")
	}
	for _, ref := range refs {
		if !strings.Contains(strings.ToLower(ref.Value), "reaction.big") {
			t.Fatalf("referência inesperada: %+v", ref)
		}
	}
	empty, err := svc.AudioReferences("   ")
	if err != nil || len(empty) != 0 {
		t.Fatalf("busca vazia = %d, %v", len(empty), err)
	}
}

func TestAudioPreviewHTTP(t *testing.T) {
	if FindVGMStream() == "" && FindFFmpeg() == "" {
		t.Skip("vgmstream-cli e ffmpeg ausentes")
	}
	_, svc := setupAudioTemp(t)
	server := httptest.NewServer(WrapAssetsHandler(svc, nil))
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/audio/preview?bank=annoname&entry=90000.wav")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prévia = %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "audio/wav" {
		t.Fatalf("content-type = %q", ct)
	}
	if len(body) < 44 || string(body[0:4]) != "RIFF" || string(body[8:12]) != "WAVE" {
		t.Fatalf("corpo não é um WAV: %d bytes", len(body))
	}

	missing, err := http.Get(server.URL + "/api/audio/preview?bank=annoname&entry=naoexiste.wav")
	if err != nil {
		t.Fatal(err)
	}
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("faixa inexistente = %d, esperado 404", missing.StatusCode)
	}

	bad, err := http.Get(server.URL + "/api/audio/preview")
	if err != nil {
		t.Fatal(err)
	}
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("sem parâmetros = %d, esperado 400", bad.StatusCode)
	}
}
