package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// dialogCancelled reconhece o cancelamento do usuário nos diálogos nativos do
// Wails (que retornam erro "cancelled by user" em vez de caminho vazio).
func dialogCancelled(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cancelled by user") || strings.Contains(msg, "canceled by user")
}

// writeExportFile grava uma exportação fora do jogo usando arquivo temporário
// na mesma pasta, fsync e rename atômico (substituindo o destino confirmado
// pelo diálogo nativo).
func writeExportFile(dest string, data []byte) error {
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return fmt.Errorf("destino de exportação inválido: %v", err)
	}
	dir := filepath.Dir(absDest)
	tmp, err := os.CreateTemp(dir, ".export-*.tmp")
	if err != nil {
		return fmt.Errorf("não foi possível gravar a exportação: %v", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("falha ao exportar: %v", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("falha ao exportar: %v", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("falha ao exportar: %v", err)
	}
	if err := os.Rename(tmpPath, absDest); err != nil {
		return fmt.Errorf("falha ao salvar a exportação: %v", err)
	}
	ok = true
	return nil
}

// exportFileName limpa um nome sugerido vindo do frontend, garantindo uma
// extensão padrão quando o usuário/frontend não informar nenhuma.
func exportFileName(suggested, fallback, ext string) string {
	name := filepath.Base(strings.TrimSpace(suggested))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = fallback
	}
	if ext != "" && !strings.HasSuffix(strings.ToLower(name), strings.ToLower(ext)) {
		if filepath.Ext(name) == "" {
			name += ext
		}
	}
	return name
}

func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(absA), filepath.Clean(absB))
}
