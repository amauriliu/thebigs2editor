package services

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"thebigs2editor/internal/codec"
)

func setupPhotosTemp(t *testing.T) (string, *EditorService) {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"database", "frontend"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for goldenRel, destRel := range map[string]string{
		"data/players.bcd":         "database/players.bcd",
		"data/frontend/photos.big": "frontend/photos.big",
	} {
		raw, err := os.ReadFile(goldenPath(strings.Split(goldenRel, "/")...))
		skipIfGoldenMissing(t, err)
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(destRel)), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewEditorService()
	if err := svc.SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	return dir, svc
}

func TestPhotosCatalog(t *testing.T) {
	_, svc := setupPhotosTemp(t)
	cat, err := svc.PhotosCatalog()
	if err != nil {
		t.Fatalf("PhotosCatalog: %v", err)
	}
	if cat.Rel != "frontend/photos.big" {
		t.Fatalf("rel inesperado: %q", cat.Rel)
	}
	if cat.Size != 11086409 {
		t.Fatalf("tamanho inesperado do archive: %d", cat.Size)
	}
	orig, err := os.ReadFile(goldenPath("data", "frontend", "photos.big"))
	skipIfGoldenMissing(t, err)
	if cat.SHA256 != codec.Sha256Hex(orig) || cat.Size != len(orig) {
		t.Fatalf("sha/tamanho do archive inesperados: %s/%d", cat.SHA256, cat.Size)
	}
	if cat.Count != 639 {
		t.Fatalf("esperado 639 entradas, veio %d", cat.Count)
	}
	if cat.PlayerCount != 705 || cat.WithPhoto != 633 || cat.Extras != 6 {
		t.Fatalf("contagens inesperadas: players=%d with=%d extras=%d", cat.PlayerCount, cat.WithPhoto, cat.Extras)
	}
	if len(cat.Rows) != 711 {
		t.Fatalf("esperado 711 linhas (705 jogadores + 6 extras), veio %d", len(cat.Rows))
	}
	var extras []int
	playerRows := 0
	withPhotoRows := 0
	for i, row := range cat.Rows {
		switch row.Kind {
		case "player":
			playerRows++
			if row.PlayerIndex < 0 || row.Name == "" {
				t.Fatalf("linha de jogador inválida: %+v", row)
			}
			wantEntry, _ := codec.PhotoName(row.PID)
			if row.Entry != wantEntry || row.Hex != "0x"+hex4(row.PID) {
				t.Fatalf("metadados de jogador inconsistentes: %+v", row)
			}
			if row.HasPhoto {
				withPhotoRows++
				if row.CompressedSize <= 0 || row.DataOffset <= 0 {
					t.Fatalf("foto existente sem tamanho/offset: %+v", row)
				}
			}
			if i > 0 && cat.Rows[i-1].Kind == "player" && cat.Rows[i-1].PlayerIndex > row.PlayerIndex {
				t.Fatalf("jogadores fora de ordem: %d antes de %d", cat.Rows[i-1].PlayerIndex, row.PlayerIndex)
			}
		case "extra":
			extras = append(extras, row.PID)
			if !row.HasPhoto || row.PlayerIndex != -1 || row.CompressedSize <= 0 {
				t.Fatalf("linha extra inválida: %+v", row)
			}
		default:
			t.Fatalf("kind desconhecido: %q", row.Kind)
		}
	}
	if playerRows != 705 || withPhotoRows != 633 {
		t.Fatalf("linhas de jogador inconsistentes: %d (com foto %d)", playerRows, withPhotoRows)
	}
	sort.Ints(extras)
	if !reflect.DeepEqual(extras, []int{0, 7944, 8090, 8107, 8159, 8175}) {
		t.Fatalf("PIDs extras inesperados: %v", extras)
	}
}

