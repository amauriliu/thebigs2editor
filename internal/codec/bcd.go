// Package codec contém o núcleo binário do editor The Bigs 2 portado para Go.
//
// Regras invioláveis (contrato da migração):
//   - nunca gravar sem backup verificado;
//   - nunca mudar o tamanho de um arquivo .bcd;
//   - preservar byte a byte tudo que não foi editado;
//   - validar o candidato antes e depois de gravar.
package codec

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DatabaseError indica arquivo ausente, incompatível ou dados inválidos.
type DatabaseError struct{ Msg string }

func (e *DatabaseError) Error() string { return e.Msg }

func dbErr(format string, args ...any) error {
	return &DatabaseError{Msg: fmt.Sprintf(format, args...)}
}

// IsDatabaseError informa se o erro é de validação/formato do banco.
func IsDatabaseError(err error) bool {
	var target *DatabaseError
	return errors.As(err, &target)
}

// Sha256Hex devolve o SHA-256 em hexadecimal minúsculo.
func Sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// toInt replica int(value) do Python para os tipos vindos de JSON/UI.
func toInt(value any) (int, error) {
	switch v := value.(type) {
	case int:
		return v, nil
	case int8:
		return int(v), nil
	case int16:
		return int(v), nil
	case int32:
		return int(v), nil
	case int64:
		return int(v), nil
	case uint:
		return int(v), nil
	case uint8:
		return int(v), nil
	case uint16:
		return int(v), nil
	case uint32:
		return int(v), nil
	case uint64:
		return int(v), nil
	case float32:
		return int(v), nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("valor inválido")
		}
		return int(v), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case string:
		text := strings.TrimSpace(v)
		n, err := strconv.Atoi(text)
		if err != nil {
			return 0, fmt.Errorf("valor inválido")
		}
		return n, nil
	case interface{ Int64() (int64, error) }:
		n, err := v.Int64()
		if err != nil {
			return 0, fmt.Errorf("valor inválido")
		}
		return int(n), nil
	default:
		return 0, fmt.Errorf("valor inválido")
	}
}

// goString replica str(value) para os campos de texto editáveis.
func goString(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprint(value)
}

// MakeBackupPath gera um caminho de backup no mesmo diretório, no padrão
// usado pelo editor Python: <nome>.bak_editor_<AAAAMMDD_HHMMSS>[_N].
func MakeBackupPath(source string) string {
	stamp := time.Now().Format("20060102_150405")
	dir := filepath.Dir(source)
	base := filepath.Base(source)
	candidate := filepath.Join(dir, base+".bak_editor_"+stamp)
	suffix := 1
	for {
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s.bak_editor_%s_%d", base, stamp, suffix))
		suffix++
	}
}

// WriteAtomic confere o hash do original, cria backup verificado, grava o
// candidato em arquivo temporário no mesmo diretório e substitui o original.
// Devolve o caminho do backup.
func WriteAtomic(source, expectedHash string, candidate []byte, validator func([]byte) error) (string, error) {
	if validator != nil {
		if err := validator(candidate); err != nil {
			return "", err
		}
	}
	current, err := os.ReadFile(source)
	if err != nil {
		return "", dbErr("Não foi possível reler o arquivo antes de gravar: %v", err)
	}
	if Sha256Hex(current) != expectedHash {
		return "", dbErr("O arquivo mudou desde que foi aberto. Reabra-o para não sobrescrever alterações mais recentes.")
	}
	if len(candidate) != len(current) {
		return "", dbErr("O tamanho do arquivo mudaria; gravação cancelada.")
	}
	backup := MakeBackupPath(source)
	var tempPath string
	cleanup := func() {
		if tempPath != "" {
			_ = os.Remove(tempPath)
		}
	}
	if err := copyFile(source, backup); err != nil {
		return "", dbErr("Falha ao gravar o arquivo: %v. Nenhum backup foi criado.", err)
	}
	backupData, err := os.ReadFile(backup)
	if err != nil || Sha256Hex(backupData) != expectedHash {
		return "", dbErr("A verificação do backup falhou; arquivo original não foi substituído.")
	}
	dir := filepath.Dir(source)
	tempFile, err := os.CreateTemp(dir, "."+filepath.Base(source)+".*.tmp")
	if err != nil {
		return "", dbErr("Falha ao gravar o arquivo: %v. O backup criado está em: %s.", err, backup)
	}
	tempPath = tempFile.Name()
	if _, err := tempFile.Write(candidate); err != nil {
		_ = tempFile.Close()
		cleanup()
		return "", dbErr("Falha ao gravar o arquivo: %v. O backup criado está em: %s.", err, backup)
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		cleanup()
		return "", dbErr("Falha ao gravar o arquivo: %v. O backup criado está em: %s.", err, backup)
	}
	if err := tempFile.Close(); err != nil {
		cleanup()
		return "", dbErr("Falha ao gravar o arquivo: %v. O backup criado está em: %s.", err, backup)
	}
	if err := os.Rename(tempPath, source); err != nil {
		cleanup()
		return "", dbErr("Falha ao gravar o arquivo: %v. O backup criado está em: %s.", err, backup)
	}
	tempPath = ""
	written, err := os.ReadFile(source)
	if err != nil {
		return backup, dbErr("A verificação após gravação falhou. O backup está preservado em: %s", backup)
	}
	if Sha256Hex(written) != Sha256Hex(candidate) {
		return backup, dbErr("A verificação após gravação falhou. O backup está preservado em: %s", backup)
	}
	return backup, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// ReadFile lê um arquivo do jogo convertendo erro de sistema em DatabaseError.
func ReadFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler o arquivo: %v", err)
	}
	return data, nil
}
