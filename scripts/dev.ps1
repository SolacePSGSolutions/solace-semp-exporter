#requires -Version 5.1
# Dev tasks. Behaviourally identical to dev.sh -- same task names, same gating,
# same footer format.
[CmdletBinding()]
param([Parameter(ValueFromRemainingArguments = $true)][string[]]$Tasks)

$ErrorActionPreference = 'Continue'
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoRoot  = Split-Path -Parent $ScriptDir
$LogDir    = Join-Path $ScriptDir 'logs'
$Dist      = Join-Path $RepoRoot 'dist'
New-Item -ItemType Directory -Force -Path $LogDir | Out-Null
Set-Location $RepoRoot
$env:NO_COLOR = '1'

# Toolchain parity with CI: when go.mod carries a `toolchain` directive it is
# the single pin, and GOTOOLCHAIN makes any go binary honour it exactly. Set
# only when unset, so an exported value wins. Non-Go stacks pin via
# rust-toolchain.toml or .tool-versions instead.
$goMod = Join-Path $RepoRoot 'go.mod'
if (-not $env:GOTOOLCHAIN -and (Test-Path $goMod)) {
  $m = Select-String -Path $goMod -Pattern '^toolchain (\S+)' | Select-Object -First 1
  if ($m) { $env:GOTOOLCHAIN = $m.Matches[0].Groups[1].Value }
}

# --- output helpers ---------------------------------------------------------
function Step { param($m) Write-Host "==> $m" -ForegroundColor Cyan }
function Ok   { param($m) Write-Host "ok: $m"    -ForegroundColor Green }
function Warn { param($m) Write-Host "warn: $m"  -ForegroundColor Yellow }
function Die  { param($m) Write-Host "error: $m" -ForegroundColor Red; exit 1 }

function Get-Now { (Get-Date).ToString('yyyy-MM-ddTHH:mm:sszzz') }
function Get-Log { param($Task) Join-Path $LogDir "$Task.log" }

# Windows PowerShell 5.1's `-Encoding utf8` ALWAYS writes a BOM, which dev.sh
# never emits. Write BOM-less UTF-8 explicitly, with a line terminator.
$Utf8NoBom = New-Object System.Text.UTF8Encoding $false

function Set-LogText {
  param([string]$Path, [string]$Text)
  [System.IO.File]::WriteAllText($Path, $Text + [Environment]::NewLine, $Utf8NoBom)
}

function Add-LogText {
  param([string]$Path, [string]$Text)
  [System.IO.File]::AppendAllText($Path, $Text + [Environment]::NewLine, $Utf8NoBom)
}

function Start-TaskLog {
  param($Task)
  Set-LogText (Get-Log $Task) ("=== {0} | {1} ===" -f (Get-Now), $Task)
}

function Write-Finish {
  param([string]$Task, [int]$Code, [int]$Seconds)
  $status = if ($Code -eq 0) { 'OK' } else { "FAILED (exit $Code)" }
  $line = '{0} | {1} | {2}s | {3}' -f (Get-Now), $Task, $Seconds, $status
  # Never Tee-Object: Tee doubles lines and writes UTF-16.
  Add-LogText (Get-Log $Task) $line
  Write-Host $line
}

# Stream each line as it arrives, to the console and the log. A long step shows
# progress, and a cancelled run keeps what it printed. Never Tee-Object (5.1
# doubles lines and writes UTF-16): one StreamWriter, BOM-less UTF-8, append,
# flushed per line, closed in finally. "$_" flattens stderr ErrorRecords (not
# terminating under 'Continue'); the CSI strip keeps the file plain text.
function Invoke-Logged {
  # NB: $CmdArgs, not $Args -- $Args is a PowerShell automatic variable, so a
  # param named $Args binds empty and `& $Exe @Args` runs $Exe with no args.
  param([string]$Task, [string]$Exe, [string[]]$CmdArgs)
  $writer = New-Object System.IO.StreamWriter((Get-Log $Task), $true, $Utf8NoBom)
  $writer.AutoFlush = $true
  # PowerShell decodes a native tool's output with [Console]::OutputEncoding,
  # the console's code page by default (437, 850, ...), which turns the UTF-8
  # that node, go and npm write into mojibake (a check mark arrives as three
  # characters). UTF-8 for the length of the command, then the caller's
  # encoding again; a host with no console refuses the setter, so it is tried.
  $prevEncoding = [Console]::OutputEncoding
  try { [Console]::OutputEncoding = $Utf8NoBom } catch { }
  try {
    & $Exe @CmdArgs 2>&1 | ForEach-Object {
      # A stderr line arrives as an ErrorRecord, and "$_" of an empty one is
      # its exception's type name ("System.Management.Automation.
      # RemoteException"). The message is the line as the tool wrote it.
      $text = if ($_ -is [System.Management.Automation.ErrorRecord]) { $_.Exception.Message } else { "$_" }
      $line = $text -replace "\x1b\[[0-9;?]*[a-zA-Z]", ""
      $writer.WriteLine($line)
      Write-Host $line
    }
    $code = $LASTEXITCODE
  } finally {
    $writer.Dispose()
    try { [Console]::OutputEncoding = $prevEncoding } catch { }
  }
  return $code
}

