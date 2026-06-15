# testdata

Captured output of OS WiFi commands, used to unit-test the per-platform parsers
without real hardware. Add fixtures as providers are implemented, e.g.:

- `netsh-show-networks.txt`     — Windows `netsh wlan show networks mode=bssid`
- `nmcli-dev-wifi.txt`          — Linux `nmcli -t -f ... dev wifi list`
- `macwifi-scan.json`           — macOS helper output
