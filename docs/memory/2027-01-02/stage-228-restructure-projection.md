---
chunk_strategy: h1-h2-h3
description: 'Exact proposed contract projection retained after the bounded 228-S review halt.'
doc_type: guide
schema_version: '1.0'
source: docs/memory/2027-01-02/stage-228-restructure-projection.md
title: '228-S proposed contract projection'
docline:
  date: '2027-01-02'
  created_at: '2027-01-02T05:41:40Z'
  agent: stage
  status: amendment-authorized
---

## Planning Snapshot

This fenced text preserves the exact contract projection and governed
operation specification. On 2027-01-02 the operator said
**"apply the restructure with both fixes"**, accepting the final ADVISORY
result and authorizing this 22-task amendment and older-checkpoint
disposition. This is not line-by-line plan reading, implementation, claim
or Ship authority. No further plan-review cycle is requested.
The two U17 corrections require recorded human reading of both runbooks
in the implementation PR and nonempty traceable execution evidence.

Canonical plan: `docs/plans/2027-01-01-data-safety-plan.md`.
Session record: `docs/memory/2027-01-02/stage-228-restructure.md`.
No source/test/config/harness/GSD change is authorized. The fenced apply
path uses only governed backlogit operations and refuses an unaccepted
review record or unexpected live scope.
The first application stopped at a queued-to-rejected transition.
The supplied, proven continuation instead uses explicit administrative
queued -> active -> abandoned -> archive, never done or implementation.
Do not rerun this whole initial-application path against its original
28-member guard. Current continuation evidence is in
`stage-228-finish-restructure.md`; earlier partial history is preserved.
The administrative continuation completed all five abandoned archives,
exact manifest order, parent/shipment descriptions and old-checkpoint
disposition. No implementation, shipment claim or new review occurred.

## Exact Projection Text

```python
"""Stage-only planning projection and governed CLI amendment for 228-S."""
import argparse
import json
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
PLAN = "docs/plans/2027-01-01-data-safety-plan.md"
SOURCE = "docs/decisions/2027-01-01-data-safety-deliberation.md"
RETIRED = {
    "002.012-T": "Typed intent/copy contracts absorbed by 002.008-T; intent behavior by 002.013-T.",
    "002.021-T": "Inventory setup performed by PR #687; remaining evidence in 002.023-T/002.024-T.",
    "002.022-T": "Registration already exists; ordered active-client verification in 002.023-T/002.024-T.",
    "002.027-T": "Both missing-file assertions and null/empty controls absorbed by 002.016-T.",
    "002.028-T": "Whole-plan invalid/unsupported artifact scenarios absorbed by 002.009-T.",
}
NAMES = {
    1: ["ReportFields", "TypedSafetyRecords", "ContextFirstCallableSignatures"],
    2: ["ExcludedFoldersPreserveLegacyControl", "InvalidCandidatesRefuseWholePlan", "CaseFoldPlannedCollision"],
    3: ["WorkspaceOperationDeclarations"],
    4: ["UnixRestrictiveCopyProtocol", "UnixPermissionFailureBeforeBytes", "UnixParentFlushPreservesSource"],
    6: ["ExclusiveIntentWriterCreatesCompatibleMetadata", "OutstandingIntentPreservesEvidence", "InterruptedIntentNeverMovesFiles"],
    7: ["IntentBeforeExclusiveCreate", "CopyConfirmedInterruptRetainsEvidence", "SourceRemovedInterruptRetainsEvidence"],
    8: ["RehydrationResultCount", "RehydrationErrorPreservesAppliedState", "RehydrationRawHashesAndEmptyControl"],
    9: ["ChangedDestinationRefuses", "LegacyEmptyStatesAndMissingFiles", "ArchivedMoveRetainsEvidence"],
    10: ["VerifiedNewDestinationReverses", "OwnedFullCopyPairReverses", "NoStateResultIsTruthful"],
    11: ["LegacyRecoveryLifecycle"],
    12: ["LayoutResultObserverDeclaration"],
    13: ["LayoutResultConsumption"],
    16: ["InvalidInventoryRefuses", "PinnedStartupAttestsRoot", "WrongRootRefuses"],
    17: [],
    18: ["MixedMovedAndNeverCreatedRetirement", "TerminalRetirementRetriesOnly", "OrphanClassificationAllowsOnlyTerminalRetirement"],
    19: ["EmptyMigrationCreatesNoState"],
    22: ["UnixCopySeamDeclaration"],
    23: ["PendingDBOnlyLinksRefuseBeforeIntent"],
    24: ["WindowsCopySeamDeclaration"],
    25: ["WindowsRestrictiveCopyProtocol", "WindowsPermissionFailureBeforeBytes", "WindowsParentFlushPreservesSource"],
    26: ["RollbackNoStateIsTruthful", "RollbackOutcomeAndErrorAreTruthful"],
    27: ["LaterMovePreservesLegacyState", "CompletedStateRetainsArchivedHistoricalTarget", "LegacyCompletedStateRefusesReuse"],
}


def cli(*args, get_json=False):
    result = subprocess.run(
        [str(ROOT / ".bin/backlogit.exe"), "--cwd", str(ROOT), "--log-level", "error", "--no-update-check", *args],
        cwd=ROOT, text=True, capture_output=True, encoding="utf-8", errors="replace",
    )
    if result.returncode:
        raise RuntimeError(f"backlogit {args[0]} failed ({result.returncode}): {result.stderr} {result.stdout}")
    if get_json:
        return json.loads(result.stdout)
    print("GOVERNED_OK:", " ".join(args[:3]), result.stdout.strip()[:240])
    return result.stdout


def scoped(unit, package, exact=None):
    selector = exact or f"^TestU228U{unit:02d}_"
    names = [exact[1:-1]] if exact else [f"TestU228U{unit:02d}_{n}" for n in NAMES[unit]]
    guards = "; ".join(
        "if ($s -notmatch '(?m)^--- PASS: " + re.escape(n) + "(?: |$)') { exit 1 }"
        for n in names
    )
    return (
        "$ErrorActionPreference='Stop'; $o=@(& go test -count=1 -v -run '" + selector + "' " + package +
        " 2>&1); $e=$LASTEXITCODE; $s=$o -join \"`n\"; Write-Output $s; "
        "if ($e -ne 0 -or $s -match 'no tests to run|no test files|--- SKIP:') { exit 1 }; "
        + guards + "; exit 0"
    )


