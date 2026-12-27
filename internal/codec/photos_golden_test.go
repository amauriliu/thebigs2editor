package codec

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type goldenPhotos struct {
	Archive struct {
		Size           int    `json:"size"`
		SourceSHA256   string `json:"source_sha256"`
		Count          int    `json:"count"`
		EntriesSHA256  string `json:"entries_sha256"`
		RawSHA256      string `json:"raw_sha256"`
		StartAlignment int    `json:"start_alignment"`
		Alignment      int    `json:"alignment"`
		FirstName      string `json:"first_name"`
		LastName       string `json:"last_name"`
	} `json:"archive"`
	DecodeCases []struct {
		PID         int    `json:"pid"`
		Name        string `json:"name"`
		HeaderHex   string `json:"header_hex"`
		TexSHA256   string `json:"tex_sha256"`
		RGBA256     string `json:"rgba_sha256"`
		AlphaUnique int    `json:"alpha_unique"`
	} `json:"decode_cases"`
	HasCases []struct {
		PID  int    `json:"pid"`
		Has  bool   `json:"has"`
		Name string `json:"name"`
	} `json:"has_cases"`
	BuildCases []struct {
		Name         string `json:"name"`
		Replacements []struct {
			PID       int `json:"pid"`
			RGBAStart int `json:"rgba_start"`
			RGBAStep  int `json:"rgba_step"`
		} `json:"replacements"`
		Changed []struct {
			PID            int    `json:"pid"`
			Name           string `json:"name"`
			HeaderHex      string `json:"header_hex"`
			BCTSHA256      string `json:"bct_sha256"`
			DecodedRGBA256 string `json:"decoded_rgba_sha256"`
			AlphaUnique    int    `json:"decoded_rgba_alpha_unique"`
		} `json:"changed"`
		ExpectedCount            int      `json:"expected_count"`
		ExpectedFirstEntry       string   `json:"expected_first_entry"`
		ExpectedLastEntry        string   `json:"expected_last_entry"`
		NewNames                 []string `json:"new_names"`
		KeptUnchanged            int      `json:"kept_unchanged"`
		CandidateStartAlignment  int      `json:"candidate_start_alignment"`
		CandidateAlignment       int      `json:"candidate_alignment"`
		CandidateHeaderDataStart int      `json:"candidate_header_data_start"`
	} `json:"build_cases"`
}

func alphaUnique(rgba []byte) int {
	seen := make(map[byte]bool)
	for i := 3; i < len(rgba); i += 4 {
		seen[rgba[i]] = true
	}
	return len(seen)
}

