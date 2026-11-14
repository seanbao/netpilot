add_executable(window_lifecycle_test window_lifecycle_test.cpp ../win32_window.cpp ../utils.cpp ../elevation.cpp ../Runner.rc)
apply_standard_settings(window_lifecycle_test)
target_compile_definitions(window_lifecycle_test PRIVATE NOMINMAX)
target_include_directories(window_lifecycle_test PRIVATE "${CMAKE_CURRENT_SOURCE_DIR}/..")
target_link_libraries(window_lifecycle_test PRIVATE flutter dwmapi shell32 advapi32)
add_test(NAME window_lifecycle COMMAND window_lifecycle_test)
set_tests_properties(window_lifecycle PROPERTIES
  WORKING_DIRECTORY "${FLUTTER_MANAGED_DIR}/ephemeral")
