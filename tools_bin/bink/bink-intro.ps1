[CmdletBinding()]
param(
  [Parameter(Mandatory = $true)][string]$Source,
  [string]$Output = "",
  [string]$WorkDir = (Join-Path $env:TEMP 'bik_intro'),
  [ValidateSet('auto', 'libx264', 'libopenh264')][string]$Encoder = 'auto',
  [int]$TestSeconds = 0,
  [switch]$ReuseIntermediate,
  [string]$InstallPath = ""
)

$ErrorActionPreference = 'Stop'

function Fail([string]$Message) {
  Write-Host "ERRO: $Message" -ForegroundColor Red
  exit 1
}

# Executa um programa externo e captura stdout+stderr sem que o PowerShell 5.1
# transforme linhas de stderr (comuns no ffmpeg/ffprobe) em erro terminante.
function Invoke-NativeCapture([string]$File, [string[]]$Arguments) {
  $old = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    $text = (& $File @Arguments 2>&1 | Out-String)
    $code = $LASTEXITCODE
  } finally {
    $ErrorActionPreference = $old
  }
  return [PSCustomObject]@{ Output = $text; ExitCode = $code }
}

$binkDir = $PSScriptRoot
$toolsBin = Split-Path $binkDir -Parent
$rad = Join-Path $binkDir 'RADTools\radvideo64.exe'
if (-not (Test-Path -LiteralPath $rad)) { Fail "radvideo64.exe nao encontrado em $rad" }

# Prefere um FFmpeg GPL colocado em tools_bin\bink\ffmpeg; senao usa tools_bin\ffmpeg.exe.
$ffDir = Join-Path $binkDir 'ffmpeg'
$ff = Join-Path $ffDir 'ffmpeg.exe'
$ffprobe = Join-Path $ffDir 'ffprobe.exe'
if (-not (Test-Path -LiteralPath $ff)) {
  $ffDir = $toolsBin
  $ff = Join-Path $ffDir 'ffmpeg.exe'
  $ffprobe = Join-Path $ffDir 'ffprobe.exe'
}
if (-not (Test-Path -LiteralPath $ff)) { Fail "ffmpeg.exe nao encontrado em $toolsBin (ou em $binkDir\ffmpeg)" }
if (-not (Test-Path -LiteralPath $ffprobe)) { Fail "ffprobe.exe nao encontrado em $ffDir" }
if ((-not $ReuseIntermediate) -and (-not (Test-Path -LiteralPath $Source))) { Fail "video fonte nao encontrado: $Source" }

$encRes = Invoke-NativeCapture $ff @('-hide_banner', '-encoders')
$encText = $encRes.Output
$filtersText = (Invoke-NativeCapture $ff @('-hide_banner', '-filters')).Output
if ($filtersText -match '(?m)^\s*\S+\s+cropdetect\s') { $cropFilter = 'cropdetect=limit=24:round=2:reset=0'; $cropName = 'cropdetect' }
else { $cropFilter = 'bbox=min_val=24,metadata=print'; $cropName = 'bbox' }
function Has-Encoder([string]$Name) {
  return ($encText -match ("(?m)^\s*V\S*\s+" + [regex]::Escape($Name) + "\s"))
}
if ($Encoder -eq 'auto') {
  if (Has-Encoder 'libx264') { $Encoder = 'libx264' }
  elseif (Has-Encoder 'libopenh264') { $Encoder = 'libopenh264' }
  else { Fail 'nenhum codificador H.264 compativel (libx264/libopenh264) encontrado no ffmpeg' }
} elseif (-not (Has-Encoder $Encoder)) {
  Fail "encoder $Encoder nao disponivel neste ffmpeg"
}

New-Item -ItemType Directory -Force -Path $WorkDir | Out-Null
if ([string]::IsNullOrWhiteSpace($Output)) {
  if ($TestSeconds -gt 0) { $Output = Join-Path $WorkDir 'test.bik' }
  else { $Output = Join-Path $WorkDir 'intro_new.bik' }
}
$Output = [IO.Path]::GetFullPath($Output)
$outParent = Split-Path $Output -Parent
if ($outParent -and (-not (Test-Path -LiteralPath $outParent))) { New-Item -ItemType Directory -Force -Path $outParent | Out-Null }
if ($TestSeconds -gt 0) { $inter = Join-Path $WorkDir 'inter_test.mp4' }
else { $inter = Join-Path $WorkDir 'inter_full.mp4' }

