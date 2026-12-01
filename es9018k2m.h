/*
 * es9018k2m.h  --  es9018k2m Soc Audio driver
 *
 * Copyright 2005 Openedhand Ltd.
 *
 * Author: Richard Purdie <richard@openedhand.com>
 *
 * Based on es9018k2m.h
 *
 * This program is free software; you can redistribute it and/or modify
 * it under the terms of the GNU General Public License version 2 as
 * published by the Free Software Foundation.
 */

#ifndef _ES9018K2M_H
#define _ES9018K2M_H

#include <linux/regmap.h>
#include <linux/regulator/consumer.h>
#include <linux/of_device.h>
#include <sound/soc.h>
#include <linux/mutex.h>

/* ES9018K2M register space */

#define ES9018K2M_SYSTEM_SETTING    			0x00
#define ES9018K2M_INPUT_CONFIG   			0x01
#define ES9018K2M_AUTOMUTE_TIME   			0x04
#define ES9018K2M_AUTOMUTE_LEVEL   			0x05
#define ES9018K2M_DEEMPHASIS    			0x06
#define ES9018K2M_GENERAL_SET   			0x07
#define ES9018K2M_GPIO_CONFIG      			0x08
#define ES9018K2M_W_MODE_CONTROL    			0x09
#define ES9018K2M_V_MODE_CONTROL    			0x0A
#define ES9018K2M_CHANNEL_MAP    			0x0B
#define ES9018K2M_DPLL   				0x0C
#define ES9018K2M_THD_COMPENSATION   			0x0D
#define ES9018K2M_SOFT_START	   			0x0E
#define ES9018K2M_VOLUME1	   			0x0F
#define ES9018K2M_VOLUME2	   			0x10
#define ES9018K2M_MASTERTRIM0	   			0x11
#define ES9018K2M_MASTERTRIM1	   			0x12
#define ES9018K2M_MASTERTRIM2	  			0x13
#define ES9018K2M_MASTERTRIM3	   			0x14
#define ES9018K2M_INPUT_SELECT	   			0x15
#define ES9018K2M_2_HARMONIC_COMPENSATION_0	    	0x16
#define ES9018K2M_2_HARMONIC_COMPENSATION_1	    	0x17
#define ES9018K2M_3_HARMONIC_COMPENSATION_0	    	0x18
#define ES9018K2M_3_HARMONIC_COMPENSATION_1	    	0x19
//#for V version
#define ES9018K2M_program_FIR_ADDR	      		0x1A
#define ES9018K2M_program_FIR_DATA1	   		0x1B
#define ES9018K2M_program_FIR_DATA2	   		0x1C
#define ES9018K2M_program_FIR_DATAC	   		0x1D
#define ES9018K2M_program_FIR_CONTROL	   		0x1E

#define ES9018K2M_CACHEREGNUM 	0x1E

#define ES9018K2M_MASTER_MODE			ES9018K2M_V_MODE_CONTROL

/* Read-only status registers */
#define ES9018K2M_CHIP_STATUS			0x40
#define ES9018K2M_MAX_REGISTER			0x5D

#define ES9018K2M_DPLL_RATIO			0x42	/* 4 bytes, LSB first */
#define ES9018K2M_DPLL_BW_I2S_MASK		0xF0
#define ES9018K2M_DPLL_BW_I2S_LOWEST		0x10
#define ES9018K2M_THD_C2			0x16	/* 2 bytes, LSB first */
#define ES9018K2M_THD_C3			0x18	/* 2 bytes, LSB first */

/* Programmable oversampling filter (revision V) */
#define ES9018K2M_FIR_ADDR			0x1A	/* bit 7: stage 2, 6:0 index */
#define ES9018K2M_FIR_COEFF			0x1B	/* 3 bytes, LSB first */
#define ES9018K2M_FIR_CONTROL			0x1E
#define ES9018K2M_FIR_STAGE2			0x80
#define ES9018K2M_FIR_CTL_EN			0x01	/* use the custom filter */
#define ES9018K2M_FIR_CTL_WE			0x02	/* coefficient write enable */
#define ES9018K2M_FIR_CTL_EVEN			0x04	/* stage 2: 28 taps, not 27 */
#define ES9018K2M_FIR_CTL_KEEP			(ES9018K2M_FIR_CTL_EN | ES9018K2M_FIR_CTL_EVEN)
#define ES9018K2M_FIR1_COEFFS			128
#define ES9018K2M_FIR2_COEFFS			16
#define ES9018K2M_FIR_BYTES_PER_COEFF		3

/* Bit fields */
#define ES9018K2M_STATUS_LOCK			0x01
#define ES9018K2M_STATUS_AUTOMUTE		0x02
#define ES9018K2M_SOFT_START_BIT		0x80
#define ES9018K2M_I2S_LENGTH_MASK		0xC0
#define ES9018K2M_I2S_LENGTH_16			0x00
#define ES9018K2M_I2S_LENGTH_24			0x40
#define ES9018K2M_I2S_LENGTH_32			0x80
/* auto_input_select off, input_select I2S */
#define ES9018K2M_INPUT_SELECT_MASK		0x0F
#define ES9018K2M_INPUT_SELECT_I2S		0x00
#define ES9018K2M_MUTE_MASK			0x03
#define ES9018K2M_STOP_DIV_MASK			0x0F
#define ES9018K2M_STOP_DIV_DEFAULT		0x05
#define ES9018K2M_CHIP_ID_MASK			0x1C
#define ES9018K2M_CHIP_ID_SHIFT			2
#define ES9018K2M_CHIP_ID			4

/* Attenuation in 0.5 dB steps: 0x80 is -64 dB */
#define ES9018K2M_VOLUME_INIT			0x80

#define ES9018K2M_SYSCLK_MCLK 1

#endif