def linux(unit):
    token = f"U{unit:02d}"
    selector = f"^TestU228{token}_"
    return (
        "$ErrorActionPreference='Stop'; " + POSIX_CHECK +
        f"$name='228-S-{token}-'+[guid]::NewGuid().ToString('N')+'.test'; $file='logs/'+$name; "
        "& git check-ignore -q -- $file; "
        "if ($LASTEXITCODE -ne 0 -or (Test-Path -LiteralPath $file)) { exit 2 }; "
        "$old=$env:GOOS; try { $env:GOOS='linux'; "
        f"& go test -c -count=1 -run '{selector}' -o $file ./internal/core; "
        "$compiled=$LASTEXITCODE } finally { $env:GOOS=$old }; "
        "if ($compiled -ne 0) { exit 2 }; "
        "$o=@(& wsl.exe --distribution Ubuntu-26.04 --cd /mnt/c/Source/GitHub/backlogit "
        "--exec /usr/bin/env "
        "BACKLOGIT_TEST_FIXTURE_ROOT=/mnt/c/Source/GitHub/backlogit/logs/posix-fixtures "
        "('/mnt/c/Source/GitHub/backlogit/logs/'+$name) "
        f"-test.count=1 -test.v -test.run '{selector}' 2>&1); $e=$LASTEXITCODE; "
        "$s=$o -join \"`n\"; Write-Output $s; "
        "if ($e -ne 0 -or $s -match 'no tests to run|no test files|--- SKIP:') { exit 1 }; "
        + "; ".join(
            f"if ($s -notmatch '(?m)^--- PASS: TestU228{token}_" + n + "(?: |$)') { exit 1 }"
            for n in NAMES[unit]
        ) + "; exit 0"
    )

POSIX_CHECK = (
    "$mount=@(& wsl.exe --distribution Ubuntu-26.04 --exec findmnt "
    "-T /mnt/c/Source/GitHub/backlogit/logs/posix-fixtures -n -o FSTYPE); "
    "if ($LASTEXITCODE -ne 0 -or ($mount -join '').Trim() -notmatch '^(ext4|xfs|btrfs)$') "
    "{ Write-Output 'POSIX_FIXTURE_FS_UNQUALIFIED'; exit 2 }; "
)

RECIPE_CHECK = (
    "$root=[IO.Path]::GetFullPath((& git rev-parse --show-toplevel)); "
    "$client=Get-Content -Raw -LiteralPath '.mcp.json' | ConvertFrom-Json; "
    "$active=$client.mcpServers.backlogit; "
    "if ($recipe -isnot [pscustomobject] -or "
    "(($recipe.PSObject.Properties.Name | Sort-Object) -join ',') -cne 'args,command,server' -or "
    "$active -isnot [pscustomobject] -or $active.type -isnot [string] -or $active.type -cne 'stdio' -or "
    "$active.command -isnot [string] -or $recipe.server -isnot [string] -or "
    "$recipe.server -cne 'backlogit' -or $recipe.command -isnot [string] -or "
    "$recipe.command -cne $active.command -or $recipe.command -cne './.bin/backlogit.exe') { exit 1 }; "
    "$expected=@('mcp','--cwd',$root); "
    "foreach ($argsList in @(@{v=$recipe.args},@{v=$active.args})) { "
    "$v=$argsList.v; if ($v -isnot [array] -or $v.Count -ne 3) { exit 1 }; "
    "for ($i=0;$i -lt 3;$i++) { if ($v[$i] -isnot [string]) { exit 1 }; "
    "if ($i -lt 2 -and $v[$i] -cne $expected[$i]) { exit 1 }; "
    "if ($i -eq 2 -and [IO.Path]::GetFullPath($v[$i]) -ine $root) { exit 1 } } }; "
)

