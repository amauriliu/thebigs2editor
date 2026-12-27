package services

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// ErrFFmpegNotFound indica que o ffmpeg.exe não foi localizado.
var ErrFFmpegNotFound = errors.New("ffmpeg.exe não encontrado (coloque em tools_bin ao lado do editor/portable ou no PATH)")

// FindFFmpeg procura ffmpeg.exe em tools_bin ao lado do executável/portable,
// nos diretórios pais (incluindo o editor Python irmão) e no PATH.
func FindFFmpeg() string {
	if env := strings.TrimSpace(os.Getenv("TB2_FFMPEG")); env != "" {
		if st, err := os.Stat(env); err == nil && !st.IsDir() {
			return env
		}
	}
	var candidates []string
	addWithParents := func(start string) {
		dir := start
		for level := 0; level < 8; level++ {
			candidates = append(candidates,
				filepath.Join(dir, "tools_bin", "ffmpeg.exe"),
				filepath.Join(dir, "_internal", "tools_bin", "ffmpeg.exe"),
				filepath.Join(dir, "TheBigs2Editor", "tools_bin", "ffmpeg.exe"),
			)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		addWithParents(filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		addWithParents(wd)
	}
	for _, candidate := range candidates {
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	if path, err := exec.LookPath("ffmpeg"); err == nil {
		return path
	}
	return ""
}

// ErrFFprobeNotFound indica que o ffprobe.exe não foi localizado.
var ErrFFprobeNotFound = errors.New("ffprobe.exe não encontrado (coloque em tools_bin ao lado do editor/portable ou no PATH)")

// FindFFprobe procura ffprobe.exe em tools_bin ao lado do executável/portable,
// nos diretórios pais e no PATH. É um utilitário opcional da suíte FFmpeg.
func FindFFprobe() string {
	if env := strings.TrimSpace(os.Getenv("TB2_FFPROBE")); env != "" {
		if st, err := os.Stat(env); err == nil && !st.IsDir() {
			return env
		}
	}
	var candidates []string
	addWithParents := func(start string) {
		dir := start
		for level := 0; level < 8; level++ {
			candidates = append(candidates,
				filepath.Join(dir, "tools_bin", "ffprobe.exe"),
				filepath.Join(dir, "_internal", "tools_bin", "ffprobe.exe"),
				filepath.Join(dir, "TheBigs2Editor", "tools_bin", "ffprobe.exe"),
			)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		addWithParents(filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		addWithParents(wd)
	}
	for _, candidate := range candidates {
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	if path, err := exec.LookPath("ffprobe"); err == nil {
		return path
	}
	return ""
}

func configureHiddenProcess(cmd *exec.Cmd) {
	if runtime.GOOS == "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	}
}

func backgroundCacheDir() string {
	if env := strings.TrimSpace(os.Getenv("TB2_BACKGROUND_CACHE")); env != "" {
		_ = os.MkdirAll(env, 0o755)
		return env
	}
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "TheBigs2Editor", "backgrounds")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func cacheKey(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func videoDurationSeconds(frames int) float64 {
	if frames <= 0 {
		return 0
	}
	return float64(frames) * (1001.0 / 30000.0)
}

func posterSeekSeconds(duration float64) float64 {
	if duration <= 0 {
		return 0
	}
	seek := duration * 0.10
	if seek < 0.5 {
		seek = 0.5
	}
	if seek > 30.0 {
		seek = 30.0
	}
	return seek
}

func (s *EditorService) videoSource(rel, entry string) (dir, target, fingerprint string, info codec.BinkInfo, err error) {
	rel = forwardSlash(rel)
	if !validVideoRelEntry(rel, entry) {
		err = fmt.Errorf("vídeo inválido: %s", rel)
		return
	}
	dir, err = s.resolve()
	if err != nil {
		return
	}
	target = s.dataPath(dir, "misc/"+entry)
	fingerprint, err = fileFingerprint(target)
	if err != nil {
		err = fmt.Errorf("vídeo não encontrado: %s", rel)
		return
	}
	info, err = codec.ReadBikInfo(target)
	return
}

func videoOutputPath(rel, entry, fingerprint string) string {
	key := cacheKey(rel, entry, fingerprint, "mp4-v1")
	return filepath.Join(backgroundCacheDir(), "video-"+key+".mp4")
}

// VideoPosterFrame extrai um quadro de capa do .bik via ffmpeg e devolve PNG.
func (s *EditorService) VideoPosterFrame(rel, entry string, width int) ([]byte, error) {
	_, target, fingerprint, info, err := s.videoSource(rel, entry)
	if err != nil {
		return nil, err
	}
	ffmpeg := FindFFmpeg()
	if ffmpeg == "" {
		return nil, ErrFFmpegNotFound
	}
	if width <= 0 {
		width = 320
	}
	if width > 1920 {
		width = 1920
	}
	sourceW, sourceH := info.Width, info.Height
	if sourceW <= 0 || sourceH <= 0 {
		sourceW, sourceH = 16, 9
	}
	dw, dh := scaleFit(sourceW, sourceH, width, 0, true)
	seek := posterSeekSeconds(videoDurationSeconds(info.Frames))
	key := cacheKey(rel, entry, fingerprint, strconv.Itoa(dw), strconv.Itoa(dh), fmt.Sprintf("%.3f", seek))
	cachePath := filepath.Join(backgroundCacheDir(), "frame-"+key+".png")
	if data, err := os.ReadFile(cachePath); err == nil && len(data) > 0 {
		return data, nil
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if seek > 0.05 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", seek))
	}
	args = append(args,
		"-i", target, "-an", "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear", dw, dh),
		"-f", "image2pipe", "-vcodec", "png", "-",
	)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	configureHiddenProcess(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 240 {
			detail = detail[:240]
		}
		if detail != "" {
			return nil, fmt.Errorf("ffmpeg não devolveu o quadro: %s", detail)
		}
		return nil, fmt.Errorf("ffmpeg não devolveu o quadro: %v", err)
	}
	if stdout.Len() == 0 {
		return nil, fmt.Errorf("ffmpeg não devolveu o quadro")
	}
	data := stdout.Bytes()
	_ = os.WriteFile(cachePath, data, 0o644)
	return data, nil
}

// VideoPrepareStatus informa o andamento da transcodificação do .bik para MP4.
type VideoPrepareStatus struct {
	Status  string `json:"status"`
	Percent int    `json:"percent"`
	Error   string `json:"error"`
	Ready   bool   `json:"ready"`
}

type videoJob struct {
	mu      sync.Mutex
	status  string
	percent int
	errMsg  string
	outPath string
}

func (j *videoJob) snapshot() VideoPrepareStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	return VideoPrepareStatus{Status: j.status, Percent: j.percent, Error: j.errMsg, Ready: j.status == "ready"}
}

func (j *videoJob) setError(message string) {
	j.mu.Lock()
	j.status = "error"
	j.errMsg = message
	j.mu.Unlock()
}

func (j *videoJob) setReady() {
	j.mu.Lock()
	j.status = "ready"
	j.percent = 100
	j.errMsg = ""
	j.mu.Unlock()
}

func (j *videoJob) setPercent(percent int) {
	j.mu.Lock()
	if j.status == "rendering" && percent > j.percent {
		if percent > 99 {
			percent = 99
		}
		j.percent = percent
	}
	j.mu.Unlock()
}

// VideoPrepare inicia (se preciso) a transcodificação do .bik para MP4 em cache.
func (s *EditorService) VideoPrepare(rel, entry string) (VideoPrepareStatus, error) {
	rel = forwardSlash(rel)
	_, target, fingerprint, info, err := s.videoSource(rel, entry)
	if err != nil {
		return VideoPrepareStatus{}, err
	}
	ffmpeg := FindFFmpeg()
	if ffmpeg == "" {
		return VideoPrepareStatus{Status: "error", Error: ErrFFmpegNotFound.Error()}, nil
	}
	outPath := videoOutputPath(rel, entry, fingerprint)
	if st, err := os.Stat(outPath); err == nil && !st.IsDir() && st.Size() > 0 {
		return VideoPrepareStatus{Status: "ready", Percent: 100, Ready: true}, nil
	}
	s.videoMu.Lock()
	if s.videoJobs == nil {
		s.videoJobs = map[string]*videoJob{}
	}
	if s.videoSem == nil {
		s.videoSem = make(chan struct{}, 1)
	}
	job := s.videoJobs[outPath]
	if job != nil {
		st := job.snapshot()
		if st.Status != "error" {
			s.videoMu.Unlock()
			return st, nil
		}
		delete(s.videoJobs, outPath)
	}
	job = &videoJob{status: "rendering", outPath: outPath}
	s.videoJobs[outPath] = job
	sem := s.videoSem
	s.videoMu.Unlock()
	go s.runVideoTranscode(job, sem, ffmpeg, target, outPath, info.Frames)
	return job.snapshot(), nil
}

var videoEncoderCache sync.Map

// pickVideoEncoder escolhe o codificador H.264 disponível no ffmpeg: libx264
// quando o build oferece; senão libopenh264 (builds LGPL compartilhados).
// O resultado fica em cache por caminho do executável.
func pickVideoEncoder(ffmpeg string) string {
	if cached, ok := videoEncoderCache.Load(ffmpeg); ok {
		if enc, ok := cached.(string); ok && enc != "" {
			return enc
		}
	}
	enc := "libx264"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders")
	configureHiddenProcess(cmd)
	if out, err := cmd.Output(); err == nil {
		text := string(out)
		switch {
		case strings.Contains(text, "libx264"):
			enc = "libx264"
		case strings.Contains(text, "libopenh264"):
			enc = "libopenh264"
		}
	}
	videoEncoderCache.Store(ffmpeg, enc)
	return enc
}

func (s *EditorService) runVideoTranscode(job *videoJob, sem chan struct{}, ffmpeg, source, outPath string, totalFrames int) {
	sem <- struct{}{}
	defer func() { <-sem }()
	if st, err := os.Stat(outPath); err == nil && !st.IsDir() && st.Size() > 0 {
		job.setReady()
		return
	}
	if dir := filepath.Dir(outPath); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	tmpPath := outPath + ".tmp.mp4"
	_ = os.Remove(tmpPath)
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", source,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", "scale=-2:360:flags=fast_bilinear",
	}
	if pickVideoEncoder(ffmpeg) == "libopenh264" {
		// Builds LGPL (sem libx264) trazem o libopenh264: H.264 compatível com <video>.
		args = append(args, "-c:v", "libopenh264", "-b:v", "1200k", "-pix_fmt", "yuv420p")
	} else {
		args = append(args, "-c:v", "libx264", "-preset", "ultrafast", "-crf", "26", "-pix_fmt", "yuv420p")
	}
	args = append(args,
		"-c:a", "aac", "-b:a", "96k",
		"-movflags", "+faststart",
		"-progress", "pipe:1", "-nostats",
		"-f", "mp4", tmpPath,
	)
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	configureHiddenProcess(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		job.setError("não foi possível iniciar o ffmpeg: " + err.Error())
		return
	}
	if err := cmd.Start(); err != nil {
		job.setError("não foi possível iniciar o ffmpeg: " + err.Error())
		return
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "frame=") {
			if n, err := strconv.Atoi(strings.TrimSpace(line[len("frame="):])); err == nil && n >= 0 && totalFrames > 0 {
				job.setPercent(n * 100 / totalFrames)
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 400 {
			detail = detail[:400]
		}
		if detail == "" {
			detail = err.Error()
		}
		job.setError("falha ao converter vídeo: " + detail)
		return
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		job.setError("falha ao salvar vídeo convertido: " + err.Error())
		return
	}
	success = true
	job.setReady()
}

// PickBackgroundVideo abre o diálogo nativo para escolher um .bik de origem.
func (s *EditorService) PickBackgroundVideo(rel, entry string) (VideoPickResult, error) {
	rel = forwardSlash(rel)
	if !validVideoRelEntry(rel, entry) {
		return VideoPickResult{}, fmt.Errorf("vídeo inválido: %s", rel)
	}
	dir, err := s.resolve()
	if err != nil {
		return VideoPickResult{}, err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return VideoPickResult{}, fmt.Errorf("diálogo nativo indisponível")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle("Trocar vídeo (.bik)").
		AddFilter("Vídeo Bink", "*.bik").
		AddFilter("Todos os arquivos", "*.*").
		PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return VideoPickResult{Cancelled: true}, nil
		}
		return VideoPickResult{}, err
	}
	if strings.TrimSpace(path) == "" {
		return VideoPickResult{Cancelled: true}, nil
	}
	target := s.dataPath(dir, "misc/"+entry)
	absSource, err := filepath.Abs(path)
	if err != nil {
		return VideoPickResult{}, err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return VideoPickResult{}, err
	}
	if strings.EqualFold(filepath.Clean(absSource), filepath.Clean(absTarget)) {
		return VideoPickResult{}, fmt.Errorf("Escolha um arquivo de vídeo diferente do original.")
	}
	info, err := codec.ReadBikInfo(path)
	if err != nil {
		return VideoPickResult{}, fmt.Errorf("Arquivo não é um vídeo Bink válido: %v", err)
	}
	if !info.Valid {
		return VideoPickResult{}, fmt.Errorf("Arquivo não é um vídeo Bink válido: %s", info.Reason)
	}
	return VideoPickResult{
		Path:      path,
		Name:      filepath.Base(path),
		Width:     info.Width,
		Height:    info.Height,
		Frames:    info.Frames,
		Size:      info.Size,
		Signature: info.Signature,
		Valid:     true,
		Reason:    info.Reason,
	}, nil
}

// ExportBackgroundVideo copia o .bik atual (sourcePath vazio) ou um arquivo
// pendente escolhido para um destino selecionado no diálogo nativo.
func (s *EditorService) ExportBackgroundVideo(rel, entry, sourcePath, suggestedName string) (string, error) {
	rel = forwardSlash(rel)
	if !validVideoRelEntry(rel, entry) {
		return "", fmt.Errorf("vídeo inválido: %s", rel)
	}
	var src string
	if strings.TrimSpace(sourcePath) != "" {
		src = sourcePath
	} else {
		dir, err := s.resolve()
		if err != nil {
			return "", err
		}
		src = s.dataPath(dir, "misc/"+entry)
	}
	stat, err := os.Stat(src)
	if err != nil || stat.IsDir() {
		return "", fmt.Errorf("arquivo de vídeo não encontrado: %s", src)
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	name := filepath.Base(strings.TrimSpace(suggestedName))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = entry
	}
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                "Exportar vídeo (.bik)",
		Filename:             name,
		CanCreateDirectories: true,
		Filters:              []application.FileFilter{{DisplayName: "Vídeo Bink", Pattern: "*.bik"}},
		AllowOtherFileTypes:  true,
	})
	dest, err := dlg.PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return "", nil
		}
		return "", err
	}
	if strings.TrimSpace(dest) == "" {
		return "", nil
	}
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return "", err
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Clean(absSrc), filepath.Clean(absDest)) {
		return "", fmt.Errorf("o destino da exportação não pode ser o próprio arquivo de origem")
	}
	in, err := os.Open(src)
	if err != nil {
		return "", fmt.Errorf("não foi possível abrir o vídeo: %v", err)
	}
	defer in.Close()
	dir := filepath.Dir(absDest)
	tmp, err := os.CreateTemp(dir, ".export-*.tmp")
	if err != nil {
		return "", fmt.Errorf("não foi possível gravar a exportação: %v", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.Copy(tmp, in); err != nil {
		return "", fmt.Errorf("falha ao exportar o vídeo: %v", err)
	}
	if err := tmp.Sync(); err != nil {
		return "", fmt.Errorf("falha ao exportar o vídeo: %v", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("falha ao exportar o vídeo: %v", err)
	}
	if err := os.Rename(tmpPath, absDest); err != nil {
		return "", fmt.Errorf("falha ao salvar a exportação: %v", err)
	}
	ok = true
	return absDest, nil
}

// WrapAssetsHandler envolve o handler de assets com as rotas /api/backgrounds/*
// (prévias PNG, capas e streaming MP4 com Range), /api/heads/* (prévias PNG de
// texturas de rosto), /api/photos/* (prévias PNG de fotos 2D) e /api/audio/*
// (prévia WAV das faixas XMA).
func WrapAssetsHandler(s *EditorService, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/backgrounds/"):
			s.serveBackgroundsHTTP(w, r)
			return
		case strings.HasPrefix(r.URL.Path, "/api/heads/"):
			s.serveHeadsHTTP(w, r)
			return
		case strings.HasPrefix(r.URL.Path, "/api/photos/"):
			s.servePhotosHTTP(w, r)
			return
		case strings.HasPrefix(r.URL.Path, "/api/audio/"):
			s.serveAudioHTTP(w, r)
			return
		case strings.HasPrefix(r.URL.Path, "/api/kits/"):
			s.serveKitsHTTP(w, r)
			return
		}
		if fallback != nil {
			fallback.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

func writeHTTPError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(message))
}

func writeHTTPJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *EditorService) serveBackgroundsHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	query := r.URL.Query()
	rel := query.Get("rel")
	entry := query.Get("entry")
	switch r.URL.Path {
	case "/api/backgrounds/preview":
		if rel == "" || entry == "" {
			writeHTTPError(w, http.StatusBadRequest, "parâmetros rel e entry são obrigatórios")
			return
		}
		width := 0
		if raw := query.Get("w"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 0 {
				writeHTTPError(w, http.StatusBadRequest, "largura inválida")
				return
			}
			width = parsed
			if width > 4096 {
				width = 4096
			}
		}
		data, err := s.BackgroundPreview(rel, entry, width)
		if err != nil {
			writeHTTPError(w, http.StatusNotFound, err.Error())
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	case "/api/backgrounds/video/frame":
		if rel == "" || entry == "" {
			writeHTTPError(w, http.StatusBadRequest, "parâmetros rel e entry são obrigatórios")
			return
		}
		width := 320
		if raw := query.Get("w"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed <= 0 {
				writeHTTPError(w, http.StatusBadRequest, "largura inválida")
				return
			}
			width = parsed
		}
		data, err := s.VideoPosterFrame(rel, entry, width)
		if err != nil {
			if errors.Is(err, ErrFFmpegNotFound) {
				writeHTTPError(w, http.StatusServiceUnavailable, err.Error())
				return
			}
			writeHTTPError(w, http.StatusNotFound, err.Error())
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	case "/api/backgrounds/video/prepare":
		if rel == "" || entry == "" {
			writeHTTPError(w, http.StatusBadRequest, "parâmetros rel e entry são obrigatórios")
			return
		}
		status, err := s.VideoPrepare(rel, entry)
		if err != nil {
			writeHTTPError(w, http.StatusNotFound, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, status)
	case "/api/backgrounds/video/stream":
		rel = forwardSlash(rel)
		if rel == "" || entry == "" || !validVideoRelEntry(rel, entry) {
			writeHTTPError(w, http.StatusBadRequest, "vídeo inválido")
			return
		}
		dir, err := s.resolve()
		if err != nil {
			writeHTTPError(w, http.StatusInternalServerError, err.Error())
			return
		}
		target := s.dataPath(dir, "misc/"+entry)
		fingerprint, err := fileFingerprint(target)
		if err != nil {
			writeHTTPError(w, http.StatusNotFound, "vídeo não encontrado")
			return
		}
		outPath := videoOutputPath(rel, entry, fingerprint)
		file, err := os.Open(outPath)
		if err != nil {
			writeHTTPError(w, http.StatusConflict, "vídeo ainda não foi preparado")
			return
		}
		defer file.Close()
		stat, err := file.Stat()
		if err != nil {
			writeHTTPError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", entry+".mp4"))
		http.ServeContent(w, r, entry+".mp4", stat.ModTime(), file)
	default:
		writeHTTPError(w, http.StatusNotFound, "rota não encontrada")
	}
}
