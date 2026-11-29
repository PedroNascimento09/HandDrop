param(
  [ValidateSet('status','start','stop')]
  [string]$Action = 'status'
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

function Write-Result([hashtable]$Value) {
  $Value | ConvertTo-Json -Compress -Depth 4
}

try {
  Add-Type -AssemblyName System.Runtime.WindowsRuntime
  [Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] | Out-Null
  [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] | Out-Null
  [Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] | Out-Null

  $asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and
    $_.GetParameters().Count -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
  })[0]
  $asTaskAction = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and
    $_.GetParameters().Count -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction'
  })[0]
  if ($null -eq $asTaskGeneric -or $null -eq $asTaskAction) {
    throw 'Windows did not expose the async bridge needed for Mobile Hotspot.'
  }

  function Await($Operation, $ResultType) {
    $Task = $asTaskGeneric.MakeGenericMethod($ResultType).Invoke($null, @($Operation))
    $Task.Wait(-1) | Out-Null
    return $Task.Result
  }
  function AwaitAction($ActionObject) {
    $Task = $asTaskAction.Invoke($null, @($ActionObject))
    $Task.Wait(-1) | Out-Null
  }

  $Profile = [Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
  if ($null -eq $Profile) {
    $Profiles = [Windows.Networking.Connectivity.NetworkInformation]::GetConnectionProfiles()
    $Profile = $Profiles | Where-Object { $_.IsWlanConnectionProfile } | Select-Object -First 1
    if ($null -eq $Profile) {
      $Profile = $Profiles | Where-Object { $null -ne $_.NetworkAdapter } | Select-Object -First 1
    }
  }
  if ($null -eq $Profile) {
    throw 'Windows has no network connection it can share. Connect to Wi-Fi or Ethernet first.'
  }

  $Manager = [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($Profile)
  $State = [string]$Manager.TetheringOperationalState

  if ($Action -eq 'status') {
    $Config = $Manager.GetCurrentAccessPointConfiguration()
    Write-Result @{
      ok = $true
      state = $State
      ssid = [string]$Config.Ssid
      clients = [int]$Manager.ClientCount
    }
    exit 0
  }

  if ($Action -eq 'stop') {
    if ($State -ne 'On') {
      Write-Result @{ ok = $true; state = 'Off'; clients = 0 }
      exit 0
    }
    $Stop = Await ($Manager.StopTetheringAsync()) ([Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult])
    if ([string]$Stop.Status -ne 'Success') {
      $Detail = [string]$Stop.AdditionalErrorMessage
      if ([string]::IsNullOrWhiteSpace($Detail)) { $Detail = 'Windows refused to stop Mobile Hotspot.' }
      throw $Detail
    }
    Write-Result @{ ok = $true; state = [string]$Manager.TetheringOperationalState; clients = 0 }
    exit 0
  }

  if ($State -eq 'On') {
    throw 'A Windows Mobile Hotspot is already on. Turn it off before HandDrop creates its own.'
  }

  $Ssid = [string]$env:HANDDROP_HOTSPOT_SSID
  $Password = [string]$env:HANDDROP_HOTSPOT_PASSWORD
  if ([string]::IsNullOrWhiteSpace($Ssid) -or [string]::IsNullOrWhiteSpace($Password)) {
    throw 'HandDrop did not supply hotspot credentials.'
  }

  $Config = $Manager.GetCurrentAccessPointConfiguration()
  $Config.Ssid = $Ssid
  $Config.Passphrase = $Password
  AwaitAction ($Manager.ConfigureAccessPointAsync($Config))

  $Start = Await ($Manager.StartTetheringAsync()) ([Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult])
  if ([string]$Start.Status -ne 'Success') {
    $Detail = [string]$Start.AdditionalErrorMessage
    if ([string]::IsNullOrWhiteSpace($Detail)) { $Detail = 'Windows refused to start Mobile Hotspot.' }
    throw $Detail
  }

  $Deadline = (Get-Date).AddSeconds(8)
  while ([string]$Manager.TetheringOperationalState -ne 'On' -and (Get-Date) -lt $Deadline) {
    Start-Sleep -Milliseconds 250
  }

  $Config = $Manager.GetCurrentAccessPointConfiguration()
  Write-Result @{
    ok = $true
    state = [string]$Manager.TetheringOperationalState
    ssid = [string]$Config.Ssid
    clients = [int]$Manager.ClientCount
  }
}
catch {
  Write-Result @{ ok = $false; error = $_.Exception.Message }
  exit 1
}
