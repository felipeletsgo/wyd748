function Read-CrashCaptureCases {
    param([string[]]$Lines)
    $cases = @{}
    foreach ($line in $Lines) {
        if ($line -notmatch '^CAPTURE ') { continue }
        $fields = @{}
        foreach ($part in $line.Substring(8).Split(' ', [StringSplitOptions]::RemoveEmptyEntries)) {
            $field = [regex]::Match($part, '^([a-z_]+)=([a-zA-Z0-9-]+)$')
            if (!$field.Success -or $fields.ContainsKey($field.Groups[1].Value)) { throw 'Invalid crash capture case fields.' }
            $fields[$field.Groups[1].Value] = $field.Groups[2].Value
        }
        if (!$fields['case'] -or $cases.ContainsKey($fields['case'])) { throw 'Missing or repeated crash capture case.' }
        $cases[$fields['case']] = $fields
    }
    return $cases
}

function Test-CrashCaptureCases {
    param([hashtable]$Cases)
    $fatal = @{
        overflow = 'C00000FD'; 'thread-overflow' = 'C00000FD'; access = 'C0000005'
        fastfail = 'C0000409'; 'heap-corruption' = 'C0000374'
    }
    $other = @{
        'write-failure' = 'C0000005'; 'dump-failure' = 'C0000005'
        handled = '00000000'; normal = '00000000'; 'geometry-lifecycle' = '00000000'
    }
    if ($Cases.Count -ne ($fatal.Count + $other.Count)) { return $false }
    foreach ($name in (@($fatal.Keys) + @($other.Keys))) {
        $case = $Cases[$name]
        $code = if ($fatal.ContainsKey($name)) { $fatal[$name] } else { $other[$name] }
        if (!$case -or $case['wait'] -cne '0' -or $case['failures'] -cne '0' -or
            $case['exit'] -cne $code -or $case['expected'] -cne $code) { return $false }
        if ($fatal.ContainsKey($name)) {
            if ($case['dump'] -cne '1' -or $case['exception'] -cne $code -or
                $case['fault_tid'] -notmatch '^[1-9][0-9]*$' -or $case['dump_tid'] -cne $case['fault_tid']) { return $false }
        } elseif ($case['dump'] -cne '0') { return $false }
    }
    foreach ($name in 'fastfail', 'heap-corruption') {
        $case = $Cases[$name]
        if ($case['external'] -cne '1' -or $case['external_log'] -cne '1' -or $case['wer_registration'] -cne '00000000') { return $false }
    }
    return $true
}

function Assert-ClientCrashCaptureReceipt {
    param([string]$ReceiptPath, [string]$ClientHash, [string]$ReporterHash)
    if (!$ReceiptPath -or !(Test-Path -LiteralPath $ReceiptPath -PathType Leaf)) {
        throw 'A matching isolated crash capture receipt is required for this client and reporter.'
    }
    $receipt = Get-Content -LiteralPath $ReceiptPath -Raw | ConvertFrom-Json -AsHashtable
    if ($receipt['schemaVersion'] -ne 1 -or $receipt['check'] -cne 'isolated-win32-crash-capture' -or
        $receipt['status'] -cne 'passed' -or $receipt['exitCode'] -ne 0 -or $receipt['werVerified'] -ne $true -or
        $receipt['clientSha256'] -ine $ClientHash -or $receipt['reporterSha256'] -ine $ReporterHash) {
        throw 'Isolated crash capture evidence does not approve this client and reporter.'
    }
    $log = Join-Path (Split-Path -Parent (Resolve-Path -LiteralPath $ReceiptPath).Path) 'capture.log'
    if (!(Test-Path -LiteralPath $log -PathType Leaf) -or
        (Get-FileHash -LiteralPath $log -Algorithm SHA256).Hash -ine $receipt['logSha256'] -or
        !(Test-CrashCaptureCases (Read-CrashCaptureCases (Get-Content -LiteralPath $log)))) {
        throw 'Crash capture evidence is incomplete or changed.'
    }
}
