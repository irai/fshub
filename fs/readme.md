

# configure PI to enable serial
https://spellfoundry.com/2016/05/29/configuring-gpio-serial-port-raspbian-jessie-including-pi-3-4/
So basically, to enable the UART for serial communication other than console:
1) sudo vi /boot/config.txt and add these two lines at the bottom 
   enable_uart=1
   dtoverlay=pi3-miniuart-bt
2) $ sudo systemctl stop serial-getty@ttyS0.service, $ sudo systemctl disable serial-getty@ttyS0.service
3) $ sudo nano /boot/cmdline.txt and remove the line: console=serial0,115200 and save ?

serial0 (/dev/devttyS0) will point to the hardware UART on pins GPIO pins 14 and 15


# add permission to serial ports for current user
sudo usermod -a -G dialout netfilter
