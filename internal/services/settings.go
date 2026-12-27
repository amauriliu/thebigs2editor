package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Configurações do editor (persistidas separadas do jogo). TB2_SETTINGS_CONFIG
// permite redirecionar o arquivo em testes.

type Settings struct {
	StartPage      string `json:"startPage"`
	Language       string `json:"language"`
	ConfirmDiscard bool   `json:"confirmDiscard"`
	ConfirmImport  bool   `json:"confirmImport"`
	ShowFullHash   bool   `json:"showFullHash"`
}

var settingsPages = map[string]bool{
	"home": true, "players": true, "teams": true, "rosters": true, "uniforms": true,
	"kits": true, "backgrounds": true, "heads": true, "texts": true, "audio": true,
	"catalogs": true, "tools": true, "settings": true,
}

// Idiomas da interface do editor (os mesmos do editor Python). Códigos
// desconhecidos ou ausentes voltam ao padrão pt-BR.
var settingsLanguages = map[string]string{
	"pt-br": "pt-BR", "pt_br": "pt-BR", "ptbr": "pt-BR", "pt": "pt-BR",
	"en": "en", "en-us": "en", "en-gb": "en",
	"es": "es", "es-es": "es",
	"ja": "ja", "ja-jp": "ja",
}

func normalizeLanguage(value string) string {
	if code, ok := settingsLanguages[strings.ToLower(strings.TrimSpace(value))]; ok {
		return code
	}
	return "pt-BR"
}

func defaultSettings() Settings {
	return Settings{
		StartPage:      "home",
		Language:       "pt-BR",
		ConfirmDiscard: true,
		ConfirmImport:  true,
		ShowFullHash:   false,
	}
}

func settingsConfigPath() string {
	if p := strings.TrimSpace(os.Getenv("TB2_SETTINGS_CONFIG")); p != "" {
		return p
	}
	base, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "TheBigs2Editor", "settings.json")
}

// GetSettings lê as configurações do editor (ou devolve os padrões).
func (s *EditorService) GetSettings() (Settings, error) {
	out := defaultSettings()
	raw, err := os.ReadFile(settingsConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	if strings.TrimSpace(string(raw)) == "" {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return defaultSettings(), fmt.Errorf("configurações inválidas: %v", err)
	}
	if !settingsPages[out.StartPage] {
		out.StartPage = "home"
	}
	out.Language = normalizeLanguage(out.Language)
	return out, nil
}

// SaveSettings valida e grava as configurações do editor atomicamente.
func (s *EditorService) SaveSettings(in Settings) (Settings, error) {
	if !settingsPages[in.StartPage] {
		in.StartPage = "home"
	}
	in.Language = normalizeLanguage(in.Language)
	raw, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return Settings{}, err
	}
	raw = append(raw, '\n')
	if err := writeNewFileAtomic(settingsConfigPath(), raw, func(b []byte) error {
		var check Settings
		return json.Unmarshal(b, &check)
	}); err != nil {
		return Settings{}, err
	}
	return in, nil
}
