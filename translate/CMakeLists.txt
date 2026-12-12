# SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
# Copyright (C) 2026 burnersen
# SPDX-License-Identifier: GPL-3.0-only
#
# Built inside the llama.cpp tree: translator.yml copies this folder to
# examples/ssv2-translate and adds it to examples/CMakeLists.txt.
set(TARGET ssv2-translate)
add_executable(${TARGET} ssv2-translate.cpp)
target_link_libraries(${TARGET} PRIVATE llama ggml ${CMAKE_THREAD_LIBS_INIT})
target_compile_features(${TARGET} PRIVATE cxx_std_17)
install(TARGETS ${TARGET} RUNTIME)
