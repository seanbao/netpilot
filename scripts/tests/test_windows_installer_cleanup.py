import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path


INSTALLER = Path(__file__).resolve().parents[1] / "netpilot_windows_installer.iss"


@unittest.skipUnless(shutil.which("fpc"), "Free Pascal compiler required")
class WindowsInstallerCleanupTest(unittest.TestCase):
    def test_post_uninstall_checks_each_registry_owner(self):
        # Compile the installer's actual Pascal event with an in-memory HKCU.
        # The three input arguments are Run, netpilot and clash, respectively.
        harness = r"""
program cleanup;
uses SysUtils;
type TUninstallStep = (usUninstall, usPostUninstall);
const HKCU = 1;
      RunKey = 'Software\Microsoft\Windows\CurrentVersion\Run';
      Classes = 'Software\Classes\';
      OpenCommand = '\shell\open\command';
function ExpandConstant(const S: String): String;
begin
  if S <> '{app}\netpilot.exe' then Halt(2);
  Result := ParamStr(1);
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
        event = INSTALLER.read_text().split("[Code]\n", 1)[1]
        main = """
begin
  if ParamStr(5) = 'post' then CurUninstallStepChanged(usPostUninstall)
  else CurUninstallStepChanged(usUninstall);
end.
"""
        with tempfile.TemporaryDirectory() as temp:
            source = Path(temp) / "cleanup.pas"
            source.write_text(harness + event + main)
            subprocess.run(["fpc", "-Mdelphiunicode", str(source)], cwd=temp, check=True)
            exe = Path(temp) / "cleanup"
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
