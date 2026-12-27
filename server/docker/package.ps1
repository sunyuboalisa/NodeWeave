$ErrorActionPreference='Stop'
$old=@($env:GOOS,$env:GOARCH,$env:CGO_ENABLED,$env:GOWORK,$env:GOPROXY)
Push-Location "$PSScriptRoot/../.."
$stage=Join-Path ([IO.Path]::GetTempPath()) ("netdock-source-"+[guid]::NewGuid())
try {
  $env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
  $env:GOWORK='off'; $env:GOPROXY='off'
  $out=(New-Item -ItemType Directory -Force build).FullName
  New-Item -ItemType Directory $stage | Out-Null
  Get-Content go.mod | Where-Object {$_ -match '^(module|go) '} | Set-Content "$stage/go.mod" -Encoding ascii
  Copy-Item server/README.md "$stage/README.md"
  foreach($dir in 'internal/control','internal/dnsname','server/registry','server/cmd/coordinator'){
    New-Item -ItemType Directory -Force "$stage/$dir" | Out-Null
    Get-ChildItem $dir -File -Filter '*.go' | Where-Object {$_.Name -notlike "*_test.go"} | Copy-Item -Destination "$stage/$dir"
  }
  $web='server/cmd/coordinator/web'
  New-Item -ItemType Directory "$stage/$web" | Out-Null
  Copy-Item "$web/app.css","$web/app.js","$web/index.html" "$stage/$web"
  Push-Location $stage
  try {
    go build -mod=readonly -trimpath -ldflags '-s -w' -o "$PSScriptRoot/payload" ./server/cmd/coordinator
    if($LASTEXITCODE){throw 'Offline standalone build failed'}
    Compress-Archive -Path go.mod,README.md,internal,server -DestinationPath "$out/NetDock-signal-source.zip" -Force
  } finally {Pop-Location}
  Set-Location $PSScriptRoot
  Compress-Archive -LiteralPath payload,Dockerfile,compose.yaml,.env.example,README.md,.dockerignore -DestinationPath "$out/NetDock-signal-standalone.zip" -Force
} finally {
  $env:GOOS,$env:GOARCH,$env:CGO_ENABLED,$env:GOWORK,$env:GOPROXY=$old
  Pop-Location
  if((Test-Path -LiteralPath $stage) -and ((Resolve-Path -LiteralPath $stage).Path -eq $stage) -and ((Split-Path $stage -Parent) -eq [IO.Path]::GetTempPath().TrimEnd('\','/'))){
    Remove-Item -LiteralPath $stage -Recurse -Force
  }
}
