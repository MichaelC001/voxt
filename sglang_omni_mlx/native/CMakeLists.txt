# SPDX-License-Identifier: Apache-2.0
# Native MLX runtime for VoxtMini (Qwen3-ASR, Silero VAD, Sortformer and Whisper).
cmake_minimum_required(VERSION 3.24)
project(sglang_omni_mlx_native LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)

# Note (Jiaxin Deng): exactly the MLX build the Python reference server runs
# on, so both produce bit-identical outputs.
set(SGLANG_OMNI_MLX_VERSION 0.32.3)
if(NOT MLX_DIR OR NOT EXISTS "${MLX_DIR}/MLXConfig.cmake")
  message(FATAL_ERROR "Set MLX_DIR to <mlx ${SGLANG_OMNI_MLX_VERSION} wheel>/share/cmake/MLX")
endif()
find_package(MLX ${SGLANG_OMNI_MLX_VERSION} EXACT CONFIG REQUIRED PATHS "${MLX_DIR}" NO_DEFAULT_PATH)

# Note (Jiaxin Deng): civetweb and PCRE2 still declare pre-3.5 minimums.
set(CMAKE_POLICY_VERSION_MINIMUM 3.5)
include(FetchContent)
FetchContent_Declare(
  nlohmann_json
  URL https://github.com/nlohmann/json/releases/download/v3.11.3/json.tar.xz
  URL_HASH SHA256=d6c65aca6b1ed68e7a182f4757257b107ae403032760ed6ef121c9d55e81757d
  EXCLUDE_FROM_ALL)
set(PCRE2_BUILD_PCRE2GREP OFF CACHE BOOL "" FORCE)
set(PCRE2_BUILD_TESTS OFF CACHE BOOL "" FORCE)
set(PCRE2_SUPPORT_UNICODE ON CACHE BOOL "" FORCE)
set(PCRE2_SUPPORT_JIT OFF CACHE BOOL "" FORCE)
FetchContent_Declare(
  pcre2
  GIT_REPOSITORY https://github.com/PCRE2Project/pcre2.git
  GIT_TAG 6ae58beca071f13ccfed31d03b3f479ab520639b # pcre2-10.44
  EXCLUDE_FROM_ALL)
set(CIVETWEB_ENABLE_WEBSOCKETS ON CACHE BOOL "" FORCE)
set(CIVETWEB_ENABLE_SSL OFF CACHE BOOL "" FORCE)
set(CIVETWEB_BUILD_TESTING OFF CACHE BOOL "" FORCE)
set(CIVETWEB_ENABLE_SERVER_EXECUTABLE OFF CACHE BOOL "" FORCE)
set(CIVETWEB_ENABLE_CXX OFF CACHE BOOL "" FORCE)
set(CIVETWEB_ENABLE_ASAN OFF CACHE BOOL "" FORCE)
set(CIVETWEB_INSTALL_EXECUTABLE OFF CACHE BOOL "" FORCE)
FetchContent_Declare(
  civetweb
  GIT_REPOSITORY https://github.com/civetweb/civetweb.git
  # Note (VoxtMini): master past v1.16 (no release since): it fixes
  # CVE-2025-55763 (the URI redirect's heap overflow, PR #1347) and the
  # WebSocket payload's allocation (d110e87). LOCAL_CHANGES.md.
  GIT_TAG d110e8731c6aa0fcd04504deb449bdb773cfb9da # v1.16-270
  EXCLUDE_FROM_ALL)
set(BUILD_SHARED_LIBS OFF)
FetchContent_MakeAvailable(nlohmann_json pcre2 civetweb)

add_library(common STATIC
  src/common/audio.cpp
  src/common/form.cpp
  src/common/layers.cpp
  src/common/npz.cpp
  src/common/tokenizer.cpp)
target_include_directories(common PUBLIC src)
target_link_libraries(common PUBLIC mlx nlohmann_json::nlohmann_json pcre2-8-static
  "-framework CoreFoundation")
target_compile_options(common PUBLIC ${MLX_CXX_FLAGS} PRIVATE -Wall -Wextra)
# Note (Jiaxin Deng): npz keeps the no-fused-multiply-add rounding it was built
# with as part of whisper_asr.
set_source_files_properties(src/common/npz.cpp PROPERTIES COMPILE_OPTIONS -ffp-contract=off)

add_library(qwen3_asr STATIC
  src/qwen3_asr/qwen3_asr_model.cpp
  src/qwen3_asr/qwen3_decoder.cpp
  src/qwen3_asr/qwen3_asr_transcriber.cpp
  src/qwen3_asr/worker.cpp
  src/qwen3_asr/realtime.cpp)
