$ErrorActionPreference = 'Stop'

Push-Location -LiteralPath $PSScriptRoot
try {
    $npmCache = Join-Path ([System.IO.Path]::GetTempPath()) 'senluo-npm-cache'
    npm.cmd --prefix frontend ci --cache $npmCache --no-audit --no-fund
    if ($LASTEXITCODE -ne 0) { throw 'Frontend dependency installation failed.' }

    npm.cmd --prefix frontend run build
    if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed.' }

    $appDirectory = Join-Path $env:LOCALAPPDATA 'Programs\SenluoExtensionEditor'
    $executable = Join-Path $appDirectory 'SenluoEditor.exe'
    New-Item -ItemType Directory -Path $appDirectory -Force | Out-Null
    go build -trimpath -tags production -ldflags '-H=windowsgui' -o $executable .
    if ($LASTEXITCODE -ne 0) { throw 'Windows application build failed.' }

    $startMenu = [Environment]::GetFolderPath([Environment+SpecialFolder]::Programs)
    $shortcutPath = Join-Path $startMenu '森罗物语扩展编辑器.lnk'
    $shellLink = New-Object -ComObject WScript.Shell
    $shortcut = $shellLink.CreateShortcut($shortcutPath)
    if ((Test-Path -LiteralPath $shortcutPath) -and $shortcut.TargetPath -ne $executable) {
        throw 'The Start menu already has a shortcut with this name and a different target.'
    }
    $shortcut.TargetPath = $executable
    $shortcut.WorkingDirectory = $appDirectory
    $shortcut.Description = '森罗物语扩展编辑器'
    $shortcut.Save()

    Get-Item -LiteralPath $executable
    Get-Item -LiteralPath $shortcutPath
} finally {
    Pop-Location
}
