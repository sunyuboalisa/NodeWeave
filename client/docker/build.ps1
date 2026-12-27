$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
$old=@($env:GOOS,$env:GOARCH,$env:CGO_ENABLED)
try {
  $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
  
  $env:GOOS='linux'
  go build -trimpath -ldflags '-s -w' -o payload ../cmd/netdockd
  if($LASTEXITCODE){throw 'Go build failed'}
  podman build --pull=never -t localhost/netdock-gateway:manual .
  if($LASTEXITCODE){throw 'Podman build failed'}
  podman compose config --quiet
  if($LASTEXITCODE){throw 'Invalid compose configuration'}
} finally {
  $env:GOOS,$env:GOARCH,$env:CGO_ENABLED=$old
  Pop-Location
}
