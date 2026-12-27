package codec

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type goldenBackgrounds struct {
	Archives  []goldenBgArchive `json:"archives"`
	Mips      []goldenMipCase   `json:"mips"`
	Synthetic goldenSynthetic   `json:"synthetic"`
}

type goldenBgEntry struct {
	Name           string `json:"name"`
	NameOffset     int    `json:"name_offset"`
	DataOffset     int    `json:"data_offset"`
	CompressedSize int    `json:"compressed_size"`
	FileFormat     uint32 `json:"file_format"`
	Mips           uint32 `json:"mips"`
	IsCompressed   bool   `json:"is_compressed"`
	IsTexture      bool   `json:"is_texture"`
}

type goldenBgTexture struct {
	Name          string `json:"name"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Format        int    `json:"format"`
	GPUFmt        int    `json:"gpu_fmt"`
	FormatHint    int    `json:"format_hint"`
	PayloadLen    int    `json:"payload_len"`
	LayoutKind    string `json:"layout_kind"`
	Safe          bool   `json:"safe"`
	Reason        string `json:"reason"`
	TexSHA256     string `json:"tex_sha256"`
	RGBASHA256    string `json:"rgba_sha256"`
	AlphaMode     string `json:"alpha_mode"`
	DisplaySHA256 string `json:"display_sha256"`
}

type goldenReplaceChange struct {
	Name         string `json:"name"`
	RGBASHA256   string `json:"rgba_sha256"`
	NewTexSHA256 string `json:"new_tex_sha256"`
	NewTexLen    int    `json:"new_tex_len"`
}

type goldenReplaceCase struct {
	Changes        []goldenReplaceChange `json:"changes"`
	ExpectedSHA256 string                `json:"expected_sha256"`
	ExpectedLen    int                   `json:"expected_len"`
}

type goldenBgArchive struct {
	Key          string              `json:"key"`
	Rel          string              `json:"rel"`
	Size         int                 `json:"size"`
	SourceSHA256 string              `json:"source_sha256"`
	IsCompressed bool                `json:"is_compressed"`
	Entries      []goldenBgEntry     `json:"entries"`
	Textures     []goldenBgTexture   `json:"textures"`
	ReplaceCases []goldenReplaceCase `json:"replace_cases"`
}

type goldenMipCase struct {
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	MaxLevels   int         `json:"max_levels"`
	BaseSize    int         `json:"base_size"`
	PayloadSize int         `json:"payload_size"`
	BlockSize   int         `json:"block_size"`
	Levels      [][]float64 `json:"levels"`
	SameSHA     string      `json:"same_tex_sha256"`
	ModSHA      string      `json:"mod_tex_sha256"`
}

type goldenOffsetCase struct {
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Pitch         int    `json:"pitch"`
	BPBLog2       int    `json:"bpb_log2"`
	OffsetsSHA256 string `json:"offsets_sha256"`
}

type goldenSpanCase struct {
	Width     int `json:"width"`
	Height    int `json:"height"`
	BlockLog2 int `json:"block_log2"`
	Span      int `json:"span"`
}

type goldenBC3Case struct {
	PixelsHex  string `json:"pixels_hex"`
	EncodedHex string `json:"encoded_hex"`
	DecodedHex string `json:"decoded_hex"`
}

type goldenBC3DecodeCase struct {
	BlockHex  string `json:"block_hex"`
	PixelsHex string `json:"pixels_hex"`
}

type goldenTiledCase struct {
	Kind             string `json:"kind"`
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	Span             int    `json:"span"`
	RGBASHA256       string `json:"rgba_sha256"`
	EncodedSHA256    string `json:"encoded_sha256"`
	EncodedLen       int    `json:"encoded_len"`
	DecodedSHA256    string `json:"decoded_sha256"`
	RawPayloadSHA256 string `json:"raw_payload_sha256"`
	RawDecodeSHA256  string `json:"raw_decode_sha256"`
}

type goldenDownsampleCase struct {
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	OutWidth   int    `json:"out_width"`
	OutHeight  int    `json:"out_height"`
	RGBASHA256 string `json:"rgba_sha256"`
	OutSHA     string `json:"out_sha256"`
}

type goldenMeanDiffCase struct {
	Len  int     `json:"len"`
	Diff float64 `json:"diff"`
}

type goldenSynthetic struct {
	TiledOffsets []goldenOffsetCase `json:"tiled_offsets"`
	Spans        []goldenSpanCase   `json:"tiled_level_spans"`
	BC3Blocks    struct {
		PixelCases  []goldenBC3Case       `json:"pixel_cases"`
		DecodeCases []goldenBC3DecodeCase `json:"decode_cases"`
	} `json:"bc3_blocks"`
	TiledRoundtrip []goldenTiledCase      `json:"tiled_roundtrip"`
	Downsample     []goldenDownsampleCase `json:"downsample"`
	MeanDiff       []goldenMeanDiffCase   `json:"mean_diff"`
}

func loadBackgroundsGolden(t *testing.T) goldenBackgrounds {
	t.Helper()
	var golden goldenBackgrounds
	readGoldenJSON(t, "backgrounds.json", &golden)
	return golden
}

func patternBytes(start, step, length int) []byte {
	out := make([]byte, length)
	for i := 0; i < length; i++ {
		out[i] = byte((i*step + start) & 0xFF)
	}
	return out
}

func mustHex(t *testing.T, text string) []byte {
	t.Helper()
	data, err := hex.DecodeString(text)
	if err != nil {
		t.Fatalf("hex inválido: %v", err)
	}
	return data
}

func TestGoldenBackgroundSynthetic(t *testing.T) {
	golden := loadBackgroundsGolden(t)
	syn := golden.Synthetic

	for _, c := range syn.TiledOffsets {
		buf := make([]byte, 0, c.Width*c.Height*4)
		for y := 0; y < c.Height; y++ {
			for x := 0; x < c.Width; x++ {
				off := TiledOffset(x, y, c.Pitch, c.BPBLog2)
				var tmp [4]byte
				binary.LittleEndian.PutUint32(tmp[:], uint32(off))
				buf = append(buf, tmp[:]...)
			}
		}
		if got := Sha256Hex(buf); got != c.OffsetsSHA256 {
			t.Fatalf("tiled offsets %dx%d pitch=%d blog=%d: %s != %s",
				c.Width, c.Height, c.Pitch, c.BPBLog2, got, c.OffsetsSHA256)
		}
	}

	for _, c := range syn.Spans {
		if got := TiledLevelSpan(c.Width, c.Height, c.BlockLog2); got != c.Span {
			t.Fatalf("span %dx%d blog=%d: %d != %d",
				c.Width, c.Height, c.BlockLog2, got, c.Span)
		}
	}

	for i, c := range syn.BC3Blocks.PixelCases {
		pixelBytes := mustHex(t, c.PixelsHex)
		if len(pixelBytes) != 64 {
			t.Fatalf("bc3 pixel case %d: %d bytes", i, len(pixelBytes))
		}
		pixels := make([][4]uint8, 16)
		for p := 0; p < 16; p++ {
			copy(pixels[p][:], pixelBytes[p*4:p*4+4])
		}
		encoded, err := EncodeBC3Block(pixels)
		if err != nil {
			t.Fatalf("bc3 encode %d: %v", i, err)
		}
		if got := hex.EncodeToString(encoded); got != c.EncodedHex {
			t.Fatalf("bc3 encode %d: %s != %s", i, got, c.EncodedHex)
		}
		decoded, err := DecodeBC3Block(mustHex(t, c.EncodedHex))
		if err != nil {
			t.Fatalf("bc3 decode %d: %v", i, err)
		}
		flat := make([]byte, 0, 64)
		for _, px := range decoded {
			flat = append(flat, px[:]...)
		}
		if got := hex.EncodeToString(flat); got != c.DecodedHex {
			t.Fatalf("bc3 decoded %d: %s != %s", i, got, c.DecodedHex)
		}
	}
	for i, c := range syn.BC3Blocks.DecodeCases {
		decoded, err := DecodeBC3Block(mustHex(t, c.BlockHex))
		if err != nil {
			t.Fatalf("bc3 decode case %d: %v", i, err)
		}
		flat := make([]byte, 0, 64)
		for _, px := range decoded {
			flat = append(flat, px[:]...)
		}
		if got := hex.EncodeToString(flat); got != c.PixelsHex {
			t.Fatalf("bc3 decode case %d: %s != %s", i, got, c.PixelsHex)
		}
	}

	dummy := &BackgroundArchive{}
	for i, c := range syn.TiledRoundtrip {
		rgba := patternBytes(3, 17, c.Width*c.Height*4)
		old := patternBytes(7, 53, c.Span)
		rawPayload := patternBytes(5, 29, c.Span)
		if c.Kind == "bc5" || c.Kind == "ctx1" {
			rawPayload = old
		}
		if got := Sha256Hex(rgba); got != c.RGBASHA256 {
			t.Fatalf("roundtrip %d %s rgba não reproduzido", i, c.Kind)
		}
		if got := Sha256Hex(rawPayload); got != c.RawPayloadSHA256 {
			t.Fatalf("roundtrip %d %s payload não reproduzido", i, c.Kind)
		}
		var encoded []byte
		var err error
		var decoded []byte
		var rawDecoded []byte
		switch c.Kind {
		case "argb_linear":
			encoded, err = encodeARGB(rgba, c.Width, c.Height)
			if err == nil {
				decoded, err = decodeARGB(encoded, c.Width, c.Height)
			}
			if err == nil {
				rawDecoded, err = decodeARGB(rawPayload, c.Width, c.Height)
			}
		case "argb_tiled":
			encoded, err = encodeARGBTiled(rgba, c.Width, c.Height, old)
			if err == nil {
				decoded, err = decodeARGBTiled(encoded, c.Width, c.Height)
			}
			if err == nil {
				rawDecoded, err = decodeARGBTiled(rawPayload, c.Width, c.Height)
			}
		case "bc3_tiled":
			encoded, err = dummy.encodeBC3Tiled(rgba, c.Width, c.Height, old)
			if err == nil {
				decoded, err = decodeBlocksTiled(encoded, c.Width, c.Height, 4, true)
			}
			if err == nil {
				rawDecoded, err = decodeBlocksTiled(rawPayload, c.Width, c.Height, 4, true)
			}
		case "dxt1_tiled":
			encoded, err = dummy.encodeDXT1Tiled(rgba, c.Width, c.Height, old)
			if err == nil {
				decoded, err = decodeBlocksTiled(encoded, c.Width, c.Height, 3, false)
			}
			if err == nil {
				rawDecoded, err = decodeBlocksTiled(rawPayload, c.Width, c.Height, 3, false)
			}
		case "bc5":
			encoded, err = EncodeBC5Tiled(rgba, c.Width, c.Height, old)
			var ok bool
			if err == nil {
				decoded, ok = DecodeBC5Level(encoded, c.Width, c.Height)
				if !ok {
					err = dbErr("bc5 decode failed")
				}
			}
			if err == nil {
				rawDecoded, ok = DecodeBC5Level(rawPayload, c.Width, c.Height)
				if !ok {
					err = dbErr("bc5 raw decode failed")
				}
			}
		case "ctx1":
			encoded, err = EncodeCTX1Tiled(rgba, c.Width, c.Height, old)
			var ok bool
			if err == nil {
				decoded, ok = DecodeCTX1Level(encoded, c.Width, c.Height)
				if !ok {
					err = dbErr("ctx1 decode failed")
				}
			}
			if err == nil {
				rawDecoded, ok = DecodeCTX1Level(rawPayload, c.Width, c.Height)
				if !ok {
					err = dbErr("ctx1 raw decode failed")
				}
			}
		default:
			t.Fatalf("kind desconhecido: %s", c.Kind)
		}
		if err != nil {
			t.Fatalf("roundtrip %d %s: %v", i, c.Kind, err)
		}
		if len(encoded) != c.EncodedLen {
			t.Fatalf("roundtrip %d %s: encoded len %d != %d",
				i, c.Kind, len(encoded), c.EncodedLen)
		}
		if got := Sha256Hex(encoded); got != c.EncodedSHA256 {
			t.Fatalf("roundtrip %d %s: encoded sha %s != %s",
				i, c.Kind, got, c.EncodedSHA256)
		}
		if got := Sha256Hex(decoded); got != c.DecodedSHA256 {
			t.Fatalf("roundtrip %d %s: decoded sha %s != %s",
				i, c.Kind, got, c.DecodedSHA256)
		}
		if got := Sha256Hex(rawDecoded); got != c.RawDecodeSHA256 {
			t.Fatalf("roundtrip %d %s: raw decode sha %s != %s",
				i, c.Kind, got, c.RawDecodeSHA256)
		}
	}

	for i, c := range syn.Downsample {
		rgba := patternBytes(13, 41, c.Width*c.Height*4)
		if got := Sha256Hex(rgba); got != c.RGBASHA256 {
			t.Fatalf("downsample %d: entrada não reproduzida", i)
		}
		out, w, h := DownsampleBox(rgba, c.Width, c.Height)
		if w != c.OutWidth || h != c.OutHeight {
			t.Fatalf("downsample %d: %dx%d != %dx%d", i, w, h, c.OutWidth, c.OutHeight)
		}
		if got := Sha256Hex(out); got != c.OutSHA {
			t.Fatalf("downsample %d: sha %s != %s", i, got, c.OutSHA)
		}
	}

	for i, c := range syn.MeanDiff {
		a := patternBytes(13, 41, c.Len)
		b := patternBytes(31, 19, c.Len)
		got, err := MeanDiff(a, b)
		if err != nil {
			t.Fatalf("mean_diff %d: %v", i, err)
		}
		if math.Abs(got-c.Diff) > 1e-9 {
			t.Fatalf("mean_diff %d: %.12f != %.12f", i, got, c.Diff)
		}
	}
}

func TestGoldenBackgroundArchives(t *testing.T) {
	golden := loadBackgroundsGolden(t)
	for _, doc := range golden.Archives {
		path := filepath.Join(goldenDir, "data", "backgrounds", doc.Key)
		raw, err := os.ReadFile(path)
		skipIfGoldenMissing(t, err)
		if len(raw) != doc.Size || Sha256Hex(raw) != doc.SourceSHA256 {
			t.Fatalf("%s: arquivo golden divergente (len=%d sha=%s)", doc.Key, len(raw), Sha256Hex(raw))
		}
		archive, err := LoadBackground(path)
		if err != nil {
			t.Fatalf("%s: LoadBackground: %v", doc.Key, err)
		}
		if archive.IsCompressed != doc.IsCompressed {
			t.Fatalf("%s: is_compressed %v != %v", doc.Key, archive.IsCompressed, doc.IsCompressed)
		}
		if len(archive.Entries) != len(doc.Entries) {
			t.Fatalf("%s: entradas %d != %d", doc.Key, len(archive.Entries), len(doc.Entries))
		}
		for i, want := range doc.Entries {
			got := archive.Entries[i]
			if got.Name != want.Name || got.NameOffset != want.NameOffset ||
				got.DataOffset != want.DataOffset || got.CompressedSize != want.CompressedSize ||
				got.FileFormat != want.FileFormat || got.Mips != want.Mips ||
				got.IsCompressed != want.IsCompressed {
				t.Fatalf("%s: entrada %d divergente: %+v != %+v", doc.Key, i, got, want)
			}
			if isTex := archive.IsTextureEntry(want.Name); isTex != want.IsTexture {
				t.Fatalf("%s: IsTextureEntry(%q) = %v != %v", doc.Key, want.Name, isTex, want.IsTexture)
			}
		}

		texByName := make(map[string]goldenBgTexture, len(doc.Textures))
		for _, want := range doc.Textures {
			texByName[want.Name] = want
			w, h, format, err := archive.TextureInfo(want.Name)
			if err != nil {
				t.Fatalf("%s::%s TextureInfo: %v", doc.Key, want.Name, err)
			}
			if w != want.Width || h != want.Height || format != want.Format {
				t.Fatalf("%s::%s TextureInfo %dx%d/%d != %dx%d/%d",
					doc.Key, want.Name, w, h, format, want.Width, want.Height, want.Format)
			}
			tex, err := archive.GetTexture(want.Name)
			if err != nil {
				t.Fatalf("%s::%s GetTexture: %v", doc.Key, want.Name, err)
			}
			if len(tex)-BCTHeader != want.PayloadLen {
				t.Fatalf("%s::%s payload %d != %d", doc.Key, want.Name, len(tex)-BCTHeader, want.PayloadLen)
			}
			if int(tex[8]) != want.GPUFmt || int(tex[11]) != want.FormatHint {
				t.Fatalf("%s::%s gpu/hint divergente", doc.Key, want.Name)
			}
			if got := Sha256Hex(tex); got != want.TexSHA256 {
				t.Fatalf("%s::%s tex sha %s != %s", doc.Key, want.Name, got, want.TexSHA256)
			}
			layout := textureLayout(w, h, format, int(tex[8]), len(tex)-BCTHeader, int(tex[11]))
			kind := ""
			if layout != nil {
				kind = layout.Kind
			}
			if kind != want.LayoutKind {
				t.Fatalf("%s::%s layout %q != %q", doc.Key, want.Name, kind, want.LayoutKind)
			}
			safe, _ := archive.ReplacementSafety(want.Name)
			if safe != want.Safe {
				t.Fatalf("%s::%s safety %v != %v", doc.Key, want.Name, safe, want.Safe)
			}
			rgba, rw, rh, err := archive.DecodeTexture(want.Name)
			if err != nil {
				t.Fatalf("%s::%s DecodeTexture: %v", doc.Key, want.Name, err)
			}
			if rw != want.Width || rh != want.Height {
				t.Fatalf("%s::%s decode dims %dx%d", doc.Key, want.Name, rw, rh)
			}
			if got := Sha256Hex(rgba); got != want.RGBASHA256 {
				t.Fatalf("%s::%s rgba sha %s != %s", doc.Key, want.Name, got, want.RGBASHA256)
			}
			if mode := RGBAAlphaMode(rgba); mode != want.AlphaMode {
				t.Fatalf("%s::%s alpha mode %q != %q", doc.Key, want.Name, mode, want.AlphaMode)
			}
			if got := Sha256Hex(RGBAForDisplay(rgba)); got != want.DisplaySHA256 {
				t.Fatalf("%s::%s display sha %s != %s", doc.Key, want.Name, got, want.DisplaySHA256)
			}
		}

		for ci, rc := range doc.ReplaceCases {
			if len(rc.Changes) != 1 {
				t.Fatalf("%s replace %d: esperado 1 change", doc.Key, ci)
			}
			change := rc.Changes[0]
			info := texByName[change.Name]
			original, _, _, err := archive.DecodeTexture(change.Name)
			if err != nil {
				t.Fatalf("%s replace %d: %v", doc.Key, ci, err)
			}
			generated := patternBytes(11, 37, info.Width*info.Height*4)
			stored := RGBAForStorage(generated, original)
			if got := Sha256Hex(stored); got != change.RGBASHA256 {
				t.Fatalf("%s replace %d: rgba armazenado %s != %s", doc.Key, ci, got, change.RGBASHA256)
			}
			built, err := archive.BuildWithReplacements([]TextureReplacement{
				{Name: change.Name, RGBA: stored},
			})
			if err != nil {
				t.Fatalf("%s replace %d BuildWithReplacements: %v", doc.Key, ci, err)
			}
			rebuilt, err := BackgroundArchiveFromBytes(path, built)
			if err != nil {
				t.Fatalf("%s replace %d parse do resultado: %v", doc.Key, ci, err)
			}
			if len(rebuilt.Entries) != len(archive.Entries) {
				t.Fatalf("%s replace %d: entradas %d != %d", doc.Key, ci, len(rebuilt.Entries), len(archive.Entries))
			}
			if !doc.IsCompressed {
				if len(built) != rc.ExpectedLen {
					t.Fatalf("%s replace %d: len %d != %d", doc.Key, ci, len(built), rc.ExpectedLen)
				}
				if got := Sha256Hex(built); got != rc.ExpectedSHA256 {
					t.Fatalf("%s replace %d: sha %s != %s", doc.Key, ci, got, rc.ExpectedSHA256)
				}
			}
			for _, originalEntry := range archive.Entries {
				if _, isTex := texByName[originalEntry.Name]; !isTex {
					continue
				}
				gotTex, err := rebuilt.GetTexture(originalEntry.Name)
				if err != nil {
					t.Fatalf("%s replace %d: GetTexture(%s): %v", doc.Key, ci, originalEntry.Name, err)
				}
				wantSHA := texByName[originalEntry.Name].TexSHA256
				if originalEntry.Name == change.Name {
					wantSHA = change.NewTexSHA256
					if len(gotTex) != change.NewTexLen {
						t.Fatalf("%s replace %d: new tex len %d != %d", doc.Key, ci, len(gotTex), change.NewTexLen)
					}
				}
				if got := Sha256Hex(gotTex); got != wantSHA {
					t.Fatalf("%s replace %d: textura %q mudou/incorreta: %s != %s",
						doc.Key, ci, originalEntry.Name, got, wantSHA)
				}
			}
			if doc.IsCompressed {
				// zlib do Python (zlib-ng) e do Go diferem no fluxo comprimido;
				// o conteúdo descomprimido acima já foi conferido entrada a entrada.
				if len(built) == 0 {
					t.Fatalf("%s replace %d: resultado vazio", doc.Key, ci)
				}
			}
		}
	}
}

func TestGoldenBackgroundMips(t *testing.T) {
	golden := loadBackgroundsGolden(t)
	for _, c := range golden.Mips {
		path := filepath.Join(goldenDir, "data", "backgrounds", c.Key)
		archive, err := LoadBackground(path)
		if err != nil && os.IsNotExist(err) {
			skipIfGoldenMissing(t, err)
		}
		if err != nil {
			t.Fatalf("mips %s::%s: %v", c.Key, c.Name, err)
		}
		mipMap, err := archive.FindMipLevels(c.Name, nil, 0, c.MaxLevels)
		if err != nil {
			t.Fatalf("mips %s::%s FindMipLevels: %v", c.Key, c.Name, err)
		}
		if mipMap.BaseSize() != c.BaseSize || mipMap.PayloadSize != c.PayloadSize || mipMap.BlockSize != c.BlockSize {
			t.Fatalf("mips %s::%s mapa divergente: base=%d payload=%d block=%d",
				c.Key, c.Name, mipMap.BaseSize(), mipMap.PayloadSize, mipMap.BlockSize)
		}
		if len(mipMap.Levels) != len(c.Levels) {
			t.Fatalf("mips %s::%s níveis %d != %d", c.Key, c.Name, len(mipMap.Levels), len(c.Levels))
		}
		for i, want := range c.Levels {
			got := mipMap.Levels[i]
			if float64(got.Level) != want[0] || float64(got.Offset) != want[1] ||
				float64(got.Width) != want[2] || float64(got.Height) != want[3] ||
				math.Abs(got.Diff-want[4]) > 1e-9 {
				t.Fatalf("mips %s::%s nível %d divergente: %+v != %v", c.Key, c.Name, i, got, want)
			}
		}
		rgba, w, h, err := archive.DecodeTexture(c.Name)
		if err != nil {
			t.Fatalf("mips %s::%s DecodeTexture: %v", c.Key, c.Name, err)
		}
		sameTex, _, err := archive.RebuildMipChain(c.Name, mipMap, rgba, w, h, 0)
		if err != nil {
			t.Fatalf("mips %s::%s rebuild same: %v", c.Key, c.Name, err)
		}
		if got := Sha256Hex(sameTex); got != c.SameSHA {
			t.Fatalf("mips %s::%s rebuild same sha %s != %s", c.Key, c.Name, got, c.SameSHA)
		}
		modified := make([]byte, len(rgba))
		for i, b := range rgba {
			if i%4 != 3 {
				modified[i] = b ^ 0x5A
			} else {
				modified[i] = b
			}
		}
		modTex, _, err := archive.RebuildMipChain(c.Name, mipMap, modified, w, h, 0)
		if err != nil {
			t.Fatalf("mips %s::%s rebuild mod: %v", c.Key, c.Name, err)
		}
		if got := Sha256Hex(modTex); got != c.ModSHA {
			t.Fatalf("mips %s::%s rebuild mod sha %s != %s", c.Key, c.Name, got, c.ModSHA)
		}
	}
}

func TestGoldenBackgroundHelpers(t *testing.T) {
	// BuildContainer/InferStartAlignment/InferContainerAlignment: ida e volta
	// com um contêiner montado e reparseado.
	entries := []ContainerEntry{
		{Name: "a.bct", Raw: []byte("abc"), FileFormat: 4, Mips: 1},
		{Name: "bb.bct", Raw: []byte("defgh"), FileFormat: 4, Mips: 1},
	}
	built, err := BuildContainer(BigMagic, entries, 4, 4)
	if err != nil {
		t.Fatalf("BuildContainer: %v", err)
	}
	parsed, err := BackgroundArchiveFromBytes("mem", built)
	if err != nil {
		t.Fatalf("parse container montado: %v", err)
	}
	if len(parsed.Entries) != 2 || parsed.Entries[0].Name != "a.bct" || parsed.Entries[1].Name != "bb.bct" {
		t.Fatalf("container montado divergente: %+v", parsed.Entries)
	}
	gotA, _ := parsed.GetTexture("a.bct")
	gotB, _ := parsed.GetTexture("bb.bct")
	if !bytes.Equal(gotA, []byte("abc")) || !bytes.Equal(gotB, []byte("defgh")) {
		t.Fatalf("payloads divergentes: %q %q", gotA, gotB)
	}

	// Alpha helpers em casos básicos.
	if mode := RGBAAlphaMode([]byte{1, 2, 3, 0, 4, 5, 6, 0}); mode != "unused" {
		t.Fatalf("alpha unused: %s", mode)
	}
	if mode := RGBAAlphaMode([]byte{1, 2, 3, 255, 4, 5, 6, 255}); mode != "opaque" {
		t.Fatalf("alpha opaque: %s", mode)
	}
	if mode := RGBAAlphaMode([]byte{1, 2, 3, 127, 4, 5, 6, 255}); mode != "alpha" {
		t.Fatalf("alpha real: %s", mode)
	}
}
