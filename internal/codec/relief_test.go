package codec

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type goldenReliefDoc struct {
	Filters map[string]goldenReliefFilter `json:"filters"`
	Cases   []goldenReliefCase            `json:"cases"`
}

type goldenReliefFilter struct {
	W         int    `json:"w"`
	H         int    `json:"h"`
	NW        int    `json:"nw"`
	NH        int    `json:"nh"`
	In        string `json:"in"`
	Out       string `json:"out"`
	OutSHA256 string `json:"out_sha256"`
}

type goldenReliefCase struct {
	Name      string  `json:"name"`
	WCm       int     `json:"w_cm"`
	HCm       int     `json:"h_cm"`
	WSm       int     `json:"w_sm"`
	HSm       int     `json:"h_sm"`
	MaskMean  float64 `json:"mask_mean"`
	MaskCount int     `json:"mask_count"`
	Pct       float64 `json:"pct"`
	OutSHA256 string  `json:"out_sha256"`
	Old       string  `json:"old"`
	New       string  `json:"new"`
	Sm        string  `json:"sm"`
	Out       string  `json:"out"`
}

func loadReliefGolden(t *testing.T) goldenReliefDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "golden", "relief.json"))
	skipIfGoldenMissing(t, err)
	var doc goldenReliefDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("json golden/relief.json: %v", err)
	}
	return doc
}

func readReliefBytes(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "golden", "data", "relief", name))
	skipIfGoldenMissing(t, err)
	return raw
}

func sha256HexLocal(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestGoldenReliefFilters(t *testing.T) {
	doc := loadReliefGolden(t)

	mustMatch := func(label string, got []byte, ref goldenReliefFilter) {
		t.Helper()
		want := readReliefBytes(t, ref.Out)
		if len(got) != len(want) {
			t.Fatalf("%s: tamanho %d != %d", label, len(got), len(want))
		}
		diff := 0
		first := -1
		maxDelta := 0
		for i := range want {
			if got[i] != want[i] {
				diff++
				d := int(got[i]) - int(want[i])
				if d < 0 {
					d = -d
				}
				if d > maxDelta {
					maxDelta = d
				}
				if first < 0 {
					first = i
				}
			}
		}
		if diff != 0 {
			t.Fatalf("%s: %d bytes diferentes (primeiro em %d: got=%d want=%d, delta máx=%d)",
				label, diff, first, got[first], want[first], maxDelta)
		}
		if sha256HexLocal(got) != ref.OutSHA256 {
			t.Fatalf("%s: sha divergente", label)
		}
	}

	if ref, ok := doc.Filters["gauss_rgb12"]; ok {
		in := readReliefBytes(t, ref.In)
		mustMatch("gauss_rgb12", gaussianBlurRGB(in, ref.W, ref.H, 12), ref)
	}
	if ref, ok := doc.Filters["gauss_l20"]; ok {
		in := readReliefBytes(t, ref.In)
		mustMatch("gauss_l20", gaussianBlurPlaneL(in, ref.W, ref.H, 20), ref)
	}
	if ref, ok := doc.Filters["rank_chain"]; ok {
		in := readReliefBytes(t, ref.In)
		out := rankFilterPlaneL(in, ref.W, ref.H, 5, false)
		out = rankFilterPlaneL(out, ref.W, ref.H, 5, true)
		out = rankFilterPlaneL(out, ref.W, ref.H, 15, true)
		mustMatch("rank_chain", out, ref)
	}
	if ref, ok := doc.Filters["nearest"]; ok {
		in := readReliefBytes(t, ref.In)
		mustMatch("nearest", nearestMaskResize(in, ref.W, ref.H, ref.NW, ref.NH), ref)
	}
}

func TestGoldenReliefCases(t *testing.T) {
	doc := loadReliefGolden(t)
	for _, c := range doc.Cases {
		oldRGBA := readReliefBytes(t, c.Old)
		newRGBA := readReliefBytes(t, c.New)
		smRGBA := readReliefBytes(t, c.Sm)
		wantOut := readReliefBytes(t, c.Out)

		mask, err := ComputeLogoChangeMask(oldRGBA, newRGBA, c.WCm, c.HCm)
		if err != nil {
			t.Fatalf("%s: ComputeLogoChangeMask: %v", c.Name, err)
		}
		count := 0
		for _, v := range mask {
			if v {
				count++
			}
		}
		mean := float64(count) / float64(len(mask))
		if count != c.MaskCount || mean != c.MaskMean {
			t.Fatalf("%s: máscara count=%d mean=%v, esperado count=%d mean=%v",
				c.Name, count, mean, c.MaskCount, c.MaskMean)
		}

		out, pct, err := CleanSpecularRelief(oldRGBA, newRGBA, c.WCm, c.HCm, smRGBA, c.WSm, c.HSm)
		if err != nil {
			t.Fatalf("%s: CleanSpecularRelief: %v", c.Name, err)
		}
		if pct != c.Pct {
			t.Fatalf("%s: pct=%v, esperado %v", c.Name, pct, c.Pct)
		}
		if sha256HexLocal(out) != c.OutSHA256 {
			diff, maxDelta, first := 0, 0, -1
			for i := range wantOut {
				if i < len(out) && out[i] != wantOut[i] {
					diff++
					d := int(out[i]) - int(wantOut[i])
					if d < 0 {
						d = -d
					}
					if d > maxDelta {
						maxDelta = d
					}
					if first < 0 {
						first = i
					}
				}
			}
			t.Fatalf("%s: saída divergente (%d bytes, delta máx=%d, primeiro em %d); sha %s != %s",
				c.Name, diff, maxDelta, first, sha256HexLocal(out), c.OutSHA256)
		}
	}
}
