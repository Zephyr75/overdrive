#!/usr/bin/env sh
# Fetches and builds Jolt Physics and the joltc C wrapper as static libraries,
# which the jolt package links when the engine is built with -tags jolt.
#
#   ./build_jolt.sh             # -> jolt/lib/libjoltc.a, libJolt.a, joltc.h
#   go run -tags jolt .         # the destruction demo on Jolt
#
# Without the tag nothing here is needed: the default build links no C++. Both
# repositories are pinned, as joltc's API follows Jolt's version. Needs git,
# cmake, ninja and a C++17 compiler.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
third=$here/jolt/third_party
lib=$here/jolt/lib

jolt_tag=v5.7.0
joltc_commit=add2fadd57f06468c1a5f70d0833ad6cf669a95d

mkdir -p "$third" "$lib"
if [ ! -d "$third/JoltPhysics" ]; then
    git clone --depth 1 --branch "$jolt_tag" https://github.com/jrouwe/JoltPhysics "$third/JoltPhysics"
fi
if [ ! -d "$third/joltc" ]; then
    git clone https://github.com/amerkoleci/joltc "$third/joltc"
fi
git -C "$third/joltc" checkout -q "$joltc_commit"

# joltc finds JoltPhysics beside itself. Static, so the binary needs no rpath
cmake -S "$third/joltc" -B "$third/build" -G Ninja -DCMAKE_BUILD_TYPE=Release \
    -DJPH_BUILD_SHARED=OFF -DJPH_SAMPLES=OFF -DJPH_BUILD_TESTS=OFF \
    -DINTERPROCEDURAL_OPTIMIZATION=OFF
cmake --build "$third/build" --target joltc

cp "$third/build/lib/libjoltc.a" "$third/build/lib/libJolt.a" "$lib/"
cp "$third/joltc/include/joltc.h" "$lib/"
echo "jolt: built into $lib"
