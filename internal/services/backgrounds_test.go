package services

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"thebigs2editor/internal/codec"
)

func realGameDataDir() string {
	return filepath.Join("..", "..", "..", "..", "game", "data")
}

func setupBackgroundTemp(t *testing.T, withMainMenu bool) (string, *EditorService) {
	t.Helper()
	dir := t.TempDir()
	db := filepath.Join(dir, "database")
	if err := os.MkdirAll(db, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(goldenPath("data", "players.bcd"))
	skipIfGoldenMissing(t, err)
	if err := os.WriteFile(filepath.Join(db, "players.bcd"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if withMainMenu {
		front := filepath.Join(dir, "frontend")
		if err := os.MkdirAll(front, 0o755); err != nil {
			t.Fatal(err)
		}
		mainmenu, err := os.ReadFile(goldenPath("data", "backgrounds", "mainmenu.tex"))
		skipIfGoldenMissing(t, err)
		if err := os.WriteFile(filepath.Join(front, "mainmenu.tex"), mainmenu, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewEditorService()
	if err := svc.SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	return dir, svc
}

func TestBackgroundCatalogMatchesGoldenDiscovery(t *testing.T) {
	dataDir := realGameDataDir()
	if info, err := os.Stat(filepath.Join(dataDir, "database", "players.bcd")); err != nil || info.IsDir() {
		t.Skip("game/data real ausente para o teste de descoberta")
	}
	raw, err := os.ReadFile(goldenPath("backgrounds_discovery.json"))
	skipIfGoldenMissing(t, err)
	var expected map[string]any
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	svc := NewEditorService()
	if err := svc.SetDataDir(dataDir); err != nil {
		t.Fatal(err)
	}
	catalog, err := svc.BackgroundCatalog()
	if err != nil {
		t.Fatalf("BackgroundCatalog: %v", err)
	}
	if len(catalog.Rows) != 276 {
		t.Fatalf("esperado 276 itens, veio %d", len(catalog.Rows))
	}
	if len(catalog.Groups) != 9 {
		t.Fatalf("esperado 9 grupos, veio %d", len(catalog.Groups))
	}
	counts := map[string]int{}
	for _, row := range catalog.Rows {
		counts[row.GroupKey]++
	}
	expectedCounts := map[string]int{
		"title": 14, "mainmenu": 18, "mmback": 34, "loading": 107,
		"tutorial": 9, "legal": 8, "challenge": 5, "credits": 44, "videos": 37,
	}
	if !reflect.DeepEqual(counts, expectedCounts) {
		t.Fatalf("contagens por grupo diferem: %v != %v", counts, expectedCounts)
	}
	encoded, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	var actual map[string]any
	if err := json.Unmarshal(encoded, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		// Ajuda a localizar a primeira diferença em vez de despejar tudo.
		expectedBytes, _ := json.MarshalIndent(expected, "", " ")
		actualBytes, _ := json.MarshalIndent(actual, "", " ")
		el := strings.Split(string(expectedBytes), "\n")
		al := strings.Split(string(actualBytes), "\n")
		for i := 0; i < len(el) && i < len(al); i++ {
			if el[i] != al[i] {
				t.Fatalf("catálogo difere do golden na linha %d:\n golden: %s\n nosso : %s", i+1, el[i], al[i])
			}
		}
		t.Fatalf("catálogo difere do golden (tamanhos %d vs %d linhas)", len(el), len(al))
	}
}

func TestBackgroundCatalogMissingAndPartialArchives(t *testing.T) {
	dir, svc := setupBackgroundTemp(t, false)
	catalog, err := svc.BackgroundCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Rows) != 0 {
		t.Fatalf("esperado 0 itens sem arquivos, veio %d", len(catalog.Rows))
	}
	if len(catalog.Groups) != 9 {
		t.Fatalf("esperado 9 grupos, veio %d", len(catalog.Groups))
	}
	front := filepath.Join(dir, "frontend")
	if err := os.MkdirAll(front, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(goldenPath("data", "backgrounds", "mainmenu.tex"))
	skipIfGoldenMissing(t, err)
	if err := os.WriteFile(filepath.Join(front, "mainmenu.tex"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	catalog, err = svc.BackgroundCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Rows) != 21 {
		t.Fatalf("esperado 21 itens (title=3 + mainmenu=18), veio %d", len(catalog.Rows))
	}
	byKey := map[string]int{}
	for _, row := range catalog.Rows {
		byKey[row.GroupKey]++
	}
	if byKey["title"] != 3 || byKey["mainmenu"] != 18 {
		t.Fatalf("contagens inesperadas: %v", byKey)
	}
}

func TestBackgroundPreviewHTTP(t *testing.T) {
	t.Setenv("TB2_BACKGROUND_CACHE", t.TempDir())
	_, svc := setupBackgroundTemp(t, true)
	server := httptest.NewServer(WrapAssetsHandler(svc, nil))
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/backgrounds/preview?rel=frontend/mainmenu.tex&entry=thebigs2.bct&w=200")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/png") {
		t.Fatalf("prévia falhou: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	img, err := png.Decode(resp.Body)
	if err != nil {
		t.Fatalf("PNG inválido: %v", err)
	}
	if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 100 {
		t.Fatalf("dimensões da miniatura: %v", img.Bounds())
	}
	if img.Bounds().Dx() < 1 {
		t.Fatal("imagem vazia")
	}
	// Logo precisa ter variação de cor (não pode ser bloco uniforme).
	seen := map[uint32]bool{}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y += 5 {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x += 7 {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			seen[uint32(c.R)<<16|uint32(c.G)<<8|uint32(c.B)] = true
		}
	}
	if len(seen) < 5 {
		t.Fatalf("prévia do logo parece uniforme (%d cores)", len(seen))
	}

	// Tamanho total sem w.
	resp2, err := http.Get(server.URL + "/api/backgrounds/preview?rel=frontend/mainmenu.tex&entry=thebigs2.bct")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	img2, err := png.Decode(resp2.Body)
	if err != nil {
		t.Fatal(err)
	}
	if img2.Bounds().Dx() != 800 || img2.Bounds().Dy() != 400 {
		t.Fatalf("dimensões completas: %v", img2.Bounds())
	}

	// Textura com alfa "unused" (loading/blue): a prévia precisa ser opaca.
	resp3, err := http.Get(server.URL + "/api/backgrounds/preview?rel=frontend/mainmenu.tex&entry=blue.bct")
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	img3, err := png.Decode(resp3.Body)
	if err != nil {
		t.Fatal(err)
	}
	c := color.NRGBAModel.Convert(img3.At(0, 0)).(color.NRGBA)
	if c.A != 255 {
		t.Fatalf("prévia de alfa não usado deveria ser opaca, alfa=%d", c.A)
	}

	// Parâmetros inválidos / caminhos desconhecidos.
	for _, url := range []string{
		server.URL + "/api/backgrounds/preview?rel=frontend/mainmenu.tex",
		server.URL + "/api/backgrounds/preview?rel=../database/players.bcd&entry=x",
		server.URL + "/api/backgrounds/preview?rel=frontend/mainmenu.tex&entry=nao_existe.bct",
	} {
		res, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 400 && res.StatusCode != 404 {
			t.Fatalf("url %s devolveu status %d", url, res.StatusCode)
		}
	}
}

func makeSolidPNGDataURL(t *testing.T, w, h int, r, g, b, a byte) string {
	t.Helper()
	rgba := make([]byte, w*h*4)
	for i := 0; i < len(rgba); i += 4 {
		rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = r, g, b, a
	}
	data, err := encodePNG(rgba, w, h)
	if err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

func avgChannel(rgba []byte, channel int) float64 {
	if len(rgba) == 0 {
		return 0
	}
	sum := 0.0
	count := 0
	for i := channel; i < len(rgba); i += 4 {
		sum += float64(rgba[i])
		count++
	}
	return sum / float64(count)
}

func TestBackgroundSaveImagesBackupAndContent(t *testing.T) {
	dir, svc := setupBackgroundTemp(t, true)
	target := filepath.Join(dir, "frontend", "mainmenu.tex")
	original, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	originalHash := codec.Sha256Hex(original)
	originalArch, err := codec.BackgroundArchiveFromBytes(target, original)
	if err != nil {
		t.Fatal(err)
	}
	originalEarth, _, _, err := originalArch.DecodeTexture("earth.bct")
	if err != nil {
		t.Fatal(err)
	}

	// Substitui o logo (800x400) e earth (512x256) numa mesma gravação.
	result, err := svc.SaveBackgroundImages("frontend/mainmenu.tex", []BackgroundImageUpload{
		{Entry: "thebigs2.bct", DataURL: makeSolidPNGDataURL(t, 800, 400, 25, 185, 60, 255)},
		{Entry: "earth.bct", DataURL: makeSolidPNGDataURL(t, 512, 256, 200, 30, 90, 255)},
	})
	if err != nil {
		t.Fatalf("SaveBackgroundImages: %v", err)
	}
	if !reflect.DeepEqual(result.Saved, []string{"thebigs2.bct", "earth.bct"}) {
		t.Fatalf("saved inesperado: %v", result.Saved)
	}
	saved, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if result.SHA256 != codec.Sha256Hex(saved) || result.Size != len(saved) {
		t.Fatalf("resultado não corresponde ao arquivo gravado")
	}
	backupData, err := os.ReadFile(result.Backup)
	if err != nil {
		t.Fatalf("backup não encontrado: %v", err)
	}
	if codec.Sha256Hex(backupData) != originalHash {
		t.Fatalf("backup não contém o original")
	}
	if !strings.Contains(filepath.Base(result.Backup), ".bak_editor_") {
		t.Fatalf("nome do backup inesperado: %s", result.Backup)
	}
	savedArch, err := codec.BackgroundArchiveFromBytes(target, saved)
	if err != nil {
		t.Fatal(err)
	}
	logo, w, h, err := savedArch.DecodeTexture("thebigs2.bct")
	if err != nil {
		t.Fatal(err)
	}
	if w != 800 || h != 400 {
		t.Fatalf("dimensões do logo: %dx%d", w, h)
	}
	for i, want := range []float64{25, 185, 60} {
		if got := avgChannel(logo, i); got < want-12 || got > want+12 {
			t.Fatalf("canal %d do logo: média %.1f, esperado ~%.0f", i, got, want)
		}
	}
	earth, ew, eh, err := savedArch.DecodeTexture("earth.bct")
	if err != nil {
		t.Fatal(err)
	}
	if ew != 512 || eh != 256 {
		t.Fatalf("dimensões de earth: %dx%d", ew, eh)
	}
	for i, want := range []float64{200, 30, 90} {
		if got := avgChannel(earth, i); got < want-25 || got > want+25 {
			t.Fatalf("canal %d de earth: média %.1f, esperado ~%.0f", i, got, want)
		}
	}

	// Outra entrada não editada continua idêntica.
	savedFog, _, _, err := savedArch.DecodeTexture("background_fog.bct")
	if err != nil {
		t.Fatal(err)
	}
	originalFog, _, _, err := originalArch.DecodeTexture("background_fog.bct")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(savedFog, originalFog) {
		t.Fatalf("entrada não editada mudou")
	}
	_ = originalEarth

	// O catálogo reflete o novo tamanho da entrada.
	catalog, err := svc.BackgroundCatalog()
	if err != nil {
		t.Fatal(err)
	}
	foundLogo := false
	for _, row := range catalog.Rows {
		if row.Rel == "frontend/mainmenu.tex" && row.Entry == "thebigs2.bct" {
			foundLogo = true
			entry, ok := savedArch.Entry("thebigs2.bct")
			if !ok || row.Size != int64(entry.CompressedSize) {
				t.Fatalf("tamanho no catálogo desatualizado: %d vs %v", row.Size, entry)
			}
		}
	}
	if !foundLogo {
		t.Fatal("logo sumiu do catálogo após salvar")
	}
}

func TestBackgroundSaveImagesResizeAndAlphaConvention(t *testing.T) {
	dir, svc := setupBackgroundTemp(t, true)
	target := filepath.Join(dir, "frontend", "mainmenu.tex")
	result, err := svc.SaveBackgroundImages("frontend/mainmenu.tex", []BackgroundImageUpload{
		// earth.bct é 512x256; imagem menor precisa ser redimensionada.
		{Entry: "earth.bct", DataURL: makeSolidPNGDataURL(t, 100, 50, 30, 140, 210, 255)},
		// blue.bct tem alfa não usado (0); o novo deve seguir a convenção.
		{Entry: "blue.bct", DataURL: makeSolidPNGDataURL(t, 8, 8, 15, 210, 40, 255)},
	})
	if err != nil {
		t.Fatalf("SaveBackgroundImages: %v", err)
	}
	if _, err := os.Stat(result.Backup); err != nil {
		t.Fatalf("backup ausente: %v", err)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	arch, err := codec.BackgroundArchiveFromBytes(target, raw)
	if err != nil {
		t.Fatal(err)
	}
	earth, w, h, err := arch.DecodeTexture("earth.bct")
	if err != nil {
		t.Fatal(err)
	}
	if w != 512 || h != 256 {
		t.Fatalf("earth redimensionado: %dx%d", w, h)
	}
	if got := avgChannel(earth, 0); got < 10 || got > 55 {
		t.Fatalf("canal R de earth redimensionado: %.1f", got)
	}
	blue, bw, bh, err := arch.DecodeTexture("blue.bct")
	if err != nil {
		t.Fatal(err)
	}
	if bw != 8 || bh != 8 {
		t.Fatalf("blue: %dx%d", bw, bh)
	}
	if mode := codec.RGBAAlphaMode(blue); mode != "unused" {
		t.Fatalf("alfa de blue deveria seguir convenção unused, veio %s", mode)
	}
	if got := avgChannel(blue, 1); got < 180 {
		t.Fatalf("canal G de blue: %.1f", got)
	}
}

func TestBackgroundSaveImagesRejectsInvalid(t *testing.T) {
	dir, svc := setupBackgroundTemp(t, true)
	target := filepath.Join(dir, "frontend", "mainmenu.tex")
	before, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	beforeHash := codec.Sha256Hex(before)
	frontDir := filepath.Join(dir, "frontend")
	countBackups := func() int {
		matches, _ := filepath.Glob(filepath.Join(frontDir, "mainmenu.tex.bak_editor_*"))
		return len(matches)
	}
	cases := []struct {
		name    string
		rel     string
		uploads []BackgroundImageUpload
	}{
		{"entrada inexistente", "frontend/mainmenu.tex", []BackgroundImageUpload{{Entry: "nao_existe.bct", DataURL: makeSolidPNGDataURL(t, 4, 4, 1, 2, 3, 255)}}},
		{"base64 inválido", "frontend/mainmenu.tex", []BackgroundImageUpload{{Entry: "thebigs2.bct", DataURL: "data:image/png;base64,@@@"}}},
		{"bytes não são imagem", "frontend/mainmenu.tex", []BackgroundImageUpload{{Entry: "thebigs2.bct", DataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("nao e png"))}}},
		{"rel desconhecido", "frontend/../database/players.bcd", []BackgroundImageUpload{{Entry: "x", DataURL: makeSolidPNGDataURL(t, 4, 4, 1, 2, 3, 255)}}},
		{"sem uploads", "frontend/mainmenu.tex", nil},
	}
	for _, tc := range cases {
		if _, err := svc.SaveBackgroundImages(tc.rel, tc.uploads); err == nil {
			t.Fatalf("%s: esperava erro", tc.name)
		}
	}
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if codec.Sha256Hex(after) != beforeHash {
		t.Fatal("arquivo original foi alterado após erros")
	}
	if countBackups() != 0 {
		t.Fatalf("nenhum backup deveria ter sido criado, veio %d", countBackups())
	}
}

func makeBikBytes(width, height, frames int) []byte {
	head := make([]byte, 64)
	copy(head[0:4], []byte("BIKi"))
	putLE32 := func(off int, v uint32) {
		head[off] = byte(v)
		head[off+1] = byte(v >> 8)
		head[off+2] = byte(v >> 16)
		head[off+3] = byte(v >> 24)
	}
	putLE32(4, 120)
	putLE32(8, uint32(frames))
	putLE32(12, 0)
	putLE32(16, uint32(frames))
	putLE32(20, uint32(width))
	putLE32(24, uint32(height))
	return head
}

func TestBackgroundSaveVideoAtomicBackup(t *testing.T) {
	dir, svc := setupBackgroundTemp(t, false)
	misc := filepath.Join(dir, "misc")
	if err := os.MkdirAll(misc, 0o755); err != nil {
		t.Fatal(err)
	}
	rel, entry := "misc/2KSports.bik", "2KSports.bik"
	target := filepath.Join(misc, entry)
	original := makeBikBytes(320, 180, 10)
	if err := os.WriteFile(target, original, 0o644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	replacement := filepath.Join(outside, "novo.bik")
	replacementData := makeBikBytes(640, 360, 12)
	if err := os.WriteFile(replacement, replacementData, 0o644); err != nil {
		t.Fatal(err)
	}
	// Descobre o vídeo com os metadados reais.
	catalog, err := svc.BackgroundCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Rows) != 1 || catalog.Rows[0].Kind != "video" || !catalog.Rows[0].Safe {
		t.Fatalf("linha de vídeo inesperada: %+v", catalog.Rows)
	}
	if catalog.Rows[0].Width != 320 || catalog.Rows[0].Frames != 10 || catalog.Rows[0].Role != "Logo 2K Sports" {
		t.Fatalf("metadados de vídeo inesperados: %+v", catalog.Rows[0])
	}

	result, err := svc.SaveBackgroundVideo(rel, entry, replacement)
	if err != nil {
		t.Fatalf("SaveBackgroundVideo: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, replacementData) {
		t.Fatal("vídeo alvo não foi substituído")
	}
	backup, err := os.ReadFile(result.Backup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backup, original) {
		t.Fatal("backup do vídeo não contém o original")
	}
	if result.SHA256 != codec.Sha256Hex(replacementData) || result.Size != len(replacementData) {
		t.Fatalf("resultado do vídeo inconsistente: %+v", result)
	}
	catalog, err = svc.BackgroundCatalog()
	if err != nil {
		t.Fatal(err)
	}
	row := catalog.Rows[0]
	if row.Width != 640 || row.Height != 360 || row.Frames != 12 || int(row.Size) != len(replacementData) {
		t.Fatalf("catálogo não refletiu o novo vídeo: %+v", row)
	}

	// Substituição inválida é recusada sem tocar no alvo nem criar backup.
	bad := filepath.Join(outside, "ruim.bik")
	if err := os.WriteFile(bad, append([]byte("NAO-BIK"), make([]byte, 100)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveBackgroundVideo(rel, entry, bad); err == nil {
		t.Fatal("vídeo inválido deveria ser recusado")
	}
	if _, err := svc.SaveBackgroundVideo(rel, entry, target); err == nil {
		t.Fatal("origem igual ao alvo deveria ser recusada")
	}
	got2, _ := os.ReadFile(target)
	if !bytes.Equal(got2, replacementData) {
		t.Fatal("alvo mudou após tentativa inválida")
	}
	matches, _ := filepath.Glob(filepath.Join(misc, entry+".bak_editor_*"))
	if len(matches) != 1 {
		t.Fatalf("esperado 1 backup, veio %d", len(matches))
	}
}

func TestBackgroundHTTPVideoFrameAndStream(t *testing.T) {
	realData := realGameDataDir()
	source := filepath.Join(realData, "misc", "2KSports.bik")
	if info, err := os.Stat(source); err != nil || info.IsDir() {
		t.Skip("game/data real ausente para o teste de vídeo")
	}
	if FindFFmpeg() == "" {
		t.Skip("ffmpeg.exe não encontrado")
	}
	t.Setenv("TB2_BACKGROUND_CACHE", t.TempDir())
	dir, svc := setupBackgroundTemp(t, false)
	misc := filepath.Join(dir, "misc")
	if err := os.MkdirAll(misc, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(misc, "2KSports.bik"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(WrapAssetsHandler(svc, nil))
	defer server.Close()

	// Capa PNG via endpoint.
	resp, err := http.Get(server.URL + "/api/backgrounds/video/frame?rel=misc/2KSports.bik&entry=2KSports.bik&w=320")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/png") {
		t.Fatalf("capa falhou: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	img, err := png.Decode(resp.Body)
	if err != nil {
		t.Fatalf("capa PNG inválida: %v", err)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 180 {
		t.Fatalf("dimensões da capa: %v", img.Bounds())
	}
	colors := map[uint32]bool{}
	for y := 2; y < 180; y += 11 {
		for x := 3; x < 320; x += 13 {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			colors[uint32(c.R)<<16|uint32(c.G)<<8|uint32(c.B)] = true
		}
	}
	if len(colors) < 5 {
		t.Fatalf("capa parece uniforme (%d cores)", len(colors))
	}

	// Stream antes de preparar deve avisar que ainda não está pronto.
	res0, err := http.Get(server.URL + "/api/backgrounds/video/stream?rel=misc/2KSports.bik&entry=2KSports.bik")
	if err != nil {
		t.Fatal(err)
	}
	res0.Body.Close()
	if res0.StatusCode != http.StatusConflict {
		t.Fatalf("stream antes de preparar: status %d", res0.StatusCode)
	}

	// Prepara (transcodifica para MP4) e aguarda.
	deadline := time.Now().Add(90 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		status, err := svc.VideoPrepare("misc/2KSports.bik", "2KSports.bik")
		if err != nil {
			t.Fatalf("VideoPrepare: %v", err)
		}
		if status.Status == "error" {
			t.Fatalf("transcodificação falhou: %s", status.Error)
		}
		if status.Ready {
			ready = true
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !ready {
		t.Fatal("transcodificação não terminou no prazo")
	}

	// Requisição Range no MP4.
	req, err := http.NewRequest("GET", server.URL+"/api/backgrounds/video/stream?rel=misc/2KSports.bik&entry=2KSports.bik", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-1023")
	streamResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer streamResp.Body.Close()
	if streamResp.StatusCode != http.StatusPartialContent {
		t.Fatalf("stream Range: status %d", streamResp.StatusCode)
	}
	if ct := streamResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "video/mp4") {
		t.Fatalf("content-type do stream: %s", ct)
	}
	if cr := streamResp.Header.Get("Content-Range"); !strings.HasPrefix(cr, "bytes 0-1023/") {
		t.Fatalf("content-range: %s", cr)
	}
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(streamResp.Body); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 1024 {
		t.Fatalf("stream Range devolveu %d bytes", buf.Len())
	}
	if !bytes.Contains(buf.Bytes(), []byte("ftyp")) {
		t.Fatal("MP4 sem caixa ftyp no início")
	}
	total := streamResp.Header.Get("Content-Range")
	if idx := strings.LastIndex(total, "/"); idx >= 0 {
		if size, err := strconv.Atoi(total[idx+1:]); err != nil || size < 100_000 {
			t.Fatalf("MP4 pequeno demais: %s", total)
		}
	}
}

func TestPosterAndDurationHelpers(t *testing.T) {
	if got := videoDurationSeconds(2790); fmt.Sprintf("%.2f", got) != "93.09" {
		t.Fatalf("duração de 2790 quadros: %.4f", got)
	}
	if got := posterSeekSeconds(93.09); fmt.Sprintf("%.3f", got) != "9.309" {
		t.Fatalf("seek: %.4f", got)
	}
	if got := posterSeekSeconds(0); got != 0 {
		t.Fatalf("seek(0) = %v", got)
	}
	if got := posterSeekSeconds(1.0); got != 0.5 {
		t.Fatalf("seek(1) = %v", got)
	}
	if got := posterSeekSeconds(900.0); got != 30.0 {
		t.Fatalf("seek(900) = %v", got)
	}
}