# --- target resolution ------------------------------------------------------
function Get-HostArch {
  switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' } 'ARM64' { 'arm64' } default { 'amd64' }
  }
}
$TOs   = if ($env:TARGET_OS)   { $env:TARGET_OS }   else { 'windows' }
$TArch = if ($env:TARGET_ARCH) { $env:TARGET_ARCH } else { Get-HostArch }
$BinName = "{0}-{1}-{2}" -f (Split-Path -Leaf $RepoRoot), $TOs, $TArch
if ($TOs -eq 'windows') { $BinName = "$BinName.exe" }

# --- project ----------------------------------------------------------------
$CmdPkg         = './cmd/solace-semp-exporter'
$VersionPkg     = 'solace_semp_exporter/internal/version'
$PromVersionPkg = 'github.com/prometheus/common/version'
$ImageRepo      = Split-Path -Leaf $RepoRoot
$ComposeFile    = Join-Path $RepoRoot 'test/oauth/docker-compose.yaml'

# Write-LogLine <task> <text> -- one line to the console and to the task's log.
function Write-LogLine {
  param([string]$Task, [string]$Text)
  Add-LogText (Get-Log $Task) $Text
  Write-Host $Text
}

# First line of a git command's output, or '' when git fails.
function Get-GitText {
  param([string[]]$GitArgs)
  $out = & git @GitArgs 2>$null
  if ($LASTEXITCODE -ne 0 -or -not $out) { return '' }
  return "$(@($out)[0])".Trim()
}

# The git tag is the version, as-is (v1.2.3). An exported VERSION wins, so a
# release never depends on `git describe` seeing history; a local build
# describes the work tree. The stamps reach the linker and docker as arguments,
# so each one is held to a plain charset before anything runs.
$Version   = if ($env:VERSION)    { $env:VERSION }    else { Get-GitText @('describe', '--tags', '--always', '--dirty') }
$Commit    = if ($env:COMMIT)     { $env:COMMIT }     else { Get-GitText @('rev-parse', '--short', 'HEAD') }
$BuildDate = if ($env:BUILD_DATE) { $env:BUILD_DATE } else { (Get-Date).ToUniversalTime().ToString('yyyy-MM-dd') }
if (-not $Version) { $Version = 'dev' }
if (-not $Commit)  { $Commit = 'unknown' }
function Test-Stamp {
  param([string]$Name, [string]$Value)
  if ($Value -cnotmatch '^[A-Za-z0-9]') {
    Die "$Name '$Value' must start with a letter or digit; export a plain value such as v1.2.3"
  }
  if ($Value -cnotmatch '^[A-Za-z0-9._+-]+$') {
    Die "$Name '$Value' has characters outside [A-Za-z0-9._+-]; export a plain value such as v1.2.3"
  }
}
Test-Stamp 'VERSION' $Version
Test-Stamp 'COMMIT' $Commit
Test-Stamp 'BUILD_DATE' $BuildDate
# Images drop the leading v (registry convention); a docker tag has no '+'.
$ImageTag = ($Version -creplace '^v', '') -replace '\+', '-'

