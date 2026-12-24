; Inno Setup script for the Windows build. One setup file carries both builds:
; the Intel/AMD (x64) payload and the ARM64 payload. Setup picks the right one
; on the target PC, so there is a single download for every supported Windows.
;
;   ISCC.exe /DAppVersion=0.1.6 /DPayloadX64=<x64 exe> /DPayloadArm64=<arm64 exe> handdrop.iss
;
; Inno creates the Start menu entry, the entry in Settings → Apps and the
; uninstaller (unins000.exe), which is what winget's "inno" installer type
; knows how to run.

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif

#ifndef PayloadX64
  #define PayloadX64 "handdrop_windows_amd64.exe"
#endif

#ifndef PayloadArm64
  #define PayloadArm64 "handdrop_windows_arm64.exe"
#endif

; 1 for a local build, 0 for an official release installer. Local installs
; write a marker so a release installer will not silently replace them.
#ifndef Local
  #define Local "0"
#endif

[Setup]
AppId={{7E1D3A64-2F1B-4C8E-9D6A-5B7C1E2F3A44}
AppName=HandDrop
AppVersion={#AppVersion}
AppVerName=HandDrop {#AppVersion}
AppPublisher=HandDrop
AppPublisherURL=https://github.com/PedroNascimento09/HandDrop
AppSupportURL=https://github.com/PedroNascimento09/HandDrop/issues
AppUpdatesURL=https://github.com/PedroNascimento09/HandDrop/releases
DefaultDirName={autopf}\HandDrop
DisableProgramGroupPage=yes
; Per-user by default, so installing never asks for an administrator password.
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible or arm64
ArchitecturesInstallIn64BitMode=x64compatible or arm64
OutputDir=..\..\dist
OutputBaseFilename=handdrop-setup_{#AppVersion}_windows
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
SetupIconFile=handdrop.ico
UninstallDisplayIcon={app}\handdrop.exe
UninstallDisplayName=HandDrop

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "portuguese"; MessagesFile: "compiler:Languages\Portuguese.isl"
Name: "brazilianportuguese"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"
Name: "spanish"; MessagesFile: "compiler:Languages\Spanish.isl"
Name: "french"; MessagesFile: "compiler:Languages\French.isl"
Name: "german"; MessagesFile: "compiler:Languages\German.isl"
Name: "italian"; MessagesFile: "compiler:Languages\Italian.isl"
Name: "dutch"; MessagesFile: "compiler:Languages\Dutch.isl"
Name: "polish"; MessagesFile: "compiler:Languages\Polish.isl"
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"
Name: "turkish"; MessagesFile: "compiler:Languages\Turkish.isl"
Name: "japanese"; MessagesFile: "compiler:Languages\Japanese.isl"
Name: "korean"; MessagesFile: "compiler:Languages\Korean.isl"

[InstallDelete]
; A release install clears the local-build marker written by a local
; installer, so later official updates do not ask again. Local installs keep
; it.
Type: files; Name: "{app}\local-build.txt"; Check: not IsLocalBuild

[Files]
; The ARM64 payload goes in first, then the x64 one; Setup installs only the
; entry whose Check returns True, so handdrop.exe is always the native build.
Source: "{#PayloadArm64}"; DestDir: "{app}"; DestName: "handdrop.exe"; Flags: ignoreversion; Check: PreferArm64Files
Source: "{#PayloadX64}"; DestDir: "{app}"; DestName: "handdrop.exe"; Flags: ignoreversion solidbreak; Check: PreferX64Files
Source: "handdrop.ico"; DestDir: "{app}"; DestName: "handdrop.ico"; Flags: ignoreversion solidbreak
Source: "local-build.txt"; DestDir: "{app}"; DestName: "local-build.txt"; Flags: ignoreversion; Check: IsLocalBuild

[Icons]
Name: "{autoprograms}\HandDrop"; Filename: "{app}\handdrop.exe"; IconFilename: "{app}\handdrop.ico"

[Run]
Filename: "{app}\handdrop.exe"; Description: "{cm:LaunchProgram,HandDrop}"; Flags: nowait postinstall skipifsilent
Filename: "{app}\handdrop.exe"; Flags: nowait; Check: RelaunchRequested

[Code]
function PreferArm64Files: Boolean;
begin
  Result := IsArm64;
end;

function PreferX64Files: Boolean;
begin
  Result := not IsArm64 and IsX64Compatible;
end;

function IsLocalBuild: Boolean;
begin
  Result := '{#Local}' = '1';
end;

function HasParam(const Want: String): Boolean;
var
  i: Integer;
begin
  Result := False;
  for i := 1 to ParamCount do
    if CompareText(ParamStr(i), Want) = 0 then
      Result := True;
end;

function IsSilentSetup: Boolean;
begin
  Result := HasParam('/SILENT') or HasParam('/VERYSILENT');
end;

function RelaunchRequested: Boolean;
begin
  Result := IsSilentSetup and HasParam('/RELAUNCH');
end;

// PrepareToInstall runs after the destination folder is resolved. The {app}
// constant cannot be expanded in InitializeSetup: Inno raises an internal
// error there, and a silent update turns that error into a no-op.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ErrorCode: Integer;
begin
  Result := '';
  if not IsLocalBuild and FileExists(ExpandConstant('{app}\local-build.txt')) then
  begin
    if HasParam('/FORCELOCAL') then
      Exit;
    if IsSilentSetup then
    begin
      Log('HandDrop: a local build is installed; update refused.');
      Result := 'HandDrop: a local build is installed; this update was not applied.';
      Exit;
    end;
    if MsgBox('This PC has a local HandDrop build. Installing a release will replace its local changes.' + #13#10 + #13#10 + 'Continue anyway?', mbConfirmation, MB_YESNO) <> IDYES then
    begin
      Result := 'Installation cancelled. The local build was left in place.';
      Exit;
    end;
  end;
  // The running app closes itself as soon as it starts this setup. Wait
  // briefly before Setup touches any file, so Restart Manager never meets a
  // process whose window is already gone and aborts a silent update after 30 s.
  // If the old process is still stuck (for example while a request drains),
  // end it so the update can finish; /RELAUNCH opens the new build right after.
  // The helper launched by newer builds already waited for the app and passes
  // /NOCLOSEAPPLICATIONS, so it skips this step.
  if not IsLocalBuild and IsSilentSetup and HasParam('/RELAUNCH') and not HasParam('/NOCLOSEAPPLICATIONS') then
  begin
    Log('HandDrop: waiting for the previous app to exit.');
    Sleep(1500);
    if not Exec(ExpandConstant('{sys}\taskkill.exe'), '/IM handdrop.exe /F', '', SW_HIDE, ewWaitUntilTerminated, ErrorCode) then
      Log('HandDrop: could not run taskkill (' + IntToStr(ErrorCode) + ').');
  end;
end;
