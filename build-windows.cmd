@echo off
setlocal
cd /d "%~dp0"
python tools\build_desktop.py %*
exit /b %ERRORLEVEL%
