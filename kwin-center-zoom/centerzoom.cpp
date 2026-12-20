#include "centerzoom.h"
#include "zoomtransform.h"

#include "effect/effecthandler.h"
#include "opengl/eglcontext.h"
#include "opengl/glshader.h"
#include "opengl/glshadermanager.h"

#include <KConfigGroup>
#include <KGlobalAccel>

#include <QKeySequence>
#include <QMatrix4x4>

#include <algorithm>

namespace KWin
{

CenterZoomEffect::CenterZoomEffect()
{
    m_toggleAction = std::make_unique<QAction>(this);
    m_toggleAction->setObjectName(QStringLiteral("centerzoom_toggle"));
    m_toggleAction->setText(QStringLiteral("Toggle Center Zoom"));
    connect(m_toggleAction.get(), &QAction::triggered, this, &CenterZoomEffect::toggleZoom);
    KGlobalAccel::setGlobalShortcut(m_toggleAction.get(), QKeySequence(Qt::META | Qt::Key_Z));

    reconfigure(ReconfigureAll);
}

void CenterZoomEffect::reconfigure(ReconfigureFlags)
{
    const KConfigGroup group(effects->config(), QStringLiteral("Effect-zoom"));
    m_zoomFactor = std::clamp(group.readEntry("ZoomFactor", 2.0), 1.01, 100.0);
    if (m_zoom > 1.0) {
        m_zoom = m_zoomFactor;
        effects->addRepaintFull();
    }
}

void CenterZoomEffect::toggleZoom()
{
    m_zoom = m_zoom > 1.0 ? 1.0 : m_zoomFactor;
    effects->addRepaintFull();
}

bool CenterZoomEffect::isActive() const
{
    return m_zoom > 1.0;
}

bool CenterZoomEffect::blocksDirectScanout() const
{
    return isActive();
}

int CenterZoomEffect::requestedEffectChainPosition() const
{
    return 10;
}

void CenterZoomEffect::prePaintScreen(ScreenPrePaintData &data)
{
    if (isActive()) {
        data.mask |= PAINT_SCREEN_TRANSFORMED;
    }
    effects->prePaintScreen(data);
}

CenterZoomEffect::OffscreenData *CenterZoomEffect::ensureOffscreenData(const RenderTarget &renderTarget, const RenderViewport &viewport, LogicalOutput *screen)
{
    OffscreenData &data = m_offscreenData[screen];
    data.viewport = viewport.renderRect();
    data.color = renderTarget.colorDescription();

    const QSize nativeSize = viewport.deviceSize();
    const GLenum textureFormat = renderTarget.colorDescription() == ColorDescription::sRGB ? GL_RGBA8 : GL_RGBA16F;
    if (!data.texture || data.texture->size() != nativeSize || data.texture->internalFormat() != textureFormat) {
        data.texture = GLTexture::allocate(textureFormat, nativeSize);
        if (!data.texture) {
            return nullptr;
        }
        data.texture->setFilter(GL_LINEAR);
        data.texture->setWrapMode(GL_CLAMP_TO_EDGE);
        data.framebuffer = std::make_unique<GLFramebuffer>(data.texture.get());
    }

    return &data;
}

bool CenterZoomEffect::paintScreen(const RenderTarget &renderTarget, const RenderViewport &viewport, int mask, const Region &deviceRegion, LogicalOutput *screen)
{
    if (!isActive()) {
        return effects->paintScreen(renderTarget, viewport, mask, deviceRegion, screen);
    }

    OffscreenData *data = ensureOffscreenData(renderTarget, viewport, screen);
    if (!data) {
        EglContext::currentContext()->setFailed();
        return false;
    }

    RenderTarget offscreenRenderTarget(data->framebuffer.get(), renderTarget.colorDescription());
    RenderViewport offscreenViewport(data->viewport, viewport.scale(), offscreenRenderTarget, QPoint());
    GLFramebuffer::pushFramebuffer(data->framebuffer.get());
    if (!effects->paintScreen(offscreenRenderTarget, offscreenViewport, mask, deviceRegion, screen)) {
        GLFramebuffer::popFramebuffer();
        return false;
    }
    GLFramebuffer::popFramebuffer();

    glClearColor(0.0, 0.0, 0.0, 0.0);
    glClear(GL_COLOR_BUFFER_BIT);

    GLShader *shader = ShaderManager::instance()->shader(ShaderTrait::MapTexture | ShaderTrait::TransformColorspace);
    if (!shader) {
        return false;
    }

    ShaderManager::instance()->pushShader(shader);
    const QPointF anchor = data->viewport.center();
    const QPointF translation = centerZoomTranslation(anchor, m_zoom);
    const double scale = viewport.scale();
    QMatrix4x4 matrix;
    matrix.translate(translation.x() * scale, translation.y() * scale);
    matrix.scale(m_zoom, m_zoom);
    matrix.translate(data->viewport.x() * scale, data->viewport.y() * scale);
    shader->setUniform(GLShader::Mat4Uniform::ModelViewProjectionMatrix, viewport.projectionMatrix() * matrix);
    shader->setUniform(GLShader::IntUniform::TextureWidth, data->texture->width());
    shader->setUniform(GLShader::IntUniform::TextureHeight, data->texture->height());
    shader->setColorspaceUniforms(data->color, renderTarget.colorDescription(), RenderingIntent::Perceptual);
    data->texture->render(data->viewport.size() * scale);
    ShaderManager::instance()->popShader();

    return true;
}

void CenterZoomEffect::postPaintScreen()
{
    effects->postPaintScreen();
}

} // namespace KWin
