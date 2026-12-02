cmake_minimum_required(VERSION 3.16)

# Both build frontends use the same component, defaults, and SDK version guard.
# PlatformIO supplies its own per-environment SDKCONFIG path.
set(SDKCONFIG_DEFAULTS "${CMAKE_CURRENT_LIST_DIR}/native/sdkconfig.defaults"
    CACHE STRING "ESP-IDF configuration defaults")
list(APPEND EXTRA_COMPONENT_DIRS "${CMAKE_CURRENT_LIST_DIR}/native/main")
include("${CMAKE_CURRENT_LIST_DIR}/native/CMakeLists.txt")
