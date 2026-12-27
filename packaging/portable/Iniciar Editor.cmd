@echo off
setlocal
if "%TB2_GAME_DATA%"=="" if exist "%~dp0game\data\players.bcd" set "TB2_GAME_DATA=%~dp0game\data"
start "" "%~dp0thebigs2editor.exe"
