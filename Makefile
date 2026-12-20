DOTFILES := $(shell pwd)
PACKAGES := tmux zsh git wezterm kitty fish alacritty ghostty sunshine systemd
CAPS_ESC_DIR := $(DOTFILES)/caps-esc-toggle
CAPS_ESC_BIN := $(CAPS_ESC_DIR)/caps-esc-toggle
CAPS_ESC_UNIT := $(CAPS_ESC_DIR)/caps-esc-toggle.service
BIN_DIR ?= /usr/local/bin
UNIT_DIR ?= /etc/systemd/system

.PHONY: all stow unstow restow adopt clean \
	caps-esc-toggle-enable caps-esc-toggle-disable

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
	sudo ln -sfn $(CAPS_ESC_BIN) $(BIN_DIR)/caps-esc-toggle
	sudo ln -sfn $(CAPS_ESC_UNIT) $(UNIT_DIR)/caps-esc-toggle.service
	sudo systemctl daemon-reload
	sudo systemctl enable caps-esc-toggle.service
	sudo systemctl restart caps-esc-toggle.service

caps-esc-toggle-disable:
	-sudo systemctl disable --now caps-esc-toggle.service
	sudo rm -f $(BIN_DIR)/caps-esc-toggle $(UNIT_DIR)/caps-esc-toggle.service
	sudo systemctl daemon-reload
