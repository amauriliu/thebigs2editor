package codec

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type goldenAudioEntry struct {
	Name           string `json:"name"`
	NameOffset     int    `json:"name_offset"`
	CompressedSize int    `json:"compressed_size"`
	DataOffset     int    `json:"data_offset"`
	FileFormat     uint32 `json:"file_format"`
	Mips           uint32 `json:"mips"`
	SampleRate     int    `json:"sample_rate"`
	Channels       int    `json:"channels"`
	DurationMS     int    `json:"duration_ms"`
}

type goldenAudioBank struct {
	Size            int                `json:"size"`
	SHA256          string             `json:"sha256"`
	IdentitySHA256  string             `json:"identity_sha256"`
	DefaultChannels int                `json:"default_channels"`
	Entries         []goldenAudioEntry `json:"entries"`
}

type goldenAudioWrap struct {
	Size          int    `json:"size"`
	Channels      int    `json:"channels"`
	SampleRate    int    `json:"sample_rate"`
	Seed          int    `json:"seed"`
	RawSHA256     string `json:"raw_sha256"`
	WrappedSize   int    `json:"wrapped_size"`
	WrappedSHA256 string `json:"wrapped_sha256"`
	WrappedHead   string `json:"wrapped_head_hex"`
	RIFF          bool   `json:"riff_passthrough"`
}

type goldenAudioWav struct {
	File       string `json:"file"`
	Size       int    `json:"size"`
	SHA256     string `json:"sha256"`
	SampleRate int    `json:"sample_rate"`
	Channels   int    `json:"channels"`
	Usable     bool   `json:"usable"`
}

type goldenAudioReference struct {
	Source   string `json:"source"`
	Object   string `json:"object"`
	Property string `json:"property"`
	Value    string `json:"value"`
}

type goldenAudioQuery struct {
	Query string                 `json:"query"`
	Count int                    `json:"count"`
	First []goldenAudioReference `json:"first"`
}

type goldenAudioMaps struct {
	File            string `json:"file"`
	Size            int    `json:"size"`
	SHA256          string `json:"sha256"`
	Blocks          int    `json:"blocks"`
	Props           int    `json:"props"`
	CanonicalSHA256 string `json:"canonical_sha256"`
}

type goldenAudio struct {
	XMASampleRate int                        `json:"xma_sample_rate"`
	Banks         map[string]goldenAudioBank `json:"banks"`
	Rebuild       struct {
		Bank         string `json:"bank"`
		Replacements []struct {
			Entry string `json:"entry"`
			Size  int    `json:"size"`
			Seed  int    `json:"seed"`
		} `json:"replacements"`
		Added []struct {
			Entry string `json:"entry"`
			Size  int    `json:"size"`
			Seed  int    `json:"seed"`
		} `json:"added"`
		CandidateSize   int    `json:"candidate_size"`
		CandidateSHA256 string `json:"candidate_sha256"`
		Entries         []struct {
			Name           string `json:"name"`
			CompressedSize int    `json:"compressed_size"`
			DataOffset     int    `json:"data_offset"`
			FileFormat     uint32 `json:"file_format"`
			Mips           uint32 `json:"mips"`
		} `json:"entries"`
	} `json:"rebuild"`
	Wrap       []goldenAudioWrap  `json:"wrap"`
	Wav        []goldenAudioWav   `json:"wav"`
	Scenegraph goldenAudioMaps    `json:"scenegraph"`
	Emitters   goldenAudioMaps    `json:"emitters"`
	References []goldenAudioQuery `json:"references"`
}

func loadGoldenAudio(t *testing.T) (goldenAudio, string) {
	t.Helper()
	base := filepath.Join("..", "..", "golden")
	raw, err := os.ReadFile(filepath.Join(base, "audio.json"))
	skipIfGoldenMissing(t, err)
	var g goldenAudio
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("parse audio.json: %v", err)
	}
	return g, base
}

func audioPattern(size, seed int) []byte {
	out := make([]byte, size)
	for i := range out {
		out[i] = byte((i*37 + seed) & 0xFF)
	}
	return out
}

