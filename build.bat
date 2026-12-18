@echo off
setlocal EnableExtensions
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
  echo error: Go is required to build the exe but was not found in PATH.
  goto :fail
)

if not defined EXODUS_TG_TOKEN set /p "EXODUS_TG_TOKEN=Telegram bot token: "
if not defined EXODUS_TG_CHAT set /p "EXODUS_TG_CHAT=Telegram chat id: "
if not defined EXODUS_TG_TOKEN (
  echo error: Telegram bot token is required.
  goto :fail
)
if not defined EXODUS_TG_CHAT (
  echo error: Telegram chat id is required.
  goto :fail
)

if not defined EXODUS_DEBUG set /p "EXODUS_DEBUG=Enable debug mode (show console and print logs)? [y/N]: "
if not defined EXODUS_STARTUP set /p "EXODUS_STARTUP=Enable startup autostart (CacheEdit, AppData\cached\edit.exe)? [y/N]: "
if not defined EXODUS_REMOTE_URL set /p "EXODUS_REMOTE_URL=Optional ASAR URL override (leave blank to use GitHub): "

set "DEBUG_VALUE=false"
if /i "%EXODUS_DEBUG%"=="y" set "DEBUG_VALUE=true"
if /i "%EXODUS_DEBUG%"=="yes" set "DEBUG_VALUE=true"
if "%EXODUS_DEBUG%"=="1" set "DEBUG_VALUE=true"

set "STARTUP_VALUE=false"
if /i "%EXODUS_STARTUP%"=="y" set "STARTUP_VALUE=true"
if /i "%EXODUS_STARTUP%"=="yes" set "STARTUP_VALUE=true"
if "%EXODUS_STARTUP%"=="1" set "STARTUP_VALUE=true"

set "TAGS="
if /i "%DEBUG_VALUE%"=="true" set "TAGS=exodusdebug"
if /i "%STARTUP_VALUE%"=="true" if defined TAGS set "TAGS=%TAGS%,exodusstartup"
if /i "%STARTUP_VALUE%"=="true" if not defined TAGS set "TAGS=exodusstartup"
set "TAG_FLAGS="
if defined TAGS set "TAG_FLAGS=-tags %TAGS%"

set "LDFLAGS=-s -w -buildid="
if defined EXODUS_REMOTE_URL set "LDFLAGS=%LDFLAGS% -X main.remoteAsarURL=%EXODUS_REMOTE_URL%"
if /i "%DEBUG_VALUE%"=="false" set "LDFLAGS=-H=windowsgui %LDFLAGS%"
set "CGO_ENABLED=0"

echo.
echo Build settings:
echo   Debug mode: %DEBUG_VALUE%
echo   Startup autostart: %STARTUP_VALUE%
if defined EXODUS_REMOTE_URL echo   ASAR URL override: %EXODUS_REMOTE_URL%
if not defined EXODUS_REMOTE_URL echo   ASAR source: GitHub database ^(default^)

pushd client
go run ./cmd/provision-cache
set "CACHE_RC=%ERRORLEVEL%"
if not "%CACHE_RC%"=="0" (
  popd
  echo error: failed to write Telegram credentials cache.
  goto :fail
)
go build -trimpath -buildvcs=false -gcflags="all=-l" %TAG_FLAGS% -ldflags "%LDFLAGS%" -o "%~dp0built.exe" ./cmd/edit
set "BUILD_RC=%ERRORLEVEL%"
popd
if not "%BUILD_RC%"=="0" (
  echo error: go build failed with exit code %BUILD_RC%.
  goto :fail
)

echo.
echo Build complete: %CD%\built.exe
echo   Telegram cache: %APPDATA%\MetaD\main.cache ^(credentials are not embedded in built.exe^)
if /i "%STARTUP_VALUE%"=="true" echo   Startup autostart: %APPDATA%\cached\edit.exe ^(Run value CacheEdit^)
if defined EXODUS_REMOTE_URL echo   ASAR URL override: %EXODUS_REMOTE_URL%
if not defined EXODUS_REMOTE_URL echo   ASAR source: GitHub database ^(default^)
echo.
echo Usage:
echo   built.exe            install patched asar from GitHub asar database
echo   built.exe --restore  restore original asar from GitHub raw database
if not defined EXODUS_NO_PAUSE pause
exit /b 0

:fail
echo.
if not defined EXODUS_NO_PAUSE pause
exit /b 1
