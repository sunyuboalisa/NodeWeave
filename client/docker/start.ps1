param([switch]$SwitchFromLegacy)
$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try {
  $cfg=Get-Content .env -Raw | ConvertFrom-StringData
  podman compose config --quiet
  if($LASTEXITCODE){throw 'Invalid Compose configuration'}
  podman image exists localhost/netdock-gateway:manual
  if($LASTEXITCODE){& ./build.ps1}
  podman volume exists $cfg.NETDOCK_VOLUME
  if($LASTEXITCODE){throw 'Missing identity volume'}
  podman network exists $cfg.NETDOCK_NETWORK
  if($LASTEXITCODE){throw 'Missing lab network'}
  $running=podman ps --format '{{.Names}}'
  if($LASTEXITCODE){throw 'Check Podman machine'}
  $legacy=$running -contains 'netdock-lab-gateway-1'
  if($legacy){
    if(!$SwitchFromLegacy){throw 'Original container is running. Use -SwitchFromLegacy to replace it.'}
    podman stop netdock-lab-gateway-1
    if($LASTEXITCODE){throw 'Original container still running'}
  }
  podman compose up -d --no-build
  if($LASTEXITCODE){throw 'Compose failed. Check podman compose ps -a before restarting the old container.'}
  
  podman compose ps
} finally {Pop-Location}
