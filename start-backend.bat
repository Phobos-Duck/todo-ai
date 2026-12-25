@echo off
cd /d "%~dp0"
set "DB_PATH=%CD%\data\tasks.db"
set "TRANSLATOR_SCRIPT=%CD%\translator.py"
set "OLLAMA_URL=http://localhost:11434"
set "OLLAMA_MODEL=qwen2.5:3b-instruct"
if exist ".venv\Scripts\python.exe" (
  set "PYTHON_BIN=%CD%\.venv\Scripts\python.exe"
) else (
  set "PYTHON_BIN=python"
)
go -C go-server run .
pause
