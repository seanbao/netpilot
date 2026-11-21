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

[CustomMessages]
ProtectedInstall=NetPilot must be installed in the protected NetPilot folder under Program Files.
ProtectedInstallZh=NetPilot 必须安装在 Program Files 下受保护的 NetPilot 文件夹中。

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  if CompareText(ExpandConstant('{app}'), ExpandConstant('{autopf}\NetPilot')) <> 0 then
    if (GetUILanguage and $3FF) = $04 then
      Result := ExpandConstant('{cm:ProtectedInstallZh}')
    else
      Result := ExpandConstant('{cm:ProtectedInstall}');
end;

function CommandTargetsNetPilot(const Command: String): Boolean;
var
  Line, Image, Separator: String;
begin
  Result := False;
  Line := Trim(Command);
  Image := ExpandConstant('{app}\netpilot.exe');
  if Copy(Line, 1, 1) = '"' then
    Image := '"' + Image + '"'
  else if Pos(' ', Image) <> 0 then
    Exit;  { An unquoted executable path containing spaces is ambiguous. }
  if CompareText(Copy(Line, 1, Length(Image)), Image) <> 0 then
    Exit;
  Separator := Copy(Line, Length(Image) + 1, 1);
  Result := (Separator = '') or (Separator = ' ') or (Separator = #9);
end;

procedure RemoveOwnedScheme(const Scheme: String);
var
  Key, Command: String;
begin
  Key := 'Software\Classes\' + Scheme;
  if RegQueryStringValue(HKCU, Key + '\shell\open\command', '', Command) then
    if CommandTargetsNetPilot(Command) then
      RegDeleteKeyIncludingSubkeys(HKCU, Key);
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  RunKey, Command: String;
begin
  if CurUninstallStep <> usPostUninstall then
    Exit;
  RunKey := 'Software\Microsoft\Windows\CurrentVersion\Run';
  if RegQueryStringValue(HKCU, RunKey, 'NetPilot', Command) then
    if CommandTargetsNetPilot(Command) then
      RegDeleteValue(HKCU, RunKey, 'NetPilot');
  RemoveOwnedScheme('netpilot');
  RemoveOwnedScheme('clash');
end;
