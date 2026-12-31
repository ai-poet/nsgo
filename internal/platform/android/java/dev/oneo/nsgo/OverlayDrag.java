package dev.oneo.nsgo;

/** One pointer, screen coordinates. Android owns click/long click until the pan wins. */
final class OverlayDrag {
    private int pointer = -1;
    private float x, y, scale, threshold;
    float dx, dy;
    boolean moving;

    void begin(int id, float rawX, float rawY, float density, float slop) {
        pointer = id;
        x = rawX;
        y = rawY;
        scale = density;
        threshold = Math.max(8, Math.min(14, slop));
        dx = dy = 0;
        moving = false;
    }

    boolean active() { return pointer >= 0; }
    boolean owns(int count, int id) { return count == 1 && id == pointer; }
    void cancel() { pointer = -1; moving = false; }

    boolean update(float rawX, float rawY) {
        if (!active()) return false;
        dx = (rawX - x) / scale;
        dy = (rawY - y) / scale;
        return moving |= Math.hypot(dx, dy) >= threshold;
    }
}
