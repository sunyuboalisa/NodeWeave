$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
function Invoke-NetDockBuildStep {
    param([string]$File, [string[]]$Arguments)
    & $File @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$File failed: $LASTEXITCODE" }
}
.\build-daemon.ps1
Invoke-NetDockBuildStep npm.cmd @('--prefix','client/frontend','run','build')
Invoke-NetDockBuildStep go @('test','-count=1','./...')
Invoke-NetDockBuildStep go @('vet','./...')
Copy-Item client/tray.ico client/build/windows/icon.ico -Force
Push-Location client
try { Invoke-NetDockBuildStep ..\.tools\wails.exe @('build','-s') } finally { Pop-Location }
Copy-Item client/build/bin/NetDock.exe build/bin/NetDock.exe -Force

Invoke-NetDockBuildStep go @('build','-o','build/coordinator.exe','./server/cmd/coordinator')
$client = @('build/bin/NetDock.exe','build/bin/Wintun-LICENSE.txt','README.md')
Compress-Archive -LiteralPath $client -DestinationPath build/NetDock-client-x64.zip -Force
Compress-Archive -LiteralPath @('build/coordinator.exe','coordinator.json','README.md') -DestinationPath build/NetDock-coordinator-x64.zip -Force