CONTENT_CHECK = (
    "function Test-U17Content([string]$a,[string]$b) { "
    "foreach ($s in @('BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1','.migration-state.meta','ownership unconfirmed',"
    "'destination_created','legacy-current-bytes','backup','separate destructive approval','227-S','30-minute',"
    "'preserve both state files','Monitoring owner: Ship','Rollback owner: operator',"
    "'hash mismatch','journal orphan','never blind-compensate')) { "
    "if (-not $a.Contains($s)) { return $false } }; "
    "$lines=@($a -split '\\r?\\n'); "
    "foreach ($line in @('Legacy source-only: refuse and retain evidence; no terminal metadata.',"
    "'Never-created destination: verified new-run intent only.',"
    "'Orphan retirement: verified terminal receipt only.')) { "
    "if (-not ($lines -ccontains $line)) { return $false } }; "
    "foreach ($s in @('OP1 is performed','PR #687','v1.14.0','47','strict',"
    "'Startup success is not a clean strict audit',"
    "'OP2 was not performed at Stage observation 2027-01-02T04:47:25Z',"
    "'Execution prerequisite: qualified workspace-contained POSIX fixtures','Observed execution evidence:')) { "
    "if (-not $b.Contains($s)) { return $false } }; "
    "if ($b.Contains('OP1 is pending') -or $b.Contains('full strict audit: PASS') -or "
    "$a.Contains('delete the journal before recovery') -or "
    "$a.Contains('Legacy source-only: retire') -or $a.Contains('Orphan retirement: any sidecar') -or "
    "$a.Contains('Never-created destination: legacy observation')) { return $false }; "
    "$blocks=[regex]::Matches($b,'(?ms)^Observed execution evidence:\\r?\\n(?<body>.*?)(?=^#{1,6}\\s|\\z)'); "
    "if ($blocks.Count -ne 1) { return $false }; $body=$blocks[0].Groups['body'].Value; "
    "$fs=[regex]::Matches($body,'(?m)^Filesystem: (ext4|xfs|btrfs)\\r?$'); "
    "$roots=[regex]::Matches($body,'(?m)^Fixture root: /mnt/c/Source/GitHub/backlogit/logs/posix-fixtures\\r?$'); "
    "$times=[regex]::Matches($body,'(?m)^Observed at UTC: ([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\\.[0-9]+)?Z)\\r?$'); "
    "$refs=[regex]::Matches($body,'(?m)^Evidence reference: (docs/[A-Za-z0-9_./-]+\\.(?:md|json)(?:#[A-Za-z0-9_-]+)?)\\r?$'); "
    "if ($fs.Count -ne 1 -or $roots.Count -ne 1 -or $times.Count -ne 1 -or $refs.Count -ne 1) { return $false }; "
    "$when=[datetimeoffset]::MinValue; if (-not [datetimeoffset]::TryParse($times[0].Groups[1].Value,[ref]$when)) { return $false }; "
    "$ref=$refs[0].Groups[1].Value.Split('#')[0]; "
    "if ($ref -match '(^|/)\\.\\.(/|$)|(^|/)(TODO|TBD|placeholder)(/|\\.|$)') { return $false }; "
    "return $true }; "
)

DOCS = (
    "$ErrorActionPreference='Stop'; " + CONTENT_CHECK +
    "$paths=@('docs/design-docs/legacy-queue-layout-recovery.md','docs/design-docs/workspace-mcp-inventory-repair.md'); "
    "foreach ($p in $paths) { if (-not (Test-Path -LiteralPath $p -PathType Leaf)) { exit 1 } }; "
    "$a=Get-Content -Raw -LiteralPath $paths[0]; $b=Get-Content -Raw -LiteralPath $paths[1]; "
    "if (-not (Test-U17Content $a $b)) { Write-Output 'Required runbook structure or execution evidence missing'; exit 1 }; "
    "$evidenceBody=[regex]::Match($b,'(?ms)^Observed execution evidence:\\r?\\n(?<body>.*?)(?=^#{1,6}\\s|\\z)').Groups['body'].Value; "
    "$trace=[regex]::Match($evidenceBody,'(?m)^Evidence reference: (docs/[A-Za-z0-9_./-]+\\.(?:md|json)(?:#[A-Za-z0-9_-]+)?)\\r?$').Groups[1].Value.Split('#')[0]; "
    "$workspace=[IO.Path]::GetFullPath((& git rev-parse --show-toplevel)); "
    "$tracePath=[IO.Path]::GetFullPath([IO.Path]::Combine($workspace,$trace)); "
    "if (-not $tracePath.StartsWith($workspace+[IO.Path]::DirectorySeparatorChar,[StringComparison]::OrdinalIgnoreCase) -or "
    "-not (Test-Path -LiteralPath $tracePath -PathType Leaf)) { exit 1 }; "
    "$f=[regex]::Matches($b,'(?ms)```json\\s*\\r?\\n(.*?)\\r?\\n```'); "
    "if ($f.Count -ne 1) { exit 1 }; $j=$f[0].Groups[1].Value | ConvertFrom-Json; "
    "$recipe=$j.registration_recipe; " + RECIPE_CHECK +
    "foreach ($p in $paths) { $o=@(& go run ./cmd/backlogit docs lint --path $p --format json); "
    "if ($LASTEXITCODE -ne 0) { exit 2 }; $r=($o -join \"`n\") | ConvertFrom-Json; "
    "if ($r.valid -ne $true -or $r.violation_count -ne 0) { exit 2 } }; "
    "Write-Output 'EXEMPT_VERIFY_OK:002.024-T'; exit 0"
)

