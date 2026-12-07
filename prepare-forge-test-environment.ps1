param(
    [Parameter(Mandatory)] [string]$JeiJar,
    [Parameter(Mandatory)] [string]$CookeryJar,
    [string]$TavernJar,
    [string]$SourceGradleUserHome = (Join-Path ([Environment]::GetFolderPath('UserProfile')) '.gradle'),
    [string]$AssetIndexPath
)

$ErrorActionPreference = 'Stop'
$environment = Join-Path $env:LOCALAPPDATA 'Programs\SenluoExtensionEditor\forge-1.20.1'
$gradleUserHome = Join-Path $environment 'gradle-user-home'
$maven = Join-Path $gradleUserHome 'senluo-test-mods\senluo\test'
$sourceForge = Join-Path $SourceGradleUserHome 'caches\forge_gradle'
$targetAssets = Join-Path $gradleUserHome 'caches\forge_gradle\assets'

Add-Type -AssemblyName System.IO.Compression.FileSystem

function Copy-TestMod([string]$jar, [string]$modId, [string]$artifact, [string]$version, [string]$manifestVersion) {
    $source = (Get-Item -LiteralPath $jar).FullName
    $archive = [System.IO.Compression.ZipFile]::OpenRead($source)
    try {
        $entry = $archive.GetEntry('META-INF/mods.toml')
        if (-not $entry) { throw "Missing Forge manifest in $source" }
        $reader = [System.IO.StreamReader]::new($entry.Open())
        try { $manifest = $reader.ReadToEnd() } finally { $reader.Dispose() }
        $idPattern = '(?m)^\s*modId\s*=\s*"' + [regex]::Escape($modId) + '"'
        $versionPattern = '(?m)^\s*version\s*=\s*"' + [regex]::Escape($manifestVersion) + '"'
        if ($manifest -notmatch $idPattern -or $manifest -notmatch $versionPattern) {
            throw "The JAR does not match the requested Forge mod and version: $source"
        }
    } finally { $archive.Dispose() }

    $directory = Join-Path $maven "$artifact\$version"
    New-Item -ItemType Directory -Force -Path $directory | Out-Null
    Copy-Item -LiteralPath $source -Destination (Join-Path $directory "$artifact-$version.jar") -Force
    $pom = "<project><modelVersion>4.0.0</modelVersion><groupId>senluo.test</groupId><artifactId>$artifact</artifactId><version>$version</version></project>"
    Set-Content -LiteralPath (Join-Path $directory "$artifact-$version.pom") -Encoding utf8 -Value $pom
}

Copy-TestMod $JeiJar 'jei' 'jei' '15.20.0.133' '15.20.0.133'
Copy-TestMod $CookeryJar 'kaleidoscope_cookery' 'kaleidoscope-cookery' '1.4.1' '1.4.1-forge+mc1.20.1'
if ($TavernJar) {
    Copy-TestMod $TavernJar 'kaleidoscope_tavern' 'kaleidoscope-tavern' '1.2.0' '1.2.0-forge+mc1.20.1'
}

$srgSource = Join-Path $SourceGradleUserHome 'caches\modules-2\files-2.1\net.minecraftforge\srgutils\0.4.11'
$srgTarget = Join-Path $gradleUserHome 'senluo-dependencies\net\minecraftforge\srgutils\0.4.11'
New-Item -ItemType Directory -Force -Path $srgTarget | Out-Null
foreach ($name in @('srgutils-0.4.11.pom', 'srgutils-0.4.11.jar')) {
    $artifact = Get-ChildItem -LiteralPath $srgSource -File -Recurse -Filter $name | Select-Object -First 1
    if (-not $artifact) { throw "Missing Forge test dependency: $name" }
    Copy-Item -LiteralPath $artifact.FullName -Destination (Join-Path $srgTarget $name) -Force
}

$versionFile = Join-Path $sourceForge 'minecraft_repo\versions\1.20.1\version.json'
$version = Get-Content -Raw -LiteralPath $versionFile | ConvertFrom-Json
$sourceAssets = Join-Path $sourceForge 'assets'
$indexName = $version.assetIndex.id + '.json'
if (-not $AssetIndexPath) {
    $AssetIndexPath = Join-Path $sourceAssets "indexes\$indexName"
}
if ((Get-FileHash -LiteralPath $AssetIndexPath -Algorithm SHA1).Hash -ne $version.assetIndex.sha1) {
    throw 'The asset index does not match the Minecraft 1.20.1 version manifest. Pass the matching index with -AssetIndexPath.'
}
$index = Get-Content -Raw -LiteralPath $AssetIndexPath | ConvertFrom-Json
$seen = [System.Collections.Generic.HashSet[string]]::new()
foreach ($item in $index.objects.PSObject.Properties) {
    $hash = [string]$item.Value.hash
    if ($hash -cnotmatch '^[0-9a-f]{40}$') { throw 'The Minecraft asset index contains an invalid hash.' }
    if (-not $seen.Add($hash)) { continue }
    $part = 'objects\' + $hash.Substring(0, 2)
    $target = Join-Path (Join-Path $targetAssets $part) $hash
    if ([System.IO.File]::Exists($target) -and [System.IO.FileInfo]::new($target).Length -eq $item.Value.size) { continue }
    $source = Join-Path (Join-Path $sourceAssets $part) $hash
    if (-not [System.IO.File]::Exists($source) -or [System.IO.FileInfo]::new($source).Length -ne $item.Value.size) {
        throw "Missing or incomplete cached Minecraft asset: $hash"
    }
    [System.IO.Directory]::CreateDirectory([System.IO.Path]::GetDirectoryName($target)) | Out-Null
    [System.IO.File]::Copy($source, $target, $true)
}
$indexTarget = Join-Path $targetAssets 'indexes'
New-Item -ItemType Directory -Force -Path $indexTarget | Out-Null
Copy-Item -LiteralPath $AssetIndexPath -Destination (Join-Path $indexTarget $indexName) -Force
Copy-Item -LiteralPath $versionFile -Destination (Join-Path $environment 'minecraft-1.20.1.json') -Force
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'forge-test-client.gradle') -Destination (Join-Path $environment 'forge-test-client.gradle') -Force

Write-Output "Prepared JEI, Kaleidoscope Cookery, and $($seen.Count) Minecraft 1.20.1 client assets."
