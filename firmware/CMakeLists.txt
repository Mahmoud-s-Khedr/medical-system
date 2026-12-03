cmake_minimum_required(VERSION 3.16)

# Both build frontends use the same component, defaults, and SDK version guard.
# PlatformIO supplies its own per-environment SDKCONFIG path.
set(SDKCONFIG_DEFAULTS "${CMAKE_CURRENT_LIST_DIR}/native/sdkconfig.defaults"
    CACHE STRING "ESP-IDF configuration defaults")
list(APPEND EXTRA_COMPONENT_DIRS "${CMAKE_CURRENT_LIST_DIR}/native/main")
include($ENV{IDF_PATH}/tools/cmake/project.cmake)
# PlatformIO also needs its generated component for shared compiler settings.
set(COMPONENTS main __pio_env)
project(medical_raw)
if(NOT IDF_VERSION_MAJOR EQUAL 5 OR NOT IDF_VERSION_MINOR EQUAL 5 OR NOT IDF_VERSION_PATCH EQUAL 0)
  message(FATAL_ERROR "Use ESP-IDF release tag v5.5 (5.5.0)")
endif()
