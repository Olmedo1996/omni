# Prepara Windows para desarrollar dentro de WSL2 (Ubuntu). Ejecutar en PowerShell como administrador:
#   powershell -ExecutionPolicy Bypass -File scripts\setup\windows.ps1
# Después, abre "Ubuntu", clona/copia el repo en ~/code/omni (NO en C:\) y ejecuta: bash scripts/setup/linux.sh
$ErrorActionPreference = "Stop"

function Say($msg) { Write-Host "`n==> $msg" -ForegroundColor Cyan }

Say "WSL2 + Ubuntu"
$wsl = wsl.exe --status 2>$null
if ($LASTEXITCODE -ne 0) {
    wsl.exe --install -d Ubuntu
    Write-Host "Reinicia Windows si te lo pide y vuelve a ejecutar este script."
} else {
    wsl.exe --set-default-version 2 | Out-Null
    Write-Host "WSL ya está instalado."
}

Say "Herramientas con winget"
$apps = @(
    "Docker.DockerDesktop",
    "Microsoft.WindowsTerminal",
    "Git.Git",
    "Microsoft.VisualStudioCode"
)
foreach ($app in $apps) {
    winget list --id $app -e | Out-Null
    if ($LASTEXITCODE -ne 0) { winget install --id $app -e --accept-source-agreements --accept-package-agreements }
    else { Write-Host "$app ya instalado" }
}

Say "Siguientes pasos"
Write-Host "1. Abre Docker Desktop > Settings > Resources > WSL integration y activa Ubuntu."
Write-Host "2. Abre 'Ubuntu' desde Windows Terminal."
Write-Host "3. mkdir -p ~/code && cd ~/code && (clona o descomprime el repo aqui)"
Write-Host "4. cd omni && bash scripts/setup/linux.sh && bash scripts/bootstrap.sh && make doctor"
Write-Host "5. En VS Code instala la extension 'WSL' y abre la carpeta con: code ."
