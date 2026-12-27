# Installs the speech recognition of TiviLauncher for the current account:
# whisper.cpp and the fast model, 265 MB, and the accurate one, 574 MB more.
# See docs/voice.md.
#   -Model fast      without the accurate model
#   -Model accurate  with it, to choose in the settings
#   -Model auto      with it from 12 cores up (the default): under, it is too slow
#   -From DIR        takes the files from a folder instead of downloading them
#   -To DIR          installs somewhere else
# All files are checked before anything is unpacked or run.
param(
    [ValidateSet('auto', 'fast', 'accurate')]
    [string]$Model = 'auto',
    [string]$From,
    [string]$To = (Join-Path $env:LOCALAPPDATA 'TiviLauncher\whisper')
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # it slows Invoke-WebRequest down tenfold

$archive = @{
    Name = 'whisper-bin-x64.zip'
    Url  = 'https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-x64.zip'
    Hash = 'ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b'
}
$fast = @{
    Name = 'ggml-small-q8_0.bin'
    Url  = 'https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-small-q8_0.bin'
    Hash = '49c8fb02b65e6049d5fa6c04f81f53b867b5ec9540406812c643f177317f779f'
}

$accurate = @{
    Name = 'ggml-large-v3-turbo-q5_0.bin'
    Url  = 'https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-large-v3-turbo-q5_0.bin'
    Hash = '394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2'
}
if ($Model -eq 'auto') {
    # The same rule as Powerful in internal/voice.
    $cores = (Get-CimInstance Win32_Processor | Measure-Object NumberOfCores -Sum).Sum
    $Model = if ($cores -ge 12) { 'accurate' } else { 'fast' }
}
$models = if ($Model -eq 'accurate') { $fast, $accurate } else { , $fast }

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

# Next to the destination, to move the files at the end instead of copying them.
$To = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($To)
$work = "$To.new"
if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
$ready = Join-Path $work 'ready'
New-Item -ItemType Directory -Force $ready | Out-Null
try {
    $zip = Get-Checked $archive $work
    $bins = foreach ($file in $models) { Get-Checked $file $work }

    # Only what both programs need. They pick the ggml-cpu-*.dll of the processor.
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $content = [IO.Compression.ZipFile]::OpenRead($zip)
    try {
        foreach ($entry in $content.Entries) {
            if ($entry.Name -match '^(whisper-(cli|server)\.exe|whisper\.dll|ggml(-base|-cpu-[a-z0-9]+)?\.dll)$') {
                [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $ready $entry.Name))
            }
        }
    } finally { $content.Dispose() }
    foreach ($bin in $bins) {
        if ($From) { Copy-Item -LiteralPath $bin $ready } else { Move-Item -LiteralPath $bin $ready }
    }

    & (Join-Path $ready 'whisper-cli.exe') --version | Out-Null
    if ($LASTEXITCODE -eq -1073741515) { # a DLL was not found
        throw 'The Microsoft Visual C++ runtime is missing. Install https://aka.ms/vs/17/release/vc_redist.x64.exe, then run this again.'
    }
    if ($LASTEXITCODE -ne 0) { throw "whisper-cli does not start here: exit code $LASTEXITCODE" }

    New-Item -ItemType Directory -Force $To | Out-Null
    # The launcher keeps the server for a few minutes after a sentence.
    $server = Join-Path $To 'whisper-server.exe'
    Get-Process whisper-server -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $server } | ForEach-Object {
        $_ | Stop-Process -Force
        $_.WaitForExit()
    }
    # Another model left there could be used instead.
    Get-ChildItem -LiteralPath $To -File | Where-Object { $_.Name -match '^(ggml.*\.(bin|dll)|whisper.*\.(exe|dll))$' } | Remove-Item -Force
    Get-ChildItem -LiteralPath $ready | Move-Item -Destination $To
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force
}
Write-Host "Installed in $To"
