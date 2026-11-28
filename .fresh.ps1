$exe = Join-Path $env:LOCALAPPDATA 'Programs\HandDrop\handdrop.exe'
$env:APPDATA = Join-Path $env:TEMP 'hd-fresh\cfg'
$env:LOCALAPPDATA = Join-Path $env:TEMP 'hd-fresh\local'
New-Item -ItemType Directory -Force -Path $env:APPDATA, $env:LOCALAPPDATA, (Join-Path $env:TEMP 'hd-fresh\recv') | Out-Null
Start-Process -FilePath $exe -ArgumentList '-port','8861','-announce=false','-dir',(Join-Path $env:TEMP 'hd-fresh\recv')
Start-Sleep -Seconds 5
Get-Process HandDrop | Select-Object Id | Out-String
