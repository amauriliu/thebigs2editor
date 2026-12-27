package codec

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func stockHeadTestHeader(fmtID byte, width, height int) []byte {
	header := make([]byte, TexHeaderSize)
	header[0], header[1], header[2], header[3] = 5, 1, 1, fmtID
	binary.BigEndian.PutUint16(header[4:6], uint16(width))
	binary.BigEndian.PutUint16(header[6:8], uint16(height))
	return header
}

func markStockHeadUsed(used []bool, fmtID byte, slots []headStockMipSlot) {
	for i := 0; i < 524288; i++ {
		used[i] = true
	}
	for _, slot := range slots {
		if fmtID == 2 {
			span := headTiledLevelSpan(slot.width, slot.width)
			for i := slot.offset; i < slot.offset+span; i++ {
				used[i] = true
			}
			continue
		}
		rowBytes := (slot.width / 4) * 8
		rows := slot.width / 4
		for row := 0; row < rows; row++ {
			start := slot.offset + row*slot.pitch
			for i := start; i < start+rowBytes; i++ {
				used[i] = true
			}
		}
	}
}

func decodeStockTestLevel(t *testing.T, payload []byte, fmtID byte, slot headStockMipSlot) []byte {
	t.Helper()
	width := slot.width
	rowBytes := (width / 4) * 8
	rows := width / 4
	linearPayload := make([]byte, width*width/2)
	if fmtID == 2 {
		for by := 0; by < rows; by++ {
			for bx := 0; bx < width/4; bx++ {
				src := TiledOffset(bx, by, width/4, 3)
				dst := (by*(width/4) + bx) * 8
				copy(linearPayload[dst:dst+8], payload[slot.offset+src:slot.offset+src+8])
			}
		}
	} else {
		for row := 0; row < rows; row++ {
			src := slot.offset + row*slot.pitch
			copy(linearPayload[row*rowBytes:(row+1)*rowBytes], payload[src:src+rowBytes])
		}
	}
	// Depois de desfazer swizzle/linhas, o nível é BC1 linear com swap16,
	// exatamente o que DecodeHeadBCT entende no formato 0.
	tex := make([]byte, TexHeaderSize+len(linearPayload))
	copy(tex[:TexHeaderSize], stockHeadTestHeader(0, width, width))
	copy(tex[TexHeaderSize:], linearPayload)
	decoded, w, h, err := DecodeHeadBCT(tex)
	if err != nil {
		t.Fatalf("DecodeHeadBCT nível %dx%d fmt %d: %v", width, width, fmtID, err)
	}
	if w != width || h != width {
		t.Fatalf("dimensões decodificadas %dx%d != %dx%d", w, h, width, width)
	}
	return decoded
}

func meanAbsRGBDiff(a, b []byte) float64 {
	if len(a) != len(b) {
		return math.Inf(1)
	}
	total := 0.0
	for i := 0; i+3 < len(a); i += 4 {
		for c := 0; c < 3; c++ {
			diff := int(a[i+c]) - int(b[i+c])
			if diff < 0 {
				diff = -diff
			}
			total += float64(diff)
		}
	}
	return total / float64(len(a)/4*3)
}

func assertStockHeadMipsFollowRGBA(t *testing.T, payload []byte, fmtID byte, rgba []byte) {
	t.Helper()
	slots, ok := headStockMipSlots[fmtID]
	if !ok {
		t.Fatalf("sem slots stock para fmt %d", fmtID)
	}
	expected := rgba
	width := 1024
	for level, slot := range slots {
		expected = downSampleHeadBox(expected, width, width)
		width /= 2
		decoded := decodeStockTestLevel(t, payload, fmtID, slot)
		diff := meanAbsRGBDiff(decoded, expected)
		t.Logf("L%d fmt %d %dx%d: diff médio RGB %.2f", level+1, fmtID, slot.width, slot.width, diff)
		if diff > 45 {
			t.Fatalf("L%d fmt %d: diff médio RGB %.2f > 45 (mip não segue o RGBA novo)", level+1, fmtID, diff)
		}
	}
}

func smoothStockTestRGBA(size int) []byte {
	out := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			i := (y*size + x) * 4
			out[i] = byte(x * 255 / (size - 1))
			out[i+1] = byte(y * 255 / (size - 1))
			out[i+2] = byte((x + y) * 127 / (size - 1))
			out[i+3] = 255
		}
	}
	return out
}