SOURCE_CHECK = (
    "function Assert-ProductionSource { "
    "$expected=@{}; "
    "$headRecords=(@(& git ls-tree -r -z HEAD -- cmd internal go.mod go.sum) -join \"`n\") -split \"`0\"; "
    "if ($LASTEXITCODE -ne 0) { exit 2 }; "
    "foreach ($record in $headRecords) { if (-not $record) { continue }; "
    "if ($record -cnotmatch '^([0-9]{6}) blob ([0-9a-f]{40})\\t(.+)$') { exit 1 }; "
    "$path=$matches[3]; if ($expected.ContainsKey($path)) { exit 1 }; "
    "$expected[$path]=@{mode=$matches[1];blob=$matches[2]} }; "
    "if ($expected.Count -eq 0) { exit 1 }; "
    "$flags=(@(& git ls-files -v -z -- cmd internal go.mod go.sum) -join \"`n\") -split \"`0\"; "
    "if ($LASTEXITCODE -ne 0) { exit 2 }; "
    "foreach ($record in $flags) { if ($record -and $record -cnotmatch '^H ') { exit 1 } }; "
    "$records=(@(& git ls-files --stage -z -- cmd internal go.mod go.sum) -join \"`n\") -split \"`0\"; "
    "if ($LASTEXITCODE -ne 0) { exit 2 }; $seen=@{}; "
    "foreach ($record in $records) { if (-not $record) { continue }; "
    "if ($record -cnotmatch '^([0-9]{6}) ([0-9a-f]{40}) 0\\t(.+)$') { exit 1 }; "
    "$mode=$matches[1]; $index=$matches[2]; $path=$matches[3]; "
    "if ($seen.ContainsKey($path) -or $path -match '(^/|(^|/)\\.\\.(/|$)|:)' -or $mode -eq '120000') { exit 1 }; "
    "if (-not $expected.ContainsKey($path) -or $expected[$path].mode -cne $mode -or "
    "$expected[$path].blob -cne $index) { exit 1 }; "
    "$seen[$path]=$true; $at=[IO.Path]::GetFullPath($path); "
    "while ($at -ine $root) { "
    "if (-not $at.StartsWith($root+[IO.Path]::DirectorySeparatorChar,[StringComparison]::OrdinalIgnoreCase)) { exit 1 }; "
    "$item=Get-Item -Force -LiteralPath $at; "
    "if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) { exit 1 }; "
    "$at=[IO.Path]::GetDirectoryName($at) }; "
    "$blob=(& git rev-parse ('HEAD:'+$path)); if ($LASTEXITCODE -ne 0) { exit 1 }; "
    "$raw=(& git hash-object --no-filters -- $path); if ($LASTEXITCODE -ne 0) { exit 1 }; "
    "$tree=(& git ls-tree HEAD -- $path); if ($LASTEXITCODE -ne 0 -or $tree -cnotmatch '^([0-9]{6}) ') { exit 1 }; "
    "if ($raw -cne $blob -or $index -cne $blob -or $mode -cne $matches[1]) { exit 1 } }; "
    "if ($seen.Count -ne $expected.Count) { exit 1 }; "
    "$extra=(@(& git ls-files --others -z -- cmd internal go.mod go.sum) -join \"`n\").Trim([char]0); "
    "if ($LASTEXITCODE -ne 0 -or $extra.Length -ne 0) { exit 1 } }; "
)

BUILD_ENV = (
    "if (-not [string]::IsNullOrWhiteSpace($env:GOFLAGS) -or (Test-Path -LiteralPath 'vendor')) { exit 2 }; "
    "$savedGoEnv=$env:GOENV; $savedGoWork=$env:GOWORK; $savedGoToolchain=$env:GOTOOLCHAIN; "
    "try { $env:GOENV='off'; $env:GOWORK='off'; $env:GOTOOLCHAIN='local'; "
    "$build=(@(& go env -json GOFLAGS GOWORK GOMOD GOTOOLCHAIN) -join \"`n\") | ConvertFrom-Json; "
    "if ($LASTEXITCODE -ne 0 -or $build.GOFLAGS -cne '' -or $build.GOWORK -cne 'off' -or "
    "$build.GOTOOLCHAIN -cne 'local' -or "
    "[IO.Path]::GetFullPath($build.GOMOD) -ine [IO.Path]::Combine($root,'go.mod')) { exit 2 }; "
    "& go mod verify; if ($LASTEXITCODE -ne 0) { exit 2 }; "
)
BUILD_ENV_END = (
    " } finally { $env:GOENV=$savedGoEnv; $env:GOWORK=$savedGoWork; "
    "$env:GOTOOLCHAIN=$savedGoToolchain }; "
)

