.PHONY: build windows test run fmt install install-desktop uninstall-desktop dist

PREFIX    ?= $(HOME)/.local
BIN        = $(PREFIX)/bin/quest
ICONS      = $(PREFIX)/share/icons/hicolor
DESKTOP    = $(PREFIX)/share/applications/Mission.desktop
APP_ID     = org.omarchy.mission

build:
	go build -o bin/quest ./cmd/quest
windows:
	GOOS=windows GOARCH=amd64 go build -o bin/quest.exe ./cmd/quest
run:
	go run ./cmd/quest
test:
	go test ./...
fmt:
	gofmt -w ./cmd ./internal

# Release archives for Windows, macOS and Linux in dist/ (same as the GitHub release).
VERSION ?= dev
dist:
	scripts/dist.sh $(VERSION)

# Install the binary to ~/.local/bin (override with PREFIX=...).
install:
	mkdir -p $(PREFIX)/bin
	go build -trimpath -ldflags "-X main.version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o $(BIN) ./cmd/quest

# Linux desktops: an app launcher with its own icon. The terminal window gets
# the app ID $(APP_ID), so taskbars and switchers show the Mission icon
# instead of the terminal's.
install-desktop: install
	mkdir -p $(ICONS)/scalable/apps $(ICONS)/256x256/apps $(ICONS)/48x48/apps $(dir $(DESKTOP))
	cp assets/mission.svg $(ICONS)/scalable/apps/mission.svg
	rsvg-convert -w 256 -h 256 assets/mission.svg -o $(ICONS)/256x256/apps/mission.png
	rsvg-convert -w 48 -h 48 assets/mission.svg -o $(ICONS)/48x48/apps/mission.png
	printf '%s\n' \
		'[Desktop Entry]' \
		'Version=1.0' \
		'Type=Application' \
		'Name=Mission' \
		'GenericName=Planner' \
		'Comment=Missions, plan, calendar and focus timer in the terminal' \
		'Comment[de]=Missionen, Plan, Kalender und Fokus-Timer im Terminal' \
		'Exec=xdg-terminal-exec --app-id=$(APP_ID) -e $(BIN)' \
		'Icon=mission' \
		'StartupWMClass=$(APP_ID)' \
		'Terminal=false' \
		'StartupNotify=true' \
		'Categories=Office;ProjectManagement;' \
		'Keywords=quest;tasks;calendar;focus;planner;' > $(DESKTOP)
	@gtk-update-icon-cache -q $(ICONS) 2>/dev/null || true
	@update-desktop-database -q $(dir $(DESKTOP)) 2>/dev/null || true
	@echo "Installed Mission launcher: $(DESKTOP)"

uninstall-desktop:
	rm -f $(DESKTOP) $(ICONS)/scalable/apps/mission.svg $(ICONS)/256x256/apps/mission.png $(ICONS)/48x48/apps/mission.png
