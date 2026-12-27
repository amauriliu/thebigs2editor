package services

import (
	"bytes"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"thebigs2editor/internal/codec"
)

func setupHeadsTemp(t *testing.T) (string, *EditorService) {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"database", "system", "heads"} {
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
	copyGolden("data/system/filetbl.txt", "system/filetbl.txt")
	copyGolden("data/heads/head0000.tex", "heads/head0000.tex")
	copyGolden("data/heads/head05dd.tex", "heads/head05dd.tex")
	// Os .big são só marcadores de presença para ScanHeadsFolder (não são lidos).
	if err := os.WriteFile(filepath.Join(dir, "heads", "head0000.big"), []byte("BIG0"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "heads", "head05dd.big"), []byte("BIG5DD"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewEditorService()
	if err := svc.SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	return dir, svc
}

func TestHeadsCatalogAndTextureInfo(t *testing.T) {
	_, svc := setupHeadsTemp(t)
	cat, err := svc.HeadsCatalog()
	if err != nil {
		t.Fatalf("HeadsCatalog: %v", err)
	}
	if len(cat.Players) != 705 {
		t.Fatalf("esperado 705 jogadores, veio %d", len(cat.Players))
	}
	if cat.FileTblCount != 2613 {
		t.Fatalf("esperado 2613 entradas em filetbl, veio %d", cat.FileTblCount)
	}
	if len(cat.Heads) != 2 {
		t.Fatalf("esperado 2 heads disponíveis, veio %d", len(cat.Heads))
	}
	if cat.Heads[0].PID != 0 || cat.Heads[1].PID != 0x05dd {
		t.Fatalf("PIDs de heads inesperados: %d, %d", cat.Heads[0].PID, cat.Heads[1].PID)
	}
	for _, h := range cat.Heads {
		if !h.HasTex || h.HeadSize <= 0 || h.TexSize <= 0 {
			t.Fatalf("head %04x sem metadados de textura/tamanho: %+v", h.PID, h)
		}
		if h.Hex != "0x0000" && h.Hex != "0x05dd" {
			t.Fatalf("hex inesperado: %q", h.Hex)
		}
	}
	if cat.Players[0].PlayerIndex > cat.Players[1].PlayerIndex {
		t.Fatalf("jogadores não estão ordenados por índice")
	}
	for _, p := range cat.Players {
		if p.PID < 0 || p.Name == "" {
			t.Fatalf("linha de jogador inválida: %+v", p)
		}
	}

	for _, tc := range []struct {
		pid       int
		file      string
		firstFmt  byte
		size      int
		firstName string
	}{
		{0, "head0000.tex", 0, 1043992, "head_cm.bct"},
		{0x05dd, "head05dd.tex", 2, 1013194, "head_cm"},
	} {
		info, err := svc.HeadTextureInfo(tc.pid)
		if err != nil {
			t.Fatalf("HeadTextureInfo(%04x): %v", tc.pid, err)
		}
		if info.TexFile != tc.file || info.Size != tc.size {
			t.Fatalf("info %04x inesperada: file=%q size=%d", tc.pid, info.TexFile, info.Size)
		}
		if len(info.Entries) != 2 {
			t.Fatalf("head %04x: esperado 2 entradas, veio %d", tc.pid, len(info.Entries))
		}
		e := info.Entries[0]
		if e.Name != tc.firstName || e.Fmt != tc.firstFmt || e.Width != 1024 || e.Height != 1024 {
			t.Fatalf("entrada 0 de %04x inesperada: %+v", tc.pid, e)
		}
		if !e.UsesPrefix {
			t.Fatalf("entrada %s deveria usar prefixo >I", e.Name)
		}
		if e.CompressedSize <= 0 || e.DataOffset <= 0 {
			t.Fatalf("entrada sem tamanho/offset: %+v", e)
		}
	}
	if _, err := svc.HeadTextureInfo(0x1234); err == nil {
		t.Fatalf("head inexistente deveria falhar")
	}
	if _, err := svc.HeadTextureInfo(-1); err == nil {
		t.Fatalf("pid inválido deveria falhar")
	}
}

func TestHeadPreviewAndHTTP(t *testing.T) {
	_, svc := setupHeadsTemp(t)
	data, err := svc.HeadPreview(0, "head_cm.bct", 96)
	if err != nil {
		t.Fatalf("HeadPreview: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("prévia não é PNG válido: %v", err)
	}
	if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
		t.Fatalf("prévia 96px esperada, veio %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	// Segunda chamada deve vir do cache com os mesmos bytes.
	again, err := svc.HeadPreview(0, "head_cm.bct", 96)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("cache de prévia divergente: %v", err)
	}
	if _, err := svc.HeadPreview(0x1234, "head_cm", 96); err == nil {
		t.Fatalf("prévia de head inexistente deveria falhar")
	}
	if _, err := svc.HeadPreview(0, "nao_existe", 96); err == nil {
		t.Fatalf("entrada inexistente deveria falhar")
	}

	server := httptest.NewServer(WrapAssetsHandler(svc, nil))
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/heads/preview?pid=0&entry=head_cm.bct&w=64")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status inesperado %d: %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content-type inesperado: %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("cache-control inesperado: %q", cc)
	}
	img, err = png.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("resposta HTTP não é PNG: %v", err)
	}
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
		t.Fatalf("PNG HTTP 64px esperado, veio %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if cl := resp.Header.Get("Content-Length"); cl != strconv.Itoa(len(body)) {
		t.Fatalf("content-length %q diverge do corpo %d", cl, len(body))
	}

	headReq, _ := http.NewRequest(http.MethodHead, server.URL+"/api/heads/preview?pid=1501&entry=head_cm&w=32", nil)
	resp, err = http.DefaultClient.Do(headReq)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HEAD deveria responder 200, veio %d", resp.StatusCode)
	}
	if resp.ContentLength <= 0 {
		t.Fatalf("HEAD deveria informar Content-Length")
	}

	for _, tc := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodPost, "/api/heads/preview?pid=0&entry=head_cm", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/heads/preview?pid=abc&entry=head_cm", http.StatusBadRequest},
		{http.MethodGet, "/api/heads/preview?pid=0", http.StatusBadRequest},
		{http.MethodGet, "/api/heads/preview?pid=0&entry=head_cm&w=-1", http.StatusBadRequest},
		{http.MethodGet, "/api/heads/preview?pid=0&entry=missing", http.StatusNotFound},
		{http.MethodGet, "/api/heads/preview?pid=4660&entry=head_cm", http.StatusNotFound},
		{http.MethodGet, "/api/heads/other", http.StatusNotFound},
	} {
		req, _ := http.NewRequest(tc.method, server.URL+tc.path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Fatalf("%s %s: esperado %d, veio %d (%s)", tc.method, tc.path, tc.status, resp.StatusCode, body)
		}
	}
}

