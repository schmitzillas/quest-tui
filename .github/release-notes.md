## Download

| System | File |
|---|---|
| Windows (Intel/AMD) | `quest-…-windows-amd64.zip` |
| Windows (ARM) | `quest-…-windows-arm64.zip` |
| macOS (Apple Silicon M1–M4) | `quest-…-darwin-arm64.tar.gz` |
| macOS (Intel) | `quest-…-darwin-amd64.tar.gz` |
| Linux | `quest-…-linux-amd64.tar.gz` / `linux-arm64` |

**Windows:** unzip, then run `quest.exe` in Windows Terminal. If SmartScreen warns, choose *More info → Run anyway* (the binary is not code-signed).

**macOS:** unpack, then remove the download quarantine once (the binary is not notarized):

```sh
tar xzf quest-*-darwin-arm64.tar.gz
cd quest-*-darwin-arm64
xattr -d com.apple.quarantine quest
./quest lang de
./quest
```

Move `quest` to a folder on your `PATH` (for example `/usr/local/bin`) to start it from anywhere. Verify downloads with `SHA256SUMS`.