func goldenAudioEntries(entries []AudioEntry) []goldenAudioEntry {
	out := make([]goldenAudioEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, goldenAudioEntry{
			Name:           e.Name,
			NameOffset:     e.NameOffset,
			CompressedSize: e.CompressedSize,
			DataOffset:     e.DataOffset,
			FileFormat:     e.FileFormat,
			Mips:           e.Mips,
			SampleRate:     e.SampleRate,
			Channels:       e.Channels,
			DurationMS:     e.DurationMS,
		})
	}
	return out
}

func TestGoldenAudioSyntheticBanks(t *testing.T) {
	g, base := loadGoldenAudio(t)
	if g.XMASampleRate != XMASampleRate {
		t.Fatalf("taxa XMA golden = %d, Go = %d", g.XMASampleRate, XMASampleRate)
	}
	if len(g.Banks) != 6 {
		t.Fatalf("bancos sintéticos = %d, esperado 6", len(g.Banks))
	}
	for filename, want := range g.Banks {
		path := filepath.Join(base, "data", "audio", "banks", filename)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", filename, err)
		}
		if len(raw) != want.Size || Sha256Hex(raw) != want.SHA256 {
			t.Fatalf("%s: %d bytes sha %s, golden %d/%s", filename, len(raw), Sha256Hex(raw), want.Size, want.SHA256)
		}
		archive, err := LoadAudio(path)
		if err != nil {
			t.Fatalf("%s: LoadAudio: %v", filename, err)
		}
		if archive.DefaultChannels != want.DefaultChannels {
			t.Fatalf("%s: canais padrão = %d, esperado %d", filename, archive.DefaultChannels, want.DefaultChannels)
		}
		gotEntries := goldenAudioEntries(archive.Entries)
		if !reflect.DeepEqual(gotEntries, want.Entries) {
			t.Fatalf("%s: entradas divergentes\n got %+v\nwant %+v", filename, gotEntries, want.Entries)
		}
		identity, err := archive.BuildWithReplacements(map[string][]byte{})
		if err != nil {
			t.Fatalf("%s: build vazio: %v", filename, err)
		}
		if !bytes.Equal(identity, raw) || Sha256Hex(identity) != want.IdentitySHA256 {
			t.Fatalf("%s: rebuild vazio não é byte-idêntico (sha %s, esperado %s)", filename, Sha256Hex(identity), want.IdentitySHA256)
		}
	}
}

func TestGoldenAudioRebuildWithReplacements(t *testing.T) {
	g, base := loadGoldenAudio(t)
	path := filepath.Join(base, "data", "audio", "banks", g.Rebuild.Bank)
	archive, err := LoadAudio(path)
	if err != nil {
		t.Fatal(err)
	}
	replacements := map[string][]byte{}
	for _, item := range g.Rebuild.Replacements {
		replacements[item.Entry] = audioPattern(item.Size, item.Seed)
	}
	for _, item := range g.Rebuild.Added {
		replacements[item.Entry] = audioPattern(item.Size, item.Seed)
	}
	candidate, err := archive.BuildWithReplacements(replacements)
	if err != nil {
		t.Fatalf("BuildWithReplacements: %v", err)
	}
	if len(candidate) != g.Rebuild.CandidateSize || Sha256Hex(candidate) != g.Rebuild.CandidateSHA256 {
		t.Fatalf("candidato = %d bytes sha %s, esperado %d/%s", len(candidate), Sha256Hex(candidate),
			g.Rebuild.CandidateSize, g.Rebuild.CandidateSHA256)
	}
	parsed, err := ParseAudioArchive(path, candidate)
	if err != nil {
		t.Fatalf("reparse do candidato: %v", err)
	}
	if len(parsed.Entries) != len(g.Rebuild.Entries) {
		t.Fatalf("entradas do candidato = %d, esperado %d", len(parsed.Entries), len(g.Rebuild.Entries))
	}
	for i, want := range g.Rebuild.Entries {
		got := parsed.Entries[i]
		if got.Name != want.Name || got.CompressedSize != want.CompressedSize ||
			got.DataOffset != want.DataOffset || got.FileFormat != want.FileFormat || got.Mips != want.Mips {
			t.Fatalf("entrada %d = %+v, esperado %+v", i, got, want)
		}
	}
	raw, ok := parsed.GetRaw("23536.xma")
	if !ok || !bytes.Equal(raw, replacements["23536.xma"]) {
		t.Fatalf("GetRaw da faixa substituída divergiu")
	}
	added, ok := parsed.GetRaw("99998.xma")
	if !ok || !bytes.Equal(added, replacements["99998.xma"]) {
		t.Fatalf("GetRaw da faixa adicionada divergiu")
	}
}

