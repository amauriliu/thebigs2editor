package codec

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type goldenHeads struct {
	FileTbl struct {
		SourceSHA256      string `json:"source_sha256"`
		Count             int    `json:"count"`
		EntriesSHA256     string `json:"entries_sha256"`
		HeadCount         int    `json:"head_count"`
		HeadEntriesSHA256 string `json:"head_entries_sha256"`
	} `json:"filetbl"`
	Mapping struct {
		SourceSHA256 string `json:"source_sha256"`
		Count        int    `json:"count"`
		RowsSHA256   string `json:"rows_sha256"`
	} `json:"mapping"`
	Files []struct {
		Key          string `json:"key"`
		Size         int    `json:"size"`
		SourceSHA256 string `json:"source_sha256"`
		Entries      []struct {
			Name           string `json:"name"`
			CompressedSize int    `json:"compressed_size"`
			DataOffset     int    `json:"data_offset"`
			FileFormat     uint32 `json:"file_format"`
			Mips           uint32 `json:"mips"`
			UsesPrefix     bool   `json:"uses_prefix"`
			RawSHA256      string `json:"raw_sha256"`
			BCTLen         int    `json:"bct_len"`
			HeaderHex      string `json:"header_hex"`
			Fmt            byte   `json:"fmt"`
			Width          int    `json:"width"`
			Height         int    `json:"height"`
			DecodedWidth   int    `json:"decoded_width"`
			DecodedHeight  int    `json:"decoded_height"`
			RGBA256        string `json:"rgba_sha256"`
		} `json:"entries"`
		StartAlignment int `json:"start_alignment"`
		Alignment      int `json:"alignment"`
		Repack         struct {
			Entry                    string `json:"entry"`
			RGBAStart                int    `json:"rgba_start"`
			RGBAStep                 int    `json:"rgba_step"`
			NewBCTLen                int    `json:"new_bct_len"`
			NewBCTSHA256             string `json:"new_bct_sha256"`
			CandidateCount           int    `json:"candidate_count"`
			CandidateHeaderDataStart int    `json:"candidate_header_data_start"`
			CandidateStartAlignment  int    `json:"candidate_start_alignment"`
			CandidateAlignment       int    `json:"candidate_alignment"`
			Untouched                map[string]struct {
				RawSHA256 string `json:"raw_sha256"`
				RawLen    int    `json:"raw_len"`
			} `json:"untouched"`
		} `json:"repack"`
	} `json:"files"`
	Synthetic struct {
		EncodeCases []struct {
			Name      string `json:"name"`
			HeaderHex string `json:"header_hex"`
			RGBAStart int    `json:"rgba_start"`
			RGBAStep  int    `json:"rgba_step"`
			KeepMips  *struct {
				Start  int `json:"start"`
				Step   int `json:"step"`
				Length int `json:"length"`
			} `json:"keep_mips"`
			ExpectedLen    int    `json:"expected_len"`
			ExpectedSHA256 string `json:"expected_sha256"`
			DecodedLen     int    `json:"decoded_len"`
			DecodedWidth   int    `json:"decoded_width"`
			DecodedHeight  int    `json:"decoded_height"`
			DecodedSHA256  string `json:"decoded_sha256"`
		} `json:"encode_cases"`
		SwapPairs        [][2]int `json:"swap_pairs"`
		SwapInstructions string   `json:"swap_instructions"`
	} `json:"synthetic"`
}

