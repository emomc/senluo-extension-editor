@echo off
setlocal
pushd "%~dp0" || exit /b 1
call build-mod.cmd test
set "RUN_RESULT=%ERRORLEVEL%"
popd
exit /b %RUN_RESULT%
