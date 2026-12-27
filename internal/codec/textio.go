package codec

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Seções do arquivo .txt de exportação/importação de textos.
const (
	TextSectionGlobstr = "globstr"
	TextSectionMusic   = "music"
	TextSectionDitty   = "ditty"
)

// EscapeText escapa barra invertida, TAB e quebra de linha para o formato de
// uma entrada por linha.
func EscapeText(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "\t", `\t`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	return value
}

// UnescapeText reverte EscapeText.
func UnescapeText(value string) string {
	var out strings.Builder
	out.Grow(len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+1 < len(value) {
			switch value[i+1] {
			case 'n':
				out.WriteByte('\n')
				i++
				continue
			case 't':
				out.WriteByte('\t')
				i++
				continue
			case '\\':
				out.WriteByte('\\')
				i++
				continue
			}
		}
		out.WriteByte(value[i])
	}
	return out.String()
}

// BuildGameTextExport monta o .txt com todas as seções (globstr, music e
// ditty) para tradução/edição externa.
func BuildGameTextExport(globals *GlobalStrings, music *MusicManifest, ditty *DittyManifest, generatedAt string) string {
	lines := []string{"# The Bigs 2 - exportação de textos do jogo"}
	if generatedAt != "" {
		lines = append(lines, "# Gerado em: "+generatedAt)
	}
	lines = append(lines,
		"# Edite apenas o texto; mantenha o ID e o TAB inicial.",
		`# Escapes: \n = quebra de linha, \t = tab, \\ = barra invertida.`,
		"",
	)
	if globals != nil {
		lines = append(lines, "["+TextSectionGlobstr+"]")
		for i, key := range globals.Keys {
			lines = append(lines, fmt.Sprintf("%d\t%s", key, EscapeText(globals.Strings[i])))
		}
		lines = append(lines, "")
	}
	if music != nil {
		lines = append(lines, "["+TextSectionMusic+"]")
		for _, track := range music.Tracks {
			lines = append(lines, fmt.Sprintf("%d\t%s\t%s\t%s",
				track.MID, EscapeText(track.Name), EscapeText(track.Artist), EscapeText(track.Album)))
		}
		lines = append(lines, "")
	}
	if ditty != nil {
		lines = append(lines, "["+TextSectionDitty+"]")
		for _, entry := range ditty.Entries {
			lines = append(lines, fmt.Sprintf("%d\t%s", entry.DID, EscapeText(entry.Text)))
		}
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// ParseGameTextExport lê o .txt exportado e devolve {seção: {id: campos}}.
// Só reconhece as seções conhecidas; comentários e linhas vazias são
// ignorados; IDs duplicados são erro.
func ParseGameTextExport(content string) (map[string]map[int][]string, error) {
	result := map[string]map[int][]string{
		TextSectionGlobstr: {},
		TextSectionMusic:   {},
		TextSectionDitty:   {},
	}
	current := ""
	for lineno, raw := range strings.Split(content, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		stripped := strings.TrimSpace(line)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if strings.HasPrefix(stripped, "[") && strings.HasSuffix(stripped, "]") {
			name := strings.ToLower(strings.TrimSpace(stripped[1 : len(stripped)-1]))
			if _, ok := result[name]; !ok {
				return nil, dbErr("Linha %d: seção desconhecida [%s].", lineno+1, stripped[1:len(stripped)-1])
			}
			current = name
			continue
		}
		if current == "" {
			return nil, dbErr("Linha %d: entrada fora de uma seção.", lineno+1)
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			return nil, dbErr("Linha %d: a entrada precisa de ID<TAB>texto.", lineno+1)
		}
		entryID, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil {
			return nil, dbErr("Linha %d: ID inválido %q.", lineno+1, parts[0])
		}
		if _, dup := result[current][entryID]; dup {
			return nil, dbErr("Linha %d: ID %d duplicado na seção [%s].", lineno+1, entryID, current)
		}
		fields := make([]string, 0, len(parts)-1)
		for _, field := range parts[1:] {
			fields = append(fields, UnescapeText(field))
		}
		result[current][entryID] = fields
	}
	if len(result[TextSectionGlobstr]) == 0 {
		return nil, dbErr("O arquivo não tem a seção [globstr] com entradas.")
	}
	return result, nil
}

// DiffGlobstr devolve só os textos de globstr que mudaram. IDs desconhecidos
// e quantidade errada de campos são erro.
func DiffGlobstr(globals *GlobalStrings, parsed map[int][]string) (map[int]string, error) {
	edits := map[int]string{}
	ids := make([]int, 0, len(parsed))
	for key := range parsed {
		ids = append(ids, key)
	}
	sort.Ints(ids)
	for _, key := range ids {
		fields := parsed[key]
		current, ok := globals.TextFor(key)
		if !ok {
			return nil, dbErr("globstr: ID %d não existe no globstr.bcs.", key)
		}
		if len(fields) != 1 {
			return nil, dbErr("globstr: o texto %d precisa de exatamente 1 campo (após o ID).", key)
		}
		if fields[0] != current {
			edits[key] = fields[0]
		}
	}
	return edits, nil
}

// DiffMusic devolve só nome/artista/álbum que mudaram em music.txt.
func DiffMusic(music *MusicManifest, parsed map[int][]string) (map[int]map[string]string, error) {
	edits := map[int]map[string]string{}
	ids := make([]int, 0, len(parsed))
	for mid := range parsed {
		ids = append(ids, mid)
	}
	sort.Ints(ids)
	for _, mid := range ids {
		fields := parsed[mid]
		pos, ok := music.byMID[mid]
		if !ok {
			return nil, dbErr("music.txt: música %d não existe.", mid)
		}
		if len(fields) < 3 {
			return nil, dbErr("music.txt: a música %d precisa de nome, artista e álbum.", mid)
		}
		track := music.Tracks[pos]
		changed := map[string]string{}
		if fields[0] != track.Name {
			changed["name"] = fields[0]
		}
		if fields[1] != track.Artist {
			changed["artist"] = fields[1]
		}
		if fields[2] != track.Album {
			changed["album"] = fields[2]
		}
		if len(changed) > 0 {
			edits[mid] = changed
		}
	}
	return edits, nil
}

// DiffDitty devolve só os textos de walk-up que mudaram em ditty.txt.
func DiffDitty(ditty *DittyManifest, parsed map[int][]string) (map[int]string, error) {
	edits := map[int]string{}
	ids := make([]int, 0, len(parsed))
	for did := range parsed {
		ids = append(ids, did)
	}
	sort.Ints(ids)
	for _, did := range ids {
		fields := parsed[did]
		pos, ok := ditty.byDID[did]
		if !ok {
			return nil, dbErr("ditty.txt: walk-up %d não existe.", did)
		}
		if len(fields) != 1 {
			return nil, dbErr("ditty.txt: o walk-up %d precisa de exatamente 1 campo.", did)
		}
		if fields[0] != ditty.Entries[pos].Text {
			edits[did] = fields[0]
		}
	}
	return edits, nil
}
