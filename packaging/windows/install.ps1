# Installs Mission for the current user (no admin rights needed):
#   - copies quest.exe and the icon to %LOCALAPPDATA%\Programs\Mission
#   - adds that folder to the user PATH, so `quest` works in any terminal
#   - adds a "Mission" profile with icon to Windows Terminal
#   - adds a "Mission" entry with icon to the Start menu; it opens Mission in its
#     own window with its own taskbar button (one window at a time)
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

# Start menu: Mission in its own window with the Mission icon and its own
# taskbar button (not grouped under Windows Terminal). quest.exe writes the
# shortcut because it needs an AppUserModelID, which WScript.Shell cannot set.
& $exe shortcut
if ($LASTEXITCODE -ne 0) { throw 'Could not create the Start menu entry.' }

Write-Host 'Mission installed.'
Write-Host '  Start menu: Mission'
Write-Host '  Taskbar: right-click Mission in the Start menu, then "Pin to taskbar"'
if (Get-Command wt.exe -ErrorAction SilentlyContinue) { Write-Host '  Windows Terminal: new profile "Mission" (restart Windows Terminal once)' }
Write-Host '  Terminal command: quest (open a new terminal first)'