VERIFY = (
    "$ErrorActionPreference='Stop'; $p='docs/closure/228-S-002023-startup-receipt.md'; "
    "if (-not (Test-Path -LiteralPath $p -PathType Leaf) -or "
    "-not (Test-Path -LiteralPath 'tests/integration/data_safety_mcp_startup_test.go' -PathType Leaf)) { exit 1 }; "
    "$text=Get-Content -Raw -LiteralPath $p; "
    "$f=[regex]::Matches($text,'(?ms)```json\\s*\\r?\\n(.*?)\\r?\\n```'); "
    "if ($f.Count -ne 1) { exit 1 }; $r=$f[0].Groups[1].Value | ConvertFrom-Json; "
    "$jsonDoc=[System.Text.Json.JsonDocument]::Parse([string]$f[0].Groups[1].Value); "
    "try { if ($jsonDoc.RootElement.ValueKind -ne [System.Text.Json.JsonValueKind]::Object) { exit 1 }; "
    "$rootNames=[Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase); "
    "$dateProps=@(); foreach ($prop in $jsonDoc.RootElement.EnumerateObject()) { "
    "if (-not $rootNames.Add($prop.Name)) { exit 1 }; if ($prop.Name -ceq 'observed_at_utc') { $dateProps+=,$prop } }; "
    "if ($dateProps.Count -ne 1 -or $dateProps[0].Value.ValueKind -ne [System.Text.Json.JsonValueKind]::String) { exit 1 }; "
    "$dateText=$dateProps[0].Value.GetString(); $date=[datetimeoffset]::MinValue; "
    "if ($dateText -cnotmatch '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\\.[0-9]+)?Z$' -or "
    "-not [datetimeoffset]::TryParse($dateText,[ref]$date)) { exit 1 } } finally { $jsonDoc.Dispose() }; "
    "if ($r -isnot [pscustomobject] -or $r.shipment -isnot [string] -or $r.task -isnot [string] -or "
    "$r.shipment -cne '228-S' -or $r.task -cne '002.023-T' -or "
    "$r.tested_revision -isnot [string] -or $r.tested_revision -notmatch '^[0-9a-f]{40}$' -or "
    "$r.pinned_version -isnot [string] -or $r.pinned_version -cne '1.14.0' -or "
    "($r.startup_violations -isnot [long] -and $r.startup_violations -isnot [int]) -or $r.startup_violations -ne 0 -or "
    "($r.initialize_exit_code -isnot [long] -and $r.initialize_exit_code -isnot [int]) -or $r.initialize_exit_code -ne 0 -or "
    "($r.tools_count -isnot [long] -and $r.tools_count -isnot [int]) -or $r.tools_count -le 0 -or "
    "$r.provenance_reference -isnot [string] -or [string]::IsNullOrWhiteSpace($r.provenance_reference)) { exit 1 }; "
    "$root=[IO.Path]::GetFullPath((& git rev-parse --show-toplevel)); $buildHead=(& git rev-parse HEAD); "
    + SOURCE_CHECK +
    "$keys=@('cmd','internal','go.mod','go.sum'); $before=@{}; "
    "if ($r.production_trees -isnot [pscustomobject] -or $r.PSObject.Properties.Name -ccontains 'fixture_binary_sha256') { exit 1 }; "
    "if ((($r.production_trees.PSObject.Properties.Name | Sort-Object) -join ',') -cne (($keys | Sort-Object) -join ',')) { exit 1 }; "
    "foreach ($k in $keys) { $oid=(& git rev-parse ('HEAD:'+$k)); if ($LASTEXITCODE -ne 0) { exit 2 }; "
    "$historical=(& git rev-parse ($r.tested_revision+':'+$k)); if ($LASTEXITCODE -ne 0) { exit 1 }; "
    "if ($r.production_trees.$k -isnot [string] -or $r.production_trees.$k -cnotmatch '^[0-9a-f]{40}$' -or "
    "$oid -cne $historical -or $oid -cne $r.production_trees.$k) { exit 1 }; $before[$k]=$oid }; Assert-ProductionSource; "
    "$recipe=$r.registration_recipe; " + RECIPE_CHECK +
    "$storage=[IO.Path]::Combine($root,'.backlogit'); $database=[IO.Path]::Combine($storage,'backlogit.db'); "
    "if ($r.workspace_root -isnot [string] -or $r.storage_root -isnot [string] -or $r.database_file -isnot [string] -or "
    "[IO.Path]::GetFullPath($r.workspace_root) -ine $root -or [IO.Path]::GetFullPath($r.storage_root) -ine $storage -or "
    "[IO.Path]::GetFullPath($r.database_file) -ine $database -or "
    "$r.catalog_snapshot -isnot [pscustomobject] -or $r.catalog_snapshot.root_path -isnot [string] -or "
    "$r.catalog_snapshot.storage_root -isnot [string] -or "
    "$r.catalog_snapshot.root_path -ine $root -or $r.catalog_snapshot.storage_root -ine $storage -or "
    "$r.database_rows -isnot [array] -or $r.database_rows.Count -ne 1 -or $r.database_rows[0].name -cne 'main' -or "
    "$r.database_rows[0] -isnot [pscustomobject] -or $r.database_rows[0].name -isnot [string] -or "
    "$r.database_rows[0].file -isnot [string] -or $r.database_rows[0].file -ine $database) { exit 1 }; "
    "$ih=(Get-FileHash -LiteralPath '.backlogit/toolchain.yaml' -Algorithm SHA256).Hash.ToLowerInvariant(); "
    "$bh=(Get-FileHash -LiteralPath '.bin/backlogit.exe' -Algorithm SHA256).Hash.ToLowerInvariant(); "
    "if ($r.inventory_sha256 -cne $ih -or $r.installed_binary_sha256 -cne $bh -or "
    "$r.inventory_sha256 -isnot [string] -or $r.installed_binary_sha256 -isnot [string] -or "
    "$bh -cne '67b7ac41714f723c57534313fd663730701d1172e0efa719491f934d21657ebf') { exit 1 }; "
    "$book=Get-Content -Raw -LiteralPath 'docs/design-docs/workspace-mcp-inventory-repair.md'; "
    "$bf=[regex]::Matches($book,'(?ms)```json\\s*\\r?\\n(.*?)\\r?\\n```'); "
    "if ($bf.Count -ne 1) { exit 1 }; $bj=$bf[0].Groups[1].Value | ConvertFrom-Json; "
    "$savedRecipe=$recipe; $recipe=$bj.registration_recipe; " + RECIPE_CHECK + "$recipe=$savedRecipe; "
    + BUILD_ENV + scoped(16, "./tests/integration").removesuffix("; exit 0") + "; "
    "$observed=@([regex]::Matches($s,'(?m)^U16_CURRENT_SOURCE:(\\{[^\\r\\n]+\\})$')); "
    "if ($observed.Count -ne 1) { exit 1 }; $current=$observed[0].Groups[1].Value | ConvertFrom-Json; "
    "if ($current -isnot [pscustomobject] -or $current.built_revision -isnot [string] -or "
    "$current.built_revision -cne $buildHead -or $current.production_trees -isnot [pscustomobject] -or "
    "(($current.production_trees.PSObject.Properties.Name | Sort-Object) -join ',') -cne (($keys | Sort-Object) -join ',') -or "
    "($current.initialize_exit_code -isnot [long] -and $current.initialize_exit_code -isnot [int]) -or "
    "($current.tools_count -isnot [long] -and $current.tools_count -isnot [int]) -or "
    "($current.startup_violations -isnot [long] -and $current.startup_violations -isnot [int]) -or "
    "$current.initialize_exit_code -ne 0 -or $current.tools_count -le 0 -or $current.startup_violations -ne 0 -or "
    "$current.tools_count -ne $r.tools_count) { exit 1 }; "
    "foreach ($k in $keys) { $after=(& git rev-parse ('HEAD:'+$k)); "
    "if ($LASTEXITCODE -ne 0 -or $after -cne $before[$k] -or $current.production_trees.$k -isnot [string] -or "
    "$current.production_trees.$k -cne $before[$k]) { exit 1 } }; Assert-ProductionSource; "
    "if ((& git rev-parse HEAD) -cne $buildHead) { exit 1 }; " + BUILD_ENV_END +
    "Write-Output 'EXEMPT_VERIFY_OK:002.023-T'; exit 0"
)


