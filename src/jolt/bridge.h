// The batched layer between Go and joltc: one cgo call per frame for the step
// and one for all the poses, rather than one per body per query
#ifndef OVERDRIVE_JOLT_BRIDGE_H
#define OVERDRIVE_JOLT_BRIDGE_H

#include <stdint.h>

// Starts Jolt and one physics system with a static and a moving layer
void od_init(float gx, float gy, float gz);
void od_shutdown(void);

// A convex hull body from points about its origin, at position and rotation
// (x, y, z, w); dynamic 0 makes it static. Returns its body id
uint32_t od_add_hull(const float* points, int count, const float* position, const float* rotation, int dynamic);
// A static box of the given half extents, centred on position
uint32_t od_add_box(const float* halfExtents, const float* position);
void od_remove(uint32_t id);

void od_set_velocity(uint32_t id, const float* linear, const float* angular);
void od_get_velocity(uint32_t id, float* linear, float* angular);

// Advances the world by dt in the given number of collision steps
void od_step(float dt, int collisionSteps);

// Writes each body's position (3 floats), rotation (4) and linear velocity (3)
// into out, 10 floats a body, and returns how many of them are active (awake)
int od_poses(const uint32_t* ids, int count, float* out);

#endif