func TestPhotoPreviewAndHTTP(t *testing.T) {
	_, svc := setupPhotosTemp(t)
	pngData, err := svc.PhotoPreview(0, 80)
	if err != nil {
		t.Fatalf("PhotoPreview(0): %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		t.Fatalf("prévia não é PNG: %v", err)
	}
	if img.Bounds().Dx() != 80 || img.Bounds().Dy() != 80 {
		t.Fatalf("prévia 80px esperada, veio %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	again, err := svc.PhotoPreview(0, 80)
	if err != nil || !bytes.Equal(again, pngData) {
		t.Fatalf("cache de prévia divergente: %v", err)
	}
	if _, err := svc.PhotoPreview(1501, 80); err == nil {
		t.Fatalf("PID sem foto deveria falhar")
	}
	if _, err := svc.PhotoPreview(-1, 80); err == nil {
		t.Fatalf("PID inválido deveria falhar")
	}
	if _, err := svc.PhotoPreview(0, -1); err == nil {
		t.Fatalf("largura negativa deveria falhar")
	}

	server := httptest.NewServer(WrapAssetsHandler(svc, nil))
	defer server.Close()
	resp, err := http.Get(server.URL + "/api/photos/preview?pid=0&w=64")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status inesperado %d: %s", resp.StatusCode, body)
	}
	if resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("cabeçalhos inesperados: %v", resp.Header)
	}
	img, err = png.Decode(bytes.NewReader(body))
	if err != nil || img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
		t.Fatalf("PNG HTTP inválido: %v %v", err, img)
	}

	for _, tc := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodPost, "/api/photos/preview?pid=0", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/photos/preview", http.StatusBadRequest},
		{http.MethodGet, "/api/photos/preview?pid=xyz", http.StatusBadRequest},
		{http.MethodGet, "/api/photos/preview?pid=0&w=-3", http.StatusBadRequest},
		{http.MethodGet, "/api/photos/preview?pid=1501", http.StatusNotFound},
		{http.MethodGet, "/api/photos/other", http.StatusNotFound},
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

func makePhotoRGBA(pid int, clear bool) []byte {
	rgba := make([]byte, codec.PhotoTexels*4)
	if clear {
		return rgba
	}
	for y := 0; y < codec.PhotoHeight; y++ {
		for x := 0; x < codec.PhotoWidth; x++ {
			i := (y*codec.PhotoWidth + x) * 4
			rgba[i] = byte((x*3 + pid) & 0xff)
			rgba[i+1] = byte((y*5 + pid/3) & 0xff)
			rgba[i+2] = byte(((x ^ y) + pid) & 0xff)
			// Inclui transparência total e parcial (fundo transparente).
			rgba[i+3] = byte((x + y + pid) & 0xff)
		}
	}
	return rgba
}

func photoDataURL(t *testing.T, rgba []byte) string {
	t.Helper()
	pngData, err := encodePNG(rgba, codec.PhotoWidth, codec.PhotoHeight)
	if err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData)
}

