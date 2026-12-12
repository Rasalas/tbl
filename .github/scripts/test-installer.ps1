$ErrorActionPreference = 'Stop'
$folder = Join-Path $env:RUNNER_TEMP "tbl-install-$([guid]::NewGuid())"
New-Item -ItemType Directory -Path $folder | Out-Null
$marker = Join-Path $folder 'keep-me.txt'
Set-Content -Path $marker -Value 'preserve'
$binary = Join-Path $folder 'tbl.exe'
$uninstaller = Join-Path $folder 'uninstall.exe'

$version = (Get-Content -Raw wails.json | ConvertFrom-Json).info.productVersion
foreach ($file in 'build/bin/tbl.exe', 'build/bin/tbl-amd64-installer.exe') {
    $info = (Get-Item $file).VersionInfo
    if ($info.ProductVersion -ne $version -or $info.FileVersion -ne $version) {
        throw "Expected file and product version $version for $file"
    }
}

# NSIS requires the unquoted /D argument last, even if the directory has spaces.
$install = Start-Process -FilePath 'build/bin/tbl-amd64-installer.exe' -ArgumentList "/S /D=$folder" -Wait -PassThru
if ($install.ExitCode -ne 0 -or !(Test-Path $uninstaller)) { throw 'Installation failed' }
if ((Get-FileHash $binary).Hash -ne (Get-FileHash 'build/bin/tbl.exe').Hash) { throw 'Unexpected installed binary' }
$uninstall = Start-Process -FilePath $uninstaller -ArgumentList '/S' -Wait -PassThru
if ($uninstall.ExitCode -ne 0 -or (Test-Path $binary)) { throw 'Uninstall failed' }
if ((Get-Content $marker) -ne 'preserve') { throw 'Uninstaller modified an unrelated file' }