func TestGoldenPhotos(t *testing.T) {
	var g goldenPhotos
	readGoldenJSON(t, "photos.json", &g)

	raw, err := os.ReadFile(filepath.Join(goldenDir, "data", "frontend", "photos.big"))
	skipIfGoldenMissing(t, err)
	if len(raw) != g.Archive.Size || Sha256Hex(raw) != g.Archive.SourceSHA256 {
		t.Fatalf("photos.big divergente: len=%d sha=%s", len(raw), Sha256Hex(raw))
	}
	arch, err := ParsePhotoArchive(raw)
	if err != nil {
		t.Fatalf("ParsePhotoArchive: %v", err)
	}
	if len(arch.Entries) != g.Archive.Count {
		t.Fatalf("count %d != %d", len(arch.Entries), g.Archive.Count)
	}
	if arch.Entries[0].Name != g.Archive.FirstName || arch.Entries[len(arch.Entries)-1].Name != g.Archive.LastName {
		t.Fatalf("primeira/última entrada divergentes: %s / %s",
			arch.Entries[0].Name, arch.Entries[len(arch.Entries)-1].Name)
	}
	entryRows := make([]string, len(arch.Entries))
	rawRows := make([]string, len(arch.Entries))
	for i, e := range arch.Entries {
		entryRows[i] = e.Name + "|" + strconv.Itoa(e.NameOffset) + "|" +
			strconv.Itoa(e.CompressedSize) + "|" + strconv.Itoa(e.DataOffset) + "|" +
			strconv.FormatUint(uint64(e.FileFormat), 10) + "|" + strconv.FormatUint(uint64(e.Mips), 10)
		pid, _ := strconv.Atoi(e.Name[4:8])
		entryRaw, err := arch.Raw(pid)
		if err != nil {
			t.Fatalf("Raw(%d): %v", pid, err)
		}
		rawRows[i] = e.Name + "|" + Sha256Hex(entryRaw)
	}
	if got := Sha256Hex([]byte(strings.Join(entryRows, "\n"))); got != g.Archive.EntriesSHA256 {
		t.Fatalf("hash das entradas divergente: %s != %s", got, g.Archive.EntriesSHA256)
	}
	if got := Sha256Hex([]byte(strings.Join(rawRows, "\n"))); got != g.Archive.RawSHA256 {
		t.Fatalf("hash dos raws divergente: %s != %s", got, g.Archive.RawSHA256)
	}
	headerDataStart := int(binary.LittleEndian.Uint32(raw[4:8]))
	sa, ok := InferStartAlignment(headerDataStart, arch.Entries[0].DataOffset)
	if !ok || sa != g.Archive.StartAlignment {
		t.Fatalf("start alignment %d != %d", sa, g.Archive.StartAlignment)
	}
	pairs := make([][2]int, len(arch.Entries))
	for i, e := range arch.Entries {
		pairs[i] = [2]int{e.DataOffset, e.CompressedSize}
	}
	if got := InferContainerAlignment(pairs, sa); got != g.Archive.Alignment {
		t.Fatalf("alignment %d != %d", got, g.Archive.Alignment)
	}

	for _, c := range g.DecodeCases {
		name, err := PhotoName(c.PID)
		if err != nil || name != c.Name {
			t.Fatalf("PhotoName(%d)=%q,%v esperado %q", c.PID, name, err, c.Name)
		}
		tex, err := arch.Tex(c.PID)
		if err != nil {
			t.Fatalf("Tex(%d): %v", c.PID, err)
		}
		if got := hex.EncodeToString(tex[:BCTHeader]); got != c.HeaderHex {
			t.Fatalf("pid %d header %s != %s", c.PID, got, c.HeaderHex)
		}
		if got := Sha256Hex(tex); got != c.TexSHA256 {
			t.Fatalf("pid %d tex sha %s != %s", c.PID, got, c.TexSHA256)
		}
		rgba, err := arch.Decode(c.PID)
		if err != nil {
			t.Fatalf("Decode(%d): %v", c.PID, err)
		}
		if got := Sha256Hex(rgba); got != c.RGBA256 {
			t.Fatalf("pid %d rgba sha %s != %s", c.PID, got, c.RGBA256)
		}
		if got := alphaUnique(rgba); got != c.AlphaUnique {
			t.Fatalf("pid %d alpha unique %d != %d", c.PID, got, c.AlphaUnique)
		}
	}
	for _, c := range g.HasCases {
		name, err := PhotoName(c.PID)
		if err != nil || name != c.Name {
			t.Fatalf("PhotoName(%d)=%q,%v esperado %q", c.PID, name, err, c.Name)
		}
		if got := arch.Has(c.PID); got != c.Has {
			t.Fatalf("Has(%d)=%v esperado %v", c.PID, got, c.Has)
		}
	}

	for _, bc := range g.BuildCases {
		t.Run(bc.Name, func(t *testing.T) {
			reps := make([]PhotoReplacement, len(bc.Replacements))
			replacementMap := make(map[int][]byte, len(bc.Replacements))
			for i, r := range bc.Replacements {
				rgba := patternBytes(r.RGBAStart, r.RGBAStep, PhotoTexels*4)
				reps[i] = PhotoReplacement{PID: r.PID, RGBA: rgba}
				replacementMap[r.PID] = rgba
			}
			candidate, err := BuildWithPhotosOrdered(arch, reps)
			if err != nil {
				t.Fatalf("BuildWithPhotosOrdered: %v", err)
			}
			byMap, err := BuildWithPhotos(arch, replacementMap)
			if err != nil {
				t.Fatalf("BuildWithPhotos: %v", err)
			}
			if !bytes.Equal(candidate, byMap) {
				t.Fatalf("BuildWithPhotos (map) divergiu de Ordered")
			}
			rebuilt, err := ParsePhotoArchive(candidate)
			if err != nil {
				t.Fatalf("ParsePhotoArchive candidato: %v", err)
			}
			if len(rebuilt.Entries) != bc.ExpectedCount {
				t.Fatalf("count %d != %d", len(rebuilt.Entries), bc.ExpectedCount)
			}
			if rebuilt.Entries[0].Name != bc.ExpectedFirstEntry ||
				rebuilt.Entries[len(rebuilt.Entries)-1].Name != bc.ExpectedLastEntry {
				t.Fatalf("primeira/última entrada divergentes")
			}
			if got := int(binary.LittleEndian.Uint32(candidate[4:8])); got != bc.CandidateHeaderDataStart {
				t.Fatalf("header_data_start %d != %d", got, bc.CandidateHeaderDataStart)
			}
			candSA, ok := InferStartAlignment(bc.CandidateHeaderDataStart, rebuilt.Entries[0].DataOffset)
			if !ok || candSA != bc.CandidateStartAlignment {
				t.Fatalf("candidate start alignment %d != %d", candSA, bc.CandidateStartAlignment)
			}
			candPairs := make([][2]int, len(rebuilt.Entries))
			for i, e := range rebuilt.Entries {
				candPairs[i] = [2]int{e.DataOffset, e.CompressedSize}
			}
			if got := InferContainerAlignment(candPairs, candSA); got != bc.CandidateAlignment {
				t.Fatalf("candidate alignment %d != %d", got, bc.CandidateAlignment)
			}
			changedNames := make(map[string]bool)
			newNames := make([]string, 0)
			for _, ch := range bc.Changed {
				name, _ := PhotoName(ch.PID)
				if name != ch.Name {
					t.Fatalf("nome divergente %s != %s", name, ch.Name)
				}
				changedNames[ch.Name] = true
				if !arch.Has(ch.PID) {
					newNames = append(newNames, ch.Name)
				}
				tex, err := rebuilt.Tex(ch.PID)
				if err != nil {
					t.Fatalf("Tex(%d) candidato: %v", ch.PID, err)
				}
				if got := hex.EncodeToString(tex[:BCTHeader]); got != ch.HeaderHex {
					t.Fatalf("pid %d header %s != %s", ch.PID, got, ch.HeaderHex)
				}
				if got := Sha256Hex(tex); got != ch.BCTSHA256 {
					t.Fatalf("pid %d bct sha %s != %s", ch.PID, got, ch.BCTSHA256)
				}
				rgba, err := rebuilt.Decode(ch.PID)
				if err != nil {
					t.Fatalf("Decode(%d) candidato: %v", ch.PID, err)
				}
				if got := Sha256Hex(rgba); got != ch.DecodedRGBA256 {
					t.Fatalf("pid %d rgba sha %s != %s", ch.PID, got, ch.DecodedRGBA256)
				}
				if got := alphaUnique(rgba); got != ch.AlphaUnique {
					t.Fatalf("pid %d alpha unique %d != %d", ch.PID, got, ch.AlphaUnique)
				}
			}
			if strings.Join(newNames, ",") != strings.Join(bc.NewNames, ",") {
				t.Fatalf("new_names %v != %v", newNames, bc.NewNames)
			}
			kept := 0
			for _, e := range arch.Entries {
				if changedNames[e.Name] {
					continue
				}
				pid, _ := strconv.Atoi(e.Name[4:8])
				origRaw, err := arch.Raw(pid)
				if err != nil {
					t.Fatalf("Raw original(%d): %v", pid, err)
				}
				candRaw, err := rebuilt.Raw(pid)
				if err != nil {
					t.Fatalf("Raw candidato(%d): %v", pid, err)
				}
				if !bytes.Equal(origRaw, candRaw) {
					t.Fatalf("entrada não substituída %s não foi preservada", e.Name)
				}
				kept++
			}
			if kept != bc.KeptUnchanged {
				t.Fatalf("kept_unchanged %d != %d", kept, bc.KeptUnchanged)
			}
		})
	}
}