if (-not $ReuseIntermediate) {
  $ffArgs = @('-hide_banner', '-loglevel', 'error', '-y', '-i', $Source)
  if ($TestSeconds -gt 0) { $ffArgs += @('-t', [string]$TestSeconds) }
  $ffArgs += @('-vf', 'scale=1280:720:flags=lanczos,setsar=1,fps=30000/1001')
  if ($Encoder -eq 'libx264') { $ffArgs += @('-c:v', 'libx264', '-preset', 'fast', '-crf', '8') }
  else { $ffArgs += @('-c:v', 'libopenh264', '-b:v', '20M') }
  $ffArgs += @('-pix_fmt', 'yuv420p', '-c:a', 'aac', '-b:a', '320k', '-ar', '48000', '-ac', '2', '-movflags', '+faststart', $inter)
  Write-Host "[1/4] Gerando intermediario H.264 1280x720 ($Encoder) com FFmpeg..."
  $sw = [Diagnostics.Stopwatch]::StartNew()
  $ffRes = Invoke-NativeCapture $ff $ffArgs
  if ($ffRes.ExitCode -ne 0) { Fail ("ffmpeg falhou (exit {0}): {1}" -f $ffRes.ExitCode, $ffRes.Output.Trim()) }
  $sw.Stop()
  Write-Host ("      ok em {0:N1}s: {1}" -f $sw.Elapsed.TotalSeconds, $inter)
} elseif (-not (Test-Path -LiteralPath $inter)) {
  Fail "intermediario nao encontrado para -ReuseIntermediate: $inter"
}

Write-Host "[2/4] Codificando BIK com RAD Video Tools (o encode completo leva ~16 min)..."
Remove-Item -LiteralPath $Output -Force -ErrorAction SilentlyContinue
$a = @(
  'binkc', ('"' + $inter + '"'), ('"' + $Output + '"'),
  '/Bink1Old', '/BinkAudio11Deprecated', '/DataRate1720000',
  '/SoundCompress4', '/OutputSndRate48000', '/Overwrite', '/AutoClose'
)
$sw = [Diagnostics.Stopwatch]::StartNew()
$p = Start-Process -FilePath $rad -ArgumentList $a -Wait -PassThru -WorkingDirectory $WorkDir
$sw.Stop()
if ($p.ExitCode -ne 0) { Fail "radvideo64 binkc falhou (exit $($p.ExitCode))" }
if (-not (Test-Path -LiteralPath $Output)) { Fail "BIK nao foi gerado: $Output" }
Write-Host ("      ok em {0:N1}s: {1}" -f $sw.Elapsed.TotalSeconds, $Output)

Write-Host "[3/4] Validando cabecalho, codecs e enquadramento (cropdetect/bbox)..."
$errors = New-Object System.Collections.Generic.List[string]
$bytes = [IO.File]::ReadAllBytes($Output)
if ($bytes.Length -lt 56) {
  $errors.Add('arquivo BIK menor que 56 bytes')
} else {
  $magic = [Text.Encoding]::ASCII.GetString($bytes, 0, 4)
  $declarado = [BitConverter]::ToUInt32($bytes, 4)
  $frames = [BitConverter]::ToUInt32($bytes, 8)
  $maiorFrame = [BitConverter]::ToUInt32($bytes, 12)
  $w = [BitConverter]::ToUInt32($bytes, 20)
  $h = [BitConverter]::ToUInt32($bytes, 24)
  $fpsNum = [BitConverter]::ToUInt32($bytes, 28)
  $fpsDen = [BitConverter]::ToUInt32($bytes, 32)
  $flagsVideo = [BitConverter]::ToUInt32($bytes, 36)
  $faixas = [BitConverter]::ToUInt32($bytes, 40)
  $maxDec = [BitConverter]::ToUInt32($bytes, 44)
  $taxa = [BitConverter]::ToUInt16($bytes, 48)
  $audioFlags = [BitConverter]::ToUInt16($bytes, 50)
  $fps = if ($fpsDen -gt 0) { $fpsNum / $fpsDen } else { 0 }
  if ($magic -ne 'BIKi') { $errors.Add("Magic=$magic (esperado BIKi)") }
  if ($frames -eq 0) { $errors.Add('Frames=0') }
  if ($w -ne 1280 -or $h -ne 720) { $errors.Add("resolucao ${w}x${h} (esperado 1280x720)") }
  if ([math]::Abs($fps - (30000 / 1001)) -gt 0.05) { $errors.Add("fps $fpsNum/$fpsDen (esperado ~30000/1001)") }
  if ($flagsVideo -ne 0) { $errors.Add(("FlagsVideo=0x{0:X8} (esperado 0x00000000)" -f $flagsVideo)) }
  if ($faixas -ne 1) { $errors.Add("FaixasAudio=$faixas (esperado 1)") }
  if ($maxDec -ne 145920) { $errors.Add("MaxDec=$maxDec (esperado 145920)") }
  if ($taxa -ne 48000) { $errors.Add("Taxa=$taxa (esperado 48000)") }
  if ($audioFlags -ne 0x7000) { $errors.Add(("AudioFlags=0x{0:X4} (esperado 0x7000)" -f $audioFlags)) }
  Write-Host ("      BIKi: {0} frames, {1}x{2}, fps {3}/{4}, AudioFlags=0x{5:X4}, FaixasAudio={6}, Taxa={7}, MaxDec={8}" -f $frames, $w, $h, $fpsNum, $fpsDen, $audioFlags, $faixas, $taxa, $maxDec)
}

