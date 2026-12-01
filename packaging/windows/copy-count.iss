; Instalador de Windows (Inno Setup). Se invoca desde el workflow de release:
;   iscc /DAppVersion=0.1.0 /DArch=amd64 packaging\windows\copy-count.iss
; Espera el binario en dist\windows\copy-count.exe
#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef Arch
  #define Arch "amd64"
#endif

[Setup]
AppId={{6C1B9E52-3F0A-4D7E-9B2C-5C09C0A1D001}
AppName=Copy Count
AppVersion={#AppVersion}
AppPublisher=Copy Count
AppPublisherURL=https://github.com/slevenlio27/copy-count
DefaultDirName={autopf}\Copy Count
DefaultGroupName=Copy Count
DisableProgramGroupPage=yes
LicenseFile=..\..\LICENSE
OutputDir=..\..\dist\installers
OutputBaseFilename=copy-count_{#AppVersion}_windows_{#Arch}_setup
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
#if Arch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
UninstallDisplayName=Copy Count

[Languages]
Name: "spanish"; MessagesFile: "compiler:Languages\Spanish.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "autostart"; Description: "Iniciar Copy Count al iniciar sesión en Windows"; GroupDescription: "Opciones:"

[Files]
Source: "..\..\dist\windows\copy-count.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
; El panel es una página web local: este acceso la abre en el navegador.
Name: "{group}\Abrir Copy Count"; Filename: "http://127.0.0.1:8080"
Name: "{group}\Iniciar Copy Count"; Filename: "{app}\copy-count.exe"
Name: "{autodesktop}\Copy Count"; Filename: "http://127.0.0.1:8080"; Tasks: autostart

[Registry]
Root: HKA; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "CopyCount"; ValueData: """{app}\copy-count.exe"""; Flags: uninsdeletevalue; Tasks: autostart

[Run]
Filename: "{app}\copy-count.exe"; Description: "Iniciar Copy Count ahora"; Flags: nowait postinstall skipifsilent
Filename: "http://127.0.0.1:8080"; Description: "Abrir el panel en el navegador"; Flags: shellexec postinstall skipifsilent unchecked

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM copy-count.exe"; Flags: runhidden; RunOnceId: "KillCopyCount"
