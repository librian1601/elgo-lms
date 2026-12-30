; Setup wizard of elgo-lms for 64-bit Windows, built with Inno Setup 6.4 or newer:
;
;   ISCC.exe /DAppVersion=v2.0.0 deploy\windows\elgo-lms.iss
;
; The program is expected at dist\elgo-lms-windows-amd64.exe, and the setup is
; written to dist\elgo-lms_v2.0.0_windows_amd64_setup.exe. /DProgram=<file> and
; /DOutput=<directory> change that. The release workflow runs the same command.
;
; The service, its account, its rights and the firewall rule are the same as
; those of deploy/install.ps1, so either one can upgrade the other.
;
; Unattended: setup.exe /VERYSILENT /SUPPRESSMSGBOXES /TASKS="service,firewall,path"
;             [/DIR="D:\elgo-lms"] [/DATADIR="D:\elgo-lms-data"] [/LOG="setup.log"]

#ifndef AppVersion
  #error Name the release, for example ISCC.exe /DAppVersion=v2.0.0 elgo-lms.iss
#endif
#ifndef Program
  #define Program "..\..\dist\elgo-lms-windows-amd64.exe"
#endif
#ifndef Output
  #define Output "..\..\dist"
#endif

; v2.0.0-rc.1 is 2.0.0-rc.1 for people and 2.0.0 for the version resource.
#define PlainVersion Copy(AppVersion, 1, 1) == "v" ? Copy(AppVersion, 2) : AppVersion
#define NumericVersion Pos("-", PlainVersion) > 0 ? Copy(PlainVersion, 1, Pos("-", PlainVersion) - 1) : PlainVersion

#define Repository "https://github.com/librian1601/elgo-lms"

