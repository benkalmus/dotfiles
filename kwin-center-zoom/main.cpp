#include "centerzoom.h"

#include <KPluginFactory>
#include <effect/effect.h>

namespace KWin
{

class CenterZoomFactory : public EffectPluginFactory
{
    Q_OBJECT
    Q_PLUGIN_METADATA(IID EffectPluginFactory_iid FILE "metadata.json")
    Q_INTERFACES(KPluginFactory)

public:
    explicit CenterZoomFactory() = default;
    ~CenterZoomFactory() override = default;

    bool isSupported() const override
    {
        return true;
    }

    bool enabledByDefault() const override
    {
        return false;
    }

    Effect *createEffect() const override
    {
        return new CenterZoomEffect();
    }
};

} // namespace KWin

#include "main.moc"
