# Builds everything into bin. The bridge and the shell are built twice: with a
# console for the command line, and without one ("w") for what Windows starts, so
# that no window shows up on the TV.
#
# TIVILAUNCHER_TWITCH_CLIENT_ID, from the environment, is the identifier of the
# Twitch application to build in. Without it, each user enters their own. The same
# goes for TIVILAUNCHER_GOOGLE_CLIENT_ID and TIVILAUNCHER_GOOGLE_CLIENT_SECRET, of
# the application that reads the YouTube subscriptions.
param(
    # Of a release, like 1.2.3. Without it, the programs do not update themselves.
    [ValidatePattern('^(\d+\.\d+\.\d+)?$')][string]$Version = '',
    [string]$Out = 'bin'
)
$ErrorActionPreference = 'Stop'
$clientId = "$env:TIVILAUNCHER_TWITCH_CLIENT_ID".Trim()
if ($clientId -notmatch '^[A-Za-z0-9]{0,64}$') { throw 'TIVILAUNCHER_TWITCH_CLIENT_ID: expected letters and digits only' }
$googleId = "$env:TIVILAUNCHER_GOOGLE_CLIENT_ID".Trim()
$googleSecret = "$env:TIVILAUNCHER_GOOGLE_CLIENT_SECRET".Trim()
if ([bool]$googleId -ne [bool]$googleSecret) { throw 'TIVILAUNCHER_GOOGLE_CLIENT_ID and TIVILAUNCHER_GOOGLE_CLIENT_SECRET go together' }
if ($googleId -and $googleId -notmatch '^[A-Za-z0-9_-]{1,128}\.apps\.googleusercontent\.com$') { throw 'TIVILAUNCHER_GOOGLE_CLIENT_ID: expected to end with .apps.googleusercontent.com' }
if ($googleSecret -and $googleSecret -notmatch '^[A-Za-z0-9_-]{8,128}$') { throw 'TIVILAUNCHER_GOOGLE_CLIENT_SECRET: unexpected characters or length' }
$stamp = if ($Version) { "-X tivilauncher/internal/update.Version=$Version" } else { '' }
$twitch = if ($clientId) { "-X tivilauncher/internal/twitch.BuiltInClientID=$clientId" } else { '' }
$google = if ($googleId) { "-X tivilauncher/internal/youtube.BuiltInClientID=$googleId -X tivilauncher/internal/youtube.BuiltInClientSecret=$googleSecret" } else { '' }

function Build-Program([string]$Command, [string]$Flags, [string]$Name = $Command) {
    # In one word: PowerShell drops an empty argument.
    go build -trimpath -tags production "-ldflags=$($Flags.Trim())" -o "$Out/$Name.exe" "./cmd/$Command"
    if ($LASTEXITCODE -ne 0) { throw "$Name was not built" }
}

function Add-Icon([string[]]$Paths) {
    go run ./cmd/tivilauncher-release icon $Paths
    if ($LASTEXITCODE -ne 0) { throw 'icons not added' }
}

Push-Location $PSScriptRoot
try {
    npm --prefix frontend install --no-audit --no-fund
    if ($LASTEXITCODE -ne 0) { throw 'npm install failed' }
    npm --prefix frontend run build
    if ($LASTEXITCODE -ne 0) { throw 'frontend build failed' }
    foreach ($name in 'tivilauncher', 'tivilauncher-config') {
        Build-Program $name "-H windowsgui $stamp $twitch $google"
    }
    Build-Program 'tivilauncher-twitch' '-H windowsgui'
    Build-Program 'tivilauncher-browser' '-H windowsgui'
    Build-Program 'tivilauncher-video' '-H windowsgui'
    Build-Program 'tivilauncher-miracast' '-H windowsgui'
    Build-Program 'tivilauncher-update' "-H windowsgui $stamp"
    foreach ($name in 'tivilauncher-bridge', 'tivilauncher-shell') {
        Build-Program $name $stamp
        Build-Program $name "-H windowsgui $stamp" "${name}w"
    }
    Add-Icon (Get-ChildItem "$Out/tivilauncher*.exe" -Exclude 'tivilauncher-setup.exe').FullName
    go run ./cmd/tivilauncher-release cookies $Out
    if ($LASTEXITCODE -ne 0) { throw 'the extension for the cookies was not copied' }
    # Last: it holds all the others.
    $payload = 'cmd/tivilauncher-setup/payload/programs.zip'
    $filter = 'cmd/tivilauncher-setup/payload/remote-filter.zip'
    try {
        go run ./cmd/tivilauncher-release bundle $Out $payload
        if ($LASTEXITCODE -ne 0) { throw 'the installer has no content' }
        # The version and the SHA-256 are in internal/extras/filter.go.
        if (Test-Path $filter) { Remove-Item $filter }
        go run ./cmd/tivilauncher-release filter $filter
        if ($LASTEXITCODE -ne 0) { throw 'the installer has no driver for the remote' }
        Build-Program 'tivilauncher-setup' "-H windowsgui $stamp"
    }
    finally { Remove-Item $payload, $filter -ErrorAction SilentlyContinue }
    Add-Icon "$Out/tivilauncher-setup.exe"
}
finally { Pop-Location }
