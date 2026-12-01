# Installs Mission for the current user (no admin rights needed):
#   - copies quest.exe and the icon to %LOCALAPPDATA%\Programs\Mission
#   - adds that folder to the user PATH, so `quest` works in any terminal
#   - adds a "Mission" profile with icon to Windows Terminal
#   - adds a "Mission" entry with icon to the Start menu
# Run again to update. Remove everything with:  install.ps1 -Uninstall
param([switch]$Uninstall)

$ErrorActionPreference = 'Stop'

$target      = Join-Path $env:LOCALAPPDATA 'Programs\Mission'
$fragmentDir = Join-Path $env:LOCALAPPDATA 'Microsoft\Windows Terminal\Fragments\Mission'
$shortcut    = Join-Path ([Environment]::GetFolderPath('Programs')) 'Mission.lnk'
$exe         = Join-Path $target 'quest.exe'
$icon        = Join-Path $target 'mission.ico'

function Get-UserPath {
    $value = [Environment]::GetEnvironmentVariable('Path', 'User')
    if ($null -eq $value) { return @() }
    return @($value -split ';' | Where-Object { $_ -ne '' })
}

function Set-UserPath([string[]]$entries) {
    [Environment]::SetEnvironmentVariable('Path', ($entries -join ';'), 'User')
}

if ($Uninstall) {
    Remove-Item -LiteralPath $shortcut -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $fragmentDir -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $target -Recurse -Force -ErrorAction SilentlyContinue
    Set-UserPath (Get-UserPath | Where-Object { $_ -ne $target })
    Write-Host 'Mission removed. Your data stays in' (Join-Path $env:APPDATA 'quest-tui')
    return
}

$source = $PSScriptRoot
New-Item -ItemType Directory -Force -Path $target | Out-Null
Copy-Item -LiteralPath (Join-Path $source 'quest.exe') -Destination $exe -Force
Copy-Item -LiteralPath (Join-Path $source 'mission.ico') -Destination $icon -Force

$path = Get-UserPath
if ($path -notcontains $target) {
    Set-UserPath ($path + $target)
}

# Windows Terminal picks up profile fragments from this folder on its next start.
New-Item -ItemType Directory -Force -Path $fragmentDir | Out-Null
$fragment = @{
    profiles = @(@{
        name                     = 'Mission'
        commandline              = "`"$exe`""
        icon                     = $icon
        tabTitle                 = 'Mission'
        suppressApplicationTitle = $true
        startingDirectory        = '%USERPROFILE%'
    })
}
$fragment | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath (Join-Path $fragmentDir 'mission.json') -Encoding UTF8

# Start menu: open the Windows Terminal profile when available, otherwise quest.exe directly.
$shell = New-Object -ComObject WScript.Shell
$link = $shell.CreateShortcut($shortcut)
$wt = Get-Command wt.exe -ErrorAction SilentlyContinue
if ($wt) {
    $link.TargetPath = $wt.Source
    $link.Arguments  = '-p "Mission"'
} else {
    $link.TargetPath = $exe
    $link.Arguments  = ''
}
$link.IconLocation     = "$icon,0"
$link.Description      = 'Missions, plan, calendar and focus timer'
$link.WorkingDirectory = $env:USERPROFILE
$link.Save()

Write-Host 'Mission installed.'
Write-Host '  Start menu: Mission'
if ($wt) { Write-Host '  Windows Terminal: new profile "Mission" (restart Windows Terminal once)' }
Write-Host '  Terminal command: quest (open a new terminal first)'