func TestGoldenHeadsFileTblAndMapping(t *testing.T) {
	var g goldenHeads
	readGoldenJSON(t, "heads.json", &g)

	ftBytes := readGoldenBytes(t, "system/filetbl.txt")
	if got := Sha256Hex(ftBytes); got != g.FileTbl.SourceSHA256 {
		t.Fatalf("sha do filetbl divergente: %s != %s", got, g.FileTbl.SourceSHA256)
	}
	entries := ParseFileTbl(ftBytes)
	if len(entries) != g.FileTbl.Count {
		t.Fatalf("filetbl count %d != %d", len(entries), g.FileTbl.Count)
	}
	rows := make([]string, len(entries))
	for i, e := range entries {
		rows[i] = strconv.Itoa(e.Index) + "|" + e.Filename + "|" +
			strconv.Itoa(e.Flags) + "|" + strconv.Itoa(e.Size) + "|" + strconv.Itoa(e.Offset)
	}
	if got := Sha256Hex([]byte(strings.Join(rows, "\n"))); got != g.FileTbl.EntriesSHA256 {
		t.Fatalf("hash das entradas do filetbl divergente: %s != %s", got, g.FileTbl.EntriesSHA256)
	}

	heads := FindHeadEntries(entries)
	if len(heads) != g.FileTbl.HeadCount {
		t.Fatalf("heads count %d != %d", len(heads), g.FileTbl.HeadCount)
	}
	pids := make([]int, 0, len(heads))
	for pid := range heads {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	headRows := make([]string, 0, len(pids))
	for _, pid := range pids {
		h := heads[pid]
		headRows = append(headRows, strconv.Itoa(pid)+"|"+h.HeadFile+"|"+h.TextureFile)
	}
	if got := Sha256Hex([]byte(strings.Join(headRows, "\n"))); got != g.FileTbl.HeadEntriesSHA256 {
		t.Fatalf("hash das entradas de head divergente: %s != %s", got, g.FileTbl.HeadEntriesSHA256)
	}

	playerBytes := readGoldenBytes(t, "players.bcd")
	if got := Sha256Hex(playerBytes); got != g.Mapping.SourceSHA256 {
		t.Fatalf("sha do players.bcd divergente: %s != %s", got, g.Mapping.SourceSHA256)
	}
	players, err := ParseDatabase(playerBytes)
	if err != nil {
		t.Fatalf("ParseDatabase: %v", err)
	}
	mapping := BuildPlayerHeadMapping(players, entries)
	if len(mapping) != g.Mapping.Count {
		t.Fatalf("mapping count %d != %d", len(mapping), g.Mapping.Count)
	}
	indices := make([]int, 0, len(mapping))
	for idx := range mapping {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	mapRows := make([]string, 0, len(indices))
	for _, idx := range indices {
		info := mapping[idx]
		has := "0"
		if info.HasHead {
			has = "1"
		}
		mapRows = append(mapRows, strconv.Itoa(idx)+"|"+strconv.Itoa(info.PID)+"|"+
			info.Name+"|"+has+"|"+info.HeadFile+"|"+info.TextureFile)
	}
	if got := Sha256Hex([]byte(strings.Join(mapRows, "\n"))); got != g.Mapping.RowsSHA256 {
		t.Fatalf("hash do mapeamento de heads divergente: %s != %s", got, g.Mapping.RowsSHA256)
	}

	want := BuildHeadSwapInstructions(g.Synthetic.SwapPairs)
	if want != g.Synthetic.SwapInstructions {
		t.Fatalf("instruções de troca divergentes:\n%s\n---\nesperado:\n%s", want, g.Synthetic.SwapInstructions)
	}
}

func TestGoldenHeadsTexFiles(t *testing.T) {
	var g goldenHeads
	readGoldenJSON(t, "heads.json", &g)
	for _, want := range g.Files {
		t.Run(want.Key, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(goldenDir, "data", "heads", want.Key))
			skipIfGoldenMissing(t, err)
			if len(data) != want.Size {
				t.Fatalf("tamanho %d != %d", len(data), want.Size)
			}
			if got := Sha256Hex(data); got != want.SourceSHA256 {
				t.Fatalf("sha do arquivo divergente: %s != %s", got, want.SourceSHA256)
			}
			entries, err := ParseHeadTex(data)
			if err != nil {
				t.Fatalf("ParseHeadTex: %v", err)
			}
			if len(entries) != len(want.Entries) {
				t.Fatalf("entradas %d != %d", len(entries), len(want.Entries))
			}
			for i, we := range want.Entries {
				e := entries[i]
				if e.Name != we.Name || e.CompressedSize != we.CompressedSize ||
					e.DataOffset != we.DataOffset || e.FileFormat != we.FileFormat || e.Mips != we.Mips {
					t.Fatalf("entrada %d divergente: %+v != %+v", i, e, we)
				}
				blob := data[e.DataOffset : e.DataOffset+e.CompressedSize]
				if got := !hasZlibSignature(blob, 0); got != we.UsesPrefix {
					t.Fatalf("entrada %s uses_prefix %v != %v", e.Name, got, we.UsesPrefix)
				}
				if got := Sha256Hex(blob); got != we.RawSHA256 {
					t.Fatalf("entrada %s raw sha %s != %s", e.Name, got, we.RawSHA256)
				}
				tex, err := LoadTexEntry(data, e)
				if err != nil {
					t.Fatalf("LoadTexEntry %s: %v", e.Name, err)
				}
				if len(tex) != we.BCTLen {
					t.Fatalf("entrada %s bct len %d != %d", e.Name, len(tex), we.BCTLen)
				}
				if got := hex.EncodeToString(tex[:TexHeaderSize]); got != we.HeaderHex {
					t.Fatalf("entrada %s header %s != %s", e.Name, got, we.HeaderHex)
				}
				if tex[3] != we.Fmt || int(binary.BigEndian.Uint16(tex[4:6])) != we.Width ||
					int(binary.BigEndian.Uint16(tex[6:8])) != we.Height {
					t.Fatalf("entrada %s cabeçalho BCT divergente", e.Name)
				}
				rgba, w, h, err := DecodeHeadBCT(tex)
				if err != nil {
					t.Fatalf("DecodeHeadBCT %s: %v", e.Name, err)
				}
				if w != we.DecodedWidth || h != we.DecodedHeight {
					t.Fatalf("entrada %s dims %dx%d != %dx%d", e.Name, w, h, we.DecodedWidth, we.DecodedHeight)
				}
				if got := Sha256Hex(rgba); got != we.RGBA256 {
					t.Fatalf("entrada %s rgba sha %s != %s", e.Name, got, we.RGBA256)
				}
			}

			headerDataStart := int(binary.LittleEndian.Uint32(data[4:8]))
			sa, ok := InferStartAlignment(headerDataStart, entries[0].DataOffset)
			if !ok || sa != want.StartAlignment {
				t.Fatalf("start alignment %d (ok=%v) != %d", sa, ok, want.StartAlignment)
			}
			pairs := make([][2]int, len(entries))
			for i, e := range entries {
				pairs[i] = [2]int{e.DataOffset, e.CompressedSize}
			}
			if got := InferContainerAlignment(pairs, sa); got != want.Alignment {
				t.Fatalf("alignment %d != %d", got, want.Alignment)
			}

			// Repack: re-encoda cm com RGBA padrão mantendo a cadeia de mips.
			rep := want.Repack
			cmEntry, ok := FindTexEntry(entries, rep.Entry)
			if !ok {
				t.Fatalf("entrada %s não encontrada", rep.Entry)
			}
			origTex, err := LoadTexEntry(data, cmEntry)
			if err != nil {
				t.Fatalf("LoadTexEntry cm: %v", err)
			}
			regWidth := int(binary.BigEndian.Uint16(origTex[4:6]))
			regHeight := int(binary.BigEndian.Uint16(origTex[6:8]))
			rgba := patternBytes(rep.RGBAStart, rep.RGBAStep, regWidth*regHeight*4)
			newBCT, err := EncodeHeadBCT(rgba, origTex[:TexHeaderSize], origTex[TexHeaderSize:])
			if err != nil {
				t.Fatalf("EncodeHeadBCT: %v", err)
			}
			if len(newBCT) != rep.NewBCTLen {
				t.Fatalf("newBCT len %d != %d", len(newBCT), rep.NewBCTLen)
			}
			if got := Sha256Hex(newBCT); got != rep.NewBCTSHA256 {
				t.Fatalf("newBCT sha %s != %s", got, rep.NewBCTSHA256)
			}
			candidate, err := RepackHeadTex(data, map[string][]byte{cmEntry.Name: newBCT}, 0)
			if err != nil {
				t.Fatalf("RepackHeadTex: %v", err)
			}
			candEntries, err := ParseHeadTex(candidate)
			if err != nil {
				t.Fatalf("ParseHeadTex candidato: %v", err)
			}
			if len(candEntries) != rep.CandidateCount {
				t.Fatalf("candidate count %d != %d", len(candEntries), rep.CandidateCount)
			}
			if got := int(binary.LittleEndian.Uint32(candidate[4:8])); got != rep.CandidateHeaderDataStart {
				t.Fatalf("candidate header_data_start %d != %d", got, rep.CandidateHeaderDataStart)
			}
			candSA, ok := InferStartAlignment(rep.CandidateHeaderDataStart, candEntries[0].DataOffset)
			if !ok || candSA != rep.CandidateStartAlignment {
				t.Fatalf("candidate start alignment %d != %d", candSA, rep.CandidateStartAlignment)
			}
			candPairs := make([][2]int, len(candEntries))
			for i, e := range candEntries {
				candPairs[i] = [2]int{e.DataOffset, e.CompressedSize}
			}
			if got := InferContainerAlignment(candPairs, candSA); got != rep.CandidateAlignment {
				t.Fatalf("candidate alignment %d != %d", got, rep.CandidateAlignment)
			}
			candCM, ok := FindTexEntry(candEntries, cmEntry.Name)
			if !ok {
				t.Fatalf("entrada cm sumiu do candidato")
			}
			candTex, err := LoadTexEntry(candidate, candCM)
			if err != nil {
				t.Fatalf("LoadTexEntry candidato: %v", err)
			}
			if !bytes.Equal(candTex, newBCT) {
				t.Fatalf("BCT da entrada atualizada não confere")
			}
			// O padrão pseudo-aleatório não passa no limite de 128 do BC1
			// (save_head_texture valida imagens reais); aqui conferimos só a
			// estrutura e o roundtrip exato do BCT reempacotado.
			decoded, dw, dh, err := DecodeHeadBCT(candTex)
			if err != nil {
				t.Fatalf("DecodeHeadBCT candidato: %v", err)
			}
			if dw != regWidth || dh != regHeight || len(decoded) != regWidth*regHeight*4 {
				t.Fatalf("dimensões decodificadas divergentes: %dx%d", dw, dh)
			}
			for _, e := range entries {
				if e.Name == cmEntry.Name {
					continue
				}
				wantUntouched, ok := rep.Untouched[e.Name]
				if !ok {
					t.Fatalf("entrada %s não está em untouched", e.Name)
				}
				ce, ok := FindTexEntry(candEntries, e.Name)
				if !ok {
					t.Fatalf("entrada %s sumiu do candidato", e.Name)
				}
				origBlob := data[e.DataOffset : e.DataOffset+e.CompressedSize]
				candBlob := candidate[ce.DataOffset : ce.DataOffset+ce.CompressedSize]
				if !bytes.Equal(origBlob, candBlob) {
					t.Fatalf("entrada %s não preservada byte a byte", e.Name)
				}
				if len(candBlob) != wantUntouched.RawLen || Sha256Hex(candBlob) != wantUntouched.RawSHA256 {
					t.Fatalf("entrada %s untouched divergente", e.Name)
				}
			}
		})
	}
}

