param(
  [string]$Version = "0.2.0",
  [switch]$SkipBuild,
  [switch]$KeepStaging
)

$ErrorActionPreference = 'Stop'
$repo = $PSScriptRoot
if (-not $repo) { $repo = (Get-Location).Path }

function Invoke-WailsBuild {
  $cmd = Get-Command wails3 -ErrorAction SilentlyContinue
  if (-not $cmd) {
    throw "wails3 nao encontrado no PATH. Instale com: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0"
  }
  $old = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    & wails3 build -nocolour
    $code = $LASTEXITCODE
  } finally {
    $ErrorActionPreference = $old
  }
  if ($code -ne 0) { throw "wails3 build falhou (exit $code)" }
}

Push-Location $repo
try {
  $exe = Join-Path $repo 'bin\thebigs2editor.exe'
  if (-not $SkipBuild) {
    Write-Host "[1/4] Build Wails (wails3 build -nocolour)..."
    Invoke-WailsBuild
  } else {
    Write-Host "[1/4] Build ignorado (-SkipBuild)."
  }
  $dist = Join-Path $repo 'frontend\dist'
  if (Test-Path $dist) {
    $gitkeep = Join-Path $dist '.gitkeep'
    if (-not (Test-Path $gitkeep)) { New-Item -ItemType File -Path $gitkeep | Out-Null }
  }
  if (-not (Test-Path $exe)) {
    throw "Executavel nao encontrado: $exe. Rode sem -SkipBuild."
  }

  $outRoot = Join-Path $repo 'dist-portable'
  $stageRoot = Join-Path $outRoot 'stage'
  $stage = Join-Path $stageRoot 'TheBigs2Editor'
  $zip = Join-Path $outRoot ("TheBigs2Editor-v{0}-portable.zip" -f $Version)

  Write-Host "[2/4] Montando pasta portatil..."
  if (Test-Path $stageRoot) { Remove-Item $stageRoot -Recurse -Force }
  New-Item -ItemType Directory -Force -Path $stage | Out-Null
  Copy-Item -LiteralPath $exe -Destination (Join-Path $stage 'thebigs2editor.exe')
  Copy-Item -LiteralPath (Join-Path $repo 'tools_bin') -Destination (Join-Path $stage 'tools_bin') -Recurse
  $gpl = Join-Path $stage 'tools_bin\bink\ffmpeg'
  if (Test-Path $gpl) { Remove-Item $gpl -Recurse -Force }
  Copy-Item -LiteralPath (Join-Path $repo 'README.md') -Destination (Join-Path $stage 'README.md')

  $readmePath = Join-Path $repo 'packaging\portable\LEIA-ME.txt'
  $readme = [IO.File]::ReadAllText($readmePath, [Text.Encoding]::UTF8)
  $readme = $readme.Replace('@VERSION@', $Version) -replace "`r?`n", "`r`n"
  [IO.File]::WriteAllText((Join-Path $stage 'LEIA-ME.txt'), $readme, (New-Object Text.UTF8Encoding($false)))

  $launcherPath = Join-Path $repo 'packaging\portable\Iniciar Editor.cmd'
  $launcher = [IO.File]::ReadAllText($launcherPath, [Text.Encoding]::ASCII) -replace "`r?`n", "`r`n"
  [IO.File]::WriteAllText((Join-Path $stage 'Iniciar Editor.cmd'), $launcher, [Text.Encoding]::ASCII)

  Write-Host "[3/4] Compactando ZIP..."
  New-Item -ItemType Directory -Force -Path $outRoot | Out-Null
  if (Test-Path $zip) { Remove-Item $zip -Force }
  Add-Type -AssemblyName System.IO.Compression.FileSystem
  # O ZIP ja tem a pasta raiz TheBigs2Editor (stageRoot contem apenas ela).
  [System.IO.Compression.ZipFile]::CreateFromDirectory(
    $stageRoot,
    $zip,
    [System.IO.Compression.CompressionLevel]::Optimal,
    $false
  )
  if (-not $KeepStaging) { Remove-Item $stageRoot -Recurse -Force }

  Write-Host "[4/4] Concluido."
  $size = (Get-Item -LiteralPath $zip).Length
  $sha = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
  Write-Host ("      ZIP    : {0}" -f $zip)
  Write-Host ("      Tamanho: {0:N0} bytes ({1:N2} MiB)" -f $size, ($size / 1MB))
  Write-Host ("      SHA-256: {0}" -f $sha)
} finally {
  Pop-Location
}
