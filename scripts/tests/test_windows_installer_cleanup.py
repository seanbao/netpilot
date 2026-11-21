import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path


INSTALLER = Path(__file__).resolve().parents[1] / "netpilot_windows_installer.iss"


@unittest.skipUnless(shutil.which("fpc"), "Free Pascal compiler required")
class WindowsInstallerCleanupTest(unittest.TestCase):
    def test_install_location_and_uninstall_registry_ownership(self):
        # Compile both installer events with simulated paths, UI language and HKCU.
        harness = r"""
program cleanup;
uses SysUtils;
type TUninstallStep = (usUninstall, usPostUninstall);
const HKCU = 1;
      RunKey = 'Software\Microsoft\Windows\CurrentVersion\Run';
      Classes = 'Software\Classes\';
      OpenCommand = '\shell\open\command';
function GetUILanguage: Integer;
begin
  Result := StrToInt(ParamStr(3));
end;
function ExpandConstant(const S: String): String;
begin
  if S = '{app}\netpilot.exe' then Result := ParamStr(1)
  else if S = '{app}' then Result := ParamStr(2)
  else if S = '{autopf}\NetPilot' then Result := 'C:\Program Files\NetPilot'
  else if (S = '{cm:ProtectedInstall}') or (S = '{cm:ProtectedInstallZh}') then Result := S
  else Halt(2);
end;
function RegQueryStringValue(Root: Integer; const Key, Name: String;
                             var Value: String): Boolean;
begin
  if Root <> HKCU then Halt(3);
  if (Key = RunKey) and (Name = 'NetPilot') then Value := ParamStr(2)
  else if (Key = Classes + 'netpilot' + OpenCommand) and (Name = '') then Value := ParamStr(3)
  else if (Key = Classes + 'clash' + OpenCommand) and (Name = '') then Value := ParamStr(4)
  else Halt(4);
  Result := Value <> '';
end;
function RegDeleteValue(Root: Integer; const Key, Name: String): Boolean;
begin
  if (Root <> HKCU) or (Key <> RunKey) or (Name <> 'NetPilot') then Halt(5);
  WriteLn('Run');
  Result := True;
end;
function RegDeleteKeyIncludingSubkeys(Root: Integer; const Key: String): Boolean;
begin
  if Root <> HKCU then Halt(6);
  if Key = Classes + 'netpilot' then WriteLn('netpilot')
  else if Key = Classes + 'clash' then WriteLn('clash')
  else Halt(7);
  Result := True;
end;
"""
        messages, event = INSTALLER.read_text(encoding="utf-8-sig").split("[Code]\n", 1)
        self.assertIn("ProtectedInstall=NetPilot must be installed", messages)
        self.assertIn("ProtectedInstallZh=NetPilot 必须安装在 Program Files", messages)
        main = """
var NeedsRestart: Boolean;
begin
  if ParamStr(1) = '--install' then WriteLn(PrepareToInstall(NeedsRestart))
  else if ParamStr(5) = 'post' then CurUninstallStepChanged(usPostUninstall)
  else CurUninstallStepChanged(usUninstall);
end.
"""
        with tempfile.TemporaryDirectory() as temp:
            source = Path(temp) / "cleanup.pas"
            source.write_text(harness + event + main)
            subprocess.run(["fpc", "-Mdelphiunicode", str(source)], cwd=temp, check=True)
            exe = Path(temp) / "cleanup"
            for directory, language, expected in [
                (r"C:\Program Files\NetPilot", 0x0804, ""),
                (r"D:\NetPilot", 0x0409, "{cm:ProtectedInstall}"),
                (r"D:\NetPilot", 0x0804, "{cm:ProtectedInstallZh}"),
            ]:
                with self.subTest(directory=directory, language=language):
                    message = subprocess.check_output([exe, "--install", directory, str(language)], text=True)
                    self.assertEqual(message.strip(), expected)
            image = r"C:\Program Files\NetPilot\netpilot.exe"
            owned = f'"{image.upper()}"'
            foreign = r'"D:\Other\netpilot.exe"'
            for title, target, run, netpilot, clash, phase, expected in [
                ("before", image, owned, owned, owned, "pre", []),
                ("missing", image, "", "", "", "post", []),
                ("mixed", image, owned + " --minimized", owned + ' "%1"', foreign, "post", ["Run", "netpilot"]),
                ("tab", image, foreign, foreign, owned + '\t"%1"', "post", ["clash"]),
                ("ambiguous", image, image, owned + "suffix", owned[1:], "post", []),
                ("foreign", image, f'"{image}.bak"', foreign + " " + owned, owned[:-1], "post", []),
                ("unquoted", r"C:\Apps\netpilot.exe", r"C:\APPS\NetPilot.exe --minimized", "", "", "post", ["Run"]),
            ]:
                with self.subTest(title=title):
                    result = subprocess.run([str(exe), target, run, netpilot, clash, phase],
                                            check=True, capture_output=True, text=True)
                    self.assertEqual(result.stdout.splitlines(), expected)
