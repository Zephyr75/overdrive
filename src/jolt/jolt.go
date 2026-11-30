//go:build jolt

// Package jolt is the engine's binding to Jolt Physics, through the joltc C
// wrapper and a thin batched layer of its own (bridge.c)
//
// Built only with -tags jolt, after ./build_jolt.sh has fetched and built the
// two static libraries into jolt/lib: the default build links no C++. One world
// per process, driven from one goroutine, as Jolt runs its own job threads.
package jolt

/*
#cgo CFLAGS: -I${SRCDIR}
#cgo LDFLAGS: -L${SRCDIR}/lib -ljoltc -lJolt -lstdc++ -lm -lpthread
#include "bridge.h"
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/mathgl/mgl32"
)

// A body's handle, Jolt's own body id
type Body uint32

// What od_add_hull returns when the points have no volume
const invalid = Body(0xffffffff)

// Starts Jolt with the given gravity; call once, before any body
func Init(gravity mgl32.Vec3) {
	C.od_init(C.float(gravity[0]), C.float(gravity[1]), C.float(gravity[2]))
}

func Shutdown() { C.od_shutdown() }

// A body shaped by the convex hull of points, given about its origin, which is
// where position puts it. ok is false when the points span no volume
func AddHull(points []mgl32.Vec3, position mgl32.Vec3, rotation mgl32.Quat, dynamic bool) (Body, bool) {
	if len(points) == 0 {
		return invalid, false
	}
	quat := [4]float32{rotation.V[0], rotation.V[1], rotation.V[2], rotation.W}
	dyn := C.int(0)
	if dynamic {
		dyn = 1
	}
	id := Body(C.od_add_hull((*C.float)(unsafe.Pointer(&points[0])), C.int(len(points)),
		(*C.float)(unsafe.Pointer(&position[0])), (*C.float)(unsafe.Pointer(&quat[0])), dyn))
	return id, id != invalid
}

// A static box centred on position, of the given half extents
func AddBox(halfExtents, position mgl32.Vec3) Body {
	return Body(C.od_add_box((*C.float)(unsafe.Pointer(&halfExtents[0])), (*C.float)(unsafe.Pointer(&position[0]))))
}

func Remove(body Body) { C.od_remove(C.uint32_t(body)) }

func SetVelocity(body Body, linear, angular mgl32.Vec3) {
	C.od_set_velocity(C.uint32_t(body), (*C.float)(unsafe.Pointer(&linear[0])), (*C.float)(unsafe.Pointer(&angular[0])))
}

func Velocity(body Body) (linear, angular mgl32.Vec3) {
	C.od_get_velocity(C.uint32_t(body), (*C.float)(unsafe.Pointer(&linear[0])), (*C.float)(unsafe.Pointer(&angular[0])))
	return linear, angular
}

// Advances the world by dt seconds
func Step(dt float32, collisionSteps int) {
	C.od_step(C.float(dt), C.int(collisionSteps))
}

// A body's position and rotation, and how fast it moves
type Pose struct {
	Position mgl32.Vec3
	Rotation mgl32.Quat
	Velocity mgl32.Vec3
}

// Every listed body's pose and velocity in one call, and how many of them are still awake
func Poses(bodies []Body) ([]Pose, int) {
	if len(bodies) == 0 {
		return nil, 0
	}
	raw := make([]float32, 10*len(bodies))
	awake := int(C.od_poses((*C.uint32_t)(unsafe.Pointer(&bodies[0])), C.int(len(bodies)), (*C.float)(unsafe.Pointer(&raw[0]))))
	poses := make([]Pose, len(bodies))
	for i := range poses {
		r := raw[10*i:]
		poses[i] = Pose{Position: mgl32.Vec3{r[0], r[1], r[2]}, Rotation: mgl32.Quat{W: r[6], V: mgl32.Vec3{r[3], r[4], r[5]}},
			Velocity: mgl32.Vec3{r[7], r[8], r[9]}}
	}
	return poses, awake
}
