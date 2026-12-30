<#
.SYNOPSIS
Installs or upgrades elgo-lms on 64-bit Windows as a Windows service.

.DESCRIPTION
Run it in a PowerShell window that was started as administrator:

  irm https://github.com/librian1601/elgo-lms/releases/latest/download/install.ps1 | iex

With options:

  & ([scriptblock]::Create((irm https://github.com/librian1601/elgo-lms/releases/latest/download/install.ps1))) -SkipDb -SkipRedis

The script downloads elgo-lms-windows-amd64.exe, compares it with SHA256SUMS.txt
and stops before it changes anything if they differ. It works with Windows
PowerShell 5.1 and PowerShell 7. See docs/DEPLOYMENT.md.

.PARAMETER Version
Release to install, such as v2.0.0. The default is the latest one.

.PARAMETER Repo
GitHub repository of the releases, as owner/repo.

.PARAMETER InstallDir
Where the program goes. The default is C:\Program Files\elgo-lms.

.PARAMETER DataDir
Configuration, uploads and logs. The default is C:\ProgramData\elgo-lms.

.PARAMETER Port
Port of the server. The default is 8080.

.PARAMETER SkipDb
Use your own PostgreSQL 16 or newer.

.PARAMETER SkipRedis
Use your own Redis 7 or newer.

.PARAMETER DryRun
Print what would be done, without a download or a change.

.PARAMETER NonInteractive
Do not ask; accept the defaults.

.PARAMETER Help
Show the options.
#>
[CmdletBinding()]
param(
    [string]$Version = 'latest',
    [string]$Repo = 'librian1601/elgo-lms',
    [string]$InstallDir = '',
    [string]$DataDir = '',
    [int]$Port = 8080,
    [switch]$SkipDb,
    [switch]$SkipRedis,
    [switch]$DryRun,
    [switch]$NonInteractive,
    [switch]$Help
)

# Everything is in one function, so a download that breaks off does nothing and
# "irm | iex" leaves no settings behind. Errors are thrown: "exit" would close
# the window of a user who came with iex.
function Install-ElgoLms {
    param(
        [string]$Version, [string]$Repo, [string]$InstallDir, [string]$DataDir, [int]$Port,
        [bool]$SkipDb, [bool]$SkipRedis, [bool]$DryRun, [bool]$NonInteractive
    )

    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

    $service = 'elgo-lms'
    $account = "NT SERVICE\$service"
    $asset = 'elgo-lms-windows-amd64.exe'
    $database = 'elgo_lms'
    $role = 'elgo'
    $postgresPackage = 'PostgreSQL.PostgreSQL.17'
    $redisPackage = 'Memurai.MemuraiDeveloper'

    function Write-Step([string]$Text) {
        Write-Host ''
        Write-Host "==> $Text"
    }

    # Invoke-Change runs a change, or names it in a dry run.
    function Invoke-Change([string]$Text, [scriptblock]$Action) {
        if ($DryRun) {
            Write-Host "  would $Text"
        }
        else {
            Write-Host "  $Text"
            & $Action
        }
    }

    # Invoke-Program runs a program and stops if it fails.
    function Invoke-Program([string]$File, [string[]]$Arguments) {
        & $File @Arguments | Out-Host
        if ($LASTEXITCODE -ne 0) { throw "$File failed with exit code $LASTEXITCODE." }
    }

    function Test-Administrator {
        $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
        $principal = New-Object Security.Principal.WindowsPrincipal($identity)
        $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
    }

    function Test-Port([int]$Number) {
        $client = New-Object Net.Sockets.TcpClient
        try {
            $client.Connect('127.0.0.1', $Number)
            return $true
        }
        catch {
            return $false
        }
        finally {
            $client.Dispose()
        }
    }

    function Wait-Port([int]$Number, [string]$Name) {
        for ($try = 0; $try -lt 60; $try++) {
            if (Test-Port $Number) { return }
            Start-Sleep -Seconds 1
        }
        throw "$Name does not answer on port $Number."
    }

    function Confirm-Choice([string]$Question) {
        $answer = Read-Host "$Question (y/n) [y]"
        return ($answer -eq '' -or $answer -like 'y*')
    }

    function New-Password {
        $bytes = New-Object byte[] 24
        $random = [Security.Cryptography.RandomNumberGenerator]::Create()
        try { $random.GetBytes($bytes) } finally { $random.Dispose() }
        return -join ($bytes | ForEach-Object { $_.ToString('x2') })
    }

    # New-PrivateDirectory creates a directory that only administrators can open.
    function New-PrivateDirectory([string]$Path) {
        New-Item -ItemType Directory -Force -Path $Path | Out-Null
        Invoke-Program 'icacls.exe' @($Path, '/inheritance:r', '/grant', '*S-1-5-18:(OI)(CI)F', '/grant', '*S-1-5-32-544:(OI)(CI)F', '/q')
    }

    # Get-VerifiedProgram downloads the program and returns its path once the
    # checksum matches. No entry, or more than one, is as bad as a wrong sum.
    function Get-VerifiedProgram([string]$Base, [string]$Directory) {
        $program = "$Directory\$asset"
        $sums = "$Directory\SHA256SUMS.txt"
        Invoke-WebRequest -UseBasicParsing -Uri "$Base/SHA256SUMS.txt" -OutFile $sums
        Invoke-WebRequest -UseBasicParsing -Uri "$Base/$asset" -OutFile $program
        $pattern = '^([0-9a-fA-F]{64}) [ *]' + [regex]::Escape($asset) + '$'
        $entries = @(Get-Content -Path $sums | Where-Object { $_ -match $pattern })
        if ($entries.Count -ne 1) { throw "SHA256SUMS.txt has no single entry for $asset; nothing was installed." }
        $expected = $entries[0].Substring(0, 64)
        $actual = (Get-FileHash -Algorithm SHA256 -Path $program).Hash
        if ($actual -ne $expected) {
            throw "The checksum of $asset is wrong, so the download is damaged or was tampered with; nothing was installed. Expected $expected, got $actual."
        }
        return $program
    }

    # Invoke-Sql runs SQL as the administrator of PostgreSQL. SQL and password do
    # not show up in the list of processes.
    function Invoke-Sql([string]$Psql, [string]$Password, [string]$Sql) {
        $before = $env:PGPASSWORD
        $env:PGPASSWORD = $Password
        try {
            $Sql | & $Psql --no-psqlrc --quiet --no-password --set=ON_ERROR_STOP=1 --host=127.0.0.1 --port=5432 --username=postgres --dbname=postgres | Out-Host
            if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL refused the setup of the database.' }
        }
        finally {
            $env:PGPASSWORD = $before
        }
    }

    function Write-Credential($Credential) {
        Write-Host ''
        Write-Host '  Database (enter it in the web installer, and keep it in a safe place):'
        Write-Host '    Host      127.0.0.1'
        Write-Host '    Port      5432'
        Write-Host "    Database  $database"
        Write-Host "    User      $role"
        Write-Host "    Password  $($Credential.Role)"
        Write-Host "  Administrator of PostgreSQL: user postgres, password $($Credential.Superuser)"
    }

    # ---- options ----

    if ($Repo -notmatch '\A[A-Za-z0-9._-]+/[A-Za-z0-9._-]+\z') { throw '-Repo must look like owner/repo.' }
    if ($Version -notmatch '\A(latest|v[0-9][A-Za-z0-9._-]*)\z') { throw '-Version must be latest or a tag such as v2.0.0.' }
    if ($Port -lt 1024 -or $Port -gt 65535) { throw '-Port must be between 1024 and 65535.' }
    if (-not $InstallDir) {
        $InstallDir = 'C:\Program Files\elgo-lms'
        if ($env:ProgramFiles) { $InstallDir = "$env:ProgramFiles\elgo-lms" }
    }
    if (-not $DataDir) {
        $DataDir = 'C:\ProgramData\elgo-lms'
        if ($env:ProgramData) { $DataDir = "$env:ProgramData\elgo-lms" }
    }
    $InstallDir = $InstallDir.TrimEnd('\')
    $DataDir = $DataDir.TrimEnd('\')
    foreach ($directory in $InstallDir, $DataDir) {
        # Both end up in the command line of the service.
        if ($directory -notmatch '\A[A-Za-z]:\\[^"<>|?*%\r\n]+\z') { throw "$directory must be a full path such as D:\elgo-lms." }
    }

    # ---- system ----

    if (-not $DryRun) {
        if ($env:OS -ne 'Windows_NT') { throw 'This script is for Windows; on Linux and macOS use install.sh.' }
        if (-not [Environment]::Is64BitOperatingSystem) { throw 'elgo-lms needs a 64-bit Windows.' }
        if (-not (Test-Administrator)) { throw 'Start PowerShell as administrator and run this script again.' }
        # Windows PowerShell 5.1 may still offer only old versions of TLS.
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    }
    $program = "$InstallDir\elgo-lms.exe"
    $config = "$DataDir\elgo.yaml"
    $upgrade = (-not $DryRun) -and (Test-Path -LiteralPath $config)

    if (-not $upgrade -and -not $NonInteractive -and -not $DryRun) {
        if (-not $SkipDb) { $SkipDb = -not (Confirm-Choice 'Install PostgreSQL on this computer? Answer n to use your own') }
        if (-not $SkipRedis) {
            $SkipRedis = -not (Confirm-Choice 'Install Memurai Developer, a Redis for Windows for development and tests? Answer n to use your own')
        }
    }
    $installDb = -not $SkipDb -and -not $upgrade
    $installRedis = -not $SkipRedis -and -not $upgrade

    Write-Step 'Plan'
    if ($upgrade) {
        Write-Host "  Upgrade:     $config exists; configuration, database server and service are kept"
        Write-Host '  Migrations:  applied to the database before the program is replaced; make a backup first'
    }
    Write-Host "  Program:     $Repo $Version, to $program"
    Write-Host "  Data:        $DataDir"
    if (-not $upgrade) {
        if ($installDb) { Write-Host "  PostgreSQL:  installed here ($postgresPackage), with the database $database" } else { Write-Host '  PostgreSQL:  your own' }
        if ($installRedis) { Write-Host "  Redis:       installed here ($redisPackage)" } else { Write-Host '  Redis:       your own' }
        Write-Host "  Service:     $service, port $Port"
    }
    if (-not $NonInteractive -and -not $DryRun -and -not (Confirm-Choice 'Go on?')) { throw 'Nothing was changed.' }

    if (-not $DryRun) {
        if (($installDb -or $installRedis) -and -not (Get-Command winget -ErrorAction SilentlyContinue)) {
            throw ('winget is not available, so PostgreSQL and Redis cannot be installed automatically. Install PostgreSQL 16 or newer ' +
                '(https://www.postgresql.org/download/windows/) and a Redis 7 server, then run this script with -SkipDb -SkipRedis.')
        }
        if ($installDb -and ((Get-Service -Name 'postgresql*' -ErrorAction SilentlyContinue) -or (Test-Port 5432))) {
            throw "A PostgreSQL server exists already. Create the user $role and the database $database in it, then run this script with -SkipDb."
        }
        if ($installRedis -and (Test-Port 6379)) { throw 'A server already uses port 6379. If it is your Redis, run this script with -SkipRedis.' }
        if (-not $upgrade -and -not (Get-Service -Name $service -ErrorAction SilentlyContinue) -and (Test-Port $Port)) {
            throw "Another program uses port $Port; choose another one with -Port."
        }
    }

    # ---- program ----

    $base = "https://github.com/$Repo/releases"
    if ($env:ELGO_RELEASE_BASE_URL) { $base = $env:ELGO_RELEASE_BASE_URL }
    if ($Version -eq 'latest') { $base = "$base/latest/download" } else { $base = "$base/download/$Version" }

    $credential = $null
    $finished = $false
    # Not in the profile of the user, whose name may hold a space.
    $work = "$env:SystemRoot\Temp\elgo-lms-$([guid]::NewGuid().ToString('N'))"
    try {
        # The program first: a bad download must not leave a half-installed system.
        Write-Step "Downloading $asset"
        if ($DryRun) {
            Write-Host "  would download $asset and SHA256SUMS.txt from $base"
            Write-Host '  would stop unless the SHA-256 checksum matches'
        }
        else {
            New-PrivateDirectory $work
            $download = Get-VerifiedProgram $base $work
            Write-Host '  the SHA-256 checksum matches'
            Invoke-Program $download @('--version')
        }

        # ---- PostgreSQL and Redis ----

        if ($installDb) {
            Write-Step 'Installing PostgreSQL'
            Invoke-Change "install $postgresPackage with winget" {
                $superuser = New-Password
                # The password goes through a file: arguments show up in the list of processes.
                Set-Content -Path "$work\postgresql.txt" -Encoding Ascii -Value @("superpassword=$superuser", 'serverport=5432')
                Invoke-Program 'winget' @('install', '--id', $postgresPackage, '--exact', '--source', 'winget',
                    '--accept-package-agreements', '--accept-source-agreements', '--override',
                    "--mode unattended --unattendedmodeui none --optionfile $work\postgresql.txt")
                Remove-Item -LiteralPath "$work\postgresql.txt"
                Wait-Port 5432 'PostgreSQL'
                $psql = Get-ChildItem -Path "$env:ProgramFiles\PostgreSQL\*\bin\psql.exe" | Select-Object -First 1
                if (-not $psql) { throw 'psql.exe was not found after the installation of PostgreSQL.' }
                $password = New-Password
                Set-Variable -Name credential -Scope 2 -Value @{ Superuser = $superuser; Role = $password }
                Invoke-Sql $psql.FullName $superuser ("CREATE ROLE $role LOGIN PASSWORD '$password';`n" +
                    "CREATE DATABASE $database OWNER $role ENCODING 'UTF8' TEMPLATE template0;")
            }
        }
        if ($installRedis) {
            Write-Step 'Installing Redis'
            Invoke-Change "install $redisPackage with winget" {
                Invoke-Program 'winget' @('install', '--id', $redisPackage, '--exact', '--source', 'winget', '--silent',
                    '--accept-package-agreements', '--accept-source-agreements')
                Wait-Port 6379 'Memurai'
            }
        }

        # ---- installation ----

        Write-Step "Installing $program"
        Invoke-Change "create $InstallDir and $DataDir" {
            New-Item -ItemType Directory -Force -Path $InstallDir, $DataDir | Out-Null
        }
        if ($upgrade) {
            # A failure leaves the installed program and the running service alone.
            Write-Host '  apply the migrations'
            $before = $env:ELGO_CONFIG_PATH
            $env:ELGO_CONFIG_PATH = $config
            Push-Location -LiteralPath $DataDir
            try { Invoke-Program $download @('migrate', 'up') }
            finally {
                Pop-Location
                $env:ELGO_CONFIG_PATH = $before
            }
        }
        $existing = $null
        if (-not $DryRun) { $existing = Get-Service -Name $service -ErrorAction SilentlyContinue }
        if ($existing) {
            Invoke-Change "stop the service $service" { Stop-Service -Name $service }
        }
        Invoke-Change "copy the program to $program" {
            # Windows keeps the file locked until the stopped program has gone.
            for ($try = 1; ; $try++) {
                try {
                    Copy-Item -LiteralPath $download -Destination $program -Force
                    break
                }
                catch {
                    if ($try -ge 10) { throw }
                    Start-Sleep -Seconds 1
                }
            }
        }

        # ---- service ----

        if ($upgrade -and $existing) {
            $settings = (Get-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Services\$service").Environment
            foreach ($setting in $settings) { if ($setting -match '^APP_PORT=([0-9]+)$') { $Port = [int]$Matches[1] } }
        }
        else {
            Write-Step "Setting up the service $service"
            $command = "`"$program`" --data-dir `"$DataDir`""
            Invoke-Change "register $command" {
                if ($existing) {
                    Set-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Services\$service" -Name ImagePath -Value $command
                }
                else {
                    New-Service -Name $service -BinaryPathName $command -DisplayName 'elgo-lms' -StartupType Automatic `
                        -Description 'elgo-lms learning management system' | Out-Null
                }
            }
            Invoke-Change "run it as $account, which has no other rights on this computer" {
                Invoke-Program 'sc.exe' @('config', $service, 'obj=', $account)
            }
            Invoke-Change 'start it again after a failure' {
                Invoke-Program 'sc.exe' @('failure', $service, 'reset=', '86400', 'actions=', 'restart/5000/restart/5000/restart/30000')
                Invoke-Program 'sc.exe' @('failureflag', $service, '1')
            }
            Invoke-Change "set APP_ENV, APP_PORT=$Port and ELGO_CONFIG_PATH" {
                New-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Services\$service" -Name Environment -PropertyType MultiString -Force `
                    -Value @('APP_ENV=production', "APP_PORT=$Port", "ELGO_CONFIG_PATH=$config") | Out-Null
            }
            Invoke-Change "open $DataDir to the service and to administrators only" {
                Invoke-Program 'icacls.exe' @($DataDir, '/inheritance:r', '/grant', '*S-1-5-18:(OI)(CI)F',
                    '/grant', '*S-1-5-32-544:(OI)(CI)F', '/grant', "${account}:(OI)(CI)M", '/q')
            }
            Write-Step 'Setting up Windows Firewall'
            Invoke-Change "allow TCP port $Port on domain and private networks" {
                Get-NetFirewallRule -Name $service -ErrorAction SilentlyContinue | Remove-NetFirewallRule
                New-NetFirewallRule -Name $service -DisplayName 'elgo-lms' -Direction Inbound -Action Allow `
                    -Protocol TCP -LocalPort $Port -Program $program -Profile Domain, Private | Out-Null
            }
        }
        Write-Step 'Starting the service'
        Invoke-Change "start $service and wait for port $Port" {
            Start-Service -Name $service
            $healthy = $false
            for ($try = 0; $try -lt 60 -and -not $healthy; $try++) {
                try {
                    $healthy = (Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 -Uri "http://127.0.0.1:$Port/healthz").StatusCode -eq 200
                }
                catch {
                    Start-Sleep -Seconds 1
                }
            }
            if (-not $healthy) { throw "The server does not answer on port $Port; see $DataDir\logs\elgo-lms.log." }
        }
        $finished = $true
    }
    finally {
        if ((-not $DryRun) -and (Test-Path -LiteralPath $work)) { Remove-Item -LiteralPath $work -Recurse -Force }
        if ($credential -and -not $finished) {
            # Nobody else knows the passwords.
            Write-Host ''
            Write-Host 'The installation stopped, but PostgreSQL is installed. Run the script again with -SkipDb.'
            Write-Credential $credential
        }
    }

    # ---- end ----

    if ($DryRun) {
        Write-Step 'Dry run: nothing was changed'
        return
    }
    if ($upgrade) {
        Write-Step 'elgo-lms was upgraded'
        return
    }
    Write-Step 'elgo-lms is installed'
    if ($credential) { Write-Credential $credential }
    if ($installRedis) {
        Write-Host ''
        Write-Host '  Redis: 127.0.0.1:6379, without a password'
        Write-Warning 'Memurai Developer is not licensed for production. Use a licensed Memurai or a Redis server on another machine there.'
    }
    Write-Host ''
    Write-Host '  1. Read the setup token, as administrator:'
    Write-Host "       Get-Content '$DataDir\logs\elgo-lms.log' -Tail 30"
    Write-Host "  2. Open the web installer: http://localhost:$Port/install"
    Write-Host ''
    Write-Host '  From other computers, browsers only keep users signed in over HTTPS. Set up a'
    Write-Host '  reverse proxy such as Caddy for that; see docs/DEPLOYMENT.md.'
}

if ($Help) {
    Write-Host @'
Install or upgrade elgo-lms on Windows. Run it as administrator.

Usage: install.ps1 [options]

  -Version <tag>       release to install, such as v2.0.0 (default: latest)
  -Repo <owner/repo>   GitHub repository of the releases
  -InstallDir <dir>    where the program goes (default: C:\Program Files\elgo-lms)
  -DataDir <dir>       configuration, uploads and logs (default: C:\ProgramData\elgo-lms)
  -Port <port>         port of the server (default: 8080)
  -SkipDb              use your own PostgreSQL 16 or newer
  -SkipRedis           use your own Redis 7 or newer
  -DryRun              print what would be done; no download, no change
  -NonInteractive      do not ask; accept the defaults
  -Help                show this help

Without -SkipDb and -SkipRedis, PostgreSQL and Memurai Developer, a Redis for
Windows, are installed with winget. A database with a random password is created
and shown at the end. An existing installation keeps its configuration, database
and service.

ELGO_RELEASE_BASE_URL names a mirror of https://github.com/<owner/repo>/releases.
'@
}
else {
    Install-ElgoLms -Version $Version -Repo $Repo -InstallDir $InstallDir -DataDir $DataDir -Port $Port `
        -SkipDb $SkipDb -SkipRedis $SkipRedis -DryRun $DryRun -NonInteractive $NonInteractive
}
