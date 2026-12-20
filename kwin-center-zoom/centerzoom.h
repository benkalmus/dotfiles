#pragma once

#include "core/colorspace.h"
#include "core/rect.h"
#include "core/rendertarget.h"
#include "core/renderviewport.h"
#include "effect/effect.h"
#include "opengl/glframebuffer.h"
#include "opengl/gltexture.h"

#include <QAction>
#include <QPointF>

#include <map>
#include <memory>

namespace KWin
{

class CenterZoomEffect : public Effect
{
    Q_OBJECT

public:
    CenterZoomEffect();
    ~CenterZoomEffect() override = default;

    void reconfigure(ReconfigureFlags flags) override;
    void prePaintScreen(ScreenPrePaintData &data) override;
    bool paintScreen(const RenderTarget &renderTarget, const RenderViewport &viewport, int mask, const Region &deviceRegion, LogicalOutput *screen) override;
    void postPaintScreen() override;
    bool isActive() const override;
    bool blocksDirectScanout() const override;
    int requestedEffectChainPosition() const override;

private Q_SLOTS:
    void toggleZoom();

private:
    struct OffscreenData {
        std::unique_ptr<GLTexture> texture;
        std::unique_ptr<GLFramebuffer> framebuffer;
        RectF viewport;
        std::shared_ptr<ColorDescription> color = ColorDescription::sRGB;
    };

    OffscreenData *ensureOffscreenData(const RenderTarget &renderTarget, const RenderViewport &viewport, LogicalOutput *screen);

    double m_zoom = 1.0;
    double m_zoomFactor = 2.0;
    std::map<LogicalOutput *, OffscreenData> m_offscreenData;
    std::unique_ptr<QAction> m_toggleAction;
};

} // namespace KWin