func TestSavePhotosBatchBackupAndValidation(t *testing.T) {
	dir, svc := setupPhotosTemp(t)
	photosPath := filepath.Join(dir, "frontend", "photos.big")
	original, err := os.ReadFile(photosPath)
	if err != nil {
		t.Fatal(err)
	}
	origArch, err := codec.ParsePhotoArchive(original)
	if err != nil {
		t.Fatal(err)
	}
	origRaw0, err := origArch.Raw(0)
	if err != nil {
		t.Fatal(err)
	}
	origRaw5698, err := origArch.Raw(5698)
	if err != nil {
		t.Fatal(err)
	}

	rgbaA := makePhotoRGBA(5698, false)
	rgbaB := makePhotoRGBA(9001, false)
	rgbaC := makePhotoRGBA(7829, true)
	urlA := photoDataURL(t, rgbaA)
	urlB := photoDataURL(t, rgbaB)
	urlC := photoDataURL(t, rgbaC)

	// O upload passa por encodePNG/decodeImageRGBA; o esperado usa o mesmo RGBA
	// normalizado que o backend decodifica do data URL.
	norm := func(url string) []byte {
		raw, err := decodeBase64Image(url)
		if err != nil {
			t.Fatal(err)
		}
		rgba, w, h, err := decodeImageRGBA(raw)
		if err != nil || w != 256 || h != 256 {
			t.Fatalf("PNG de teste inválido: %v %dx%d", err, w, h)
		}
		return rgba
	}
	expectedCandidate, err := codec.BuildWithPhotos(origArch, map[int][]byte{
		5698: norm(urlA),
		9001: norm(urlB),
		7829: norm(urlC),
	})
	if err != nil {
		t.Fatalf("BuildWithPhotos: %v", err)
	}

	// Envia fora de ordem para conferir a ordenação dos PIDs no resultado.
	res, err := svc.SavePhotos([]PhotoUpload{
		{PID: 9001, DataURL: urlB},
		{PID: 7829, DataURL: urlC},
		{PID: 5698, DataURL: urlA},
	})
	if err != nil {
		t.Fatalf("SavePhotos: %v", err)
	}
	saved, err := os.ReadFile(photosPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, expectedCandidate) {
		t.Fatalf("photos.big gravado difere do candidato esperado (tam %d vs %d)", len(saved), len(expectedCandidate))
	}
	if res.Rel != "frontend/photos.big" || res.Size != len(expectedCandidate) || res.SHA256 != codec.Sha256Hex(expectedCandidate) {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if !reflect.DeepEqual(res.Saved, []int{5698, 7829, 9001}) {
		t.Fatalf("PIDs salvos inesperados: %v", res.Saved)
	}
	if !reflect.DeepEqual(res.SavedNames, []string{"phot5698.bct", "phot7829.bct", "phot9001.bct"}) {
		t.Fatalf("nomes salvos inesperados: %v", res.SavedNames)
	}
	if !reflect.DeepEqual(res.NewNames, []string{"phot9001.bct"}) {
		t.Fatalf("novos nomes inesperados: %v", res.NewNames)
	}
	backupBytes, err := os.ReadFile(res.Backup)
	if err != nil {
		t.Fatalf("backup não encontrado: %v", err)
	}
	if !bytes.Equal(backupBytes, original) {
		t.Fatalf("backup difere do photos.big original")
	}

	savedArch, err := codec.ParsePhotoArchive(saved)
	if err != nil {
		t.Fatalf("fotos salvas não reabrem: %v", err)
	}
	if len(savedArch.Entries) != 640 {
		t.Fatalf("esperado 640 entradas após adicionar 9001, veio %d", len(savedArch.Entries))
	}
	if !savedArch.Has(9001) || savedArch.Entries[len(savedArch.Entries)-1].Name != "phot9001.bct" {
		t.Fatalf("nova foto deveria ser anexada ao fim: última=%q", savedArch.Entries[len(savedArch.Entries)-1].Name)
	}
	// Fotos não alteradas precisam manter os bytes comprimidos originais.
	for _, pid := range []int{0, 1500, 5000} {
		if !origArch.Has(pid) {
			continue
		}
		a, _ := origArch.Raw(pid)
		b, _ := savedArch.Raw(pid)
		if !bytes.Equal(a, b) {
			t.Fatalf("bytes comprimidos da foto %d foram alterados", pid)
		}
	}
	if newRaw, _ := savedArch.Raw(0); !bytes.Equal(newRaw, origRaw0) {
		t.Fatalf("foto 0 mudou de bytes")
	}
	if newRaw5698, _ := savedArch.Raw(5698); bytes.Equal(newRaw5698, origRaw5698) {
		t.Fatalf("foto 5698 deveria ter sido regravada")
	}
	decodedC, err := savedArch.Decode(7829)
	if err != nil || len(decodedC) != codec.PhotoTexels*4 {
		t.Fatalf("foto limpa inválida: %v", err)
	}
	nonZero := false
	for i, v := range decodedC {
		if v != 0 {
			nonZero = true
			break
		}
		_ = i
	}
	if nonZero {
		t.Fatalf("foto limpa (RGBA zero) deveria decodificar toda transparente/preta")
	}
	decodedB, err := savedArch.Decode(9001)
	if err != nil || len(decodedB) != codec.PhotoTexels*4 {
		t.Fatalf("nova foto não decodifica: %v", err)
	}

	// O cache do serviço deve refletir o novo arquivo sem reiniciar.
	postCat, err := svc.PhotosCatalog()
	if err != nil {
		t.Fatalf("PhotosCatalog pós-gravação: %v", err)
	}
	if postCat.Count != 640 || postCat.WithPhoto != 633 || postCat.Extras != 7 || postCat.SHA256 != res.SHA256 {
		t.Fatalf("catálogo pós-gravação incoerente: count=%d with=%d extras=%d", postCat.Count, postCat.WithPhoto, postCat.Extras)
	}
	foundNew := false
	for _, row := range postCat.Rows {
		if row.Kind == "extra" && row.PID == 9001 && row.Entry == "phot9001.bct" {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("nova foto 9001 ausente do catálogo pós-gravação")
	}
	if _, err := svc.PhotoPreview(9001, 64); err != nil {
		t.Fatalf("prévia da nova foto deveria funcionar: %v", err)
	}
	if _, err := svc.PhotoPreview(7829, 64); err != nil {
		t.Fatalf("prévia da foto limpa deveria funcionar: %v", err)
	}

	// Erros de validação não podem modificar o arquivo.
	before := saved
	badUploads := []struct {
		name    string
		uploads []PhotoUpload
	}{
		{"vazio", nil},
		{"duplicado", []PhotoUpload{{PID: 9001, DataURL: urlB}, {PID: 9001, DataURL: urlB}}},
		{"pid inválido", []PhotoUpload{{PID: 70000, DataURL: urlB}}},
		{"pid negativo", []PhotoUpload{{PID: -1, DataURL: urlB}}},
		{"dataurl inválido", []PhotoUpload{{PID: 9001, DataURL: "data:image/png;base64,@@@"}}},
	}
	smallPNG, _ := encodePNG(make([]byte, 64*64*4), 64, 64)
	smallURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(smallPNG)
	if _, decW, decH, err := decodeImageRGBA(smallPNG); err != nil || decW != 64 || decH != 64 {
		t.Fatalf("PNG pequeno de teste inválido: %v", err)
	}
	badUploads = append(badUploads, struct {
		name    string
		uploads []PhotoUpload
	}{"dimensão errada", []PhotoUpload{{PID: 9001, DataURL: smallURL}}})
	// PNG de tamanho errado no mesmo data URL scheme
	for _, tc := range badUploads {
		if _, err := svc.SavePhotos(tc.uploads); err == nil {
			t.Fatalf("caso %q deveria falhar", tc.name)
		}
		now, _ := os.ReadFile(photosPath)
		if !bytes.Equal(now, before) {
			t.Fatalf("caso %q modificou photos.big após erro", tc.name)
		}
	}
}

func TestSavePhotosBatchPersistenceAcrossService(t *testing.T) {
	dir, svc := setupPhotosTemp(t)
	photosPath := filepath.Join(dir, "frontend", "photos.big")
	rgba := makePhotoRGBA(5698, false)
	if _, err := svc.SavePhotos([]PhotoUpload{{PID: 5698, DataURL: photoDataURL(t, rgba)}}); err != nil {
		t.Fatalf("SavePhotos: %v", err)
	}
	// Um novo serviço (sem cache) precisa reler o arquivo salvo.
	fresh := NewEditorService()
	if err := fresh.SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	cat, err := fresh.PhotosCatalog()
	if err != nil {
		t.Fatalf("PhotosCatalog (novo serviço): %v", err)
	}
	if cat.Count != 639 {
		t.Fatalf("contagem após substituição deveria permanecer 639, veio %d", cat.Count)
	}
	saved, _ := os.ReadFile(photosPath)
	if cat.SHA256 != codec.Sha256Hex(saved) {
		t.Fatalf("novo serviço não leu o arquivo salvo")
	}
}