# internal/version backs solace_exporter_build_info and --version;
# prometheus/common/version backs the "Build context" startup log line. Both
# are fed the same three stamps so they cannot disagree.
$LdFlags = '-s -w'
$LdFlags += " -X ${VersionPkg}.Version=${Version} -X ${VersionPkg}.Commit=${Commit} -X ${VersionPkg}.BuildDate=${BuildDate}"
$LdFlags += " -X ${PromVersionPkg}.Version=${Version} -X ${PromVersionPkg}.Revision=${Commit} -X ${PromVersionPkg}.BuildDate=${BuildDate}"

# The coverage floor is the last total a PASSING run recorded: every run
# writes the floor it inherited first and its own total only when it passed,
# so the last `floor:` line is the bar. Read now -- Start-TaskLog truncates
# cov.log before Task-cov runs.
$PrevFloor = ''
$covLog = Get-Log 'cov'
if (Test-Path $covLog) {
  foreach ($l in @(Get-Content $covLog)) {
    if ("$l" -cmatch '^floor: ([0-9.]+)% ') { $PrevFloor = $Matches[1] }
  }
}

function ConvertTo-Number {
  param([string]$Text)
  return [double]::Parse($Text, [Globalization.CultureInfo]::InvariantCulture)
}

# --- tasks ------------------------------------------------------------------
# PowerShell returns EVERY uncaptured pipeline value, not just `return`: a bare
# external command inside a task turns $code into an array. Route commands
# through Invoke-Logged, or pipe anything you don't return to Out-Null.
function Task-build {
  New-Item -ItemType Directory -Force -Path $Dist | Out-Null
  $prevCgo = $env:CGO_ENABLED; $prevOs = $env:GOOS; $prevArch = $env:GOARCH
  try {
    $env:CGO_ENABLED = '0'; $env:GOOS = $TOs; $env:GOARCH = $TArch
    return (Invoke-Logged 'build' 'go' @('build', '-trimpath', '-ldflags', $LdFlags, '-o', (Join-Path $Dist $BinName), $CmdPkg))
  } finally {
    $env:CGO_ENABLED = $prevCgo; $env:GOOS = $prevOs; $env:GOARCH = $prevArch
  }
}

function Task-vet {
  $code = 0
  $c = Invoke-Logged 'vet' 'go' @('vet', './...'); if ($c -ne 0) { $code = $c }
  # gofmt -l exits 0 either way, so a listed file is the failure.
  $gofmtName = if ($env:OS -eq 'Windows_NT') { 'gofmt.exe' } else { 'gofmt' }
  $goRoot = "$(& go env GOROOT)".Trim()
  $gofmt = Join-Path (Join-Path $goRoot 'bin') $gofmtName
  $listed = @(& $gofmt -l . 2>&1 | ForEach-Object { "$_" } | Where-Object { $_ })
  if ($LASTEXITCODE -ne 0 -or $listed.Count -gt 0) {
    Write-LogLine 'vet' 'gofmt: these files are not formatted (fix with gofmt -w):'
    foreach ($f in $listed) { Write-LogLine 'vet' $f }
    $code = 1
  }
  # go.mod and go.sum must already be tidy; -diff reports without writing.
  $c = Invoke-Logged 'vet' 'go' @('mod', 'tidy', '-diff'); if ($c -ne 0) { $code = $c }
  # Pinned as go.mod tool directives, so the toolchain pin applies to them too.
  $c = Invoke-Logged 'vet' 'go' @('tool', 'staticcheck', './...'); if ($c -ne 0) { $code = $c }
  $c = Invoke-Logged 'vet' 'go' @('tool', 'errcheck', './...'); if ($c -ne 0) { $code = $c }
  return $code
}

# Invoke-GoTest <task> [extra go test flags...] -- the suite, under the race
# detector wherever a C compiler exists. CI must not pass without it.
function Invoke-GoTest {
  param([string]$Task, [string[]]$Extra = @())
  if (Get-Command gcc -ErrorAction SilentlyContinue) {
    $prevCgo = $env:CGO_ENABLED
    try {
      $env:CGO_ENABLED = '1'
      return (Invoke-Logged $Task 'go' (@('test', '-race', '-count=1') + $Extra + @('./...')))
    } finally {
      $env:CGO_ENABLED = $prevCgo
    }
  }
  if ($env:CI) {
    Write-LogLine $Task 'error: go test: no gcc on PATH, and CI must run the race detector'
    return 1
  }
  Write-LogLine $Task 'go test: -race skipped, no gcc on PATH'
  return (Invoke-Logged $Task 'go' (@('test', '-count=1') + $Extra + @('./...')))
}

