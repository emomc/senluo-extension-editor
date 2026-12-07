@echo off
setlocal
set "FORGE_ENV=%LOCALAPPDATA%\Programs\SenluoExtensionEditor\forge-1.20.1"
set "JAVA_HOME=%FORGE_ENV%\jdk-17"
set "GRADLE_USER_HOME=%FORGE_ENV%\gradle-user-home"
set "GRADLE_LAUNCHER=%FORGE_ENV%\gradle-8.12.1\bin\gradle.bat"

if not exist "%JAVA_HOME%\bin\javac.exe" (
    echo Senluo Editor's Java 17 environment is missing.
    exit /b 1
)
if not exist "%GRADLE_LAUNCHER%" (
    echo Senluo Editor's Gradle 8.12.1 environment is missing.
    exit /b 1
)

pushd "%~dp0" || exit /b 1
rem The prepared offline environment does not need ForgeGradle's Maven connectivity probe.
if /I "%~1"=="test" (
    call "%GRADLE_LAUNCHER%" --offline --no-daemon "-Dnet.minecraftforge.gradle.check.certs=false" --init-script "%FORGE_ENV%\forge-test-client.gradle" runClient
) else (
    call "%GRADLE_LAUNCHER%" --offline --no-daemon "-Dnet.minecraftforge.gradle.check.certs=false" build
)
set "BUILD_RESULT=%ERRORLEVEL%"
popd
exit /b %BUILD_RESULT%
