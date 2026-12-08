#include <stdint.h>

typedef struct {
    uint32_t seed, start, count;
} sample_input;

_Static_assert(sizeof(sample_input) == 12, "sample input ABI size");

#define ARENA_SIZE 24
#include "arena.h"

int32_t run(uint32_t input_ptr, uint32_t input_len, uint32_t output_ptr, uint32_t output_cap) {
    uint32_t base = (uint32_t)(uintptr_t)arena;
    if (input_ptr != base || input_len != sizeof(sample_input) ||
        output_ptr != base + 16 || output_cap != sizeof(uint32_t) || used != sizeof(arena)) {
        return -1;
    }

    sample_input p;
    __builtin_memcpy(&p, arena, sizeof(p));
    if (p.start >= 100000000 || p.count == 0 || p.count > 250000 ||
        p.count > 100000000 - p.start) {
        return -1;
    }

    uint32_t inside = 0;
    for (uint32_t i = p.start; i < p.start + p.count; i++) {
        uint64_t z = ((uint64_t)p.seed << 32) | i;
        z += UINT64_C(0x9e3779b97f4a7c15);
        z = (z ^ (z >> 30)) * UINT64_C(0xbf58476d1ce4e5b9);
        z = (z ^ (z >> 27)) * UINT64_C(0x94d049bb133111eb);
        z ^= z >> 31;
        uint64_t x = z >> 33;
        uint64_t y = z & UINT64_C(0x7fffffff);
        if (x * x + y * y <= UINT64_C(1) << 62) {
            inside++;
        }
    }
    __builtin_memcpy(arena + 16, &inside, sizeof(inside));
    return sizeof(inside);
}
