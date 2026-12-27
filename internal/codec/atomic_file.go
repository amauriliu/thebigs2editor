package codec

import (
	"os"
	"path/filepath"
)

// WriteFileAtomic substitui um arquivo permitindo mudança de tamanho (ex.:
// arquivos de tela .tex/.big e vídeos .bik), mantendo as mesmas garantias de
// WriteAtomic: valida o candidato, confere o hash do original, cria backup
// verificado ao lado do original, grava em arquivo temporário com fsync e
// renomeia atomicamente. Devolve o caminho do backup.
func WriteFileAtomic(source, expectedHash string, candidate []byte, validator func([]byte) error) (string, error) {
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
	backup := MakeBackupPath(source)
	if err := copyFile(source, backup); err != nil {
		return "", dbErr("Falha ao gravar o arquivo: %v. Nenhum backup foi criado.", err)
	}
	backupData, err := os.ReadFile(backup)
	if err != nil || Sha256Hex(backupData) != expectedHash {
		_ = os.Remove(backup)
		return "", dbErr("A verificação do backup falhou; o original não foi substituído.")
	}
	dir := filepath.Dir(source)
	tempFile, err := os.CreateTemp(dir, "."+filepath.Base(source)+".*.tmp")
	if err != nil {
		return "", dbErr("Falha ao gravar o arquivo: %v. O backup criado está em: %s.", err, backup)
	}
	tempPath := tempFile.Name()
	cleanup := func() {
		_ = os.Remove(tempPath)
	}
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
	written, err := os.ReadFile(source)
	if err != nil || Sha256Hex(written) != Sha256Hex(candidate) {
		return backup, dbErr("A verificação após gravação falhou. O backup está preservado em: %s", backup)
	}
	return backup, nil
}