function Task-test {
  # With cov queued in this invocation the suite runs once, there.
  if ($CovQueued) {
    Write-LogLine 'test' 'suite: skipped here, cov runs it'
    return 0
  }
  return (Invoke-GoTest 'test')
}

function Task-cov {
  $prof = Join-Path $RepoRoot 'coverage.out'
  $html = Join-Path $RepoRoot 'coverage.html'
  if ($PrevFloor) { Write-LogLine 'cov' "floor: ${PrevFloor}% (inherited)" }
  $c = Invoke-GoTest 'cov' @('-covermode=atomic', "-coverprofile=$prof"); if ($c -ne 0) { return $c }
  $c = Invoke-Logged 'cov' 'go' @('tool', 'cover', "-html=$prof", '-o', $html); if ($c -ne 0) { return $c }
  $total = ''
  foreach ($l in @(& go tool cover "-func=$prof" 2>&1)) {
    if ("$l" -cmatch '^total:.*\s([0-9.]+)%\s*$') { $total = $Matches[1] }
  }
  if (-not $total) {
    Write-LogLine 'cov' "cov: no total in the coverage profile $prof"
    return 1
  }
  Write-LogLine 'cov' "coverage total: ${total}%"
  if ($PrevFloor -and ((ConvertTo-Number $total) -lt (ConvertTo-Number $PrevFloor))) {
    Write-LogLine 'cov' "cov: total ${total}% is below the floor ${PrevFloor}%: add the missing tests, or state the drop in the change and delete scripts/logs/cov.log"
    return 1
  }
  Write-LogLine 'cov' "floor: ${total}% (recorded)"
  return 0
}

# The image is Linux. A Windows-container daemon (the windows runner) or no
# daemon at all cannot build or scan it.
$DockerWhy = ''
function Test-LinuxDocker {
  if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    $script:DockerWhy = 'docker not on PATH'
    return $false
  }
  $t = "$(@(& docker info --format '{{.OSType}}' 2>&1)[0])".Trim()
  if ($t -ceq 'linux') { return $true }
  $script:DockerWhy = "docker info: $t"
  return $false
}

# Skip-NoLinuxDocker <task> -- fatal on a Linux CI runner, which always has a
# daemon; a logged skip anywhere else.
function Skip-NoLinuxDocker {
  param([string]$Task)
  $msg = "no linux-container docker daemon ($DockerWhy)"
  if ($env:CI -and $IsLinux) {
    Write-LogLine $Task "error: $msg"
    return 1
  }
  Write-LogLine $Task "$msg; skipping the image step"
  return 0
}

# The actual build, logged under the calling task so a standalone `scan` never
# appends to a stale image.log.
function Build-Image {
  param([string]$Task)
  return (Invoke-Logged $Task 'docker' @(
    'build', '--progress=plain',
    '--build-arg', "VERSION=$Version", '--build-arg', "COMMIT=$Commit", '--build-arg', "BUILD_DATE=$BuildDate",
    '-t', "${ImageRepo}:${ImageTag}", $RepoRoot))
}

function Task-image {
  if (-not (Test-LinuxDocker)) { return (Skip-NoLinuxDocker 'image') }
  return (Build-Image 'image')
}

# trivy natively when it is on PATH, otherwise the container. --pull=always
# matters more than the tag: without it docker reuses whatever :latest resolved
# to months ago -- unpinned AND stale. The docker.sock mount lets the
# containerised trivy see the image just built locally.
function Invoke-Trivy {
  param([string]$Ref)
  $scan = @('image', '--quiet', '--exit-code', '1', '--severity', 'HIGH,CRITICAL', '--ignore-unfixed', $Ref)
  if (Get-Command trivy -ErrorAction SilentlyContinue) {
    return (Invoke-Logged 'scan' 'trivy' $scan)
  }
  return (Invoke-Logged 'scan' 'docker' (@(
    'run', '--rm', '--pull=always', '-e', 'NO_COLOR=1',
    '-v', '/var/run/docker.sock:/var/run/docker.sock',
    'aquasec/trivy:latest') + $scan))
}