func makePatternPNG(t *testing.T, w, h int) ([]byte, []byte) {
	t.Helper()
	rgba := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			rgba[i] = byte(x * 255 / w)
			rgba[i+1] = byte(y * 255 / h)
			rgba[i+2] = byte((x + y) % 256)
			rgba[i+3] = 255
		}
	}
	data, err := encodePNG(rgba, w, h)
	if err != nil {
		t.Fatal(err)
	}
	return rgba, data
}

func TestSaveHeadTextureResizeAndBackup(t *testing.T) {
	dir, svc := setupHeadsTemp(t)
	_, pngData := makePatternPNG(t, 40, 30)
	src := filepath.Join(t.TempDir(), "rosto.png")
	if err := os.WriteFile(src, pngData, 0o644); err != nil {
		t.Fatal(err)
	}

	texPath := filepath.Join(dir, "heads", "head0000.tex")
	original, err := os.ReadFile(texPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeEntries, err := codec.ParseHeadTex(original)
	if err != nil {
		t.Fatal(err)
	}
	beforeNMBCT, err := codec.LoadTexEntry(original, beforeEntries[1])
	if err != nil {
		t.Fatal(err)
	}

	// Sem resize e com dimensões diferentes deve recusar e não tocar no arquivo.
	if _, err := svc.SaveHeadTexture(0, "head_cm", src, false, codec.Sha256Hex(original)); err == nil {
		t.Fatalf("dimensões divergentes sem resize deveriam falhar")
	}
	if _, err := svc.SaveHeadTexture(0, "head_cm", src, true, "hash-errado"); err == nil {
		t.Fatalf("expectedHash divergente deveria falhar")
	}
	// Entrada desconhecida deve ser recusada.
	if _, err := svc.SaveHeadTexture(0, "nao_existe", src, true, codec.Sha256Hex(original)); err == nil {
		t.Fatalf("entrada desconhecida deveria falhar")
	}
	afterFailures, _ := os.ReadFile(texPath)
	if !bytes.Equal(original, afterFailures) {
		t.Fatalf("falhas não deveriam modificar o .tex")
	}

	res, err := svc.SaveHeadTexture(0, "head_cm", src, true, codec.Sha256Hex(original))
	if err != nil {
		t.Fatalf("SaveHeadTexture: %v", err)
	}
	if res.PID != 0 || res.Entry != "head_cm.bct" || res.TexFile != "head0000.tex" {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if !res.Resized || res.Width != 1024 || res.Height != 1024 {
		t.Fatalf("resize esperado para 1024x1024: %+v", res)
	}
	saved, err := os.ReadFile(texPath)
	if err != nil {
		t.Fatal(err)
	}
	if res.Size <= 0 || res.Size != len(saved) {
		t.Fatalf("tamanho do resultado diverge do arquivo gravado: %d vs %d", res.Size, len(saved))
	}
	if res.SHA256 != codec.Sha256Hex(saved) {
		t.Fatalf("SHA do resultado diverge do arquivo gravado")
	}
	if bytes.Equal(saved, original) {
		t.Fatalf("textura não foi alterada")
	}
	backup, err := os.ReadFile(res.Backup)
	if err != nil {
		t.Fatalf("backup não encontrado em %s: %v", res.Backup, err)
	}
	if !bytes.Equal(backup, original) {
		t.Fatalf("backup difere do original")
	}

	afterEntries, err := codec.ParseHeadTex(saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterEntries) != len(beforeEntries) {
		t.Fatalf("quantidade de entradas mudou: %d -> %d", len(beforeEntries), len(afterEntries))
	}
	for i := range beforeEntries {
		if afterEntries[i].Name != beforeEntries[i].Name {
			t.Fatalf("entrada %d mudou de nome: %q -> %q", i, beforeEntries[i].Name, afterEntries[i].Name)
		}
	}
	// head_nm (não editado) precisa ficar idêntico byte a byte.
	bRawBefore := original[beforeEntries[1].DataOffset : beforeEntries[1].DataOffset+beforeEntries[1].CompressedSize]
	bRawAfter := saved[afterEntries[1].DataOffset : afterEntries[1].DataOffset+afterEntries[1].CompressedSize]
	if !bytes.Equal(bRawBefore, bRawAfter) {
		t.Fatalf("blob comprimido de head_nm foi alterado")
	}
	afterNMBCT, err := codec.LoadTexEntry(saved, afterEntries[1])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeNMBCT, afterNMBCT) {
		t.Fatalf("normal map (bct descompactado) foi alterado")
	}
	rgba, w, h, err := codec.LoadHeadTexture(saved, "head_cm.bct")
	if err != nil {
		t.Fatalf("textura salva não decodifica: %v", err)
	}
	if w != 1024 || h != 1024 || len(rgba) != 1024*1024*4 {
		t.Fatalf("textura salva com dimensões erradas: %dx%d (%d bytes)", w, h, len(rgba))
	}
	info, err := svc.HeadTextureInfo(0)
	if err != nil {
		t.Fatal(err)
	}
	if info.SHA256 != res.SHA256 {
		t.Fatalf("HeadTextureInfo não reflete o arquivo salvo")
	}
	// Cache de prévia precisa ser invalidado após a gravação.
	if _, err := svc.HeadPreview(0, "head_cm.bct", 32); err != nil {
		t.Fatalf("HeadPreview pós-gravação: %v", err)
	}
}

func TestSaveHeadTextureFmt2(t *testing.T) {
	dir, svc := setupHeadsTemp(t)
	_, pngData := makePatternPNG(t, 1024, 1024)
	src := filepath.Join(t.TempDir(), "rosto1024.png")
	if err := os.WriteFile(src, pngData, 0o644); err != nil {
		t.Fatal(err)
	}
	texPath := filepath.Join(dir, "heads", "head05dd.tex")
	original, _ := os.ReadFile(texPath)
	beforeEntries, err := codec.ParseHeadTex(original)
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.SaveHeadTexture(0x05dd, "head_cm", src, false, "")
	if err != nil {
		t.Fatalf("SaveHeadTexture fmt2: %v", err)
	}
	if res.Resized || res.Width != 1024 || res.Height != 1024 {
		t.Fatalf("resultado inesperado fmt2: %+v", res)
	}
	saved, _ := os.ReadFile(texPath)
	backupBytes, err := os.ReadFile(res.Backup)
	if err != nil || !bytes.Equal(backupBytes, original) {
		t.Fatalf("backup fmt2 inválido: %v", err)
	}
	afterEntries, err := codec.ParseHeadTex(saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterEntries) != len(beforeEntries) {
		t.Fatalf("entradas fmt2 mudaram de quantidade")
	}
	nmBefore := original[beforeEntries[1].DataOffset : beforeEntries[1].DataOffset+beforeEntries[1].CompressedSize]
	nmAfter := saved[afterEntries[1].DataOffset : afterEntries[1].DataOffset+afterEntries[1].CompressedSize]
	if !bytes.Equal(nmBefore, nmAfter) {
		t.Fatalf("head_nm fmt2 foi alterado")
	}
	rgba, w, h, err := codec.LoadHeadTexture(saved, "head_cm")
	if err != nil || w != 1024 || h != 1024 || len(rgba) != 1024*1024*4 {
		t.Fatalf("textura fmt2 salva inválida: %v %dx%d", err, w, h)
	}
}

func TestHeadSwapInstructions(t *testing.T) {
	_, svc := setupHeadsTemp(t)
	cat, err := svc.HeadsCatalog()
	if err != nil {
		t.Fatal(err)
	}
	// Escolhe um jogador que não use o head 0 como head atual.
	var target HeadPlayerRow
	found := false
	for _, p := range cat.Players {
		if p.PID != 0 && p.PID != 0x05dd {
			target = p
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("nenhum jogador para testar troca")
	}
	req := []HeadSwapRequest{{PlayerIndex: target.PlayerIndex, SourcePID: 0}}
	text, err := svc.HeadSwapInstructions(req)
	if err != nil {
		t.Fatalf("HeadSwapInstructions: %v", err)
	}
	if !strings.HasPrefix(text, "# Instruções para troca de heads 3D") {
		t.Fatalf("cabeçalho inesperado: %q", text[:minInt(len(text), 60)])
	}
	if !strings.Contains(text, `copy heads\head0000.big heads\head`+hex4(target.PID)+`.big`) {
		t.Fatalf("instrução de cópia ausente:\n%s", text)
	}
	// Deve ser idêntico ao golden diferencial de BuildHeadSwapInstructions.
	pairs := [][2]int{{0, target.PID}}
	if codec.BuildHeadSwapInstructions(pairs) != text {
		t.Fatalf("texto diverge de codec.BuildHeadSwapInstructions")
	}

	if _, err := svc.HeadSwapInstructions(nil); err == nil {
		t.Fatalf("lista vazia deveria falhar")
	}
	if _, err := svc.HeadSwapInstructions([]HeadSwapRequest{{PlayerIndex: target.PlayerIndex, SourcePID: target.PID}}); err == nil {
		t.Fatalf("troca para o próprio head deveria falhar")
	}
	if _, err := svc.HeadSwapInstructions([]HeadSwapRequest{{PlayerIndex: target.PlayerIndex, SourcePID: 0x1234}}); err == nil {
		t.Fatalf("origem inexistente deveria falhar")
	}
	if _, err := svc.HeadSwapInstructions([]HeadSwapRequest{{PlayerIndex: -5, SourcePID: 0}}); err == nil {
		t.Fatalf("jogador inexistente deveria falhar")
	}
	if _, err := svc.HeadSwapInstructions([]HeadSwapRequest{req[0], req[0]}); err == nil {
		t.Fatalf("jogador duplicado deveria falhar")
	}
}

func hex4(v int) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[(v>>12)&0xf], digits[(v>>8)&0xf], digits[(v>>4)&0xf], digits[v&0xf]})
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
