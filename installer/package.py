"""Create a payload from the freshly built emulator and the launcher."""
import pathlib, sys, zipfile
runtime,launcher,out=map(pathlib.Path,sys.argv[1:4])
assert (runtime/'krkr2.exe').is_file(),runtime
assert (runtime/'Resources').is_dir(),runtime
assert launcher.is_file(),launcher
with zipfile.ZipFile(out,'w',zipfile.ZIP_DEFLATED,compresslevel=6) as z:
    for p in sorted(runtime.rglob('*')):
        if p.is_file() and p.suffix.lower() not in {'.ilk','.pdb','.lib','.exp'}:
            z.write(p,p.relative_to(runtime).as_posix())
    z.write(launcher,'__launcher.exe')
with zipfile.ZipFile(out) as z:
    assert z.testzip() is None
    assert 'krkr2.exe' in z.namelist() and '__launcher.exe' in z.namelist()
print('Payload verified:',out.stat().st_size,'bytes')
