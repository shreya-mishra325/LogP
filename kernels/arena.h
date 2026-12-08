static _Alignas(8) uint8_t arena[ARENA_SIZE];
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
