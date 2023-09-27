
#
ALlow panel builders to use their own panel, firmware. Essentially use any board you like.
Board agnostic, choose any board you like as long as it can present itself as a serial USB port when connected to a PC
Keep simple logic in the micro processor board - these are hard to debug and complex logic takes a long time to get right. 
Keep the actual logic in the hub via high level go functions.
Flight simulator agnostic - you can replace the flight simulator interface with your own implementation and all your panels will continue to work

#
Three parts
.Panel Protocol - panels send events and receive variables. You can access the panel protocl via serial USB or TCP.
.Simulator interface
.Connector - configuration to connect Panels to Simulator events and variables


# configure PI 3 for serial panel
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