def projection():
    plan = (ROOT / PLAN).read_text(encoding="utf-8")
    units = []
    scenario_section = plan.split("### Required Scenarios and Outcomes\n", 1)[1].split("\n## Typed Copy", 1)[0]
    for line in plan.splitlines():
        if not line.startswith("| 002.") or " | ordinary " not in line and " | verification-only " not in line and " | docs-only " not in line:
            continue
        cells = [x.strip() for x in line.strip("|").split("|")]
        item, token, title, files, kind, wave, deps = cells
        unit = int(re.search(r"\d+", token).group())
        names = [f"TestU228U{unit:02d}_{n}" for n in NAMES[unit]]
        # Individual bullet extraction is exact; combined platform/declaration bullets are shared.
        chunks = re.split(r"\n(?=\* \*\*)", scenario_section.strip())
        own = next((c for c in chunks if re.search(rf"\*\*[^*]*\bU{unit:02d}\b[^*]*\*\*", c)), None)
        if own is None:
            raise RuntimeError(f"Missing scenario paragraph for U{unit:02d}")
        package = "./internal/cli" if files.startswith("internal/cli") else "./tests/integration" if files.startswith("tests/") else "./internal/core"
        command = DOCS if kind == "docs-only" else VERIFY if kind == "verification-only" else linux(4) if unit == 4 else (
            scoped(18, package).removesuffix("; exit 0") + "; " + linux(18)
        ) if unit == 18 else scoped(unit, package)
        if unit == 18:
            command = "$ErrorActionPreference='Stop'; " + POSIX_CHECK + command
        dependencies = [] if deps == "none" else deps.split(",")
        labels = ["data-safety", f"plan-unit:U{unit:02d}", "stage-reviewed"]
        labels += ["domain:docs" if kind == "docs-only" else "domain:verification" if kind == "verification-only" else "domain:code"]
        labels += ["harness-exempt"] if kind in ("docs-only", "verification-only") else ["harness-surface:harness-architect"]
        acceptance = own.replace("* **", "* **", 1)
        if names:
            acceptance += "\n* Exact required test functions: " + ", ".join(f"`{n}`" for n in names)
        acceptance += "\n* At most two allowed files, four implementation functions, three concrete scenarios and approximately two hours"
        acceptance += "\n* All retained safety controls pass; no assertion is omitted, weakened or skipped"
        if unit == 17:
            acceptance += (
                "\n* Required downstream implementation-PR acceptance before merge: a named human actually reads BOTH runbooks "
                "in that PR and records reviewer, PR URL, reviewed HEAD/file identity, UTC time and decision. "
                "The operator's ADVISORY acceptance is not that future read. Machine string/whole-line checks cannot judge "
                "meaning, detect contradictory surrounding prose or certify paraphrases"
                "\n* Carry human_runbook_review as an unsatisfied PR/release condition until that actual read is recorded; "
                "mechanical task completion does not satisfy it, and no early PR creation is needed for the task loop"
                "\n* Under Observed execution evidence: include unique nonempty Filesystem, Fixture root, Observed at UTC "
                "and Evidence reference lines; the referenced contained docs artifact must exist. A bare heading, "
                "whitespace, malformed time, unqualified filesystem or placeholder reference fails"
            )
        description = (
            f"Plan unit U{unit:02d}; existing chore 002-C; queued shipment 228-S.\n"
            f"Source IDs 7506CAF8/02C82A03; decision `{SOURCE}`; governing plan `{PLAN}`.\n"
            f"Purpose: {title}. Class: {kind}. Proposed Kahn wave: {wave}.\n\n"
            "* Allowed files: " + "; ".join(f"`{p}`" for p in files.split("; ")) + "\n"
            "* Execution posture: test-first" + ("; governed P-002.1 alternative, no fabricated RED" if kind in ("docs-only", "verification-only") else ": Ship's harness-architect writes compiling failing tests before build-feature implementation") + "\n"
            "* Harness surface: " + ("none; harness-exempt" if kind in ("docs-only", "verification-only") else "`harness-surface:harness-architect`") + "\n"
            "* Dependencies: " + (", ".join(dependencies) if dependencies else "none") + "\n"
            "* Read first: live Design, Implementation Units, Hardening and final Plan Review; prior snapshot is historical only\n"
            "* Captured source_stash_* metadata is historical provenance, not execution instructions\n"
            "* Scope freeze: this task's files and behavior only; no config, GSD, unrelated shipment/stash or harness-policy edits\n"
        )
        notes = (
            "Operator said \"apply the restructure with both fixes\" on 2027-01-02 UTC: accepts the ADVISORY result "
            "and authorizes staging amendment, not line-by-line plan reading, claim, implementation or Ship.\n"
            "OP1 is performed by PR #687, pinning v1.14.0. This task does not repeat setup.\n"
            "Native/cross-compile verification and all observed compile/RED/GREEN are Ship-owned.\n"
            "Use contained disposable fixtures under already-ignored workspace logs; no shared mutable globals, "
            "parallel tests, TestMain, new skips or policy weakening.\n"
            "No red-deliverable or covered-by route. Ordinary tasks enter needs-harness and drive their own RED GREEN.\n"
            "Declaration AST harness precedes its inert non-I/O declaration; no stub is scaffolded ahead of that harness. "
            "Dependent behavior harnesses land in later waves.\n"
            "Code tasks own their declared test surface; build-feature must not weaken its specification.\n"
            "Before every harness/deliverable commit run go vet ./... and constitutional lint/format gates. "
            "Typed compile-time blank references keep private declarations statically used without I/O wiring.\n"
            + ("" if kind in ("docs-only", "verification-only") else
               "Expected compile and scoped command:\n\n```text\n" + command + "\n```\n")
        )
        if kind in ("docs-only", "verification-only"):
            reason = "New content-verified recovery/bootstrap runbooks only" if kind == "docs-only" else "New current-source GREEN guards and independently bound startup evidence only"
            notes += (
                "\n<!-- BEGIN:harness-exemption-contract -->\n\n```text\n"
                f"harness_exemption_class: {kind}\n"
                f"harness_exemption_reason: {reason}\n"
                "harness_owner: none\n"
                f"exempt_verification_command: {command}\n"
                "exempt_precondition: must-fail-before-deliverable\n```\n\n"
                "<!-- END:harness-exemption-contract -->\n"
                "Closed exempt set is exactly {002.023-T,002.024-T}. Missing new deliverables must fail pre-work. "
                "Nonempty class-bounded delta and exact final marker are required; no source/config change.\n"
                "After creating only the two named new files, use git add --intent-to-add -- <those exact files> "
                "before the working-tree delta gate. This does not commit or stage their content; full staging/Commit "
                "remain after all quality gates. It makes new files visible to the prescribed P-002.4 diff. "
                "If unsupported, halt and report the reachable untracked-delta harness defect; no waiver.\n"
            )
        if unit == 8:
            guard = scoped(19, "./internal/core", "^TestU228U19_EmptyMigrationCreatesNoState$")
            notes += (
                "\n<!-- BEGIN:green-regression-contract -->\n\n```json\n"
                + json.dumps({"green_regression_cmds": [guard]}, indent=2)
                + "\n```\n\n<!-- END:green-regression-contract -->\n"
            )
        if unit in (4, 18):
            notes += "\nOP2 performed: Orchestrator verified ext4 at 2027-01-02T08:22:22Z, 0600/0400 permission readback and directory fsync; separately verified a Linux core test binary runs from this workspace. Stage only rechecked findmnt, not those tests. Backing image logs/posix-fixtures.img is gitignored; mount is not persistent across WSL stop/Windows restart. Before every native run detect it with the exact findmnt guard. If lost/unqualified, halt POSIX_FIXTURE_FS_UNQUALIFIED and ask operator softwaresalt to restore; Stage/Ship must not mount, alter or delete the image/fixtures. Windows Go cross-compiles fresh GUID binaries; no /tmp fallback, skip or simulated native proof. U18 requires both hosts.\n"
        body = (
            "## Description\n\n<!-- BEGIN:description -->\n" + description + "<!-- END:description -->\n\n"
            "## Acceptance Criteria\n\n<!-- BEGIN:acceptance-criteria -->\n" + acceptance + "\n<!-- END:acceptance-criteria -->\n\n"
            "## Implementation Notes\n\n<!-- BEGIN:implementation-notes -->\n" + notes + "<!-- END:implementation-notes -->\n"
        )
        units.append(dict(id=item, unit=unit, title=title, files=files.split("; "), kind=kind, wave=int(wave),
                          dependencies=dependencies, names=names, command=command, labels=labels, body=body))
    return plan, units


