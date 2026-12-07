#include <stdint.h>

typedef struct {
    uint32_t width, height, max_iter;
    uint32_t x, y, w, h, reserved;
    double xmin, xmax, ymin, ymax;
} tile_input;

_Static_assert(sizeof(tile_input) == 64, "input ABI size");
_Static_assert(__builtin_offsetof(tile_input, xmin) == 32, "input ABI alignment");

static _Alignas(8) uint8_t arena[64 + 2 * 64 * 64];
static uint32_t used;

uint32_t alloc(uint32_t len) {
    if (len == 0 || len > sizeof(arena) - used) {
        return 0;
    }
    uint32_t ptr = (uint32_t)(uintptr_t)(arena + used);
    used += (len + 7) & ~7u;
    return ptr;
}

void dealloc(uint32_t ptr, uint32_t len) {
    uint32_t base = (uint32_t)(uintptr_t)arena;
    if (ptr >= base && len > 0 && len <= sizeof(arena) &&
        ptr - base <= used && used - (ptr - base) == ((len + 7) & ~7u)) {
        used = ptr - base;
    }
}

int32_t run(uint32_t input_ptr, uint32_t input_len, uint32_t output_ptr, uint32_t output_cap) {
    uint32_t base = (uint32_t)(uintptr_t)arena;
    if (input_ptr != base || input_len != sizeof(tile_input) ||
        output_ptr != base + sizeof(tile_input) || used < sizeof(tile_input) ||
        output_cap > used - sizeof(tile_input)) {
        return -1;
    }
    tile_input p;
    __builtin_memcpy(&p, arena, sizeof(p));
    if (p.reserved != 0 || p.width == 0 || p.width > 2048 ||
        p.height == 0 || p.height > 2048 || p.max_iter == 0 || p.max_iter > 2048 ||
        p.w == 0 || p.w > 64 || p.w > p.width || p.x > p.width - p.w ||
        p.h == 0 || p.h > 64 || p.h > p.height || p.y > p.height - p.h ||
        output_cap < 2 * p.w * p.h) {
        return -1;
    }
    double dx = p.xmax - p.xmin;
    double dy = p.ymax - p.ymin;
    if (!(dx > 0 && dy > 0) ||
        !__builtin_isfinite(dx * p.width) || !__builtin_isfinite(dy * p.height)) {
        return -1;
    }

    uint8_t *out = arena + sizeof(tile_input);
    for (uint32_t row = 0; row < p.h; row++) {
        double y = p.ymax - (p.y + row + 0.5) * dy / p.height;
        for (uint32_t col = 0; col < p.w; col++) {
            double x = p.xmin + (p.x + col + 0.5) * dx / p.width;
            double zr = 0, zi = 0;
            uint32_t iter = 0;
            while (iter < p.max_iter) {
                double r2 = zr * zr, i2 = zi * zi;
                if (!(r2 + i2 <= 4)) {
                    break;
                }
                zi = (2 * zr) * zi + y;
                zr = r2 - i2 + x;
                iter++;
            }
            *out++ = (uint8_t)iter;
            *out++ = (uint8_t)(iter >> 8);
        }
    }
    return 2 * p.w * p.h;
}
