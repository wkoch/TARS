# Teste da porta do painel da chefe (TARS)
# Rode no PowerShell como administrador, no PC de trabalho.
# Ele abre a porta 7879 só para a rede local, responde "TARS ok" e desfaz tudo quando você aperta Ctrl+C.

$porta = 7879
$regra = "TARS teste $porta"

Write-Host "== 1. Nome e IPs deste PC ==" -ForegroundColor Cyan
Write-Host "Nome: $env:COMPUTERNAME"
Get-NetIPAddress -AddressFamily IPv4 |
  Where-Object { $_.IPAddress -notlike '127.*' -and $_.IPAddress -notlike '169.254.*' } |
  Select-Object IPAddress, InterfaceAlias, PrefixOrigin | Format-Table -AutoSize

Write-Host "== 2. Perfil da rede (Domain, Private ou Public) ==" -ForegroundColor Cyan
Get-NetConnectionProfile | Select-Object InterfaceAlias, NetworkCategory | Format-Table -AutoSize

Write-Host "== 3. A política de domínio aceita regras locais de firewall? ==" -ForegroundColor Cyan
Write-Host "Se AllowLocalFirewallRules vier False no perfil ativo, a regra criada aqui será ignorada."
Get-NetFirewallProfile -PolicyStore ActiveStore |
  Select-Object Name, Enabled, DefaultInboundAction, AllowLocalFirewallRules | Format-Table -AutoSize

Write-Host "== 4. A porta já está em uso? ==" -ForegroundColor Cyan
$uso = Get-NetTCPConnection -LocalPort 7878, $porta -ErrorAction SilentlyContinue
if ($uso) { $uso | Format-Table -AutoSize } else { Write-Host "Livres: 7878 e $porta" }

Write-Host "== 5. Criando a regra temporária (só rede local) ==" -ForegroundColor Cyan
New-NetFirewallRule -DisplayName $regra -Direction Inbound -Protocol TCP -LocalPort $porta `
  -Action Allow -Profile Domain, Private -RemoteAddress LocalSubnet | Out-Null
Write-Host "Regra criada: $regra"

Write-Host "== 6. Servidor de teste ligado ==" -ForegroundColor Cyan
Write-Host "De OUTRO PC (de preferência na rede da sua chefe), abra no navegador:"
Write-Host "   http://$($env:COMPUTERNAME):$porta"
Write-Host "   http://<um dos IPs acima>:$porta"
Write-Host "Ou, no PowerShell do outro PC:  Test-NetConnection $env:COMPUTERNAME -Port $porta"
Write-Host "Cada acesso aparece aqui embaixo. Ctrl+C encerra e remove a regra."

$l = [System.Net.Sockets.TcpListener]::new([ipaddress]::Any, $porta)
try {
  $l.Start()
  while ($true) {
    # Pending() em vez de esperar parado, para o Ctrl+C funcionar
    if (-not $l.Pending()) { Start-Sleep -Milliseconds 200; continue }
    $c = $l.AcceptTcpClient()
    $origem = $c.Client.RemoteEndPoint
    $s = $c.GetStream()
    $r = New-Object IO.StreamReader($s)
    $linha = $r.ReadLine()
    $w = New-Object IO.StreamWriter($s)
    $w.Write("HTTP/1.1 200 OK`r`nContent-Type: text/plain; charset=utf-8`r`nConnection: close`r`n`r`nTARS ok`r`n")
    $w.Flush()
    $c.Close()
    Write-Host "$(Get-Date -Format HH:mm:ss)  acesso de $origem  $linha" -ForegroundColor Green
  }
}
finally {
  $l.Stop()
  Remove-NetFirewallRule -DisplayName $regra -ErrorAction SilentlyContinue
  Write-Host "Servidor parado e regra removida." -ForegroundColor Yellow
}