target_link_libraries(qwen3_asr PUBLIC common)
target_compile_options(qwen3_asr PRIVATE -Wall -Wextra)

add_library(silero_vad STATIC src/silero_vad/silero_vad.cpp)
target_include_directories(silero_vad PUBLIC src)
target_link_libraries(silero_vad PUBLIC qwen3_asr)
target_compile_options(silero_vad PUBLIC ${MLX_CXX_FLAGS} PRIVATE -Wall -Wextra)

add_library(sortformer STATIC
  src/sortformer/sortformer.cpp
  src/sortformer/sortformer_checkpoint.cpp
  src/sortformer/sortformer_features.cpp
  src/sortformer/sortformer_state.cpp)
target_include_directories(sortformer PUBLIC src)
target_link_libraries(sortformer PUBLIC qwen3_asr)
target_compile_options(sortformer PUBLIC ${MLX_CXX_FLAGS} PRIVATE -Wall -Wextra)

add_library(asr_service STATIC src/qwen3_asr/asr_service.cpp src/common/http.cpp src/common/guard.cpp)
target_link_libraries(asr_service PUBLIC qwen3_asr civetweb-c-library)
target_compile_options(asr_service PRIVATE -Wall -Wextra)

add_executable(qwen3_asr_server src/qwen3_asr/qwen3_asr_server.cpp src/silero_vad/vad_service.cpp
  src/sortformer/sortformer_service.cpp)
target_link_libraries(qwen3_asr_server PRIVATE asr_service silero_vad sortformer)

# Note (khazic): Whisper: whisper_server, with qwen3_asr_server's API without realtime, and
# its parity tool. Both reuse the WAV decoder, form parser and byte-level
# tokenizer above.
add_library(swift_port STATIC src/common/swift_port.cpp)
target_include_directories(swift_port PUBLIC src)
target_link_libraries(swift_port PUBLIC mlx)
add_library(whisper_asr STATIC src/whisper/whisper_model.cpp src/whisper/whisper_transcriber.cpp)
target_link_libraries(whisper_asr PUBLIC qwen3_asr swift_port)
# Note (khazic): CPU float math rounds each operation, as Swift does: no fused multiply-add.
target_compile_options(swift_port PRIVATE -Wall -Wextra -ffp-contract=off)
target_compile_options(whisper_asr PRIVATE -Wall -Wextra -ffp-contract=off)
add_executable(whisper_server src/whisper/whisper_server.cpp)
target_link_libraries(whisper_server PRIVATE whisper_asr asr_service)

# The app runs only the servers. Native CI also needs a parity tool per model family.
set(runtime_targets qwen3_asr_server whisper_server)
option(OMNI_BUILD_PARITY_TOOLS "Build the tools for the native golden checks" ON)
if(OMNI_BUILD_PARITY_TOOLS)
  add_executable(qwen3_asr_transcribe tools/qwen3_asr_transcribe.cpp)
  target_link_libraries(qwen3_asr_transcribe PRIVATE qwen3_asr)
  add_executable(silero_vad_probe tools/silero_vad_probe.cpp)
  target_link_libraries(silero_vad_probe PRIVATE silero_vad qwen3_asr)
  add_executable(sortformer_probe tools/sortformer_probe.cpp)
  target_link_libraries(sortformer_probe PRIVATE sortformer qwen3_asr)
  add_executable(whisper_transcribe tools/whisper_transcribe.cpp)
  target_link_libraries(whisper_transcribe PRIVATE whisper_asr)
  list(APPEND runtime_targets qwen3_asr_transcribe silero_vad_probe sortformer_probe whisper_transcribe)
endif()

# Note (Jiaxin Deng): binaries sit next to libmlx.dylib and mlx.metallib,
# which MLX loads from beside its library.
set_target_properties(${runtime_targets} PROPERTIES
  BUILD_RPATH "${MLX_LIBRARY_DIRS};@loader_path"
  INSTALL_RPATH "@loader_path")
install(TARGETS ${runtime_targets} RUNTIME DESTINATION bin)
# Note (Jiaxin Deng): libmlx.dylib loads sibling dylibs (libjaccl) via @rpath.
file(GLOB MLX_RUNTIME_FILES "${MLX_LIBRARY_DIRS}/*.dylib" "${MLX_LIBRARY_DIRS}/mlx.metallib")
foreach(runtime_file ${MLX_RUNTIME_FILES})
  file(REAL_PATH "${runtime_file}" resolved_file)
  install(FILES "${resolved_file}" DESTINATION bin)
endforeach()
