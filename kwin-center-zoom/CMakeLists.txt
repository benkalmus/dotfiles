cmake_minimum_required(VERSION 3.20)

project(centerzoom LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_AUTOMOC ON)

find_package(Qt6 REQUIRED COMPONENTS Core)
find_package(KWin REQUIRED)
find_package(KF6GlobalAccel REQUIRED)
include(GNUInstallDirs)

add_library(centerzoom MODULE
    centerzoom.cpp
    main.cpp
)

target_link_libraries(centerzoom PRIVATE
    KWin::kwin
    KF6::GlobalAccel
)

set_target_properties(centerzoom PROPERTIES
    PREFIX ""
    OUTPUT_NAME "centerzoom"
)

install(TARGETS centerzoom
    LIBRARY DESTINATION ${CMAKE_INSTALL_LIBDIR}/qt6/plugins/kwin/effects/plugins
)

enable_testing()

add_executable(centerzoom_transform_test transform_test.cpp)
target_include_directories(centerzoom_transform_test PRIVATE ${CMAKE_CURRENT_SOURCE_DIR})
target_link_libraries(centerzoom_transform_test PRIVATE Qt6::Core)
add_test(NAME centerzoom_transform_test COMMAND centerzoom_transform_test)
