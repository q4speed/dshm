; Lab installer. All files are mandatory and originate from the Windows build host.
[Setup]
AppId=DSHM.Lab
AppName=DSHM Lab
AppVersion=0.0.1
DefaultDirName={localappdata}\Programs\DSHM-Lab
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible and not arm64
OutputBaseFilename=DSHM-Lab-win-x64
Compression=lzma2
SolidCompression=yes
DisableProgramGroupPage=yes

[Files]
Source: "{#NodeExe}"; DestDir: "{app}\runtime"; DestName: "node.exe"; Flags: ignoreversion
Source: "{#NodeLicense}"; DestDir: "{app}\runtime"; DestName: "node-LICENSE"
Source: "{#DshDir}\*"; DestDir: "{app}\runtime\dsh"; Flags: recursesubdirs createallsubdirs ignoreversion
Source: "..\plugin\*"; DestDir: "{app}\plugin"; Flags: recursesubdirs ignoreversion
Source: "..\client.mjs"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\local-only.mjs"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\DSHM Lab"; Filename: "{app}\runtime\node.exe"; Parameters: """{app}\client.mjs"""; WorkingDir: "{app}"
