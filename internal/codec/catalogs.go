package codec

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
)

// CatalogJSON é o catálogo extraído do jogo pelo codec Python (golden/catalogs.json).
//
//go:embed catalogs.json
var CatalogJSON []byte

// Catalogs é a visão tipada dos catálogos de boosts, arremessos e aparência.
type Catalogs struct {
	Boosts             [][]any                      `json:"boosts"`
	BoostNames         map[string]string            `json:"boost_names"`
	BoostOptionsList   [][]any                      `json:"boost_options"`
	PitchTypes         [][]any                      `json:"pitch_types"`
	PitchNames         map[string]string            `json:"pitch_names"`
	AppearanceCatalogs map[string]map[string]string `json:"appearance_catalogs"`
	NumericOnly        []string                     `json:"numeric_only"`
	Mirrored           map[string]string            `json:"mirrored"`
}

// ParsedCatalogs devolve os catálogos decodificados (pânico só se o embed
// estiver corrompido, o que é detectado pelos testes).
func ParsedCatalogs() Catalogs {
	var c Catalogs
	if err := json.Unmarshal(CatalogJSON, &c); err != nil {
		panic("catálogos embutidos inválidos: " + err.Error())
	}
	return c
}

func intKeyMap(m map[string]string) map[int]string {
	out := make(map[int]string, len(m))
	for k, v := range m {
		if n, err := strconv.Atoi(k); err == nil {
			out[n] = v
		}
	}
	return out
}

// BoostNames devolve id -> descrição do power-up.
func BoostNames() map[int]string { return intKeyMap(ParsedCatalogs().BoostNames) }

// PitchNames devolve id -> nome do tipo de arremesso.
func PitchNames() map[int]string { return intKeyMap(ParsedCatalogs().PitchNames) }

// AppearanceCatalog devolve o catálogo de um campo de aparência (pode ser nil).
func AppearanceCatalog(key string) map[int]string {
	raw := ParsedCatalogs().AppearanceCatalogs[key]
	if raw == nil {
		return nil
	}
	return intKeyMap(raw)
}

// LabelForValue replica o rótulo "Nome  [N]" do editor Python.
func LabelForValue(value int, names map[int]string, prefix string) string {
	name, ok := names[value]
	if !ok {
		if names != nil {
			name = prefix + " " + strconv.Itoa(value) + " (fora do catálogo)"
		} else {
			name = prefix + " " + strconv.Itoa(value)
		}
	}
	return name + "  [" + strconv.Itoa(value) + "]"
}

// OptionsFor devolve as opções ordenadas de um campo de aparência.
func OptionsFor(key string, current int) []string {
	names := AppearanceCatalog(key)
	if names == nil {
		return []string{LabelForValue(current, nil, "Valor")}
	}
	values := make([]int, 0, len(names)+1)
	seen := map[int]bool{}
	for v := range names {
		values = append(values, v)
		seen[v] = true
	}
	if !seen[current] {
		values = append(values, current)
	}
	sort.Ints(values)
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = LabelForValue(v, names, "Valor")
	}
	return out
}

var labelRe = regexp.MustCompile(`\[(\d+)\]\s*$`)

// ValueFromLabel extrai o número final de um rótulo "Nome [N]".
func ValueFromLabel(label string) (int, bool) {
	m := labelRe.FindStringSubmatch(label)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// BoostOptions devolve as opções de power-up incluindo o valor atual.
func BoostOptions(current int) []string {
	c := ParsedCatalogs()
	names := intKeyMap(c.BoostNames)
	values := []int{0}
	seen := map[int]bool{0: true}
	for _, raw := range c.BoostOptionsList {
		if len(raw) == 0 {
			continue
		}
		if n, ok := raw[0].(float64); ok {
			v := int(n)
			if !seen[v] {
				values = append(values, v)
				seen[v] = true
			}
		}
	}
	if !seen[current] {
		values = append(values, current)
	}
	sort.Ints(values)
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v == 0 {
			out = append(out, LabelForValue(0, map[int]string{0: "Nenhum (sem power-up)"}, ""))
		} else {
			out = append(out, LabelForValue(v, names, "Boost"))
		}
	}
	return out
}

// PitchOptions devolve as opções de tipo de arremesso incluindo o valor atual.
func PitchOptions(current int) []string {
	names := PitchNames()
	values := make([]int, 0, len(names)+1)
	seen := map[int]bool{}
	for v := range names {
		values = append(values, v)
		seen[v] = true
	}
	if !seen[current] {
		values = append(values, current)
	}
	sort.Ints(values)
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = LabelForValue(v, names, "Tipo")
	}
	return out
}
