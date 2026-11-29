"""Apply the desktop prototype to upstream commit 6542a12 (fail closed)."""
from pathlib import Path
import sys, re, shutil
root=Path(sys.argv[1]).resolve()
patch=Path(__file__).resolve().parent
files={}
def read(rel):
    return files.setdefault(rel,(root/rel).read_text(encoding='utf-8-sig'))
def replace(rel,old,new):
    s=read(rel)
    if s.count(old)!=1: raise RuntimeError(f'{rel}: expected one occurrence of {old!r}, found {s.count(old)}')
    files[rel]=s.replace(old,new,1)
layout='cpp/core/environ/ui/csd/CsdUILayout.h'
replace(layout,'#include <cocos/ui/CocosGUI.h>', '#include <cocos/ui/CocosGUI.h>\n#include <algorithm>')
replace(layout,'return static_cast<int>(relWx(designFont, canvasW) + 0.5f);', '''#ifdef _WIN32
            return (std::max)(1, static_cast<int>(relWx(designFont, canvasW) * scale + 0.5f));
#else
            return static_cast<int>(relWx(designFont, canvasW) + 0.5f);
#endif''')
replace(layout,'return relWx(designRowH, canvasW);','''#ifdef _WIN32
            return relWx(designRowH, canvasW) * scale;
#else
            return relWx(designRowH, canvasW);
#endif''')
widgets='cpp/core/environ/ui/csd/CsdUIWidgets.cpp'
s=read(widgets)
# Factories were using ctx.relHy against a zero-height input, even after computing row height.
# Keep width for full row hit targets; populate the computed height before vertical layout.
s,n=re.subn(r'(const float (rowH|itemH) = ctx\.rowH\([^;]+\);)',r'\1\n#ifdef _WIN32\n        if(ctx.size.height <= 0.f) ctx.size.height = \2;\n#endif',s)
if n<7: raise RuntimeError(f'Only {n} row factories matched')
files[widgets]=s
for var in ('boxSide','iconSide'):
    replace(widgets,f'const float {var} = ctx.relWx(80, kCanvasComctrlW);',f'''#ifdef _WIN32
        const float {var} = (std::min)(ctx.relWx(80, kCanvasComctrlW) * scale, itemH * 0.83f);
#else
        const float {var} = ctx.relWx(80, kCanvasComctrlW);
#endif''')
scene='cpp/core/environ/cocos2d/MainScene.cpp'
replace(scene,'#include "TVPLog.h"','#include "TVPLog.h"\n#ifdef _WIN32\n#include "DesktopMenuWin.h"\n#include <algorithm>\n#endif')
replace(scene,'    ::Application->Run();\n', '''    ::Application->Run();
#ifdef _WIN32
    if(auto view = Director::getInstance()->getOpenGLView()) {
        // Do not invoke script menu commands while a Cocos form is active.
        if(_gameMenu && UINode)
            krkr_desktop_menu::update(view->getWin32Window(),
                UINode->getChildrenCount() == 0 && !TVPWindowLayer::_windowMgrOverlay);
    }
#endif
''')
replace(scene,'    return 0.35f;', '''    // Aim for 20 device-independent pixels, not a fraction of window width.
    UINT dpi = 96;
    HWND hwnd = glview->getWin32Window();
    if(hwnd) {
        using GetDpiForWindowFn = UINT (WINAPI *)(HWND);
        auto fn = reinterpret_cast<GetDpiForWindowFn>(GetProcAddress(GetModuleHandleW(L"user32.dll"), "GetDpiForWindow"));
        if(fn) { const UINT v = fn(hwnd); if(v) dpi = v; }
    }
    const float width = designSize.width;
    const float pixelScale = (std::max)(0.01f, glview->getScaleX());
    const float nominal = (std::max)(1.f, 64.f * width / 640.f * pixelScale);
    return (std::max)(0.025f, (std::min)(1.f, (20.f * dpi / 96.f) / nominal));''')
replace(scene,'    static float uiscale = _getUIScale();\n    return uiscale;','''#ifdef _WIN32
    return _getUIScale();
#else
    static float uiscale = _getUIScale();
    return uiscale;
#endif''')
main='platforms/windows/main.cpp'
replace(main,'    UNREFERENCED_PARAMETER(hPrevInstance);','''    // Explicit process DPI awareness, before creating the Cocos/GLFW window.
    // The manifest sets the same context; a second call can legitimately fail.
    using SetDpiContext = BOOL (WINAPI *)(HANDLE);
    auto dpiContext = reinterpret_cast<SetDpiContext>(GetProcAddress(
        GetModuleHandleW(L"user32.dll"), "SetProcessDpiAwarenessContext"));
    if(dpiContext) dpiContext(reinterpret_cast<HANDLE>(static_cast<INT_PTR>(-4)));
    else SetProcessDPIAware();
    UNREFERENCED_PARAMETER(hPrevInstance);''')
# Use original Cocos startup size; the portable launcher already has a working enlarge/center step.
for rel,text in files.items():
    (root/rel).write_text(text,encoding='utf-8',newline='\n')
shutil.copyfile(patch/'DesktopMenuWin.h',root/'cpp/core/environ/cocos2d/DesktopMenuWin.h')
print(f'Patched {len(files)} source files and added native menu implementation ({n} row factories).')