func TestGoldenAudioWrapXMA(t *testing.T) {
	g, base := loadGoldenAudio(t)
	for _, c := range g.Wrap {
		var raw []byte
		if c.RIFF {
			// O caso RIFF usa exatamente a entrada WAV embutida em annoname.big.
			archive, err := LoadAudio(filepath.Join(base, "data", "audio", "banks", "annoname.big"))
			if err != nil {
				t.Fatal(err)
			}
			raw, _ = archive.GetRaw("90000.wav")
		} else {
			raw = audioPattern(c.Size, c.Seed)
		}
		if Sha256Hex(raw) != c.RawSHA256 {
			t.Fatalf("raw do caso %d/%d divergiu", c.Size, c.Seed)
		}
		wrapped, err := WrapXMAWav(raw, c.Channels, c.SampleRate)
		if err != nil {
			t.Fatalf("WrapXMAWav(%d,%d): %v", c.Size, c.Channels, err)
		}
		if len(wrapped) != c.WrappedSize || Sha256Hex(wrapped) != c.WrappedSHA256 {
			t.Fatalf("wrapper %d/%d = %d bytes sha %s, esperado %d/%s", c.Size, c.Channels,
				len(wrapped), Sha256Hex(wrapped), c.WrappedSize, c.WrappedSHA256)
		}
		head := wrapped
		if len(head) > 64 {
			head = head[:64]
		}
		if hex.EncodeToString(head) != c.WrappedHead {
			t.Fatalf("cabeçalho do wrapper %d/%d divergiu", c.Size, c.Channels)
		}
	}
}

func TestGoldenAudioWavInfoAndUsable(t *testing.T) {
	g, base := loadGoldenAudio(t)
	for _, c := range g.Wav {
		path := filepath.Join(base, "data", "audio", "wav", c.File)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) != c.Size || Sha256Hex(raw) != c.SHA256 {
			t.Fatalf("%s: bytes divergentes", c.File)
		}
		rate, channels := WavInfo(raw)
		if rate != c.SampleRate || channels != c.Channels {
			t.Fatalf("%s: WavInfo = %d/%d, esperado %d/%d", c.File, rate, channels, c.SampleRate, c.Channels)
		}
		if got := WavIsUsable(path); got != c.Usable {
			t.Fatalf("%s: WavIsUsable = %v, esperado %v", c.File, got, c.Usable)
		}
	}
}

func canonicalNamedBlocks(blocks *NamedBlocks) []byte {
	var out bytes.Buffer
	for _, block := range blocks.Blocks {
		out.WriteString("[" + block.Name + "]\n")
		for _, prop := range block.Props {
			out.WriteString(prop.Key + "=" + prop.Value + "\n")
		}
	}
	return out.Bytes()
}

