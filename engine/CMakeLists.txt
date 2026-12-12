# SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
# Copyright (C) 2026 burnersen
# SPDX-License-Identifier: GPL-3.0-only
#
# Built inside the whisper.cpp tree: engine.yml copies this folder to
# examples/ssv2-engine and adds it to examples/CMakeLists.txt.
set(TARGET ssv2-engine)
add_executable(${TARGET} ssv2-engine.cpp)
include(DefaultTargetOptions)
target_link_libraries(${TARGET} PRIVATE whisper ggml ${CMAKE_THREAD_LIBS_INIT})
install(TARGETS ${TARGET} RUNTIME)
