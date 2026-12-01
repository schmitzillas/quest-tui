## Download

| System | File |
|---|---|
| Windows (Intel/AMD) | `quest-…-windows-amd64.zip` |
| Windows (ARM) | `quest-…-windows-arm64.zip` |
| macOS (Apple Silicon M1–M4) | `quest-…-darwin-arm64.tar.gz` |
| macOS (Intel) | `quest-…-darwin-amd64.tar.gz` |
| Linux | `quest-…-linux-amd64.tar.gz` / `linux-arm64` |

### Windows

1. Unzip the archive.
2. Double-click **`install.cmd`**. It installs Mission for your user (no admin rights) and adds:
   - a **Mission** entry with icon to the Start menu,
   - a **Mission** profile with icon to Windows Terminal (restart Windows Terminal once),
   - the `quest` command to your `PATH`.
3. Start Mission from the Start menu. To remove it: `install.cmd -Uninstall` (your data stays).

If SmartScreen warns, choose *More info → Run anyway* (the files are not code-signed). The running window shows the Windows Terminal icon in the taskbar; its tab shows the Mission icon.

### macOS

The archive contains **`Mission.app`** (a launcher with the Mission icon that opens Mission in Terminal) and the plain `quest` command.

```sh
tar xzf quest-*-darwin-arm64.tar.gz
cd quest-*-darwin-arm64
xattr -dr com.apple.quarantine Mission.app quest   # not notarized
mv Mission.app /Applications/
sudo ln -sf /Applications/Mission.app/Contents/MacOS/quest /usr/local/bin/quest   # optional: quest in any terminal
```

Start it from Launchpad, Spotlight or the Dock. To use iTerm or Ghostty instead of Terminal: `mkdir -p ~/.config/mission && echo Ghostty > ~/.config/mission/terminal`. The running window shows the terminal's icon in the Dock.

### Linux

Unpack and put `quest` on your `PATH`. For a launcher with the icon, clone the repository and run `make install-desktop`.

Verify downloads with `SHA256SUMS`. Switch the interface to German with `quest lang de`.
