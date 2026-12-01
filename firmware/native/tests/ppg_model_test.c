#include <assert.h>
#include "../../chips/max30101.chip.c"
static uint32_t period;
uint32_t attr_read(uint32_t id) {
    (void)id;
    return 1;
}
float attr_read_float(uint32_t id) {
    (void)id;
    return 74;
}
uint32_t attr_init(const char *s, uint32_t v) {
    (void)s;
    return v;
}
uint32_t attr_init_float(const char *s, float v) {
    (void)s;
    return (uint32_t)v;
}
pin_t pin_init(const char *s, uint32_t m) {
    (void)s;
    (void)m;
    return 0;
}
i2c_dev_t i2c_init(const i2c_config_t *c) {
    (void)c;
    return 0;
}
timer_t timer_init(const timer_config_t *c) {
    (void)c;
    return 1;
}
void timer_start(timer_t t, uint32_t us, bool repeat) {
    (void)t;
    (void)repeat;
    period = us;
}
static void set(uint8_t reg, uint8_t value) {
    on_i2c_connect(&g_chip, 0x57, false);
    on_i2c_write(&g_chip, reg);
    on_i2c_write(&g_chip, value);
}
int main(void) {
    chip_init();
    on_timer(&g_chip);
    assert(g_chip.count == 0); // disabled at reset
    set(0x0a, 0x27);
    set(0x08, 0);
    set(0x09, 3);
    assert(period == 10000);
    on_timer(&g_chip);
    assert(g_chip.count == 1);
    uint32_t red = g_chip.fifo[0].red, ir = g_chip.fifo[0].ir;
    g_chip.reg_addr = 7;
    uint32_t got_red = 0, got_ir = 0;
    for (int i = 0; i < 3; i++) {
        got_red = (got_red << 8) | on_i2c_read(&g_chip);
        assert(g_chip.count == 0);
    }
    for (int i = 0; i < 3; i++)
        got_ir = (got_ir << 8) | on_i2c_read(&g_chip);
    assert(got_red == red && got_ir == ir && g_chip.count == 0);
    for (int i = 0; i < 70; i++)
        on_timer(&g_chip);
    assert(g_chip.count == 32 && g_chip.regs[5] == 31); // saturation, no overwrite
    g_chip.reg_addr = 7;
    on_i2c_read(&g_chip);
    assert(g_chip.regs[5] == 0 && g_chip.count == 31);
    set(4, 0);
    set(5, 0);
    set(6, 0);
    assert(g_chip.count == 0);
    set(0x08, 0x20);
    assert(period == 20000); // average two
    set(0x09, 0x83);
    on_timer(&g_chip);
    assert(g_chip.count == 0); // shutdown
    set(0x09, 0x40);
    assert(g_chip.regs[9] == 0 && g_chip.count == 0);
}
