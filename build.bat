@echo off
rem Builds dist\HK-DM40-View.exe (GUI), dist\hkdm40.exe (CLI / MCP) and dist\hk-dm40-mcp.exe (standalone MCP).
setlocal
set "ROOT=%~dp0"
if exist "%ROOT%..\.tools\go\bin\go.exe" (
  set "PATH=%ROOT%..\.tools\go\bin;%ROOT%..\.tools\gopath\bin;%PATH%"
  set "GOPATH=%ROOT%..\.tools\gopath"
  set "GOCACHE=%ROOT%..\.tools\gocache"
)
cd /d "%ROOT%"
where go-winres >nul 2>nul && go-winres make --in winres\winres.json --arch amd64 --out rsrc
go vet ./... || exit /b 1
go test ./... || exit /b 1
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist\HK-DM40-View.exe . || exit /b 1
go build -trimpath -ldflags "-s -w" -o dist\hkdm40.exe . || exit /b 1
go build -trimpath -ldflags "-s -w" -o dist\hk-dm40-mcp.exe .\cmd\hk-dm40-mcp || exit /b 1
echo OK: dist\HK-DM40-View.exe dist\hkdm40.exe dist\hk-dm40-mcp.exe