func TestGoldenAudioScenegraphAndEmitters(t *testing.T) {
	g, base := loadGoldenAudio(t)
	sgPath := filepath.Join(base, "data", "audio", "scenegraph.txt")
	emPath := filepath.Join(base, "data", "audio", "emitters.txt")
	sgRaw, err := os.ReadFile(sgPath)
	if err != nil {
		t.Fatal(err)
	}
	emRaw, err := os.ReadFile(emPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(sgRaw) != g.Scenegraph.Size || Sha256Hex(sgRaw) != g.Scenegraph.SHA256 {
		t.Fatalf("scenegraph golden divergente")
	}
	if len(emRaw) != g.Emitters.Size || Sha256Hex(emRaw) != g.Emitters.SHA256 {
		t.Fatalf("emitters golden divergente")
	}
	sg, err := ParseScenegraph(sgPath)
	if err != nil {
		t.Fatal(err)
	}
	em, err := ParseEmitters(emPath)
	if err != nil {
		t.Fatal(err)
	}
	for label, pair := range map[string]struct {
		blocks *NamedBlocks
		want   goldenAudioMaps
	}{
		"scenegraph": {sg, g.Scenegraph},
		"emitters":   {em, g.Emitters},
	} {
		props := 0
		for _, block := range pair.blocks.Blocks {
			props += len(block.Props)
		}
		if len(pair.blocks.Blocks) != pair.want.Blocks || props != pair.want.Props {
			t.Fatalf("%s: %d blocos/%d props, esperado %d/%d", label, len(pair.blocks.Blocks), props,
				pair.want.Blocks, pair.want.Props)
		}
		if Sha256Hex(canonicalNamedBlocks(pair.blocks)) != pair.want.CanonicalSHA256 {
			t.Fatalf("%s: hash canônico divergente", label)
		}
	}
	for _, q := range g.References {
		refs := FindAudioReferences(sg, em, q.Query)
		if len(refs) != q.Count {
			t.Fatalf("consulta %q: %d referências, esperado %d", q.Query, len(refs), q.Count)
		}
		for i, want := range q.First {
			got := refs[i]
			if got.Source != want.Source || got.Object != want.Object || got.Property != want.Property || got.Value != want.Value {
				t.Fatalf("consulta %q[%d] = %+v, esperado %+v", q.Query, i, got, want)
			}
		}
	}
}

func TestAudioRejectsMalformedArchives(t *testing.T) {
	if _, err := ParseAudioArchive("music.big", []byte("curto")); err == nil {
		t.Fatal("arquivo curto deveria falhar")
	}
	bad := make([]byte, 24)
	if _, err := ParseAudioArchive("music.big", bad); err == nil {
		t.Fatal("assinatura inválida deveria falhar")
	}
	if _, err := WrapXMAWav(nil, 2, XMASampleRate); err == nil {
		t.Fatal("XMA vazio deveria falhar")
	}
	if _, ok := (&AudioArchive{}).GetRaw("x"); ok {
		t.Fatal("GetRaw em arquivo vazio deveria falhar")
	}
}

func TestGoldenAudioRealBankMetadata(t *testing.T) {
	audioDir := os.Getenv("TB2_AUDIO_DIR")
	if audioDir == "" {
		t.Skip("defina TB2_AUDIO_DIR para validar os seis bancos reais")
	}
	base := filepath.Join("..", "..", "golden")
	raw, err := os.ReadFile(filepath.Join(base, "audio_real.json"))
	skipIfGoldenMissing(t, err)
	var golden struct {
		Banks map[string]goldenAudioBank `json:"banks"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Banks) != 6 {
		t.Fatalf("bancos reais no golden = %d, esperado 6", len(golden.Banks))
	}
	for filename, want := range golden.Banks {
		path := filepath.Join(audioDir, filename)
		archive, err := LoadAudio(path)
		if err != nil {
			t.Fatalf("%s: %v", filename, err)
		}
		if len(archive.Data) != want.Size || Sha256Hex(archive.Data) != want.SHA256 {
			t.Fatalf("%s: bytes reais divergem do golden", filename)
		}
		if archive.DefaultChannels != want.DefaultChannels {
			t.Fatalf("%s: canais padrão = %d, esperado %d", filename, archive.DefaultChannels, want.DefaultChannels)
		}
		if got := goldenAudioEntries(archive.Entries); !reflect.DeepEqual(got, want.Entries) {
			t.Fatalf("%s: metadados das entradas divergem do golden", filename)
		}
	}
}
