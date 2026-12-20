# caps-esc-toggle

User daemon that toggles KDE's Caps Lock mapping between `caps:escape` and `caps:capslock` when both Shift keys are pressed.

Enable and disable from the repo root:

```sh
make caps-esc-toggle-enable
make caps-esc-toggle-disable
```

## Test

```sh
cd caps-esc-toggle
go test ./...
go vet ./...
```

## Build

```sh
cd caps-esc-toggle
go build -o caps-esc-toggle .
```

## Status

```sh
systemctl status caps-esc-toggle.service --no-pager
```

## Logs

```sh
journalctl -u caps-esc-toggle.service -f
```
