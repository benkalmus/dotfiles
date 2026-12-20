#include "zoomtransform.h"

#include <QPointF>

#include <cmath>
#include <cstdio>
#include <cstdlib>

namespace
{
QPointF mapPoint(const QPointF &point, const QPointF &anchor, qreal zoom)
{
    const QPointF translation = centerZoomTranslation(anchor, zoom);
    return QPointF(point.x() * zoom + translation.x(), point.y() * zoom + translation.y());
}

bool near(const QPointF &actual, const QPointF &expected)
{
    return std::abs(actual.x() - expected.x()) < 1e-9 && std::abs(actual.y() - expected.y()) < 1e-9;
}

void check(bool ok, const char *name)
{
    if (!ok) {
        std::fprintf(stderr, "FAIL: %s\n", name);
        std::exit(1);
    }
}
}

int main()
{
    const QPointF anchor(960.0, 540.0);
    const qreal zoom = 2.0;

    check(near(mapPoint(anchor, anchor, zoom), anchor), "centre stays fixed");
    check(near(mapPoint(QPointF(480.0, 270.0), anchor, zoom), QPointF(0.0, 0.0)), "src 480 maps to output left edge");
    check(near(mapPoint(QPointF(1440.0, 810.0), anchor, zoom), QPointF(1920.0, 1080.0)), "src 1440 maps to output right edge");
    check(near(mapPoint(anchor, anchor, 1.0), anchor), "zoom 1 leaves centre fixed");

    return 0;
}
