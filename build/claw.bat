@echo off
chcp 65001 >nul
title claw

REM Get the directory where this .bat file lives
cd /d "%~dp0"

REM Ensure workspace exists
if not exist "workspace" mkdir "workspace"

REM Run claw
claw-windows-amd64.exe

REM Keep the window open if claw exits with an error
if %ERRORLEVEL% NEQ 0 (
    echo.
    echo claw exited with error code %ERRORLEVEL%
    pause
)
