<#
.SYNOPSIS
Installs PostgreSQL 16 or Memurai Developer with winget, for the setup wizard.

.DESCRIPTION
Part of the setup of deploy/windows/elgo-lms.iss, which runs it as administrator.
PostgreSQL gets random passwords, a role "elgo" and an empty database "elgo_lms".
They are written to a file that only administrators can open, never to the log.
Works with Windows PowerShell 5.1.

.PARAMETER Component
postgresql or memurai.

.PARAMETER CredentialFile
Where the passwords of PostgreSQL go.

.PARAMETER LogFile
Where the output goes, besides the window.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][ValidateSet('postgresql', 'memurai')][string]$Component,
    [Parameter(Mandatory = $true)][string]$CredentialFile,
    [Parameter(Mandatory = $true)][string]$LogFile
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$database = 'elgo_lms'
$role = 'elgo'

# Invoke-Program runs a program and stops if it fails.
function Invoke-Program([string]$File, [string[]]$Arguments) {
    & $File @Arguments | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "$File failed with exit code $LASTEXITCODE." }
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

function New-Password {
    $bytes = New-Object byte[] 24
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    return -join ($bytes | ForEach-Object { $_.ToString('x2') })
}

# Set-PrivateContent writes a file that only the system and administrators can
# open. The rights are set before the content.
function Set-PrivateContent([string]$Path, [string[]]$Lines) {
    Set-Content -LiteralPath $Path -Value '' -Encoding Ascii
    Invoke-Program 'icacls.exe' @($Path, '/inheritance:r', '/grant', '*S-1-5-18:F', '/grant', '*S-1-5-32-544:F', '/q')
    Set-Content -LiteralPath $Path -Value $Lines -Encoding Ascii
}

# Invoke-Sql runs SQL as the administrator of PostgreSQL. SQL and password do not
# show up in the list of processes.
function Invoke-Sql([string]$Psql, [string]$Password, [string]$Sql) {
    $env:PGPASSWORD = $Password
    try {
        $Sql | & $Psql --no-psqlrc --quiet --no-password --set=ON_ERROR_STOP=1 --host=127.0.0.1 --port=5432 --username=postgres --dbname=postgres | Out-Host
        if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL refused the setup of the database.' }
    }
    finally {
        $env:PGPASSWORD = $null
    }
}

function Install-PostgreSql {
    if ((Get-Service -Name 'postgresql*' -ErrorAction SilentlyContinue) -or (Test-Port 5432)) {
        throw "A PostgreSQL server exists already. Create the user $role and the database $database in it instead."
    }
    $superuser = New-Password
    $password = New-Password
    # Written first: once PostgreSQL is installed, nobody else knows the passwords.
    Set-PrivateContent $CredentialFile @(
        'Database for the web installer:',
        '  Host      127.0.0.1',
        '  Port      5432',
        "  Database  $database",
        "  User      $role",
        "  Password  $password",
        "Administrator of PostgreSQL: user postgres, password $superuser"
    )
    # The password goes through a file: arguments show up in the list of processes.
    # Not in the profile of the user, whose name may hold a space.
    $options = "$env:SystemRoot\Temp\elgo-lms-$([guid]::NewGuid().ToString('N')).txt"
    try {
        Set-PrivateContent $options @("superpassword=$superuser", 'serverport=5432')
        Invoke-Program 'winget' @('install', '--id', 'PostgreSQL.PostgreSQL.16', '--exact', '--source', 'winget',
            '--accept-package-agreements', '--accept-source-agreements', '--override',
            "--mode unattended --unattendedmodeui none --optionfile $options")
    }
    finally {
        if (Test-Path -LiteralPath $options) { Remove-Item -LiteralPath $options -Force }
    }
    Wait-Port 5432 'PostgreSQL'
    $psql = "$env:ProgramFiles\PostgreSQL\16\bin\psql.exe"
    if (-not (Test-Path -LiteralPath $psql)) { throw "$psql was not found after the installation of PostgreSQL." }
    Invoke-Sql $psql $superuser ("CREATE ROLE $role LOGIN PASSWORD '$password';`n" +
        "CREATE DATABASE $database OWNER $role ENCODING 'UTF8' TEMPLATE template0;")
}

function Install-Memurai {
    if (Test-Port 6379) { throw 'A server already uses port 6379. If it is your Redis, use it instead.' }
    Invoke-Program 'winget' @('install', '--id', 'Memurai.MemuraiDeveloper', '--exact', '--source', 'winget', '--silent',
        '--accept-package-agreements', '--accept-source-agreements')
    Wait-Port 6379 'Memurai'
}

$status = 0
Start-Transcript -LiteralPath $LogFile -Force | Out-Null
try {
    if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
        throw 'winget is not available on this computer, for example on Windows Server 2019.'
    }
    if ($Component -eq 'postgresql') { Install-PostgreSql } else { Install-Memurai }
    Write-Host 'Done.'
}
catch {
    Write-Host "error: $($_.Exception.Message)"
    $status = 1
}
finally {
    Stop-Transcript | Out-Null
}
exit $status