[Setup]
AppId={{7D0B6E0C-3C1F-4B52-9C0E-5E1B7A2F4D16}
AppName=elgo-lms
AppVersion={#PlainVersion}
AppVerName=elgo-lms {#PlainVersion}
AppPublisher=elgo-lms contributors
AppPublisherURL={#Repository}
AppSupportURL={#Repository}/blob/main/docs/DEPLOYMENT.md
AppUpdatesURL={#Repository}/releases
VersionInfoVersion={#NumericVersion}
VersionInfoDescription=elgo-lms setup

DefaultDirName={autopf}\elgo-lms
DisableDirPage=no
DisableProgramGroupPage=yes
DisableWelcomePage=no
LicenseFile=..\..\LICENSE
UninstallDisplayIcon={app}\elgo-lms.exe

PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0

OutputDir={#Output}
OutputBaseFilename=elgo-lms_{#AppVersion}_windows_amd64_setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
SetupLogging=yes
ChangesEnvironment=yes
; The script stops and starts the service itself.
CloseApplications=no

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"

[Messages]
WelcomeLabel2=This will install [name/ver], a learning management system, on your computer.%n%nelgo-lms needs PostgreSQL 16 or newer and Redis 7 or newer, on this computer or on another one. Setup can install both for you.

[Tasks]
Name: "service"; Description: "Register and start the Windows service ""elgo-lms"""; GroupDescription: "Server:"
Name: "firewall"; Description: "Allow inbound TCP port 8080 in Windows Firewall (domain and private networks)"; GroupDescription: "Server:"
Name: "path"; Description: "Add the program folder to PATH, for ""elgo-lms backup"", ""restore"" and ""migrate"" in a terminal"; GroupDescription: "Server:"
Name: "openinstaller"; Description: "Open the web installer (http://localhost:8080/install) when setup has finished"; GroupDescription: "Server:"
Name: "postgresql"; Description: "PostgreSQL 16, with an empty database and random passwords"; GroupDescription: "Optional, installed with winget from the internet:"; Flags: unchecked
Name: "memurai"; Description: "Memurai Developer, a Redis 7 for Windows. For development and tests only: its license does not allow production use"; GroupDescription: "Optional, installed with winget from the internet:"; Flags: unchecked

[Files]
Source: "{#Program}"; DestDir: "{app}"; DestName: "elgo-lms.exe"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion
Source: "..\..\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "install-dependencies.ps1"; Flags: dontcopy

[Run]
Filename: "{code:PortalURL|/install}"; Description: "Open the web installer"; Flags: postinstall shellexec nowait skipifsilent; Tasks: openinstaller; Check: WaitsForInstaller

[Code]
const
  ServiceName = 'elgo-lms';
  ServiceAccount = 'NT SERVICE\elgo-lms';
  ServiceKey = 'SYSTEM\CurrentControlSet\Services\elgo-lms';
  EnvironmentKey = 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment';
  DefaultPort = '8080';
  CredentialFile = 'database-credentials.txt';

var
  DataDirPage: TInputDirWizardPage;
  NextStepsPage: TOutputMsgMemoWizardPage;
  // The service existed before: its settings are kept.
  HadService: Boolean;
  // Setup stopped the service and has to start it again, also when it fails.
  StoppedService: Boolean;
  // elgo.yaml existed before: an upgrade, without the web installer.
  WasConfigured: Boolean;
  ServerAnswers: Boolean;
  Failures: String;

// ---- helpers ----

procedure Fail(const Text: String);
begin
  Log('Failure: ' + Text);
  if Failures <> '' then
    Failures := Failures + #13#10;
  Failures := Failures + '- ' + Text;
end;

// Runs a program of Windows without a window and reports whether it succeeded.
function RunSystem(const FileName, Params: String): Boolean;
var
  Code: Integer;
begin
  Result := Exec(ExpandConstant('{sys}\') + FileName, Params, '', SW_HIDE, ewWaitUntilTerminated, Code);
  if Result then
    Log(FileName + ' ended with code ' + IntToStr(Code))
  else
    Log(FileName + ' did not start: ' + SysErrorMessage(Code));
  Result := Result and (Code = 0);
end;

procedure MustRun(const What, FileName, Params: String);
begin
  if not RunSystem(FileName, Params) then
    Fail('Could not ' + What + '.');
end;

function ServiceExists: Boolean;
begin
  Result := RegKeyExists(HKEY_LOCAL_MACHINE, ServiceKey);
end;

// A variable of the environment of the registered service, or an empty string.
function ServiceVariable(const Name: String): String;
var
  Lines, Line: String;
  Ending: Integer;
begin
  Result := '';
  if not RegQueryMultiStringValue(HKEY_LOCAL_MACHINE, ServiceKey, 'Environment', Lines) then
    Exit;
  while Lines <> '' do
  begin
    Ending := Pos(#0, Lines);
    if Ending = 0 then
      Ending := Length(Lines) + 1;
    Line := Copy(Lines, 1, Ending - 1);
    Delete(Lines, 1, Ending);
    if Pos(Name + '=', Line) = 1 then
      Result := Copy(Line, Length(Name) + 2, Length(Line));
  end;
end;

function ServerPort: String;
begin
  Result := ServiceVariable('APP_PORT');
  if StrToIntDef(Result, 0) = 0 then
    Result := DefaultPort;
end;

function PortalURL(Path: String): String;
begin
  Result := 'http://localhost:' + ServerPort + Path;
end;

function DataDir: String;
begin
  Result := RemoveBackslashUnlessRoot(DataDirPage.Values[0]);
end;

function WaitsForInstaller: Boolean;
begin
  Result := ServerAnswers and not WasConfigured;
end;

// "net stop" returns once the service has stopped; the process ends right after.
procedure StopService;
begin
  if RunSystem('net.exe', 'stop ' + ServiceName) then
    Sleep(1000);
end;

// ---- pages ----

procedure InitializeWizard;
var
  Directory: String;
begin
  HadService := ServiceExists;

  DataDirPage := CreateInputDirPage(wpSelectDir, 'Select Data Folder',
    'Where should elgo-lms keep its data?',
    'The configuration (elgo.yaml), uploaded files and logs go to this folder. ' +
    'It is closed to other users of this computer, and it stays when elgo-lms is uninstalled.' + #13#10#13#10 +
    'To continue, click Next. To choose another folder, click Browse.',
    False, 'elgo-lms');
  DataDirPage.Add('');

  Directory := ExpandConstant('{param:DATADIR|}');
  if HadService and (ServiceVariable('ELGO_CONFIG_PATH') <> '') then
    Directory := ExtractFileDir(ServiceVariable('ELGO_CONFIG_PATH'));
  if Directory = '' then
    Directory := GetPreviousData('DataDir', ExpandConstant('{commonappdata}\elgo-lms'));
  DataDirPage.Values[0] := Directory;

  NextStepsPage := CreateOutputMsgMemoPage(wpInstalling, 'Next Steps',
    'elgo-lms is installed. The web installer asks for the values below.',
    'Copy them before you go on:', '');
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  // The data folder of a registered service does not change.
  if PageID = DataDirPage.ID then
    Result := HadService and (ServiceVariable('ELGO_CONFIG_PATH') <> '');
  if PageID = NextStepsPage.ID then
    Result := WasConfigured and (Failures = '');
end;

// Both folders end up in the command line of the service.
function PathProblem(const Path: String): String;
var
  I: Integer;
begin
  Result := '';
  if (Length(Path) < 4) or (Copy(Path, 2, 2) <> ':\') then
    Result := 'Choose a folder on a drive of this computer, such as D:\elgo-lms.';
  for I := 1 to Length(Path) do
    if Pos(Path[I], '"<>|?*%') > 0 then
      Result := 'The folder must not contain any of these characters: " < > | ? * %';
end;

function DataDirProblem: String;
begin
  Result := PathProblem(DataDir);
  // The uninstaller removes the program folder.
  if (Result = '') and (Pos(AddBackslash(Lowercase(WizardDirValue)), AddBackslash(Lowercase(DataDir))) = 1) then
    Result := 'Choose a data folder outside of the program folder.';
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Problem: String;
begin
  Problem := '';
  if CurPageID = wpSelectDir then
    Problem := PathProblem(WizardDirValue);
  if CurPageID = DataDirPage.ID then
    Problem := DataDirProblem;
  Result := Problem = '';
  if not Result then
    SuppressibleMsgBox(Problem, mbError, MB_OK, IDOK);
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo,
  MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  Result := MemoDirInfo + NewLine + NewLine + 'Data folder:' + NewLine + Space + DataDir;
  if FileExists(DataDir + '\elgo.yaml') then
    Result := Result + NewLine + NewLine + 'Upgrade:' + NewLine + Space +
      'The configuration and the data are kept. The database is updated first,' + NewLine + Space +
      'so make a backup before you go on.';
  if MemoTasksInfo <> '' then
    Result := Result + NewLine + NewLine + MemoTasksInfo;
end;

procedure RegisterPreviousData(PreviousDataKey: Integer);
begin
  SetPreviousData(PreviousDataKey, 'DataDir', DataDir);
end;

// ---- before the files are copied ----

// Applies the migrations with the new program, then stops the service. If the
// migrations fail, the installed program and the running service stay.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Code: Integer;
begin
  Result := DataDirProblem;
  if Result <> '' then
    Exit;
  WasConfigured := FileExists(DataDir + '\elgo.yaml');
  if WasConfigured then
  begin
    ExtractTemporaryFile('elgo-lms.exe');
    // Reads elgo.yaml in the working directory.
    if not Exec(ExpandConstant('{tmp}\elgo-lms.exe'), 'migrate up', DataDir, SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) then
    begin
      Result := 'The database could not be updated, so nothing was changed. Check that PostgreSQL is running and that ' +
        DataDir + '\elgo.yaml has the right address, then start this setup again.' + #13#10#13#10 +
        'To see the reason, run "elgo-lms.exe migrate up" in that folder, in a terminal started as administrator.';
      Exit;
    end;
  end;
  if HadService then
  begin
    StoppedService := True;
    StopService;
  end;
end;

// ---- after the files are copied ----

// Only the system, administrators and the service may open the data folder.
procedure PrepareDataDir;
begin
  if not ForceDirectories(DataDir) then
  begin
    Fail('Could not create ' + DataDir + '.');
    Exit;
  end;
  if not HadService then
    MustRun('protect ' + DataDir, 'icacls.exe', '"' + DataDir +
      '" /inheritance:r /grant *S-1-5-18:(OI)(CI)F /grant *S-1-5-32-544:(OI)(CI)F /q');
end;

// Runs install-dependencies.ps1 in a window that shows its progress.
procedure InstallDependency(const Name, Component: String);
var
  Code: Integer;
begin
  ExtractTemporaryFile('install-dependencies.ps1');
  WizardForm.StatusLabel.Caption := 'Installing ' + Name + '. This can take several minutes...';
  if not Exec(ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoProfile -ExecutionPolicy Bypass -File "' + ExpandConstant('{tmp}\install-dependencies.ps1') +
    '" -Component ' + Component + ' -CredentialFile "' + DataDir + '\' + CredentialFile + '" -LogFile "' +
    DataDir + '\setup-' + Component + '.log"',
    '', SW_SHOWNORMAL, ewWaitUntilTerminated, Code) or (Code <> 0) then
    Fail(Name + ' was not installed; ' + DataDir + '\setup-' + Component + '.log has the reason. ' +
      'You can install it yourself, or use a server on another computer.');
end;

procedure RegisterService;
var
  Command: String;
begin
  WizardForm.StatusLabel.Caption := 'Registering the Windows service...';
  Command := '\"' + ExpandConstant('{app}') + '\elgo-lms.exe\" --data-dir \"' + DataDir + '\"';
  if HadService then
  begin
    MustRun('update the service', 'sc.exe', 'config ' + ServiceName + ' binPath= "' + Command + '"');
    Exit;
  end;
  MustRun('register the service', 'sc.exe', 'create ' + ServiceName + ' binPath= "' + Command +
    '" start= auto DisplayName= "elgo-lms"');
  RunSystem('sc.exe', 'description ' + ServiceName + ' "elgo-lms learning management system"');
  // An account of its own, with no other rights on this computer.
  MustRun('set the account of the service', 'sc.exe', 'config ' + ServiceName + ' obj= "' + ServiceAccount + '"');
  RunSystem('sc.exe', 'failure ' + ServiceName + ' reset= 86400 actions= restart/5000/restart/5000/restart/30000');
  RunSystem('sc.exe', 'failureflag ' + ServiceName + ' 1');
  if not RegWriteMultiStringValue(HKEY_LOCAL_MACHINE, ServiceKey, 'Environment',
    'APP_ENV=production' + #0 + 'APP_PORT=' + DefaultPort + #0 + 'ELGO_CONFIG_PATH=' + DataDir + '\elgo.yaml') then
    Fail('Could not write the settings of the service.');
  MustRun('open ' + DataDir + ' to the service', 'icacls.exe', '"' + DataDir + '" /grant "' + ServiceAccount + ':(OI)(CI)M" /q');
end;

// Setup Mode answers here too, so this works before the web installer ran.
function IsHealthy: Boolean;
var
  Request: Variant;
begin
  Result := False;
  try
    Request := CreateOleObject('WinHttp.WinHttpRequest.5.1');
    Request.SetTimeouts(2000, 2000, 2000, 2000);
    Request.Open('GET', 'http://127.0.0.1:' + ServerPort + '/healthz', False);
    Request.Send('');
    Result := Request.Status = 200;
  except
    Log('The server does not answer yet: ' + GetExceptionMessage);
  end;
end;

procedure StartService;
var
  Attempt: Integer;
begin
  WizardForm.StatusLabel.Caption := 'Starting the service...';
  StoppedService := False;
  RunSystem('net.exe', 'start ' + ServiceName);
  for Attempt := 1 to 30 do
  begin
    ServerAnswers := IsHealthy;
    if ServerAnswers then
      Exit;
    Sleep(1000);
  end;
  Fail('The server does not answer on port ' + ServerPort + '. Is another program using the port? See ' +
    DataDir + '\logs\elgo-lms.log.');
end;

procedure AllowPort;
begin
  // The rule of an earlier version, or of install.ps1.
  RunSystem('netsh.exe', 'advfirewall firewall delete rule name="' + ServiceName + '"');
  MustRun('add the firewall rule', 'netsh.exe', 'advfirewall firewall add rule name="' + ServiceName +
    '" dir=in action=allow protocol=TCP localport=' + ServerPort + ' profile=domain,private program="' +
    ExpandConstant('{app}') + '\elgo-lms.exe"');
end;

procedure AddToPath(const Directory: String);
var
  Paths: String;
begin
  // Without the current value, writing would lose it.
  if not RegQueryStringValue(HKEY_LOCAL_MACHINE, EnvironmentKey, 'Path', Paths) then
  begin
    Fail('Could not read PATH.');
    Exit;
  end;
  if Pos(';' + Lowercase(Directory) + ';', ';' + Lowercase(Paths) + ';') > 0 then
    Exit;
  if (Paths <> '') and (Copy(Paths, Length(Paths), 1) <> ';') then
    Paths := Paths + ';';
  if not RegWriteExpandStringValue(HKEY_LOCAL_MACHINE, EnvironmentKey, 'Path', Paths + Directory) then
    Fail('Could not add the program folder to PATH.');
end;

// The setup token that the server printed when it started last.
function SetupToken: String;
var
  Content: AnsiString;
  Lines: String;
  Found: Integer;
begin
  Result := '';
  if not LoadStringFromLockedFile(DataDir + '\logs\elgo-lms.log', Content) then
    Exit;
  Lines := String(Content);
  Found := Pos('Setup token:', Lines);
  while Found > 0 do
  begin
    Delete(Lines, 1, Found + Length('Setup token:') - 1);
    if Pos(#10, Lines) > 0 then
      Result := Trim(Copy(Lines, 1, Pos(#10, Lines) - 1));
    Found := Pos('Setup token:', Lines);
  end;
end;

procedure DescribeNextSteps;
var
  Text: String;
  Credentials: AnsiString;
begin
  Text := '';
  if Failures <> '' then
    Text := 'Some steps did not work:' + #13#10 + Failures + #13#10#13#10;
  if WaitsForInstaller then
  begin
    Text := Text + 'Web installer:  ' + PortalURL('/install') + #13#10;
    if SetupToken <> '' then
      Text := Text + 'Setup token:    ' + SetupToken + #13#10#13#10 +
        'The token changes when the service starts again. The current one is at the end of' + #13#10 +
        DataDir + '\logs\elgo-lms.log.' + #13#10#13#10
    else
      Text := Text + 'Setup token:    see the end of ' + DataDir + '\logs\elgo-lms.log' + #13#10#13#10;
  end
  else if not ServiceExists then
    Text := Text + 'No service was registered. Start the server in a terminal opened as administrator:' + #13#10 +
      '"' + ExpandConstant('{app}') + '\elgo-lms.exe" --data-dir "' + DataDir + '"' + #13#10#13#10;
  if WizardIsTaskSelected('postgresql') and LoadStringFromFile(DataDir + '\' + CredentialFile, Credentials) then
    Text := Text + String(Credentials) + #13#10 + 'This is also in ' + DataDir + '\' + CredentialFile +
      ', which only administrators can open.' + #13#10 + 'Delete the file when you have the passwords in a safe place.' + #13#10#13#10;
  if WizardIsTaskSelected('memurai') then
    Text := Text + 'Redis: 127.0.0.1:6379, without a password' + #13#10 +
      'Memurai Developer is not licensed for production. Use a licensed Memurai or a Redis' + #13#10 +
      'server on another computer there.' + #13#10#13#10;
  Text := Text + 'From other computers, browsers only keep users signed in over HTTPS. Set up a reverse' + #13#10 +
    'proxy such as Caddy for that; see docs/DEPLOYMENT.md.';
  NextStepsPage.RichEditViewer.Lines.Text := Text;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep <> ssPostInstall then
    Exit;
  PrepareDataDir;
  if WizardIsTaskSelected('postgresql') then
    InstallDependency('PostgreSQL 16', 'postgresql');
  if WizardIsTaskSelected('memurai') then
    InstallDependency('Memurai Developer', 'memurai');
  if WizardIsTaskSelected('service') or HadService then
  begin
    RegisterService;
    StartService;
  end;
  if WizardIsTaskSelected('firewall') then
    AllowPort;
  if WizardIsTaskSelected('path') then
    AddToPath(ExpandConstant('{app}'));
  DescribeNextSteps;
end;

// For unattended installations, which show no page.
function GetCustomSetupExitCode: Integer;
begin
  Result := 0;
  if Failures <> '' then
    Result := 10;
end;

procedure DeinitializeSetup;
begin
  // Setup was cancelled or failed after it had stopped the service.
  if StoppedService then
    RunSystem('net.exe', 'start ' + ServiceName);
end;

// ---- uninstaller ----

procedure RemoveFromPath(const Directory: String);
var
  Paths: String;
  Found: Integer;
begin
  if not RegQueryStringValue(HKEY_LOCAL_MACHINE, EnvironmentKey, 'Path', Paths) then
    Exit;
  Found := Pos(';' + Lowercase(Directory) + ';', ';' + Lowercase(Paths) + ';');
  if Found = 0 then
    Exit;
  if Found = 1 then
    Delete(Paths, 1, Length(Directory) + 1)
  else
    Delete(Paths, Found - 1, Length(Directory) + 1);
  RegWriteExpandStringValue(HKEY_LOCAL_MACHINE, EnvironmentKey, 'Path', Paths);
end;

// Removes what this setup added to Windows. The data folder is not among it: it
// holds the configuration and the files of the institution.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    if ServiceExists then
    begin
      StopService;
      RunSystem('sc.exe', 'delete ' + ServiceName);
    end;
    RunSystem('netsh.exe', 'advfirewall firewall delete rule name="' + ServiceName + '"');
    RemoveFromPath(ExpandConstant('{app}'));
  end;
  if (CurUninstallStep = usPostUninstall) and not UninstallSilent then
    SuppressibleMsgBox('elgo-lms was removed. Your data is still here:' + #13#10#13#10 +
      GetPreviousData('DataDir', ExpandConstant('{commonappdata}\elgo-lms')) + #13#10#13#10 +
      'It holds the configuration, uploaded files and logs. The database, PostgreSQL and Memurai were not changed either. ' +
      'Delete them yourself if you no longer need them.', mbInformation, MB_OK, IDOK);
end;
