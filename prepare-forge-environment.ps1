param(
    [Parameter(Mandatory)] [string]$JavaHome,
    [Parameter(Mandatory)] [string]$GradleHome,
    [string]$SourceGradleUserHome = (Join-Path ([Environment]::GetFolderPath('UserProfile')) '.gradle')
)

$ErrorActionPreference = 'Stop'
$destination = Join-Path $env:LOCALAPPDATA 'Programs\SenluoExtensionEditor\forge-1.20.1'
$targetCache = Join-Path $destination 'gradle-user-home\caches'
$sourceCache = Join-Path $SourceGradleUserHome 'caches'

function Copy-Directory([string]$source, [string]$target) {
    if (-not (Test-Path -LiteralPath $source -PathType Container)) {
        throw "Missing environment directory: $source"
    }
    robocopy.exe $source $target /E /XJ /R:1 /W:1 /NFL /NDL /NJH /NJS /NP /XF '*.lock' 'gc.properties'
    if ($LASTEXITCODE -ge 8) { throw "Unable to copy environment directory: $source" }
}

if (-not (Test-Path -LiteralPath (Join-Path $JavaHome 'bin\javac.exe'))) { throw 'A Java 17 JDK is required.' }
if (-not (Test-Path -LiteralPath (Join-Path $GradleHome 'lib\gradle-launcher-8.12.1.jar'))) { throw 'Gradle 8.12.1 is required.' }

$jdkRelease = Get-Content -Raw -LiteralPath (Join-Path $JavaHome 'release')
if ($jdkRelease -notmatch '(?m)^JAVA_VERSION="17(?:[."-])') { throw 'The JDK must be Java 17.' }

Copy-Directory $JavaHome (Join-Path $destination 'jdk-17')
Copy-Directory $GradleHome (Join-Path $destination 'gradle-8.12.1')

$cachePaths = @(
    'modules-2',
    'forge_gradle\maven_downloader',
    'forge_gradle\mcp_repo',
    'forge_gradle\minecraft_repo',
    'forge_gradle\minecraft_user_repo\net\minecraftforge\forge\1.20.1-47.4.29',
    'forge_gradle\minecraft_user_repo\net\minecraftforge\forge\1.20.1-47.4.29_mapped_official_1.20.1'
)
foreach ($path in $cachePaths) {
    Copy-Directory (Join-Path $sourceCache $path) (Join-Path $targetCache $path)
}

$mergeToolSource = Join-Path $sourceCache 'modules-2\files-2.1\net.minecraftforge\mergetool\1.1.5'
$mergeToolTarget = Join-Path $destination 'gradle-user-home\senluo-dependencies\net\minecraftforge\mergetool\1.1.5'
New-Item -ItemType Directory -Force -Path $mergeToolTarget | Out-Null
foreach ($name in @('mergetool-1.1.5.pom', 'mergetool-1.1.5.module', 'mergetool-1.1.5.jar', 'mergetool-1.1.5-api.jar')) {
    $artifact = Get-ChildItem -LiteralPath $mergeToolSource -File -Recurse -Filter $name | Select-Object -First 1
    if (-not $artifact) { throw "Missing Forge tool dependency: $name" }
    Copy-Item -LiteralPath $artifact.FullName -Destination (Join-Path $mergeToolTarget $name) -Force
}

Get-Item -LiteralPath $destination