func TestGoldenHeadsSyntheticEncode(t *testing.T) {
	var g goldenHeads
	readGoldenJSON(t, "heads.json", &g)
	for _, c := range g.Synthetic.EncodeCases {
		t.Run(c.Name, func(t *testing.T) {
			header, err := hex.DecodeString(c.HeaderHex)
			if err != nil || len(header) != TexHeaderSize {
				t.Fatalf("header inválido: %v", err)
			}
			width := int(binary.BigEndian.Uint16(header[4:6]))
			height := int(binary.BigEndian.Uint16(header[6:8]))
			rgba := patternBytes(c.RGBAStart, c.RGBAStep, width*height*4)
			var keep []byte
			if c.KeepMips != nil {
				keep = patternBytes(c.KeepMips.Start, c.KeepMips.Step, c.KeepMips.Length)
			}
			bct, err := EncodeHeadBCT(rgba, header, keep)
			if err != nil {
				t.Fatalf("EncodeHeadBCT: %v", err)
			}
			if len(bct) != c.ExpectedLen || Sha256Hex(bct) != c.ExpectedSHA256 {
				t.Fatalf("bct divergente: len=%d sha=%s (esperado len=%d sha=%s)",
					len(bct), Sha256Hex(bct), c.ExpectedLen, c.ExpectedSHA256)
			}
			decoded, w, h, err := DecodeHeadBCT(bct)
			if err != nil {
				t.Fatalf("DecodeHeadBCT: %v", err)
			}
			if len(decoded) != c.DecodedLen || w != c.DecodedWidth || h != c.DecodedHeight {
				t.Fatalf("decoded dims/len divergentes: %d %dx%d", len(decoded), w, h)
			}
			if got := Sha256Hex(decoded); got != c.DecodedSHA256 {
				t.Fatalf("decoded sha %s != %s", got, c.DecodedSHA256)
			}
		})
	}
}
