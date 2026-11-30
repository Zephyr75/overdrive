//go:build jolt

#include "bridge.h"
#include "lib/joltc.h"

// Static bodies never collide with each other; moving ones collide with everything
enum { LAYER_STATIC = 0, LAYER_MOVING = 1 };

static JPH_TempAllocator* temp;
static JPH_JobSystem* jobs;
static JPH_ObjectLayerPairFilter* pairs;
static JPH_BroadPhaseLayerInterface* broadphase;
static JPH_ObjectVsBroadPhaseLayerFilter* objectVsBroadphase;
static JPH_PhysicsSystem* physics;
static JPH_BodyInterface* bodies;

void od_init(float gx, float gy, float gz) {
	JPH_RegisterDefaultAllocator();
	JPH_CreateFactory();
	JPH_RegisterTypes();
	temp = JPH_TempAllocator_CreateDefault();
	jobs = JPH_JobSystemThreadPool_Create(0);

	pairs = JPH_ObjectLayerPairFilterTable_Create(2);
	JPH_ObjectLayerPairFilterTable_EnableCollision(pairs, LAYER_STATIC, LAYER_MOVING);
	JPH_ObjectLayerPairFilterTable_EnableCollision(pairs, LAYER_MOVING, LAYER_MOVING);
	broadphase = JPH_BroadPhaseLayerInterfaceTable_Create(2, 2);
	JPH_BroadPhaseLayerInterfaceTable_MapObjectToBroadPhaseLayer(broadphase, LAYER_STATIC, 0);
	JPH_BroadPhaseLayerInterfaceTable_MapObjectToBroadPhaseLayer(broadphase, LAYER_MOVING, 1);
	objectVsBroadphase = JPH_ObjectVsBroadPhaseLayerFilterTable_Create(broadphase, 2, pairs, 2);

	JPH_PhysicsSystemSettings settings = {0};
	settings.maxBodies = 65536;
	settings.maxBodyPairs = 65536;
	settings.maxContactConstraints = 65536;
	settings.broadPhaseLayerInterface = broadphase;
	settings.objectLayerPairFilter = pairs;
	settings.objectVsBroadPhaseLayerFilter = objectVsBroadphase;
	physics = JPH_PhysicsSystem_Create(&settings);
	bodies = JPH_PhysicsSystem_GetBodyInterface(physics);
	JPH_Vec3 g = {gx, gy, gz};
	JPH_PhysicsSystem_SetGravity(physics, &g);
}

void od_shutdown(void) {
	JPH_PhysicsSystem_Destroy(physics);
	JPH_ObjectVsBroadPhaseLayerFilter_Destroy(objectVsBroadphase);
	JPH_BroadPhaseLayerInterface_Destroy(broadphase);
	JPH_ObjectLayerPairFilter_Destroy(pairs);
	JPH_JobSystem_Destroy(jobs);
	JPH_TempAllocator_Destroy(temp);
	JPH_UnregisterTypes();
	JPH_DestroyFactory();
}

static uint32_t add(const JPH_Shape* shape, const float* position, const float* rotation, int dynamic) {
	JPH_RVec3 p = {position[0], position[1], position[2]};
	JPH_Quat q = {rotation[0], rotation[1], rotation[2], rotation[3]};
	JPH_BodyCreationSettings* settings = JPH_BodyCreationSettings_Create3(shape, &p, &q,
		dynamic ? JPH_MotionType_Dynamic : JPH_MotionType_Static, dynamic ? LAYER_MOVING : LAYER_STATIC);
	JPH_BodyCreationSettings_SetFriction(settings, 0.6f);
	JPH_BodyCreationSettings_SetRestitution(settings, 0.1f);
	uint32_t id = JPH_BodyInterface_CreateAndAddBody(bodies, settings,
		dynamic ? JPH_Activation_Activate : JPH_Activation_DontActivate);
	JPH_BodyCreationSettings_Destroy(settings);
	// The body holds its own reference
	JPH_Shape_Destroy((JPH_Shape*)shape);
	return id;
}

uint32_t od_add_hull(const float* points, int count, const float* position, const float* rotation, int dynamic) {
	JPH_ConvexHullShapeSettings* settings = JPH_ConvexHullShapeSettings_Create((const JPH_Vec3*)points, (uint32_t)count, 0.01f);
	JPH_ConvexHullShape* shape = JPH_ConvexHullShapeSettings_CreateShape(settings);
	JPH_ShapeSettings_Destroy((JPH_ShapeSettings*)settings);
	if (!shape) {
		return 0xffffffffu;
	}
	return add((const JPH_Shape*)shape, position, rotation, dynamic);
}

uint32_t od_add_box(const float* halfExtents, const float* position) {
	JPH_Vec3 half = {halfExtents[0], halfExtents[1], halfExtents[2]};
	JPH_BoxShape* shape = JPH_BoxShape_Create(&half, JPH_DEFAULT_CONVEX_RADIUS);
	const float identity[4] = {0, 0, 0, 1};
	return add((const JPH_Shape*)shape, position, identity, 0);
}

void od_remove(uint32_t id) {
	JPH_BodyInterface_RemoveAndDestroyBody(bodies, id);
}

void od_set_velocity(uint32_t id, const float* linear, const float* angular) {
	JPH_Vec3 l = {linear[0], linear[1], linear[2]};
	JPH_Vec3 a = {angular[0], angular[1], angular[2]};
	JPH_BodyInterface_SetLinearVelocity(bodies, id, &l);
	JPH_BodyInterface_SetAngularVelocity(bodies, id, &a);
}

void od_get_velocity(uint32_t id, float* linear, float* angular) {
	JPH_Vec3 l, a;
	JPH_BodyInterface_GetLinearVelocity(bodies, id, &l);
	JPH_BodyInterface_GetAngularVelocity(bodies, id, &a);
	linear[0] = l.x; linear[1] = l.y; linear[2] = l.z;
	angular[0] = a.x; angular[1] = a.y; angular[2] = a.z;
}

void od_step(float dt, int collisionSteps) {
	JPH_PhysicsSystem_Update(physics, dt, collisionSteps, temp, jobs);
}

int od_poses(const uint32_t* ids, int count, float* out) {
	int active = 0;
	for (int i = 0; i < count; i++) {
		JPH_RVec3 p;
		JPH_Quat q;
		JPH_Vec3 v;
		JPH_BodyInterface_GetPositionAndRotation(bodies, ids[i], &p, &q);
		JPH_BodyInterface_GetLinearVelocity(bodies, ids[i], &v);
		float* o = out + 10 * i;
		o[0] = (float)p.x; o[1] = (float)p.y; o[2] = (float)p.z;
		o[3] = q.x; o[4] = q.y; o[5] = q.z; o[6] = q.w;
		o[7] = v.x; o[8] = v.y; o[9] = v.z;
		active += JPH_BodyInterface_IsActive(bodies, ids[i]) ? 1 : 0;
	}
	return active;
}
