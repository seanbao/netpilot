; Build with package_desktop_windows.ps1 -BuildInstaller (Inno Setup 6.3+).
#ifndef BundleDir
  #error BundleDir must point to the verified extracted release archive
#endif
#ifndef AppVersion
  #error AppVersion is required
#endif

[Setup]
AppId=NetPilot.Desktop
AppName=NetPilot
AppVersion={#AppVersion}
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DefaultDirName={autopf}\NetPilot
UsePreviousAppDir=no
DisableDirPage=yes
DefaultGroupName=NetPilot
DisableProgramGroupPage=yes
UninstallDisplayIcon={app}\netpilot.exe
SetupIconFile=..\ui\flutter\windows\runner\resources\app_icon.ico
Compression=lzma2
SolidCompression=yes

[Files]
Source: "{#BundleDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\NetPilot"; Filename: "{app}\netpilot.exe"; WorkingDir: "{app}"
Name: "{group}\{cm:UninstallProgram,NetPilot}"; Filename: "{uninstallexe}"

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  if CompareText(ExpandConstant('{app}'), ExpandConstant('{autopf}\NetPilot')) <> 0 then
    Result := 'Install NetPilot in its protected Program Files directory.';
end;
