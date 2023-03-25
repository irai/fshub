
# configure PI 3 for serial comms
## enable serial and disable console
```
sudo raspi-config
 - Interfacing Options
   Serial : disable login shell and enable serial

vi /boot/config.txt and add the following lines
enable_uart=1
dtoverlay=disable-bt
sudo reboot
```