def validate(units):
    assert len(units) == 22
    assert len({u["id"] for u in units}) == 22
    ids = {u["id"] for u in units}
    remaining = {u["id"]: set(u["dependencies"]) for u in units}
    waves, done = [], set()
    while remaining:
        ready = sorted(k for k, v in remaining.items() if v <= done)
        assert ready, f"Cycle or external edge: {remaining}"
        waves.append(ready)
        done.update(ready)
        remaining = {k: v for k, v in remaining.items() if k not in ready}
    for u in units:
        assert u["id"] not in RETIRED
        assert len(u["files"]) <= 2 and len(u["names"]) <= 3
        assert u["dependencies"] == sorted(set(u["dependencies"]))
        assert set(u["dependencies"]) <= ids
        assert u["wave"] == next(i for i, w in enumerate(waves, 1) if u["id"] in w)
        assert "BEGIN:red-deliverable-contract" not in u["body"]
        assert "harness_exemption_class: covered-by" not in u["body"]
        assert "harness-ready" not in u["labels"]
    print(json.dumps({"tasks": len(units), "manifest_members": 23,
                      "edges": sum(len(u["dependencies"]) for u in units), "waves": waves,
                      "retired": RETIRED}, indent=2))


def apply(plan, units):
    final = plan.rsplit("## Plan Review", 1)[-1]
    passed = re.search(r"(?m)^decision: PASS$", final)
    accepted = re.search(r"(?m)^decision: ADVISORY$", final) and re.search(r"(?m)^operator_authorization: approved$", final)
    assert passed or accepted, "Live amendment requires PASS or explicitly accepted ADVISORY"
    assert re.search(r"(?m)^dispatch_mode: (multi-agent-dispatch|single-agent-declared-degradation)$", final)
    current = cli("get", "228-S", "--format", "json", get_json=True)
    assert current["status"] == "queued"
    expected_original = {"002-C"} | {f"002.{i:03d}-T" for i in range(8, 35)}
    assert set(current["custom_fields"]["items"]) == expected_original
    parent = cli("get", "002-C", "--format", "json", get_json=True)
    assert parent["artifact_type"] == "chore" and parent["status"] == "queued"
    originals = {}
    for i in range(8, 35):
        item = f"002.{i:03d}-T"
        old = cli("get", item, "--format", "json", get_json=True)
        assert old["id"] == item and old["artifact_type"] == "task" and old["status"] == "queued" and old["parent_id"] == "002-C"
        assert set(old.get("dependencies", [])) <= expected_original - {"002-C"}
        originals[item] = old
    targets = ",".join("'" + item + "'" for item in RETIRED)
    rows = cli("query", "SELECT COUNT(*) AS active_linked FROM stash_links sl "
               "JOIN stash_entries se ON se.stash_id=sl.stash_id WHERE sl.item_id IN (" +
               targets + ") AND se.state='active'", get_json=True)
    assert rows == [{"active_linked": 0}], "Archive would mutate active linked stash; halt"
    # Preserve each retired item's original evidence and record the operator-bound absorption.
    for item, reason in RETIRED.items():
        cli("comment", "add", item, "--actor", "stage", "--comment",
            "ADMINISTRATIVE RETIREMENT ONLY: brief active status is solely the permitted transition path to abandoned; "
            "no implementation work started and no shipment was claimed. " + reason)
        cli("shipment", "remove", "228-S", item, "--reason", reason)
    # Remove the old entire internal graph through governed operations, then add exactly the reviewed graph.
    for i in range(8, 35):
        item = f"002.{i:03d}-T"
        old = originals[item]
        for dep in old.get("dependencies", []):
            cli("dep", "remove", item, dep)
    for u in units:
        cli("update", u["id"], "--title", u["title"], "--description", u["body"], "--labels", ",".join(u["labels"]))
        cli("update", u["id"], "--complexity", "medium", "--complexity-source", "agent",
            "--complexity-ruleset-version", "stage-228-restructure-v1")
        for dep in u["dependencies"]:
            cli("dep", "add", u["id"], dep, "--type", "blocks")
    protected = [cli("get", i, "--format", "json", get_json=True) for i in ("002-C", "228-S")]
    for item in RETIRED:
        for state in ("active", "abandoned"):
            cli("move", item, "--status", state)
            for baseline in protected:
                observed = cli("get", baseline["id"], "--format", "json", get_json=True)
                for key in ("status", "body", "labels", "dependencies", "custom_fields"):
                    assert baseline.get(key) == observed.get(key), "Unexpected protected-item side effect"
        cli("archive", item)
        archived = cli("get", item, "--format", "json", get_json=True)
        assert archived["status"] == "archived" and archived["archived_status"] == "abandoned"
        for baseline in protected:
            observed = cli("get", baseline["id"], "--format", "json", get_json=True)
            for key in ("status", "body", "labels", "dependencies", "custom_fields"):
                assert baseline.get(key) == observed.get(key), "Unexpected protected-item side effect"
    order = ["002-C"] + [u["id"] for u in sorted(units, key=lambda u: (u["wave"], u["id"]))]
    cli("shipment", "reorder", "228-S", "--items", ",".join(order))
    cli("update", "002-C", "--description",
        "Cover only 7506CAF8/02C82A03; decision " + SOURCE + "; live plan " + PLAN +
        ". Restructured 228-S has 22 bounded tasks, zero red deliverables/covered-by and two closed exemptions "
        "(002.023-T verification-only,002.024-T docs-only). OP1 performed by PR #687, pins v1.14.0. "
        "Operator accepted ADVISORY and authorized this staging amendment with both runbook fixes; not line-by-line reading or claim authority. "
        "OP2 ext4/mode/fsync verified by Orchestrator at 2027-01-02T08:22:22Z; volatile mount restored only by operator if lost. "
        "Required human reading of both runbooks in implementation PR remains a before-merge/release condition. "
        "Five superseded children archived as abandoned with traceability; administrative active was not implementation. "
        "Ship must honor 20-task session limit and normal same-shipment recovery. "
        "Orchestrator owns source Docline/Markdown validation and administrative integration. "
        "No held shipment/config/harness/GSD/stash scope.")
    cli("update", "228-S", "--description",
        "Queued bounded restructure of 002-C; live plan " + PLAN + "; source " + SOURCE +
        ". Parent-first exact 22-task manifest; 13 dependency waves; zero red-deliverable mapping. "
        "Only 002.023-T/002.024-T are harness-exempt. Ordinary code/declaration tasks use test-first "
        "harness-surface:harness-architect; no initial harness-ready claim. OP1 performed by PR #687. "
        "Operator accepted ADVISORY for Stage amendment, not line-by-line reading or Ship authority. "
        "OP2 performed by operator and verified by Orchestrator; recheck mount before native runs and ask operator to restore if lost. "
        "Record actual human reading of both runbooks in implementation PR before merge/release. "
        "20-task Ship session limit requires governed pause/resume; no automatic resumption. "
        "Verify current-source startup/recipe and full strict-audit residuals without configuration mutation. "
        "Prior amendment history is historical in docs/memory/2027-01-02/stage-228-superseded-plan.md.")
    print("AMENDMENT_APPLIED", order)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--preview", action="store_true")
    parser.add_argument("--commands", action="store_true")
    parser.add_argument("--apply", action="store_true")
    options = parser.parse_args()
    document, candidates = projection()
    validate(candidates)
    if options.preview:
        print(json.dumps(candidates, indent=2))
    if options.commands:
        print(json.dumps([u["command"] for u in candidates] +
                         [scoped(19, "./internal/core", "^TestU228U19_EmptyMigrationCreatesNoState$")]))
    if options.apply:
        apply(document, candidates)
```
