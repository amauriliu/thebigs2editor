package codec

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileAtomicChangesSizeAndCreatesVerifiedBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "systemtextures.tex")
	original := []byte{0, 1, 2, 3, 4, 5, 6, 7}
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	candidate := append([]byte{9, 8, 7, 9}, original...)
	validatorCalled := false
	backup, err := WriteFileAtomic(path, Sha256Hex(original), candidate, func(b []byte) error {
		validatorCalled = true
		if !bytes.Equal(b, candidate) {
			return errors.New("candidato inesperado")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	if !validatorCalled {
		t.Fatal("validador não foi chamado")
	}
	if !strings.Contains(filepath.Base(backup), "systemtextures.tex.bak_editor_") {
		t.Fatalf("nome de backup inesperado: %s", backup)
	}
	backupData, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backupData, original) {
		t.Fatal("backup não contém o original")
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written, candidate) {
		t.Fatal("arquivo gravado difere do candidato")
	}
	if len(written) == len(original) {
		t.Fatal("o teste deveria mudar o tamanho do arquivo")
	}
	tmps, _ := filepath.Glob(filepath.Join(dir, ".systemtextures.tex.*.tmp"))
	if len(tmps) != 0 {
		t.Fatalf("sobraram temporários: %v", tmps)
	}
}

func TestWriteFileAtomicRejectsBeforeBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "loading.big")
	original := []byte("conteudo original")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	originalHash := Sha256Hex(original)

	// Validador rejeita: sem backup e sem alteração.
	if _, err := WriteFileAtomic(path, originalHash, []byte("outro"), func([]byte) error {
		return errors.New("candidato inválido")
	}); err == nil {
		t.Fatal("candidato rejeitado pelo validador deveria falhar")
	}
	// Hash esperado desatualizado: sem backup e sem alteração.
	if _, err := WriteFileAtomic(path, Sha256Hex([]byte("outro original")), []byte("novo"), func([]byte) error {
		return nil
	}); err == nil {
		t.Fatal("hash desatualizado deveria falhar")
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written, original) {
		t.Fatal("arquivo original foi alterado após erro")
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "loading.big.bak_editor_*"))
	if len(backups) != 0 {
		t.Fatalf("nenhum backup deveria existir: %v", backups)
	}
	tmps, _ := filepath.Glob(filepath.Join(dir, ".loading.big.*.tmp"))
	if len(tmps) != 0 {
		t.Fatalf("sobraram temporários: %v", tmps)
	}
}
