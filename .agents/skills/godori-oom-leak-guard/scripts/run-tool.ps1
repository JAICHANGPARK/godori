$ErrorActionPreference = "Stop"

$cliVersion = (Get-Content -LiteralPath (Join-Path $PSScriptRoot "VERSION") -TotalCount 1).Trim()
$modulePath = "github.com/JAICHANGPARK/godori/cmd/godori"
$binaryName = "godori.exe"

if ($env:LOCALAPPDATA) {
    $cacheRoot = Join-Path $env:LOCALAPPDATA "godori"
} else {
    Write-Error "godori: LOCALAPPDATA must be set"
    exit 1
}

# GODORI_DEV runs the binary built by dev-install.
if ($env:GODORI_DEV) {
    $devBinary = Join-Path (Join-Path $cacheRoot "dev") $binaryName
    if (-not (Test-Path -LiteralPath $devBinary -PathType Leaf)) {
        Write-Error "godori: GODORI_DEV is set but no dev build found; run make dev-install"
        exit 1
    }
    & $devBinary @args
    exit $LASTEXITCODE
}

# Detect local godori source checkout (skills/... or .agents/skills/...).
foreach ($rel in @("..\..\..", "..\..\..\..")) {
    $candidate = Join-Path $PSScriptRoot $rel
    if ((Test-Path -LiteralPath (Join-Path $candidate "cmd\godori") -PathType Container) -and (Test-Path -LiteralPath (Join-Path $candidate "go.mod") -PathType Leaf)) {
        $repoRoot = (Resolve-Path -LiteralPath $candidate).Path
        $localBin = Join-Path $repoRoot "bin\$binaryName"
        if (-not (Test-Path -LiteralPath $localBin -PathType Leaf)) {
            New-Item -ItemType Directory -Path (Join-Path $repoRoot "bin") -Force | Out-Null
            Push-Location -LiteralPath $repoRoot
            try {
                go build -o $localBin ./cmd/godori
            } finally {
                Pop-Location
            }
        }
        & $localBin @args
        exit $LASTEXITCODE
    }
}

$installDir = Join-Path $cacheRoot $cliVersion
$binaryPath = Join-Path $installDir $binaryName

if (-not (Test-Path -LiteralPath $binaryPath -PathType Leaf)) {
    if (Get-Command go -ErrorAction SilentlyContinue) {
        $tmpDir = "$installDir.tmp.$PID"
        Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
        New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null

        Write-Host "godori: installing $modulePath@$cliVersion into $installDir" -ForegroundColor DarkGray

        try {
            $previousGoBin = $env:GOBIN
            $previousGoFlags = $env:GOFLAGS
            $previousGoWork = $env:GOWORK
            $previousCgoEnabled = $env:CGO_ENABLED
            $env:GOBIN = $tmpDir
            $env:GOFLAGS = ""
            $env:GOWORK = "off"
            $env:CGO_ENABLED = "0"
            Push-Location -LiteralPath $tmpDir
            try {
                go install -trimpath -ldflags="-s -w" "$modulePath@$cliVersion"
            } finally {
                Pop-Location
                $env:GOBIN = $previousGoBin
                $env:GOFLAGS = $previousGoFlags
                $env:GOWORK = $previousGoWork
                $env:CGO_ENABLED = $previousCgoEnabled
            }

            $tmpBinary = Join-Path $tmpDir $binaryName
            if (Test-Path -LiteralPath $tmpBinary -PathType Leaf) {
                $actualVersion = (& $tmpBinary --version 2>$null)
                if ($actualVersion -like "*$cliVersion*") {
                    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
                    $stagedBinary = "$binaryPath.tmp.$PID"
                    Move-Item -LiteralPath $tmpBinary -Destination $stagedBinary -Force
                    Move-Item -LiteralPath $stagedBinary -Destination $binaryPath -Force
                }
            }
        } catch {
            # Fall through to PATH fallback below.
        } finally {
            Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }

    if (-not (Test-Path -LiteralPath $binaryPath -PathType Leaf)) {
        $globalCmd = Get-Command godori -ErrorAction SilentlyContinue
        if ($globalCmd) {
            & $globalCmd.Source @args
            exit $LASTEXITCODE
        }
        Write-Error "godori: failed to install $modulePath@$cliVersion; run: go install $modulePath@latest"
        exit 1
    }
}

& $binaryPath @args
exit $LASTEXITCODE
