#pragma once
// Included in MainScene.cpp, after engine headers. Windows desktop only.
#include <windows.h>
#include <string>
#include <vector>
#include <utility>
#include <cstdint>
#include <cstdio>
#include "MenuItemIntf.h"

iTJSDispatch2 *TVPGetMenuDispatch(tTVInteger hWnd);

namespace krkr_desktop_menu {
struct Entry {
    std::vector<size_t> path;
    std::string caption;
    std::uintptr_t identity = 0;
    bool enabled = false, checked = false, radio = false, separator = false;
    std::vector<Entry> children;
    bool operator==(const Entry &o) const {
        return path == o.path && caption == o.caption && identity == o.identity &&
            enabled == o.enabled && checked == o.checked && radio == o.radio &&
            separator == o.separator && children == o.children;
    }
};
struct State {
    HWND hwnd = nullptr;
    WNDPROC previous = nullptr;
    HMENU bar = nullptr;
    bool tracking = false, sizing = false, blocked = false, dispatching = false;
    bool dirty = true;
    std::uintptr_t root = 0;
    std::vector<Entry> tree, commands;
    std::vector<Entry> pending;
};
inline State &state() { static State s; return s; }
inline tTJSNI_MenuItem *activeRoot() {
    auto *win = TVPWindowLayer::TVPGetActiveWindow();
    if(!win) return nullptr;
    auto *obj = TVPGetMenuDispatch(reinterpret_cast<tjs_intptr_t>(win));
    if(!obj) return nullptr;
    tTJSNI_MenuItem *menu = nullptr;
    obj->NativeInstanceSupport(TJS_NIS_GETINSTANCE, tTJSNC_MenuItem::ClassID,
                               reinterpret_cast<iTJSNativeInstance **>(&menu));
    return menu;
}
inline std::wstring wide(const std::string &s) {
    if(s.empty()) return {};
    int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()), nullptr, 0);
    if(n <= 0) return {};
    std::wstring w(static_cast<size_t>(n), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()), w.data(), n);
    return w;
}
inline std::vector<Entry> snapshot(tTJSNI_MenuItem *parent, std::vector<size_t> path,
                                   bool enabled, unsigned depth = 0) {
    std::vector<Entry> result;
    if(!parent || depth > 24) return result;
    const auto &children = parent->GetChildren();
    for(size_t i = 0; i < children.size(); ++i) {
        auto *item = static_cast<tTJSNI_MenuItem *>(children.at(i));
        if(!item || !item->GetVisible()) continue;
        ttstr caption;
        item->GetCaption(caption);
        if(caption.IsEmpty() || caption == TJS_W("+")) continue;
        Entry e;
        e.path = path;
        e.path.push_back(i);
        e.caption = caption.AsStdString();
        e.identity = reinterpret_cast<std::uintptr_t>(item);
        e.enabled = enabled && item->GetEnabled();
        e.checked = item->GetChecked();
        e.radio = item->GetRadio();
        e.separator = caption == TJS_W("-");
        if(depth == 0 && e.separator) continue;
        e.children = snapshot(item, e.path, e.enabled, depth + 1);
        // A submenu containing only invisible children is not an actionable leaf.
        if(!item->GetChildren().empty() && e.children.empty()) e.enabled = false;
        result.push_back(std::move(e));
    }
    return result;
}
inline constexpr UINT firstId = 0x4000;
inline constexpr UINT maxId = 0xEFFF;
inline bool appendTree(HMENU menu, const std::vector<Entry> &entries,
                       std::vector<Entry> &commands, bool top = false) {
    for(const auto &e : entries) {
        if(e.separator) { if(!top && !AppendMenuW(menu, MF_SEPARATOR, 0, nullptr)) return false; continue; }
        const auto text = wide(e.caption);
        UINT flags = MF_STRING | (e.enabled ? MF_ENABLED : MF_GRAYED);
        if(!e.children.empty()) {
            HMENU popup = CreatePopupMenu();
            if(!popup) return false;
            if(!appendTree(popup, e.children, commands) ||
               !AppendMenuW(menu, flags | MF_POPUP, reinterpret_cast<UINT_PTR>(popup), text.c_str())) {
                DestroyMenu(popup);
                return false;
            }
        } else {
            if(commands.size() > maxId - firstId) return false;
            UINT id = firstId + static_cast<UINT>(commands.size());
            if(!AppendMenuW(menu, flags | (e.checked ? MF_CHECKED : MF_UNCHECKED), id, text.c_str())) return false;
            commands.push_back(e);
            if(e.radio) {
                MENUITEMINFOW info{}; info.cbSize = sizeof(info); info.fMask = MIIM_FTYPE;
                info.fType = MFT_STRING | MFT_RADIOCHECK;
                SetMenuItemInfoW(menu, id, FALSE, &info);
            }
        }
    }
    return true;
}
inline LRESULT CALLBACK windowProc(HWND hwnd, UINT message, WPARAM w, LPARAM l) {
    auto &s = state();
    auto previous = s.previous;
    if(message == WM_ENTERMENULOOP) s.tracking = true;
    if(message == WM_EXITMENULOOP) s.tracking = false;
    if(message == WM_ENTERSIZEMOVE) s.sizing = true;
    if(message == WM_EXITSIZEMOVE) s.sizing = false;
    if(message == WM_GETMINMAXINFO) {
        LRESULT result = previous ? CallWindowProcW(previous, hwnd, message, w, l)
                                  : DefWindowProcW(hwnd, message, w, l);
        auto *limits = reinterpret_cast<MINMAXINFO *>(l);
        if(limits) {
            if(limits->ptMinTrackSize.x < 420) limits->ptMinTrackSize.x = 420;
            if(limits->ptMinTrackSize.y < 320) limits->ptMinTrackSize.y = 320;
        }
        return result;
    }
    if(message == WM_COMMAND && l == 0 && HIWORD(w) == 0) {
        UINT id = LOWORD(w);
        if(id >= firstId && id - firstId < s.commands.size()) {
            // Queue, don't execute game code from inside the OS callback.
            const auto &entry = s.commands[id - firstId];
            if(entry.enabled && !s.blocked && !s.dispatching) s.pending.push_back(entry);
            return 0;
        }
    }
    // Let GLFW handle WM_DPICHANGED; avoid rebuilding the menu for a DPI change.
    if(message == WM_NCDESTROY) {
        SetWindowLongPtrW(hwnd, GWLP_WNDPROC, reinterpret_cast<LONG_PTR>(previous));
        // Windows destroys the attached menu when the host is destroyed.
        s = State{};
    }
    return previous ? CallWindowProcW(previous, hwnd, message, w, l)
                    : DefWindowProcW(hwnd, message, w, l);
}
inline void dispatch(tTJSNI_MenuItem *root, const Entry &entry) {
    if(!root || !root->GetEnabled() || !root->GetVisible()) return;
    auto *item = root;
    for(auto i : entry.path) {
        const auto &c = item->GetChildren();
        if(i >= c.size()) return;
        item = static_cast<tTJSNI_MenuItem *>(c.at(i));
        if(!item || !item->GetVisible() || !item->GetEnabled()) return;
    }
    ttstr cap;
    item->GetCaption(cap);
    if(reinterpret_cast<std::uintptr_t>(item) != entry.identity || cap.AsStdString() != entry.caption ||
        !item->GetChildren().empty()) return;
    item->OnClick();
}
inline void update(HWND hwnd, bool allowCommands) {
    if(!hwnd || !IsWindow(hwnd)) return;
    auto &s = state();
    if(s.hwnd != hwnd) {
        if(s.hwnd && IsWindow(s.hwnd)) return; // one Cocos host window
        SetLastError(0);
        auto previous = reinterpret_cast<WNDPROC>(SetWindowLongPtrW(hwnd, GWLP_WNDPROC,
                                  reinterpret_cast<LONG_PTR>(&windowProc)));
        if(!previous) return;
        s.hwnd = hwnd; s.previous = previous; s.dirty = true;
    }
    if(s.tracking || s.sizing) return;
    // Keep the same bar attached during modal windows or emulator forms.
    // Detaching it changes the Win32 client height and invalidates hit targets.
    if(!allowCommands || s.dispatching) {
        s.pending.clear();
        if(s.bar && !s.blocked) {
            for(int i = 0; i < GetMenuItemCount(s.bar); ++i)
                EnableMenuItem(s.bar, i, MF_BYPOSITION | MF_GRAYED);
            s.blocked = true;
            DrawMenuBar(hwnd);
        }
        return;
    }
    auto *root = activeRoot();
    auto rootId = reinterpret_cast<std::uintptr_t>(root);
    auto pending = std::move(s.pending); s.pending.clear();
    if(rootId == s.root && !pending.empty() && !s.blocked) {
        // Use the application's user-message queue, like the upstream Exit button.
        const Entry entry = pending.front();
        s.dispatching = true;
        if(s.bar && !s.blocked) {
            for(int i = 0; i < GetMenuItemCount(s.bar); ++i)
                EnableMenuItem(s.bar, i, MF_BYPOSITION | MF_GRAYED);
            s.blocked = true;
            DrawMenuBar(hwnd);
        }
        std::fputs("Desktop r2: menu queued\n", stderr); std::fflush(stderr);
        ::Application->PostUserMessage([entry, rootId]() {
            struct Reset { ~Reset() { state().dispatching = false; } } reset;
            auto *layer = TVPWindowLayer::_currentWindowLayer;
            if(!layer || layer->in_mode_) return;
            auto *current = activeRoot();
            if(reinterpret_cast<std::uintptr_t>(current) == rootId) {
                std::fputs("Desktop r2: menu dispatched\n", stderr); std::fflush(stderr);
                dispatch(current, entry);
                std::fputs("Desktop r2: menu returned\n", stderr); std::fflush(stderr);
            }
        });
        return;
    }
    // Some games switch to a dialog window with no menu. Retain the last bar
    // disabled until the original window becomes active again.
    const auto style = GetWindowLongPtrW(hwnd, GWL_STYLE);
    if(!(style & WS_CAPTION)) return;
    std::vector<Entry> tree;
    if(root && root->GetVisible()) tree = snapshot(root, {}, root->GetEnabled());
    if(tree.empty() && s.bar) {
        if(!s.blocked) {
            for(int i = 0; i < GetMenuItemCount(s.bar); ++i)
                EnableMenuItem(s.bar, i, MF_BYPOSITION | MF_GRAYED);
            s.blocked = true; DrawMenuBar(hwnd);
        }
        return;
    }
    if(!s.dirty && rootId == s.root && tree == s.tree && GetMenu(hwnd) == s.bar) {
        if(s.blocked && s.bar) {
            for(size_t i = 0; i < s.tree.size(); ++i)
                EnableMenuItem(s.bar, static_cast<UINT>(i), MF_BYPOSITION |
                    (s.tree[i].enabled ? MF_ENABLED : MF_GRAYED));
            s.blocked = false; DrawMenuBar(hwnd);
        }
        return;
    }
    HMENU next = tree.empty() ? nullptr : CreateMenu();
    std::vector<Entry> commands;
    if(!tree.empty() && (!next || !appendTree(next, tree, commands, true))) {
        if(next) DestroyMenu(next);
        return;
    }
    if(!SetMenu(hwnd, next)) { if(next) DestroyMenu(next); return; }
    if(s.bar) DestroyMenu(s.bar);
    s.bar = next; s.commands = std::move(commands); s.tree = std::move(tree);
    s.root = rootId; s.dirty = false; s.blocked = false;
    DrawMenuBar(hwnd);
}
} // namespace krkr_desktop_menu
