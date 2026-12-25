param(
    [string]$Dotnet = 'dotnet',
    [string]$OutputDirectory = '',
    [switch]$SkipChecks
)
$ErrorActionPreference = 'Stop'
$projectDir = $PSScriptRoot
$repoDir = (Resolve-Path (Join-Path $projectDir '../..')).Path
$outputDir = if ($OutputDirectory.Length -gt 0) {
    $targetPath = if ([IO.Path]::IsPathRooted($OutputDirectory)) { $OutputDirectory } else { Join-Path $repoDir $OutputDirectory }
    [IO.Path]::GetFullPath($targetPath)
} else { Join-Path $repoDir 'dist/PaleticaStudio' }
$env:DOTNET_CLI_TELEMETRY_OPTOUT = '1'
& $Dotnet publish (Join-Path $projectDir 'PaleticaStudio.csproj') -c Release -r win-x64 --self-contained true -p:PublishSingleFile=true -p:IncludeNativeLibrariesForSelfExtract=true -p:EnableCompressionInSingleFile=true -o $outputDir --nologo
if ($LASTEXITCODE -ne 0) { throw 'Не удалось собрать Paletica Studio.' }
if (-not $SkipChecks) {
    $checksDir = Join-Path $repoDir ('bin/studio-checks-' + [Guid]::NewGuid().ToString('N'))
    $process = Start-Process -FilePath (Join-Path $outputDir 'PaleticaStudio.exe') -ArgumentList @('--self-test', ('"' + $checksDir + '"')) -Wait -PassThru -WindowStyle Hidden
    if ($process.ExitCode -ne 0) { throw "Не прошла самопроверка. Подробности: $checksDir/failure.txt" }
    Write-Host "Проверки: $checksDir/checks.json"
}
Copy-Item -LiteralPath (Join-Path $projectDir 'README.md') -Destination (Join-Path $outputDir 'README.md') -Force
$zipName = if ($OutputDirectory.Length -gt 0) { (Split-Path $outputDir -Leaf) + '-Windows-x64.zip' } else { 'PaleticaStudio-Windows-x64.zip' }
$zipPath = Join-Path $repoDir ('dist/' + $zipName)
Compress-Archive -Path (Join-Path $outputDir '*') -DestinationPath $zipPath -Force
Write-Host "Программа: $outputDir/PaleticaStudio.exe"
Write-Host "Архив: $zipPath"
