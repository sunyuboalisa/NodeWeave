$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
$target='internal/bootstrap/assets'
New-Item -ItemType Directory -Force $target | Out-Null
if ((Get-FileHash build/bin/wintun.dll).Hash -ne 'E5DA8447DC2C320EDC0FC52FA01885C103DE8C118481F683643CACC3220DAFCE') {throw 'Unexpected Wintun DLL'}
Copy-Item build/bin/wintun.dll "$target/wintun.dll" -Force
go build -trimpath -ldflags '-s -w' -o "$target/netdockd.exe" ./client/cmd/netdockd
if($LASTEXITCODE){throw 'Service build failed'}
