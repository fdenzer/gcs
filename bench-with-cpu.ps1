param(
	[ValidateRange(1, 100)]
	[int]$HighLoadThreshold = 90
)

$ErrorActionPreference = 'Stop'
$repoRoot = $PSScriptRoot
$benchRunner = Join-Path $repoRoot 'bench.sh'
if (-not (Test-Path -LiteralPath $benchRunner)) {
	throw "Benchmark runner not found: $benchRunner"
}

$gitCommand = Get-Command git.exe -ErrorAction Stop
$gitRoot = Split-Path (Split-Path $gitCommand.Source -Parent) -Parent
$bash = Join-Path $gitRoot 'bin\bash.exe'
if (-not (Test-Path -LiteralPath $bash)) {
	throw "Git Bash not found beside Git executable: $bash"
}

$benchDir = Join-Path $repoRoot 'bench'
New-Item -ItemType Directory -Force -Path $benchDir | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$cpuLog = Join-Path $benchDir "cpu-$stamp.log"
Set-Content -LiteralPath $cpuLog -Value '# total CPU utilization, Processor(_Total) % Processor Time'

function Write-CpuSample([string]$Label) {
	$value = [math]::Round($script:counter.NextValue(), 1)
	$line = '{0} {1} {2}%' -f (Get-Date -Format o), $Label, $value
	Add-Content -LiteralPath $script:cpuLog -Value $line
	Write-Output $line
}

$counter = [System.Diagnostics.PerformanceCounter]::new('Processor', '% Processor Time', '_Total')
$null = $counter.NextValue()
Start-Sleep -Seconds 1
Write-CpuSample 'pre-2s'
Start-Sleep -Seconds 1
Write-CpuSample 'pre-1s'

$cpuJob = Start-Job -ArgumentList $cpuLog -ScriptBlock {
	param($Path)
	$counter = [System.Diagnostics.PerformanceCounter]::new('Processor', '% Processor Time', '_Total')
	$null = $counter.NextValue()
	while ($true) {
		Start-Sleep -Seconds 1
		$value = [math]::Round($counter.NextValue(), 1)
		Add-Content -LiteralPath $Path -Value ('{0} sample {1}%' -f (Get-Date -Format o), $value)
	}
}

Add-Content -LiteralPath $cpuLog -Value ('{0} benchmark-start' -f (Get-Date -Format o))
Push-Location $repoRoot
try {
	& $bash $benchRunner
	$benchExit = $LASTEXITCODE
} finally {
	Pop-Location
}
Add-Content -LiteralPath $cpuLog -Value ('{0} benchmark-end exit={1}' -f (Get-Date -Format o), $benchExit)

# Allow a full post-run sample interval before stopping the sampler.
Start-Sleep -Seconds 3
Stop-Job $cpuJob
Receive-Job $cpuJob -ErrorAction SilentlyContinue | Out-Null
Remove-Job $cpuJob
$counter.Dispose()

$lines = Get-Content -LiteralPath $cpuLog
$startLine = $lines | Where-Object { $_ -match ' benchmark-start$' } | Select-Object -Last 1
$endLine = $lines | Where-Object { $_ -match ' benchmark-end ' } | Select-Object -Last 1
$startTime = [datetimeoffset]::Parse(($startLine -split '\s+')[0])
$endTime = [datetimeoffset]::Parse(($endLine -split '\s+')[0])
$postWindowEnd = $endTime.AddSeconds(2)
$highSamples = @(
	foreach ($line in $lines) {
		if ($line -match '^([^ ]+) (pre-2s|pre-1s|sample) (\d+(?:\.\d+)?)%$') {
			$sampleTime = [datetimeoffset]::Parse($Matches[1])
			$isPre = $Matches[2] -like 'pre-*' -and $sampleTime -le $startTime -and $sampleTime -ge $startTime.AddSeconds(-2)
			$isPost = $Matches[2] -eq 'sample' -and $sampleTime -gt $endTime -and $sampleTime -le $postWindowEnd
			if (($isPre -or $isPost) -and [double]$Matches[3] -ge $HighLoadThreshold) {
				$line
			}
		}
	}
)
if ($highSamples.Count -gt 0) {
	Add-Content -LiteralPath $cpuLog -Value "# DISMISS: CPU reached $HighLoadThreshold% or higher in the two-second pre/post window."
	Write-Warning "Dismiss this benchmark run: high CPU load was recorded around the run. See $cpuLog"
} else {
	Add-Content -LiteralPath $cpuLog -Value "# No pre/post CPU sample reached $HighLoadThreshold%."
}

Write-Output "CPU load log saved to $cpuLog"
if ($benchExit -ne 0) {
	exit $benchExit
}
