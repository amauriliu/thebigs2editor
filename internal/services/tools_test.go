package services

import (
	"strings"
	"testing"
)

func TestOpenExternalURLRejectsInvalidOrUnsafe(t *testing.T) {
	svc := NewEditorService()
	for _, raw := range []string{
		"",
		"   ",
		"ffmpeg.org",
		"javascript:alert(1)",
		"file:///C:/Windows/win.ini",
		"ftp://example.com/ffmpeg.zip",
	} {
		if err := svc.OpenExternalURL(raw); err == nil {
			t.Errorf("OpenExternalURL(%q) deveria ser recusado", raw)
		}
	}
}

func TestMediaToolsCatalog(t *testing.T) {
	svc := NewEditorService()
	tools := svc.MediaTools()
	if len(tools) != 3 {
		t.Fatalf("esperava 3 programas de mídia, recebeu %d", len(tools))
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		seen[tool.ID] = true
		if tool.Name == "" {
			t.Errorf("ferramenta sem nome: %+v", tool)
		}
		if !strings.HasPrefix(tool.SiteURL, "https://") {
			t.Errorf("%s: siteUrl deveria ser https: %q", tool.ID, tool.SiteURL)
		}
		if !strings.HasPrefix(tool.DownloadURL, "https://") {
			t.Errorf("%s: downloadUrl deveria ser https: %q", tool.ID, tool.DownloadURL)
		}
		if tool.Status != "ok" && tool.Status != "missing" {
			t.Errorf("%s: status inválido %q", tool.ID, tool.Status)
		}
		if tool.Status == "ok" && strings.TrimSpace(tool.Path) == "" {
			t.Errorf("%s: status ok sem caminho", tool.ID)
		}
		if tool.Status == "missing" && strings.TrimSpace(tool.Path) != "" {
			t.Errorf("%s: status missing com caminho %q", tool.ID, tool.Path)
		}
	}
	if !seen["ffmpeg"] || !seen["ffprobe"] || !seen["vgmstream"] {
		t.Fatalf("catálogo de mídia incompleto: %+v", tools)
	}
}

func TestPickVideoEncoder(t *testing.T) {
	ffmpeg := FindFFmpeg()
	if ffmpeg == "" {
		t.Skip("ffmpeg.exe ausente")
	}
	enc := pickVideoEncoder(ffmpeg)
	if enc != "libx264" && enc != "libopenh264" {
		t.Fatalf("codificador H.264 inesperado: %q", enc)
	}
	if cached := pickVideoEncoder(ffmpeg); cached != enc {
		t.Fatalf("cache divergente: %q != %q", cached, enc)
	}
}
