DOTFILES := $(shell pwd)
PACKAGES := tmux zsh git wezterm konsole kitty fish alacritty ghostty sunshine systemd scripts
CAPS_ESC_DIR := $(DOTFILES)/caps-esc-toggle
CAPS_ESC_BIN := $(CAPS_ESC_DIR)/caps-esc-toggle
CAPS_ESC_UNIT := $(CAPS_ESC_DIR)/caps-esc-toggle.service
KWIN_CENTER_ZOOM_DIR := $(DOTFILES)/kwin-center-zoom
KWIN_CENTER_ZOOM_BUILD := $(KWIN_CENTER_ZOOM_DIR)/build
KWIN_EFFECTS_DIR ?= $(shell qmake6 -query QT_INSTALL_PLUGINS)/kwin/effects/plugins
KWIN_CENTER_ZOOM_PLUGIN := $(KWIN_EFFECTS_DIR)/centerzoom.so
BIN_DIR ?= /usr/local/bin
UNIT_DIR ?= /etc/systemd/system

.PHONY: all stow unstow restow adopt clean \
	caps-esc-toggle-enable caps-esc-toggle-disable \
	kwin-center-zoom-build kwin-center-zoom-enable kwin-center-zoom-disable \
	sunshine-cap-hook-enable

all: stow

stow:
	@for pkg in $(PACKAGES); do \
		echo "Stowing $$pkg..."; \
		stow -v -R -t $(HOME) $$pkg; \
	done

unstow:
	@for pkg in $(PACKAGES); do \
		echo "Unstowing $$pkg..."; \
		stow -v -D -t $(HOME) $$pkg; \
	done

restow: unstow stow

adopt:
	@for pkg in $(PACKAGES); do \
		echo "Adopting $$pkg..."; \
		stow -v --adopt -t $(HOME) $$pkg; \
	done

clean:
	@echo "Removing old symlinks..."
	@for pkg in $(PACKAGES); do \
		stow -v -D -t $(HOME) $$pkg 2>/dev/null; \
	done
	@rm -f $(HOME)/.zshrc $(HOME)/.tmux.conf $(HOME)/.gitconfig \
		$(HOME)/.aliases $(HOME)/.p10k.zsh $(HOME)/.wezterm.lua
	@rm -rf $(HOME)/.config/ghostty/config $(HOME)/.config/kitty $(HOME)/.config/alacritty $(HOME)/.config/scripts $(HOME)/.config/zsh
	@echo "Clean. Run 'make stow' to deploy."

caps-esc-toggle-enable:
	cd $(CAPS_ESC_DIR) && go build -o caps-esc-toggle .
	sudo rm -f $(BIN_DIR)/caps-esc-toggle $(UNIT_DIR)/caps-esc-toggle.service
	sudo install -Dm0755 $(CAPS_ESC_BIN) $(BIN_DIR)/caps-esc-toggle
	sudo install -Dm0644 $(CAPS_ESC_UNIT) $(UNIT_DIR)/caps-esc-toggle.service
	sudo systemctl daemon-reload
	sudo systemctl enable caps-esc-toggle.service
	sudo systemctl restart caps-esc-toggle.service

caps-esc-toggle-disable:
	-sudo systemctl disable --now caps-esc-toggle.service
	sudo rm -f $(BIN_DIR)/caps-esc-toggle $(UNIT_DIR)/caps-esc-toggle.service
	sudo systemctl daemon-reload

kwin-center-zoom-build:
	cmake -S $(KWIN_CENTER_ZOOM_DIR) -B $(KWIN_CENTER_ZOOM_BUILD) -G Ninja -DCMAKE_BUILD_TYPE=Release
	cmake --build $(KWIN_CENTER_ZOOM_BUILD)
	ctest --test-dir $(KWIN_CENTER_ZOOM_BUILD) --output-on-failure

kwin-center-zoom-enable: kwin-center-zoom-build
	sudo install -Dm755 $(KWIN_CENTER_ZOOM_BUILD)/centerzoom.so $(KWIN_CENTER_ZOOM_PLUGIN)
	kwriteconfig6 --file kwinrc --group Plugins --key centerzoomEnabled true
	qdbus6 org.kde.KWin /KWin org.kde.KWin.reconfigure
	-qdbus6 org.kde.KWin /Effects org.kde.kwin.Effects.loadEffect centerzoom
	test "$$(qdbus6 org.kde.KWin /Effects org.kde.kwin.Effects.isEffectLoaded centerzoom)" = "true"

kwin-center-zoom-disable:
	-kwriteconfig6 --file kwinrc --group Plugins --key centerzoomEnabled false
	-qdbus6 org.kde.KWin /Effects org.kde.kwin.Effects.unloadEffect centerzoom
	qdbus6 org.kde.KWin /KWin org.kde.KWin.reconfigure
	sudo rm -f $(KWIN_CENTER_ZOOM_PLUGIN)

sunshine-cap-hook-enable:
	sudo install -Dm0644 $(DOTFILES)/pacman-hooks/sunshine-cap.hook /etc/pacman.d/hooks/sunshine-cap.hook
