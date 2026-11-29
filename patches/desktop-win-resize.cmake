# Windows-only overlay source transformation for Cocos2d-x 3.17.2.
# Each anchor is checked for uniqueness; fail before compiling if it changes.
set(_desktop_source "${SOURCE_PATH}/cocos/platform/desktop/CCGLViewImpl-desktop.cpp")
file(READ "${_desktop_source}" _desktop_text)
string(REPLACE "\r\n" "\n" _desktop_text "${_desktop_text}")
set(_desktop_before "${_desktop_text}")
function(_desktop_replace_once old new marker)
    # vcpkg may reuse an already extracted directory; make this idempotent.
    string(FIND "${_desktop_text}" "${marker}" applied)
    if(NOT applied EQUAL -1)
        string(FIND "${_desktop_text}" "${new}" verified)
        if(verified EQUAL -1)
            message(FATAL_ERROR "Incomplete previous desktop edit: ${marker}")
        endif()
        return()
    endif()
    string(FIND "${_desktop_text}" "${old}" found)
    if(found EQUAL -1)
        message(FATAL_ERROR "Cocos desktop anchor missing: ${old}")
    endif()
    string(LENGTH "${old}" oldlen)
    math(EXPR after "${found} + ${oldlen}")
    string(SUBSTRING "${_desktop_text}" ${after} -1 tail)
    string(FIND "${tail}" "${old}" duplicate)
    if(NOT duplicate EQUAL -1)
        message(FATAL_ERROR "Cocos desktop anchor is ambiguous: ${old}")
    endif()
    string(REPLACE "${old}" "${new}" _desktop_text "${_desktop_text}")
    set(_desktop_text "${_desktop_text}" PARENT_SCOPE)
endfunction()
_desktop_replace_once([=[void GLViewImpl::onGLFWMouseCallBack(GLFWwindow* /*window*/, int button, int action, int /*modify*/)
{]=] [=[void GLViewImpl::onGLFWMouseCallBack(GLFWwindow* window, int button, int action, int /*modify*/)
{
#if (CC_TARGET_PLATFORM == CC_PLATFORM_WIN32)
    // KRKR_DESKTOP_CURSOR_R21
    double clientX = 0.0, clientY = 0.0;
    glfwGetCursorPos(window, &clientX, &clientY);
    _mouseX = static_cast<float>(clientX) / _frameZoomFactor;
    _mouseY = static_cast<float>(clientY) / _frameZoomFactor;
#endif]=] "KRKR_DESKTOP_CURSOR_R21")
_desktop_replace_once([=[void GLViewImpl::onGLFWframebuffersize(GLFWwindow* window, int w, int h)
{]=] [=[void GLViewImpl::onGLFWframebuffersize(GLFWwindow* window, int w, int h)
{
#if (CC_TARGET_PLATFORM == CC_PLATFORM_WIN32)
    // KRKR_DESKTOP_FRAMEBUFFER_R21
    // Do not run the Retina window resize heuristic on Windows.
    return;
#endif]=] "KRKR_DESKTOP_FRAMEBUFFER_R21")
# Only the exact statement is needed; surrounding blank lines are irrelevant.
_desktop_replace_once([=[setFrameSize(frameWidth, frameHeight);]=] [=[
#if (CC_TARGET_PLATFORM == CC_PLATFORM_WIN32)
        // KRKR_DESKTOP_WINDOWSIZE_R21
        GLView::setFrameSize(frameWidth, frameHeight);
#else
        setFrameSize(frameWidth, frameHeight);
#endif]=] "KRKR_DESKTOP_WINDOWSIZE_R21")
if(NOT "${_desktop_text}" STREQUAL "${_desktop_before}")
    file(WRITE "${_desktop_source}" "${_desktop_text}")
endif()
message(STATUS "KrKr2 desktop r2.1: all three Cocos resize/input edits verified")
