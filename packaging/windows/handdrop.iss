; Inno Setup script for the Windows build. One file builds both installers:
;
;   ISCC.exe /DAppVersion=0.1.2.1 /DArch=x64compatible /DPayload=<path to handdrop.exe> handdrop.iss
;
; Inno creates the Start menu entry, the entry in Settings → Apps and the
; uninstaller (unins000.exe), which is what winget's "inno" installer type
; knows how to run.

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif

#ifndef Arch
  #define Arch "x64compatible"
#endif

#ifndef GoArch
  #define GoArch "amd64"
#endif

#ifndef Payload
  #define Payload "handdrop.exe"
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
ArchitecturesAllowed={#Arch}
ArchitecturesInstallIn64BitMode={#Arch}
OutputDir=..\..\dist
OutputBaseFilename=handdrop-setup_{#AppVersion}_windows_{#GoArch}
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

[Files]
Source: "{#Payload}"; DestDir: "{app}"; DestName: "handdrop.exe"; Flags: ignoreversion
Source: "handdrop.ico"; DestDir: "{app}"; DestName: "handdrop.ico"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\HandDrop"; Filename: "{app}\handdrop.exe"; IconFilename: "{app}\handdrop.ico"

[Run]
Filename: "{app}\handdrop.exe"; Description: "{cm:LaunchProgram,HandDrop}"; Flags: nowait postinstall skipifsilent
Filename: "{app}\handdrop.exe"; Flags: nowait; Check: RelaunchRequested

[Code]
function RelaunchRequested: Boolean;
var
  i: Integer;
begin
  Result := False;
  if not WizardSilent then
    Exit;
  for i := 1 to ParamCount do
    if CompareText(ParamStr(i), '/RELAUNCH') = 0 then
      Result := True;
end;
