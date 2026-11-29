KRKR2 DESKTOP WINDOWS PROTOTYPE — SOURCE BUILD KIT
=================================================
This is a source patch and build recipe, NOT a compiled emulator. The Windows
C++ build and visual tests have not been performed in the assistant environment.
Upstream: https://github.com/2468785842/krkr2
Pinned source revision: 6542a12 (matches the previously supplied build reference).

QUICK START — compile on GitHub Actions, not on your own PC
1. Extract this kit into an empty folder (not the game folder).
2. Install Git and GitHub CLI if absent (the BAT tells you the commands).
3. Run Build_On_GitHub.bat and choose PUBLIC or PRIVATE; authenticate to GitHub
   if necessary. The script creates a new repository containing only kit source.
   If you choose public, the source is public. Private Windows runner usage can
   use your quota and incur charges if your account allows it.
4. Open the repo's Actions tab. The push starts the build; if it does not,
   manually select the workflow and Run workflow. It clones upstream, applies
   the patch, uses the upstream MSVC/vcpkg CMake preset, runs the existing
   Cocos tests, embeds the DPI manifest, and bundles the new executable.
5. If the workflow passes, download the KrKr2-Desktop-Installer artifact,
   extract, run Install_KrKr2_Desktop.exe, choose your original EXE OR an
   existing launcher (e.g. spcm Modern.exe). It backs up the old files and
   retains the game EXE icon/name and current auto-resize behavior.
6. The installer removes only the exact '~ DPIUNAWARE' registry value previously
   added by the kit for the installed runtime. No new DPI override is written.
   If you have additional custom compatibility settings, remove them yourself.

CHANGES IN THE SOURCE PATCH
- Native Win32 menu bar mirrors the active game's MenuItem tree; captions,
  nested menus, visible/enabled/checked/radio states, and original callbacks.
  No hard-coded or fake save/load actions; original game controls are reused.
  The original emulator overlay remains as a fallback for settings/fullscreen.
- Desktop font/row sizes use DPI and render scale; compact checkbox/submenu icons;
  calculated row heights are propagated to the vertical widget layout.
- Native per-monitor-v2 DPI process setting and manifest, not DPI virtualization.
  GLFW/Cocos remains responsible for viewport and WM_DPICHANGED processing.
- Runtime remains portable. The previous launcher window-enlarge behavior is
  preserved; installer does not edit game scripts or saves.

VALIDATION REQUIRED (not performed here)
- At 100%, 150%, 200% Windows scaling, verify menu sizes and hit targets.
- Move window between different-DPI monitors; resize and maximize, check game
  image and mouse coordinates, reopen settings. Cocos forms already open at
  a DPI transition may need reopening; this patch is not a complete DPI audit.
- Exercise original save, load, volume, text, disabled menu items and checkmarks.
- Exercise fullscreen/borderless, multiple logical windows, modal forms and exit.
- Confirm correct title/menu/viewport on SPCM and another KAG game.
- A passing compilation and upstream tests do NOT validate this new Win32 menu.
  If build fails, keep the existing runtime; share the failing workflow log.

LICENSE: retain upstream MIT license and bundled third-party notices. This kit
includes source edits and launcher source; no game files or uploaded binary.
