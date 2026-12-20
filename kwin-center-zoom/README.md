# kwin-center-zoom

KWin effect that zooms the whole output around its centre. Press `Meta+Z` to zoom in. Press `Meta+Z` again to return to 1x. The zoom does not follow the pointer and does not send input to the game.

## Enable

```sh
make kwin-center-zoom-enable
```

The target builds the effect, installs `centerzoom.so`, enables the effect, and reloads KWin. The install step asks for your sudo password.

## Use

Press `Meta+Z` to toggle the zoom. The zoom factor comes from KDE's existing Zoom setting, `[Effect-zoom] ZoomFactor` in `~/.config/kwinrc`. Change it in System Settings under Accessibility, Zoom, or with:

```sh
kwriteconfig6 --file kwinrc --group Effect-zoom --key ZoomFactor 1.45
qdbus6 org.kde.KWin /KWin org.kde.KWin.reconfigure
```

## Disable

```sh
make kwin-center-zoom-disable
```

The target disables the effect, unloads it, removes `centerzoom.so`, and leaves this source tree in place. The install step asks for your sudo password.

## Test

```sh
make kwin-center-zoom-build
```

The build target runs the transform test. The live check is in a game or on the desktop: press `Meta+Z` twice.

## Rebuild after KWin updates

The effect links against KWin's private API. Rebuild and reinstall it after each KWin or Plasma update:

```sh
make kwin-center-zoom-enable
```

## Notes

The effect draws an offscreen copy of the composited output, then scales it around the output centre. It runs inside KWin, so it adds no screen capture and no external process. It blocks direct scanout only while zoomed.
