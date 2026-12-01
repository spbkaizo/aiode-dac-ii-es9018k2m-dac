KVER ?= $(shell uname -r)
KDIR ?= /lib/modules/$(KVER)/build
DTC ?= dtc
MODDIR = /lib/modules/$(KVER)/kernel/sound/soc
# Raspberry Pi OS Bookworm and later use /boot/firmware
OVERLAYS ?= $(if $(wildcard /boot/firmware/overlays),/boot/firmware/overlays,/boot/overlays)
DTBO = es9018k2m-dac.dtbo

obj-m := es9018k2m.o

.PHONY: all clean dtbs modules_install modules_remove install_dtb remove_dtb install remove

all:
	$(MAKE) -C $(KDIR) M=$(CURDIR) modules

clean:
	$(MAKE) -C $(KDIR) M=$(CURDIR) clean
	rm -f $(DTBO)

dtbs: $(DTBO)

$(DTBO): es9018k2m-dac-overlay.dts
	$(DTC) -@ -I dts -O dtb -o $@ $<

modules_install:
	install -D -m 0644 es9018k2m.ko $(MODDIR)/codecs/es9018k2m.ko
	depmod -a $(KVER)

modules_remove:
	rm -f $(MODDIR)/codecs/es9018k2m.ko
	depmod -a $(KVER)

install_dtb: dtbs
	install -m 0644 $(DTBO) $(OVERLAYS)/

remove_dtb:
	rm -f $(OVERLAYS)/$(DTBO)

install: all modules_install install_dtb
	modprobe es9018k2m

remove:
	modprobe -r es9018k2m
