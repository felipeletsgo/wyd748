# Compile the instrumented copies outside the release targets.
[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$project = (Resolve-Path "$PSScriptRoot/..").Path
$repository = (Resolve-Path "$project/../../..").Path
$app = Join-Path $project 'internal/app/scenes'
$work = (New-Item -ItemType Directory -Force (Join-Path $repository 'build/temporary/client-build/mounted-probes/native')).FullName

function Replace-Unique([string]$Text, [string]$Marker, [string]$Replacement) {
    if ($Text.Split($Marker, [StringSplitOptions]::None).Count -ne 2) { throw "Expected one marker: $Marker" }
    return $Text.Replace($Marker, $Replacement)
}
$entry = 'const wchar_t ClassName[] = L"WYD";'
$frame = 'TMScene* frameScene = m_pObjectManager ? m_pObjectManager->GetCurrentScene() : nullptr;'
$end = 'if (!frame.End(1)) return S_FALSE;'
$packet = 'auto pTarget = (TMHuman*)g_pObjectManager->GetHumanByID(pAttack->Dam[0].TargetID);'
$appText = Get-Content -LiteralPath (Join-Path $app 'NewApp.cpp') -Raw
$probe = Get-Content -LiteralPath "$PSScriptRoot/MountedCombatProbe.inl" -Raw
$appText = Replace-Unique $appText $entry "$probe`n$entry"
$appText = Replace-Unique $appText $frame "$frame`n    RunLocalGameplayProbe(frameScene);`n    RunCombatProbe(frameScene);"
$capture = @'
    if (CombatSnapshotDue()) SnapshotCombatProbe(m_pRenderDevice);
    if (!frame.End(1)) return S_FALSE;
'@
$appText = Replace-Unique $appText $end $capture
$netText = Get-Content -LiteralPath (Join-Path $app 'TMFieldSceneCombatPackets.cpp') -Raw
$netText = Replace-Unique $netText $packet @'
    auto pTarget = (TMHuman*)g_pObjectManager->GetHumanByID(pAttack->Dam[0].TargetID);
    void ObserveCombatProbe(int, unsigned, unsigned, int, int, TMHuman*);
    ObserveCombatProbe(pAttack->SkillIndex, pAttack->AttackerID, pAttack->Dam[0].TargetID,
        pAttack->Dam[0].Damage, pAttack->FlagLocal, m_pMyHuman);
'@
[IO.File]::WriteAllText((Join-Path $work 'CombatProbeApp.cpp'), $appText)
[IO.File]::WriteAllText((Join-Path $work 'CombatProbePackets.cpp'), $netText)
$targets = Join-Path $work 'CombatProbe.targets'
@'
<Project xmlns="http://schemas.microsoft.com/developer/msbuild/2003">
  <ItemGroup Condition="'$(MSBuildProjectName)' == 'TMProject748'">
    <ClCompile Remove="internal\app\scenes\NewApp.cpp;internal\app\scenes\TMFieldSceneCombatPackets.cpp" />
    <ClCompile Include="$(WydCombatProbeDirectory)\CombatProbeApp.cpp;$(WydCombatProbeDirectory)\CombatProbePackets.cpp">
      <AdditionalIncludeDirectories>$(MSBuildProjectDirectory)\internal\app\scenes;%(AdditionalIncludeDirectories)</AdditionalIncludeDirectories>
    </ClCompile>
  </ItemGroup>
</Project>
'@ | Set-Content -LiteralPath $targets
$finder = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio/Installer/vswhere.exe'
$msbuild = & $finder -latest -products '*' -requires Microsoft.Component.MSBuild -find 'MSBuild\Current\Bin\MSBuild.exe' | Select-Object -First 1
if (!$msbuild) { throw 'MSBuild not found.' }
$name = 'WYD-CombatProbe'
$properties = @(
    '/p:Configuration=Release', '/p:Platform=Win32', "/p:SolutionDir=$project\..\"
    '/p:BuildProjectReferences=false'
    "/p:WydCombatProbeDirectory=$work", "/p:ForceImportAfterCppTargets=$targets"
    "/p:TargetName=$name", "/p:OutDir=$work\bin\", "/p:IntDir=$work\obj\", "/p:TLogLocation=$work\obj\logs\"
)
& $msbuild "$project/TMProject748.vcxproj" /t:Build @properties /m /nologo /v:minimal
if ($LASTEXITCODE) { throw "Failed to build $name (exit $LASTEXITCODE)." }
Get-FileHash -LiteralPath "$work/bin/$name.exe"
