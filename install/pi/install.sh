#!/bin/sh
# Installs fshub on a Raspberry Pi (Raspberry Pi OS Lite, no desktop):
#   sudo ./install.sh fshub-linux-arm
# Then reboot. On first boot the screen asks which panel it is.
set -e
BIN=${1:-fshub-linux-arm}
[ "$(id -u)" = 0 ] || { echo "run with sudo"; exit 1; }
install -m 0755 "$BIN" /usr/local/bin/fshub
id fshub >/dev/null 2>&1 || useradd --system --home /var/lib/fshub --shell /usr/sbin/nologin fshub
install -m 0644 "$(dirname "$0")/fshub.service" /etc/systemd/system/fshub.service
# no console cursor blinking over the panel
grep -q "vt.global_cursor_default=0" /boot/firmware/cmdline.txt 2>/dev/null || \
  sed -i 's/$/ vt.global_cursor_default=0/' /boot/firmware/cmdline.txt 2>/dev/null || true
systemctl daemon-reload
systemctl enable --now fshub
echo "fshub installed and started. Logs: journalctl -u fshub -f"