func TestHeadStockMipChain1024MatchesPythonOracle(t *testing.T) {
	// Mesmo padrão de bytes do golden (start=11, step=37), RGBA 1024².
	// Hashes calculados com o oráculo Python (codec.heads.encode_head_bct).
	rgba := patternBytes(11, 37, 1024*1024*4)
	cases := []struct {
		name   string
		fmtID  byte
		sha256 string
	}{
		{"fmt2", 2, "c62e92d7fb4088d790b4798aea19f718049b9366f81e8eadca70bc72cfa845ac"},
		{"fmt0", 0, "16122a88e03d3fc2ec87be8702bc1cd8902a6fe7d248b66aa97b5a8cd0489d60"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bct, err := EncodeHeadBCT(rgba, stockHeadTestHeader(tc.fmtID, 1024, 1024), nil)
			if err != nil {
				t.Fatalf("EncodeHeadBCT: %v", err)
			}
			if len(bct) != 720944 {
				t.Fatalf("tamanho do BCT = %d; esperado 720944 (48 + 720896)", len(bct))
			}
			if got := Sha256Hex(bct); got != tc.sha256 {
				t.Fatalf("SHA do BCT stock divergente do oráculo Python: %s != %s", got, tc.sha256)
			}
			payload := bct[TexHeaderSize:]
			used := make([]bool, len(payload))
			markStockHeadUsed(used, tc.fmtID, headStockMipSlots[tc.fmtID])
			for i, b := range payload {
				if !used[i] && b != 0 {
					t.Fatalf("padding stock não zerado no offset %d: %#02x", i, b)
				}
			}
			assertStockHeadMipsFollowRGBA(t, payload, tc.fmtID, rgba)
		})
	}
}

func TestSaveHeadTextureRegeneratesStockMips(t *testing.T) {
	// head05dd.tex = fmt 2 (tiled) e head0000.tex = fmt 0 (linear/pitch 256).
	for _, name := range []string{"head05dd.tex", "head0000.tex"} {
		t.Run(name, func(t *testing.T) {
			original := readGoldenBytes(t, "heads/"+name)
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, original, 0o644); err != nil {
				t.Fatal(err)
			}
			entries, err := ParseHeadTex(original)
			if err != nil {
				t.Fatalf("ParseHeadTex: %v", err)
			}
			cm, ok := FindTexEntry(entries, "head_cm")
			if !ok {
				t.Fatalf("head_cm ausente em %s", name)
			}
			rgba := smoothStockTestRGBA(1024)
			originalHash := Sha256Hex(original)
			backup, err := SaveHeadTexture(path, rgba, cm.Name, originalHash)
			if err != nil {
				t.Fatalf("SaveHeadTexture: %v", err)
			}
			backupBytes, err := os.ReadFile(backup)
			if err != nil || !bytes.Equal(backupBytes, original) {
				t.Fatalf("backup inválido: %v", err)
			}
			saved, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			savedEntries, err := ParseHeadTex(saved)
			if err != nil {
				t.Fatalf("ParseHeadTex salvo: %v", err)
			}
			if len(savedEntries) != len(entries) {
				t.Fatalf("quantidade de entradas mudou: %d -> %d", len(entries), len(savedEntries))
			}
			for i := range entries {
				if savedEntries[i].Name == cm.Name {
					continue
				}
				before := original[entries[i].DataOffset : entries[i].DataOffset+entries[i].CompressedSize]
				after := saved[savedEntries[i].DataOffset : savedEntries[i].DataOffset+savedEntries[i].CompressedSize]
				if !bytes.Equal(before, after) {
					t.Fatalf("entrada %s não foi preservada byte a byte", entries[i].Name)
				}
			}
			savedCM, ok := FindTexEntry(savedEntries, cm.Name)
			if !ok {
				t.Fatalf("head_cm sumiu do arquivo salvo")
			}
			bct, err := LoadTexEntry(saved, savedCM)
			if err != nil {
				t.Fatalf("LoadTexEntry salvo: %v", err)
			}
			header := bct[:TexHeaderSize]
			payload := bct[TexHeaderSize:]
			fmtID := header[3]
			if len(payload) != 720896 {
				t.Fatalf("payload salvo com %d bytes; esperado 720896", len(payload))
			}
			assertStockHeadMipsFollowRGBA(t, payload, fmtID, rgba)
		})
	}
}
