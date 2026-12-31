package dev.oneo.nsgo;

final class DragTest {
    private static void check(boolean value) {
        if (!value) throw new AssertionError();
    }

    public static void main(String[] args) {
        OverlayDrag drag = new OverlayDrag();
        drag.begin(7, 100, 400, 2, 12);
        check(drag.owns(1, 7) && !drag.owns(2, 7) && !drag.owns(1, 2));
        check(!drag.update(116, 416));
        check(drag.update(118, 418));
        check(drag.dx == 9 && drag.dy == 9);
        check(drag.update(102, 400) && drag.dx == 1);
        drag.cancel();
        check(!drag.update(500, 400));
        drag.begin(3, 200, 100, 2, 12);
        check(!drag.moving && !drag.update(223, 100) && drag.update(224, 100));
    }
}
