# Installs the voices that read the answers of the assistant, for the current
# account: sherpa-onnx, the French model Pocket TTS and its voices, 120 MB. See
# docs/speech.md.
#   -From DIR  takes both archives from a folder instead of downloading them
#   -To DIR    installs somewhere else
# Both archives are checked before anything is unpacked or run.
param(
    [string]$From,
    [string]$To = (Join-Path $env:LOCALAPPDATA 'TiviLauncher\speech')
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # it slows Invoke-WebRequest down tenfold

# The variant that holds the Visual C++ runtime, for nothing else to install.
$engine = @{
    Name = 'sherpa-onnx-v2.0.4-win-x64-shared-MT-Release.tar.bz2'
    Url  = 'https://github.com/k2-fsa/sherpa-onnx/releases/download/v2.0.4/sherpa-onnx-v2.0.4-win-x64-shared-MT-Release.tar.bz2'
    Hash = '111d4a471e049b65137bef589837f4fdcab4d4732cc4e4a7f2412f16063d41bc'
}
$model = @{
    Name = 'pocket-french-int8.tar.bz2'
    Url  = 'https://huggingface.co/Duf-1/pocket-tts-sherpa-onnx/resolve/d92afeb9a95280981a81ab4af17f5fd665312419/pocket-french-int8.tar.bz2'
    Hash = 'e8ade9d1043dfec6e5d0e85770171cf5363d2def53196e9c19dbb1624095f9ef'
}

function Get-Checked($File, [string]$Folder) {
    if ($From) {
        $path = Join-Path $From $File.Name
        if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "$($File.Name) is not in $From" }
    } else {
        $path = Join-Path $Folder $File.Name
        Write-Host "Downloading $($File.Name)..."
        [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
        Invoke-WebRequest -Uri $File.Url -OutFile $path -UseBasicParsing
    }
    if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $File.Hash) {
        throw "$path is not the expected file: nothing was installed"
    }
    $path
}

function Expand-Checked([string]$Archive, [string]$Folder) {
    New-Item -ItemType Directory -Force $Folder | Out-Null
    # That of Windows, by its full name: another tar may come first.
    & (Join-Path $env:SystemRoot 'System32\tar.exe') -xf $Archive -C $Folder
    if ($LASTEXITCODE -ne 0) { throw "cannot unpack ${Archive}: exit code $LASTEXITCODE" }
}

# Next to the destination, to move the files at the end instead of copying them.
$To = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($To)
$work = "$To.new"
if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
$ready = Join-Path $work 'ready'
New-Item -ItemType Directory -Force $ready | Out-Null
try {
    Expand-Checked (Get-Checked $engine $work) (Join-Path $work 'engine')
    Expand-Checked (Get-Checked $model $work) (Join-Path $work 'model')
    foreach ($name in 'sherpa-onnx-c-api.dll', 'onnxruntime.dll') {
        Move-Item (Join-Path $work "engine\*\lib\$name") $ready
    }
    Get-ChildItem (Join-Path $work 'model\*') | Get-ChildItem | Move-Item -Destination $ready
    # Those of TiviLauncher, see tools/voices/README.md.
    Copy-Item (Join-Path $PSScriptRoot 'voices\*.wav') (Join-Path $ready 'voices')

    # Nothing else is ever put there.
    if (Test-Path -LiteralPath $To) { Remove-Item -LiteralPath $To -Recurse -Force }
    Move-Item -LiteralPath $ready -Destination $To
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force
}
Write-Host "Installed in $To"