$probeRes = Invoke-NativeCapture $ffprobe @('-v', 'error', '-show_entries', 'format=duration,size,bit_rate:stream=index,codec_name,codec_type,width,height,r_frame_rate,sample_rate,channels', '-of', 'default=nw=1', $Output)
$probe = $probeRes.Output
if ($probeRes.ExitCode -ne 0) {
  $errors.Add("ffprobe falhou (exit $($probeRes.ExitCode)): $($probe.Trim())")
} else {
  foreach ($needle in @('codec_name=binkvideo', 'codec_name=binkaudio_dct', 'width=1280', 'height=720', 'r_frame_rate=30000/1001', 'sample_rate=48000', 'channels=2')) {
    if ($probe -notmatch ("(?m)^" + [regex]::Escape($needle) + "\s*$")) { $errors.Add("ffprobe: esperado $needle") }
  }
  $duration = 0.0
  $m = [regex]::Match($probe, '(?m)^duration=([0-9.]+)')
  if ($m.Success) { $duration = [double]::Parse($m.Groups[1].Value, [Globalization.CultureInfo]::InvariantCulture) }
  if ($duration -le 0) {
    $errors.Add('ffprobe: duracao invalida')
  } else {
    if ($duration -gt 6) { $times = @([math]::Round($duration * 0.35, 2), [math]::Round($duration * 0.7, 2)) }
    else { $times = @([math]::Max(0.2, [math]::Round($duration * 0.25, 2)), [math]::Max(0.2, [math]::Round($duration * 0.65, 2))) }
    foreach ($t in $times) {
      $tt = $t.ToString([Globalization.CultureInfo]::InvariantCulture)
      $cdRes = Invoke-NativeCapture $ff @('-hide_banner', '-ss', $tt, '-i', $Output, '-vf', $cropFilter, '-frames:v', '3', '-f', 'null', '-')
      $ms = [regex]::Matches($cdRes.Output, 'crop=(\d+:\d+:\d+:\d+)')
      if ($ms.Count -eq 0) {
        $errors.Add("$cropName sem resultado em ${tt}s")
      } else {
        $crop = $ms[$ms.Count - 1].Groups[1].Value
        Write-Host ("      {0} @{1}s = crop={2}" -f $cropName, $tt, $crop)
        if ($crop -ne '1280:720:0:0') { $errors.Add("$cropName em ${tt}s = crop=$crop (esperado 1280:720:0:0)") }
      }
    }
  }
}

if ($errors.Count -gt 0) {
  Write-Host ''
  foreach ($e in $errors) { Write-Host "FALHOU: $e" -ForegroundColor Red }
  Fail "validacao do BIK falhou ($($errors.Count) erro(s)); arquivo mantido para inspecao: $Output"
}

$hash = (Get-FileHash -LiteralPath $Output -Algorithm SHA256).Hash
$size = (Get-Item -LiteralPath $Output).Length
Write-Host "[4/4] Validacao concluida."
Write-Host ("      Arquivo : {0}" -f $Output)
Write-Host ("      Tamanho : {0:N0} bytes ({1:N2} MB)" -f $size, ($size / 1MB))
Write-Host ("      SHA-256 : {0}" -f $hash)
Write-Host ("      Interm. : {0} (encoder {1})" -f $inter, $Encoder)

if (-not [string]::IsNullOrWhiteSpace($InstallPath)) {
  $InstallPath = [IO.Path]::GetFullPath($InstallPath)
  if (Test-Path -LiteralPath $InstallPath) {
    $bak = "$InstallPath.bak"
    if (Test-Path -LiteralPath $bak) { $bak = "$InstallPath.bak_" + (Get-Date -Format 'yyyyMMdd_HHmmss') }
    Copy-Item -LiteralPath $InstallPath -Destination $bak -Force
    Write-Host "Backup  : $bak"
  }
  $instDir = Split-Path $InstallPath -Parent
  if ($instDir -and (-not (Test-Path -LiteralPath $instDir))) { New-Item -ItemType Directory -Force -Path $instDir | Out-Null }
  Copy-Item -LiteralPath $Output -Destination $InstallPath -Force
  Write-Host "Instalado: $InstallPath"
}
exit 0
