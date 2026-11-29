param([Parameter(Mandatory=$true)][string]$Exe)
$ErrorActionPreference = 'Stop'
$Exe = (Resolve-Path -LiteralPath $Exe).Path
$manifest = Join-Path ([System.IO.Path]::GetTempPath()) ('krkr2-' + [guid]::NewGuid() + '.manifest')
try {
    & mt.exe "-inputresource:$Exe;#1" "-out:$manifest" -nologo
    if ($LASTEXITCODE -ne 0) { throw 'Could not extract original manifest; refusing to overwrite unknown manifest.' }
    [xml]$doc = Get-Content -LiteralPath $manifest -Raw
    $ns3 = 'urn:schemas-microsoft-com:asm.v3'
    $app = $doc.SelectSingleNode("/*[local-name()='assembly']/*[local-name()='application' and namespace-uri()='$ns3']")
    if (-not $app) { $app = $doc.CreateElement('asmv3','application',$ns3); [void]$doc.DocumentElement.AppendChild($app) }
    $settings = $app.SelectSingleNode("*[local-name()='windowsSettings']")
    if (-not $settings) { $settings = $doc.CreateElement('asmv3','windowsSettings',$ns3); [void]$app.AppendChild($settings) }
    foreach ($node in @($settings.SelectNodes("*[local-name()='dpiAware' or local-name()='dpiAwareness']"))) { [void]$settings.RemoveChild($node) }
    $old = $doc.CreateElement('dpiAware','http://schemas.microsoft.com/SMI/2005/WindowsSettings'); $old.InnerText = 'true/PM'; [void]$settings.AppendChild($old)
    $new = $doc.CreateElement('dpiAwareness','http://schemas.microsoft.com/SMI/2016/WindowsSettings'); $new.InnerText = 'PerMonitorV2, PerMonitor'; [void]$settings.AppendChild($new)
    $doc.Save($manifest)
    & mt.exe -nologo -manifest $manifest "-outputresource:$Exe;#1"
    if ($LASTEXITCODE -ne 0) { throw 'Manifest embedding failed.' }
    & mt.exe -nologo "-inputresource:$Exe;#1" "-out:$manifest"
    if ($LASTEXITCODE -ne 0 -or (Get-Content -LiteralPath $manifest -Raw) -notmatch 'PerMonitorV2') { throw 'DPI manifest verification failed.' }
} finally { Remove-Item -LiteralPath $manifest -ErrorAction SilentlyContinue }
