@echo off
echo Building view-opportunities utility...
go build -o view-opportunities.exe ./cmd/view-opportunities
if %errorlevel% neq 0 (
    echo Build failed!
    pause
    exit /b %errorlevel%
)

echo Starting Opportunity Viewer...
view-opportunities.exe
pause

