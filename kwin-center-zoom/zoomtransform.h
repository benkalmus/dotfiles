#pragma once

#include <QPointF>

// Returns the translation that keeps anchor fixed while the screen scales by zoom.
inline QPointF centerZoomTranslation(const QPointF &anchor, qreal zoom)
{
    return QPointF(anchor.x() * (1.0 - zoom), anchor.y() * (1.0 - zoom));
}
