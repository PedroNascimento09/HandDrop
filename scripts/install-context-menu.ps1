# Install (or remove) HandDrop in the Explorer right-click menu.
# User scope, no admin. Requires HandDrop running on 127.0.0.1:8778.
param([switch]$Remove)
$key = 'HKCU:\Software\Classes\*\shell\HandDropSend'
$exe = 'handdrop.exe'
if ($Remove) { Remove-Item $key -Recurse -Force -ErrorAction SilentlyContinue; Write-Host 'removed'; exit }
New-Item -Path $key -Force | Out-Null
Set-ItemProperty -Path $key -Name '(default)' -Value 'Send to phone via HandDrop'
New-Item -Path "$key\command" -Force | Out-Null
Set-ItemProperty -Path "$key\command" -Name '(default)' -Value "`"$exe`" send `"%1`""
Write-Host 'installed: right-click any file -> Send to phone via HandDrop'
