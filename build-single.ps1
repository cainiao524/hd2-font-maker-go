param([string]$Go, [string]$UcrtBin='C:\msys64\ucrt64\bin', [string]$WinRes, [int]$Jobs=4, [switch]$Test)
# All downloads, archives, object files and overlays below are build-time only.
$ErrorActionPreference='Stop'
$root=$PSScriptRoot; $native=Join-Path $root 'native_go'; $tp=Join-Path $native 'third_party';$build=Join-Path $native 'build';$dist=Join-Path $root 'dist'
if (!(Test-Path -LiteralPath (Join-Path $UcrtBin 'g++.exe'))) {throw 'Install the MSYS2 UCRT64 GCC, CMake and Ninja tools for this source build.'}
$env:Path="$UcrtBin;$env:Path";$env:CC= (Join-Path $UcrtBin 'gcc.exe');$env:CXX=(Join-Path $UcrtBin 'g++.exe');$env:CGO_ENABLED='1';$env:GOTOOLCHAIN='local'
if (!$env:GOPATH) { $env:GOPATH=Join-Path $root '.toolchains/gopath' }
if (!$env:GOCACHE) { $env:GOCACHE=Join-Path $root '.toolchains/gocache' }
if(!$Go){$Go=Join-Path $root '.toolchains/go1.27.4/go/bin/go.exe';if(!(Test-Path -LiteralPath $Go)){$Go=(Get-Command go.exe).Source}}
if(!$WinRes){$WinRes=Join-Path $env:GOPATH 'bin/go-winres.exe';if(!(Test-Path -LiteralPath $WinRes)){$WinRes=(Get-Command go-winres.exe).Source}}
New-Item -ItemType Directory -Force -Path $tp,$build,$dist | Out-Null
function Source([string]$File,[string]$URL,[string]$Hash,[string]$Check){
    $archive=Join-Path $tp $File
    if(!(Test-Path -LiteralPath $archive) -or (Get-FileHash -LiteralPath $archive).Hash -ne $Hash){
        & curl.exe -fLsS --retry 3 --output $archive $URL
        if($LASTEXITCODE -or (Get-FileHash -LiteralPath $archive).Hash -ne $Hash){throw "Source checksum failed: $File"}
    }
    if(!(Test-Path -LiteralPath (Join-Path $tp $Check))){& tar.exe -xf $archive -C $tp;if($LASTEXITCODE){throw "Cannot extract build source $File"}}
}
$hb='c7a7457b7385f33178e8cf87615ca077a810bbe7';$ms='1874bcf7d9624ccc85b4bc9a85d78116f690f35b'
Source 'static-hb.tar.gz' "https://codeload.github.com/harfbuzz/harfbuzz/tar.gz/$hb" '10dcea60bd85ff219490d55525630650ac8c57044c4efdc878162f286451775b' "harfbuzz-$hb/src/hb.h"
Source 'skia-pathops-0.9.2.tar.gz' 'https://files.pythonhosted.org/packages/4a/f6/ab37d6fa21f25965d4ad059745c76f13ddfb92a2c06a842a42ad77961c24/skia_pathops-0.9.2.tar.gz' '4b6d8459f6f4a69282cb26fca0c2bb0b321cc58a9bf9cc6579a52a391edc0319' 'skia_pathops-0.9.2/src/cpp/skia-builder/skia/src/core/SkStroke.cpp'
Source 'msdf-atlas-v1.4.tar.gz' 'https://codeload.github.com/Chlumsky/msdf-atlas-gen/tar.gz/refs/tags/v1.4' '57db9548b30905b18640ceab5011144e9d362f33a53748bef6be53dd743c9992' 'msdf-atlas-gen-1.4/msdf-atlas-gen/TightAtlasPacker.cpp'
Source 'msdfgen-pinned.tar.gz' "https://codeload.github.com/Chlumsky/msdfgen/tar.gz/$ms" 'cef1f49b755427371fe3416a1a8ec8fc4632d44f30a034b0e887ccae72d46fc8' "msdfgen-$ms/ext/import-font.cpp"
Source 'freetype-2.13.3.tar.xz' 'https://download.savannah.gnu.org/releases/freetype/freetype-2.13.3.tar.xz' '0550350666d427c74daeb85d5ac7bb353acba5f76956395995311a9c6f063289' 'freetype-2.13.3/src/base/ftbase.c'
$hbuild=Join-Path $build 'single-hb';$abuild=Join-Path $build 'single-atlas';$c=Join-Path $UcrtBin 'cmake.exe';$nj=(Join-Path $UcrtBin 'ninja.exe').Replace('\','/')
& $c -S "$native/native/harfbuzz" -B $hbuild -G Ninja "-DCMAKE_MAKE_PROGRAM=$nj" '-DHD2_STATIC=ON' '-DCMAKE_BUILD_TYPE=Release' '-DCMAKE_CXX_FLAGS_RELEASE=-O2 -DNDEBUG -Wa,-mbig-obj' "-DHARFBUZZ_SOURCE=$tp/harfbuzz-$hb";if($LASTEXITCODE){throw 'Configure HarfBuzz failed'}
& $c --build $hbuild --target hd2harfbuzz --parallel $Jobs;if($LASTEXITCODE){throw 'Build HarfBuzz failed'}
& $c -S "$native/native/standalone" -B $abuild -G Ninja "-DCMAKE_MAKE_PROGRAM=$nj" '-DCMAKE_BUILD_TYPE=Release' '-DCMAKE_CXX_FLAGS_RELEASE=-O2 -DNDEBUG -ffunction-sections -fdata-sections -Wa,-mbig-obj';if($LASTEXITCODE){throw 'Configure atlas failed'}
& $c --build $abuild --parallel $Jobs;if($LASTEXITCODE){throw 'Build Skia/atlas failed'}
# Apply DONTADDTORECENT to both native file pickers. On Save additionally use
# NOTESTFILECREATE: Windows must not create a probe file just to pick a name.
# Keep the shared MyGo module cache and the regular edition untouched.
Push-Location "$native/mygoapp"
try {
    $module=& $Go list -m -f '{{.Dir}}' github.com/egoist/mygo;if($LASTEXITCODE){throw 'Resolve MyGo failed'}
    $src=Join-Path $module 'internal/windows/dialog.go';$localMygo=Join-Path $build 'mygo-single-v0.9.1'; $modfile=Join-Path $build 'single-ui.mod';$utf8=[Text.UTF8Encoding]::new($false)
    if((Get-FileHash -LiteralPath $src).Hash -ne '595C560166E0A929AAF4EB75C6B6DB3E5982660C73BA47DD9570EA1D1BB97BA2'){throw 'Unexpected MyGo v0.9.1 dialog source; review the no-write flags'}
    $text=[IO.File]::ReadAllText($src).Replace('uint32(fosForceFileSystem | fosPathMustExist)', 'uint32(0x02000000 | fosForceFileSystem | fosPathMustExist)').Replace('uint32(fosForceFileSystem | fosOverwritePrompt | fosPathMustExist)', 'uint32(0x02000000 | 0x00010000 | fosForceFileSystem | fosPathMustExist)');if(!(Test-Path -LiteralPath (Join-Path $localMygo 'go.mod'))){New-Item -ItemType Directory -Force -Path $localMygo|Out-Null;Get-ChildItem -LiteralPath $module -Force|ForEach-Object{Copy-Item -LiteralPath $_.FullName -Destination $localMygo -Recurse -Force}}
    $patched=Join-Path $localMygo 'internal/windows/dialog.go';(Get-Item -LiteralPath $patched).IsReadOnly=$false;[IO.File]::WriteAllText($patched,$text,$utf8)
    Copy-Item -LiteralPath 'go.mod' -Destination $modfile -Force;Copy-Item -LiteralPath 'go.sum' -Destination (Join-Path $build 'single-ui.sum') -Force
    & $Go mod edit "-modfile=$modfile" '-replace=github.com/egoist/mygo=../build/mygo-single-v0.9.1';if($LASTEXITCODE){throw 'Prepare isolated UI module failed'}
    $a=$abuild.Replace('\','/');$h=$hbuild.Replace('\','/');$env:CGO_LDFLAGS="-static -Wl,--gc-sections -Wl,--start-group `"-L$a/lib`" `"-L$h`" `"-L$h/harfbuzz`" -lhdatlas -lhdgeom -lfreetype -lhd2harfbuzz -lharfbuzz-subset -lharfbuzz -lstdc++ -lwinpthread -Wl,--end-group"
    if ($Test) {
        $env:HD2_NATIVE_PIPELINE_TEST='1'
        & $Go test -count=1 -tags singleexe "-modfile=$modfile" ./...
        if ($LASTEXITCODE) { throw 'Single executable UI tests failed' }
        & $Go vet -tags singleexe "-modfile=$modfile" ./...
        if ($LASTEXITCODE) { throw 'Single executable UI static checks failed' }
        Push-Location $native
        try {
            & $Go test -count=1 -tags singleexe ./...
            if ($LASTEXITCODE) { throw 'Single executable core tests failed' }
            & $Go vet -tags singleexe ./...
            if ($LASTEXITCODE) { throw 'Single executable core static checks failed' }
        } finally { Pop-Location }
    }
    $out=Join-Path $dist 'HD2FontMaker.exe'
    & $Go build -tags singleexe "-modfile=$modfile" -trimpath -buildvcs=false -ldflags '-s -w -H=windowsgui -linkmode=external -extldflags=-static' -o $out ./cmd/hd2font-mygo;if($LASTEXITCODE){throw 'Single executable link failed'}
    & $WinRes patch --no-backup --in "$native/mygoapp/winres.json" $out;if($LASTEXITCODE){throw 'Executable resource version update failed'}
    Get-FileHash -LiteralPath $out
} finally {Pop-Location}