# One task, every applicable check. FATAL on fixable CVEs.
#  1. govulncheck through the go.mod tool directive (`go tool`, never
#     `go run pkg@version`, which ignores the toolchain pin). It reports only
#     vulnerabilities the code actually calls.
#  2. trivy over a freshly built image, never a stale one.
function Task-scan {
  $code = 0
  $c = Invoke-Logged 'scan' 'go' @('tool', 'govulncheck', './...'); if ($c -ne 0) { $code = $c }
  if (-not (Test-LinuxDocker)) {
    $c = Skip-NoLinuxDocker 'scan'; if ($c -ne 0) { $code = $c }
    return $code
  }
  $c = Build-Image 'scan'; if ($c -ne 0) { return $c }
  $c = Invoke-Trivy "${ImageRepo}:${ImageTag}"; if ($c -ne 0) { $code = $c }
  return $code
}

# The compose stack is the OAuth end-to-end check: Keycloak, a broker, the
# exporter built from this tree, and a one-shot scrape check whose exit code is
# the verdict.
function Task-up {
  $c = Invoke-Logged 'up' 'docker' @('compose', '-f', $ComposeFile, 'up', '--build', '--wait', '--wait-timeout', '600')
  if ($c -ne 0) { return $c }
  $id = "$(@(& docker compose -f $ComposeFile ps -aq check_metric_scrape 2>$null)[0])".Trim()
  $status = "$(@(& docker inspect -f '{{.State.ExitCode}}' $id 2>&1)[0])".Trim()
  Write-LogLine 'up' "check_metric_scrape exit code: $status"
  if ($status -ceq '0') { return 0 }
  return 1
}
function Task-down { return (Invoke-Logged 'down' 'docker' @('compose', '-f', $ComposeFile, 'down')) }

# Local only: the graph is a developer artifact, not a CI output.
function Task-graphify {
  if ($env:CI) { Warn 'graphify is local-only; skipping in CI'; return 0 }
  if (-not (Get-Command graphify -ErrorAction SilentlyContinue)) {
    Warn 'graphify not on PATH; skipping'; return 0
  }
  return (Invoke-Logged 'graphify' 'graphify' @('update', '.'))
}

# --- dispatch ---------------------------------------------------------------
$All  = @('build','vet','test')
$Full = @('build','vet','test','cov','image','scan','graphify')
# Every task name, for the exact check below. Keep in step with the Task-* functions.
$KnownTasks = @('build','vet','test','cov','scan','image','up','down','graphify')

function Show-Usage {
  @"
usage: dev.ps1 <task>...

  build vet test cov scan image up down graphify
  all   = $($All -join ' ')            (what CI runs, as: all cov scan)
  full  = $($Full -join ' ')           (pre-tag sweep)
"@ | Write-Host
}

if (-not $Tasks -or $Tasks[0] -cin @('-h','--help','help')) { Show-Usage; exit 0 }

$queue = @()
foreach ($t in $Tasks) {
  switch -CaseSensitive ($t) { 'all' { $queue += $All } 'full' { $queue += $Full } default { $queue += $t } }
}

# Every name is checked before anything runs, so a typo late in the list fails
# at once rather than after the tasks ahead of it.
# Exact and case-sensitive, as dev.sh: Get-Command takes wildcards (b*) and
# ignores case (BUILD), so it is not used for this.
foreach ($task in $queue) {
  if ($KnownTasks -cnotcontains $task) { Die "unknown task: $task" }
}
$CovQueued = $queue -contains 'cov'

$failed = 0
foreach ($task in $queue) {
  Step $task
  Start-TaskLog $task
  $sw = [Diagnostics.Stopwatch]::StartNew()
  $code = 0
  try { $code = & "Task-$task" } catch { $code = 1 }
  if ($null -eq $code) { $code = 0 }
  $sw.Stop()
  Write-Finish -Task $task -Code $code -Seconds ([int]$sw.Elapsed.TotalSeconds)
  if ($code -ne 0) { $failed = 1; Warn "$task failed; stopping"; break }
  Ok $task
}
exit $failed
