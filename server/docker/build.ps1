$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
$old=@($env:GOOS,$env:GOARCH,$env:CGO_ENABLED)
try {
  $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
  $env:GOOS='windows'
  if(!(Test-Path ../../build/netdock-bridge.exe)){
    New-Item -ItemType Directory -Force ../../build | Out-Null
    go build -trimpath -o ../../build/netdock-bridge.exe ../cmd/windowsbridge
    if($LASTEXITCODE){throw 'bridge build failed'}
  }
  $env:GOOS='linux'
  go build -trimpath -ldflags '-s -w' -o payload ../cmd/coordinator
  if($LASTEXITCODE){throw 'Go build failed'}
  podman build --pull=never -t localhost/netdock-coordinator:manual .
  if($LASTEXITCODE){throw 'Podman build failed'}
  podman tag localhost/netdock-coordinator:manual localhost/netdock-signal:standalone
  podman compose -f compose.windows.yaml config --quiet
  if($LASTEXITCODE){throw 'Invalid compose configuration'}
} finally {
  $env:GOOS,$env:GOARCH,$env:CGO_ENABLED=$old
  Pop-Location
}

