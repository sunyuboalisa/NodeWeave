param([switch]$SwitchFromLegacy)
$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try {
  $cfg=Get-Content .env -Raw | ConvertFrom-StringData
  podman compose -f compose.windows.yaml config --quiet
  if($LASTEXITCODE){throw 'Invalid Compose configuration'}
  podman image exists localhost/netdock-coordinator:manual
  if($LASTEXITCODE){& ./build.ps1}
  $data=$cfg.NETDOCK_DATA -replace '^/mnt/([a-z])/','$1:/'
  $config=Get-Content "$data/coordinator.json" -Raw|ConvertFrom-Json
  if($config.port -ne [int]$cfg.NETDOCK_PORT -or $config.advertiseIP -ne $cfg.NETDOCK_ADDRESS -or (Get-Item "$data/bridge.key").Length -ne 32){throw 'Check address, port and bridge key'}
  $bridge=Get-Process -Name netdock-bridge -ErrorAction SilentlyContinue
  if(!$bridge -and !(Test-Path ../../build/netdock-bridge.exe)){& ./build.ps1}
  $running=podman ps --format '{{.Names}}'
  if($LASTEXITCODE){throw 'Check Podman machine'}
  $legacy=$running -contains 'netdock-coordinator-9443'
  if($legacy){
    if(!$SwitchFromLegacy){throw 'Original container is running. Use -SwitchFromLegacy to replace it.'}
    podman stop netdock-coordinator-9443
    if($LASTEXITCODE){throw 'Original container still running'}
  }
  podman compose -f compose.windows.yaml up -d --no-build
  if($LASTEXITCODE){throw 'Compose failed. Check podman compose -f compose.windows.yaml ps -a before restarting the old container.'}
  if(!$bridge){
    $argsList=@("$($cfg.NETDOCK_ADDRESS):$($cfg.NETDOCK_PORT)","127.0.0.1:$($cfg.NETDOCK_LOOPBACK_PORT)",('"' + $data + '/bridge.key"'))
    Start-Process -FilePath (Resolve-Path ../../build/netdock-bridge.exe).Path -ArgumentList $argsList -WindowStyle Hidden
  }
  podman compose -f compose.windows.yaml ps
} finally {Pop-Location}
