// SPDX-License-Identifier: GPL-2.0-only
/*
 * Driver for the ESS ES9018K2M
 *
 * Author: Satoru Kawase, Takahito Nishiara
 *      Copyright 2016
 *
 * This program is free software; you can redistribute it and/or
 * modify it under the terms of the GNU General Public License
 * version 2 as published by the Free Software Foundation.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU
 * General Public License for more details.
 */


#include <linux/clk.h>
#include <linux/delay.h>
#include <linux/init.h>
#include <linux/module.h>
#include <linux/regmap.h>
#include <linux/i2c.h>
#include <linux/mutex.h>
#include <linux/version.h>
#include <sound/soc.h>
#include <sound/pcm_params.h>
#include <sound/tlv.h>

#include "es9018k2m.h"

static int max_volume_db;
module_param(max_volume_db, int, 0444);
MODULE_PARM_DESC(max_volume_db,
		 "Highest volume the mixer allows, in dB from -127 to 0 (default 0)");

struct es9018k2m_priv {
	struct regmap *regmap;
	unsigned long mclk_rate;	/* 0 if the device tree gives no clock */
	struct mutex lock;		/* protects everything below */
	bool stream_muted;
	unsigned int user_mute;		/* mute bits chosen with the mixer */
	/* The coefficient RAM cannot be read back, so keep what was loaded */
	u8 fir[2][ES9018K2M_FIR1_COEFFS * ES9018K2M_FIR_BYTES_PER_COEFF];
};

static bool es9018k2m_writeable(struct device *dev, unsigned int reg)
{
	/* Registers 2 and 3 are reserved */
	return reg <= ES9018K2M_CACHEREGNUM && reg != 2 && reg != 3;
}

static bool es9018k2m_readable(struct device *dev, unsigned int reg)
{
	return es9018k2m_writeable(dev, reg) ||
	       (reg >= ES9018K2M_CHIP_STATUS && reg <= ES9018K2M_MAX_REGISTER);
}

static bool es9018k2m_volatile(struct device *dev, unsigned int reg)
{
	/* Read-only status registers must never be served from the cache */
	return reg >= ES9018K2M_CHIP_STATUS;
}

/*
 * Use the chip's soft mute so that the user's volume setting is never
 * overwritten.  A channel is muted if no stream is running or the user
 * switched it off.  Caller holds lock.
 */
static int es9018k2m_apply_mute(struct es9018k2m_priv *priv)
{
	return regmap_update_bits(priv->regmap, ES9018K2M_GENERAL_SET,
				  ES9018K2M_MUTE_MASK,
				  priv->stream_muted ? ES9018K2M_MUTE_MASK :
						       priv->user_mute);
}

/* The ASoC core calls this from process context, where I2C may sleep. */
static int es9018k2m_mute_stream(struct snd_soc_dai *dai, int mute,
				 int direction)
{
	struct es9018k2m_priv *priv =
		snd_soc_component_get_drvdata(dai->component);
	int ret;

	mutex_lock(&priv->lock);
	priv->stream_muted = mute;
	ret = es9018k2m_apply_mute(priv);
	mutex_unlock(&priv->lock);

	return ret;
}

static int es9018k2m_switch_get(struct snd_kcontrol *kcontrol,
				struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);

	mutex_lock(&priv->lock);
	uc->value.integer.value[0] = !(priv->user_mute & BIT(0));
	uc->value.integer.value[1] = !(priv->user_mute & BIT(1));
	mutex_unlock(&priv->lock);

	return 0;
}

static int es9018k2m_switch_put(struct snd_kcontrol *kcontrol,
				struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);
	unsigned int mute = 0;
	int ret = 0;

	if (!uc->value.integer.value[0])
		mute |= BIT(0);
	if (!uc->value.integer.value[1])
		mute |= BIT(1);

	mutex_lock(&priv->lock);
	if (mute != priv->user_mute) {
		priv->user_mute = mute;
		ret = es9018k2m_apply_mute(priv);
		if (!ret)
			ret = 1;	/* value changed */
	}
	mutex_unlock(&priv->lock);

	return ret;
}

/*
 * THD compensation coefficients: signed 16 bit, low byte first.  The
 * registers are accessed one at a time.
 */
static int es9018k2m_thd_info(struct snd_kcontrol *kcontrol,
			      struct snd_ctl_elem_info *info)
{
	info->type = SNDRV_CTL_ELEM_TYPE_INTEGER;
	info->count = 1;
	info->value.integer.min = S16_MIN;
	info->value.integer.max = S16_MAX;
	return 0;
}

static int es9018k2m_thd_read(struct es9018k2m_priv *priv, unsigned int reg,
			      s16 *value)
{
	unsigned int lo, hi;
	int ret;

	ret = regmap_read(priv->regmap, reg, &lo);
	if (ret)
		return ret;
	ret = regmap_read(priv->regmap, reg + 1, &hi);
	if (ret)
		return ret;

	*value = (s16)(hi << 8 | lo);
	return 0;
}

static int es9018k2m_thd_get(struct snd_kcontrol *kcontrol,
			     struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);
	s16 value;
	int ret;

	mutex_lock(&priv->lock);
	ret = es9018k2m_thd_read(priv, kcontrol->private_value, &value);
	mutex_unlock(&priv->lock);
	if (ret)
		return ret;

	uc->value.integer.value[0] = value;
	return 0;
}

static int es9018k2m_thd_put(struct snd_kcontrol *kcontrol,
			     struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);
	unsigned int reg = kcontrol->private_value;
	long value = uc->value.integer.value[0];
	s16 old;
	int ret;

	if (value < S16_MIN || value > S16_MAX)
		return -EINVAL;

	mutex_lock(&priv->lock);
	ret = es9018k2m_thd_read(priv, reg, &old);
	if (ret || value == old)
		goto unlock;

	ret = regmap_write(priv->regmap, reg, value & 0xff);
	if (!ret)
		ret = regmap_write(priv->regmap, reg + 1, (value >> 8) & 0xff);
	if (!ret)
		ret = 1;	/* value changed */
unlock:
	mutex_unlock(&priv->lock);

	return ret;
}

#define ES9018K2M_THD(xname, xreg) {			\
	.iface = SNDRV_CTL_ELEM_IFACE_MIXER,		\
	.name = xname,					\
	.info = es9018k2m_thd_info,			\
	.get = es9018k2m_thd_get,			\
	.put = es9018k2m_thd_put,			\
	.private_value = xreg,				\
}

/*
 * Programmable oversampling filter.  Each stage is a bytes control holding
 * 24-bit coefficients, three bytes each, least significant byte first.
 * Stage 1 has 128 coefficients, stage 2 has 16 (only the first 14 are used).
 * The chip bypasses the custom filter while its write enable bit is set, so
 * the outputs are muted for the duration of a load.
 */
static unsigned int es9018k2m_fir_size(unsigned int stage)
{
	return (stage ? ES9018K2M_FIR2_COEFFS : ES9018K2M_FIR1_COEFFS) *
	       ES9018K2M_FIR_BYTES_PER_COEFF;
}

static int es9018k2m_fir_info(struct snd_kcontrol *kcontrol,
			      struct snd_ctl_elem_info *info)
{
	info->type = SNDRV_CTL_ELEM_TYPE_BYTES;
	info->count = es9018k2m_fir_size(kcontrol->private_value);
	return 0;
}

static int es9018k2m_fir_get(struct snd_kcontrol *kcontrol,
			     struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);
	unsigned int stage = kcontrol->private_value;

	mutex_lock(&priv->lock);
	memcpy(uc->value.bytes.data, priv->fir[stage], es9018k2m_fir_size(stage));
	mutex_unlock(&priv->lock);

	return 0;
}

/* Caller holds lock */
static int es9018k2m_fir_load(struct es9018k2m_priv *priv, unsigned int stage,
			      const u8 *data)
{
	unsigned int i, n = es9018k2m_fir_size(stage) /
			    ES9018K2M_FIR_BYTES_PER_COEFF;
	int ret, ret2;

	ret = regmap_update_bits(priv->regmap, ES9018K2M_GENERAL_SET,
				 ES9018K2M_MUTE_MASK, ES9018K2M_MUTE_MASK);
	if (ret)
		return ret;

	/*
	 * Touch only the write enable bit, atomically, so a concurrent change
	 * to the custom filter switch is not overwritten.  The _write_bits
	 * variant always writes, as the chip needs a write per coefficient.
	 */
	for (i = 0; i < n && !ret; i++) {
		ret = regmap_write(priv->regmap, ES9018K2M_FIR_ADDR,
				   (stage ? ES9018K2M_FIR_STAGE2 : 0) | i);
		if (!ret)
			ret = regmap_bulk_write(priv->regmap, ES9018K2M_FIR_COEFF,
				data + i * ES9018K2M_FIR_BYTES_PER_COEFF,
				ES9018K2M_FIR_BYTES_PER_COEFF);
		if (!ret)
			ret = regmap_write_bits(priv->regmap, ES9018K2M_FIR_CONTROL,
						ES9018K2M_FIR_CTL_WE,
						ES9018K2M_FIR_CTL_WE);
	}

	/* Always drop the write enable bit again */
	ret2 = regmap_write_bits(priv->regmap, ES9018K2M_FIR_CONTROL,
				 ES9018K2M_FIR_CTL_WE, 0);
	if (!ret)
		ret = ret2;

	ret2 = es9018k2m_apply_mute(priv);
	return ret ? ret : ret2;
}

static int es9018k2m_fir_put(struct snd_kcontrol *kcontrol,
			     struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);
	unsigned int stage = kcontrol->private_value;
	unsigned int size = es9018k2m_fir_size(stage);
	int ret;

	mutex_lock(&priv->lock);
	if (!memcmp(priv->fir[stage], uc->value.bytes.data, size)) {
		mutex_unlock(&priv->lock);
		return 0;
	}

	ret = es9018k2m_fir_load(priv, stage, uc->value.bytes.data);
	if (!ret)
		memcpy(priv->fir[stage], uc->value.bytes.data, size);
	mutex_unlock(&priv->lock);

	return ret ? ret : 1;
}

#define ES9018K2M_FIR(xname, xstage) {			\
	.iface = SNDRV_CTL_ELEM_IFACE_MIXER,		\
	.name = xname,					\
	.info = es9018k2m_fir_info,			\
	.get = es9018k2m_fir_get,			\
	.put = es9018k2m_fir_put,			\
	.private_value = xstage,			\
}

/* Read-only status: lock and automute flags, and the measured sample rate */
static int es9018k2m_status_get(struct snd_kcontrol *kcontrol,
				struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);
	unsigned int status;
	int ret;

	ret = regmap_read(priv->regmap, ES9018K2M_CHIP_STATUS, &status);
	if (ret)
		return ret;

	uc->value.integer.value[0] = !!(status & kcontrol->private_value);
	return 0;
}

static int es9018k2m_rate_info(struct snd_kcontrol *kcontrol,
			       struct snd_ctl_elem_info *info)
{
	info->type = SNDRV_CTL_ELEM_TYPE_INTEGER;
	info->count = 1;
	info->value.integer.min = 0;
	info->value.integer.max = 1000000;
	return 0;
}

static int es9018k2m_rate_get(struct snd_kcontrol *kcontrol,
			      struct snd_ctl_elem_value *uc)
{
	struct snd_soc_component *component = snd_kcontrol_chip(kcontrol);
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);
	unsigned int status, byte, i;
	u32 ratio = 0;
	int ret;

	ret = regmap_read(priv->regmap, ES9018K2M_CHIP_STATUS, &status);
	if (ret)
		return ret;

	uc->value.integer.value[0] = 0;
	if (!(status & ES9018K2M_STATUS_LOCK))
		return 0;

	/* Reading the low byte latches the other three */
	mutex_lock(&priv->lock);
	for (i = 0; i < 4; i++) {
		ret = regmap_read(priv->regmap, ES9018K2M_DPLL_RATIO + i, &byte);
		if (ret)
			break;
		ratio |= byte << (8 * i);
	}
	mutex_unlock(&priv->lock);
	if (ret)
		return ret;

	uc->value.integer.value[0] = ((u64)ratio * priv->mclk_rate) >> 32;
	return 0;
}

#define ES9018K2M_STATUS(xname, xmask) {		\
	.iface = SNDRV_CTL_ELEM_IFACE_MIXER,		\
	.name = xname,					\
	.access = SNDRV_CTL_ELEM_ACCESS_READ |		\
		  SNDRV_CTL_ELEM_ACCESS_VOLATILE,	\
	.info = snd_ctl_boolean_mono_info,		\
	.get = es9018k2m_status_get,			\
	.private_value = xmask,				\
}

static const struct snd_kcontrol_new es9018k2m_rate_control = {
	.iface = SNDRV_CTL_ELEM_IFACE_MIXER,
	.name = "DAC Measured Sample Rate",
	.access = SNDRV_CTL_ELEM_ACCESS_READ | SNDRV_CTL_ELEM_ACCESS_VOLATILE,
	.info = es9018k2m_rate_info,
	.get = es9018k2m_rate_get,
};

static const char * const es9018k2m_filter_texts[] = {
	"Fast Roll-Off", "Slow Roll-Off", "Minimum Phase"
};
static SOC_ENUM_SINGLE_DECL(es9018k2m_filter_enum, ES9018K2M_GENERAL_SET, 5,
			    es9018k2m_filter_texts);

static const char * const es9018k2m_iir_texts[] = {
	"47k", "50k", "60k", "70k"
};
static SOC_ENUM_SINGLE_DECL(es9018k2m_iir_enum, ES9018K2M_GENERAL_SET, 2,
			    es9018k2m_iir_texts);

/* Bit 6 bypasses de-emphasis, bits 5:4 choose the curve */
static const char * const es9018k2m_deemph_texts[] = {
	"Off", "32kHz", "44.1kHz", "48kHz"
};
static const unsigned int es9018k2m_deemph_values[] = { 4, 0, 1, 2 };
static SOC_VALUE_ENUM_SINGLE_DECL(es9018k2m_deemph_enum, ES9018K2M_DEEMPHASIS,
				  4, 0x7, es9018k2m_deemph_texts,
				  es9018k2m_deemph_values);

/* Bit 0 chooses the source of output 1, bit 1 of output 2 (0 = left) */
static const char * const es9018k2m_channel_texts[] = {
	"Stereo", "Swapped", "Mono Left", "Mono Right"
};
static const unsigned int es9018k2m_channel_values[] = { 2, 1, 0, 3 };
static SOC_VALUE_ENUM_SINGLE_DECL(es9018k2m_channel_enum,
				  ES9018K2M_CHANNEL_MAP, 0, 0x3,
				  es9018k2m_channel_texts,
				  es9018k2m_channel_values);

/* GPIO pin functions; 3 (MCLK output) and the input modes are not offered */
static const char * const es9018k2m_gpio_texts[] = {
	"Automute", "DPLL Lock", "Minimum Volume", "Lock Interrupt",
	"Automute Interrupt", "Lock or Automute Interrupt", "Low", "High"
};
static const unsigned int es9018k2m_gpio_values[] = { 0, 1, 2, 4, 5, 6, 7, 15 };
static SOC_VALUE_ENUM_SINGLE_DECL(es9018k2m_gpio1_enum, ES9018K2M_GPIO_CONFIG,
				  0, 0xf, es9018k2m_gpio_texts,
				  es9018k2m_gpio_values);
static SOC_VALUE_ENUM_SINGLE_DECL(es9018k2m_gpio2_enum, ES9018K2M_GPIO_CONFIG,
				  4, 0xf, es9018k2m_gpio_texts,
				  es9018k2m_gpio_values);

/* Volume Scale: 0 dB down to -127.5 dB in 0.5 dB steps */
static const DECLARE_TLV_DB_SCALE(volume_tlv, -12750, 50, 1);

/* Automute threshold in 1 dB steps below full scale */
static const DECLARE_TLV_DB_SCALE(automute_tlv, -12700, 100, 0);

/* Controls.  Defaults are the chip's, except volume and DPLL bandwidth. */
static const struct snd_kcontrol_new es9018k2m_controls[] = {
	/* Must stay first: max_volume_db limits it */
	SOC_DOUBLE_R_TLV("Digital Playback Volume", ES9018K2M_VOLUME1,
			 ES9018K2M_VOLUME2, 0, 255, 1, volume_tlv),
	SOC_DOUBLE_EXT("Digital Playback Switch", SND_SOC_NOPM, 0, 1, 1, 0,
		       es9018k2m_switch_get, es9018k2m_switch_put),

	/* Filters */
	SOC_ENUM("DSP Filter Shape", es9018k2m_filter_enum),
	SOC_ENUM("IIR Filter Bandwidth", es9018k2m_iir_enum),
	SOC_SINGLE("IIR Filter Switch", ES9018K2M_INPUT_SELECT, 2, 1, 1),
	/* Off bypasses the chip's own 8x filter: only for input already upsampled 8x */
	SOC_SINGLE("Oversampling Filter Switch", ES9018K2M_INPUT_SELECT, 0, 1, 1),
	SOC_ENUM("Deemphasis", es9018k2m_deemph_enum),

	/* Routing */
	SOC_ENUM("Channel Mode", es9018k2m_channel_enum),
	SOC_DOUBLE("Phase Invert Switch", ES9018K2M_CHANNEL_MAP, 2, 3, 1, 0),

	/* Clock recovery and muting behaviour */
	SOC_SINGLE_RANGE("DPLL Bandwidth", ES9018K2M_DPLL, 4, 1, 15, 0),
	SOC_SINGLE("Volume Ramp Time", ES9018K2M_DEEMPHASIS, 0, 7, 0),
	SOC_SINGLE("Lock Loss Mute Switch", ES9018K2M_SOFT_START, 5, 1, 0),
	SOC_SINGLE("Lock Loss Output Low Switch", ES9018K2M_SOFT_START, 6, 1, 0),
	SOC_SINGLE("Soft Start Time", ES9018K2M_SOFT_START, 0, 20, 0),
	SOC_SINGLE("Automute Time", ES9018K2M_AUTOMUTE_TIME, 0, 255, 0),
	SOC_SINGLE_TLV("Automute Threshold", ES9018K2M_AUTOMUTE_LEVEL, 0, 127,
		       1, automute_tlv),
	SOC_SINGLE("Automute Ramp Down Switch", ES9018K2M_AUTOMUTE_LEVEL, 7,
		   1, 0),

	/* Harmonic distortion compensation; needs measurement gear to tune */
	SOC_SINGLE("THD Compensation Switch", ES9018K2M_THD_COMPENSATION, 6,
		   1, 1),
	ES9018K2M_THD("THD 2nd Harmonic Coefficient", ES9018K2M_THD_C2),
	ES9018K2M_THD("THD 3rd Harmonic Coefficient", ES9018K2M_THD_C3),

	/* Custom oversampling filter; load both stages before enabling it */
	SOC_SINGLE("Custom Filter Switch", ES9018K2M_FIR_CONTROL, 0, 1, 0),
	SOC_SINGLE("Custom Filter Even Stage 2 Switch", ES9018K2M_FIR_CONTROL, 2,
		   1, 0),
	ES9018K2M_FIR("Custom Filter Stage 1 Coefficients", 0),
	ES9018K2M_FIR("Custom Filter Stage 2 Coefficients", 1),

	/* What the two GPIO pins signal; the board may route them to LEDs */
	SOC_ENUM("GPIO1 Function", es9018k2m_gpio1_enum),
	SOC_ENUM("GPIO2 Function", es9018k2m_gpio2_enum),

	ES9018K2M_STATUS("DAC Locked", ES9018K2M_STATUS_LOCK),
	ES9018K2M_STATUS("DAC Automuted", ES9018K2M_STATUS_AUTOMUTE),
};

/*
 * Cap the volume for every user of the mixer.  This runs before the core adds
 * the controls, and the core rejects writes above platform_max.
 */
static void es9018k2m_limit_volume(struct device *dev)
{
	struct soc_mixer_control *mc =
		(struct soc_mixer_control *)es9018k2m_controls[0].private_value;

	if (!max_volume_db)
		return;

	if (max_volume_db > 0 || max_volume_db < -127) {
		dev_warn(dev, "ignoring max_volume_db=%d, not in -127..0\n",
			 max_volume_db);
		return;
	}

	mc->platform_max = 255 + 2 * max_volume_db;	/* 0.5 dB steps */
}

static int es9018k2m_component_probe(struct snd_soc_component *component)
{
	struct es9018k2m_priv *priv = snd_soc_component_get_drvdata(component);

	es9018k2m_limit_volume(component->dev);

	/* The rate calculation needs the master clock frequency */
	if (!priv->mclk_rate)
		return 0;

	return snd_soc_add_component_controls(component,
					      &es9018k2m_rate_control, 1);
}

static const unsigned int es9018k2m_dai_rates[] = {
	8000, 11025, 16000, 22050, 32000, 44100, 48000, 64000, 88200, 96000,
	176400, 192000, 352800, 384000
};

static const struct snd_pcm_hw_constraint_list es9018k2m_constraints = {
	.list  = es9018k2m_dai_rates,
	.count = ARRAY_SIZE(es9018k2m_dai_rates),
};

static int es9018k2m_dai_startup(struct snd_pcm_substream *substream,
				 struct snd_soc_dai *dai)
{
	return snd_pcm_hw_constraint_list(substream->runtime, 0,
					  SNDRV_PCM_HW_PARAM_RATE,
					  &es9018k2m_constraints);
}

static int es9018k2m_hw_params(struct snd_pcm_substream *substream,
			       struct snd_pcm_hw_params *params,
			       struct snd_soc_dai *dai)
{
	struct snd_soc_component *component = dai->component;
	unsigned int length, stop_div;
	int ret;

	/*
	 * With its own filter bypassed the chip needs input that is already
	 * oversampled 8x.  The switch may have been restored after a reboot.
	 */
	if (params_rate(params) < ES9018K2M_BYPASS_MIN_RATE &&
	    (snd_soc_component_read(component, ES9018K2M_INPUT_SELECT) &
	     ES9018K2M_BYPASS_OSF)) {
		dev_err_ratelimited(component->dev,
				    "%u Hz refused: turn on 'Oversampling Filter Switch' or upsample to 352.8/384 kHz\n",
				    params_rate(params));
		return -EINVAL;
	}

	switch (params_format(params)) {
	case SNDRV_PCM_FORMAT_S16_LE:
		length = ES9018K2M_I2S_LENGTH_16;
		break;
	case SNDRV_PCM_FORMAT_S24_LE:
		/* The Pi sends 48 bit clocks per frame, not 64 */
		length = ES9018K2M_I2S_LENGTH_24;
		break;
	case SNDRV_PCM_FORMAT_S32_LE:
		length = ES9018K2M_I2S_LENGTH_32;
		break;
	default:
		return -EINVAL;
	}

	ret = snd_soc_component_update_bits(component, ES9018K2M_INPUT_CONFIG,
					    ES9018K2M_I2S_LENGTH_MASK, length);
	if (ret < 0)
		return ret;

	/* The datasheet requires stop_div = 0 above 96 kHz */
	stop_div = params_rate(params) > 96000 ? 0 : ES9018K2M_STOP_DIV_DEFAULT;

	ret = snd_soc_component_update_bits(component, ES9018K2M_MASTER_MODE,
					    ES9018K2M_STOP_DIV_MASK, stop_div);

	return ret < 0 ? ret : 0;
}

static int es9018k2m_set_fmt(struct snd_soc_dai *dai, unsigned int fmt)
{
	if ((fmt & SND_SOC_DAIFMT_FORMAT_MASK) != SND_SOC_DAIFMT_I2S)
		return -EINVAL;

	if ((fmt & SND_SOC_DAIFMT_INV_MASK) != SND_SOC_DAIFMT_NB_NF)
		return -EINVAL;

	/* Only clock consumer mode is implemented */
	if ((fmt & SND_SOC_DAIFMT_CLOCK_PROVIDER_MASK) != SND_SOC_DAIFMT_CBC_CFC)
		return -EINVAL;

	return 0;
}

static const struct snd_soc_dai_ops es9018k2m_dai_ops = {
	.startup         = es9018k2m_dai_startup,
	.hw_params       = es9018k2m_hw_params,
	.set_fmt         = es9018k2m_set_fmt,
	.mute_stream     = es9018k2m_mute_stream,
	.no_capture_mute = 1,
};

static struct snd_soc_dai_driver es9018k2m_dai = {
	.name = "es9018k2m-dai",
	.playback = {
		.stream_name  = "Playback",
		.channels_min = 2,
		.channels_max = 2,
		.rates        = SNDRV_PCM_RATE_CONTINUOUS,
		.rate_min     = 8000,
		.rate_max     = 384000,
		.formats      = SNDRV_PCM_FMTBIT_S16_LE |
				SNDRV_PCM_FMTBIT_S24_LE |
				SNDRV_PCM_FMTBIT_S32_LE,
	},
	.ops = &es9018k2m_dai_ops,
};

static const struct snd_soc_component_driver es9018k2m_component_driver = {
	.probe        = es9018k2m_component_probe,
	.controls     = es9018k2m_controls,
	.num_controls = ARRAY_SIZE(es9018k2m_controls),
};

/*
 * No reg_defaults: the chip keeps its registers across a warm reboot, so
 * the cache has to be filled from the hardware.
 */
static const struct regmap_config es9018k2m_regmap = {
	.reg_bits      = 8,
	.val_bits      = 8,
	.max_register  = ES9018K2M_MAX_REGISTER,
	.writeable_reg = es9018k2m_writeable,
	.readable_reg  = es9018k2m_readable,
	.volatile_reg  = es9018k2m_volatile,
	.cache_type    = REGCACHE_RBTREE,
};

static int es9018k2m_i2c_probe(struct i2c_client *i2c)
{
	struct device *dev = &i2c->dev;
	struct es9018k2m_priv *priv;
	struct regmap *regmap;
	struct clk *mclk;
	unsigned int status, chip_id;
	int ret;

	priv = devm_kzalloc(dev, sizeof(*priv), GFP_KERNEL);
	if (!priv)
		return -ENOMEM;

	mutex_init(&priv->lock);

	mclk = devm_clk_get_optional_enabled(dev, NULL);
	if (IS_ERR(mclk))
		return dev_err_probe(dev, PTR_ERR(mclk), "bad master clock\n");
	priv->mclk_rate = clk_get_rate(mclk);	/* 0 for a missing clock */

	regmap = devm_regmap_init_i2c(i2c, &es9018k2m_regmap);
	if (IS_ERR(regmap))
		return PTR_ERR(regmap);

	ret = regmap_read(regmap, ES9018K2M_CHIP_STATUS, &status);
	if (ret)
		return dev_err_probe(dev, ret, "no response from chip\n");

	chip_id = (status & ES9018K2M_CHIP_ID_MASK) >> ES9018K2M_CHIP_ID_SHIFT;
	if (chip_id != ES9018K2M_CHIP_ID)
		dev_warn(dev, "unexpected chip id %u\n", chip_id);

	priv->regmap = regmap;
	priv->stream_muted = true;
	i2c_set_clientdata(i2c, priv);

	/* Stay muted until a stream starts */
	ret = es9018k2m_apply_mute(priv);
	if (ret)
		return ret;

	/* Ramp the outputs back up in case shutdown left them at ground */
	ret = regmap_update_bits(regmap, ES9018K2M_SOFT_START,
				 ES9018K2M_SOFT_START_BIT,
				 ES9018K2M_SOFT_START_BIT);
	if (ret)
		return ret;

	/*
	 * Only I2S is wired up.  Left to auto-detect, the chip can take a
	 * stream for DSD and play noise.
	 */
	ret = regmap_update_bits(regmap, ES9018K2M_INPUT_CONFIG,
				 ES9018K2M_INPUT_SELECT_MASK,
				 ES9018K2M_INPUT_SELECT_I2S);
	if (ret)
		return ret;

	/*
	 * Narrowest DPLL bandwidth.  The Pi's I2S clock wanders by tens of ppm
	 * at the chip's default setting, and only about 1 ppm at the lowest;
	 * lock is still held at every rate from 8 kHz to 384 kHz.
	 */
	ret = regmap_update_bits(regmap, ES9018K2M_DPLL,
				 ES9018K2M_DPLL_BW_I2S_MASK,
				 ES9018K2M_DPLL_BW_I2S_LOWEST);
	if (ret)
		return ret;

	/* The chip powers up at 0 dB (full scale); start much quieter */
	ret = regmap_write(regmap, ES9018K2M_VOLUME1, ES9018K2M_VOLUME_INIT);
	if (ret)
		return ret;

	ret = regmap_write(regmap, ES9018K2M_VOLUME2, ES9018K2M_VOLUME_INIT);
	if (ret)
		return ret;

	return devm_snd_soc_register_component(dev, &es9018k2m_component_driver,
					       &es9018k2m_dai, 1);
}

/* Mute and ramp the outputs to ground before power goes, to avoid a thump */
static void es9018k2m_i2c_shutdown(struct i2c_client *i2c)
{
	struct es9018k2m_priv *priv = i2c_get_clientdata(i2c);

	if (!priv)
		return;

	mutex_lock(&priv->lock);
	priv->stream_muted = true;
	es9018k2m_apply_mute(priv);
	mutex_unlock(&priv->lock);

	regmap_update_bits(priv->regmap, ES9018K2M_SOFT_START,
			   ES9018K2M_SOFT_START_BIT, 0);
	msleep(100);	/* the default ramp takes 84 ms at 100 MHz */
}

static const struct i2c_device_id es9018k2m_i2c_id[] = {
	{ "es9018k2m", },
	{ }
};
MODULE_DEVICE_TABLE(i2c, es9018k2m_i2c_id);

static const struct of_device_id es9018k2m_of_match[] = {
	{ .compatible = "ess,es9018k2m", },
	{ }
};
MODULE_DEVICE_TABLE(of, es9018k2m_of_match);

static struct i2c_driver es9018k2m_i2c_driver = {
	.driver = {
		.name = "es9018k2m-i2c",
		.of_match_table = es9018k2m_of_match,
	},
#if LINUX_VERSION_CODE < KERNEL_VERSION(6, 3, 0)
	.probe_new = es9018k2m_i2c_probe,
#else
	.probe = es9018k2m_i2c_probe,
#endif
	.shutdown = es9018k2m_i2c_shutdown,
	.id_table = es9018k2m_i2c_id,
};
module_i2c_driver(es9018k2m_i2c_driver);

MODULE_DESCRIPTION("AIODE DAC II codec driver");
MODULE_AUTHOR("Simon B <simonb@kaizo.org>");
MODULE_AUTHOR("Satoru Kawase <satoru.kawase@gmail.com>");
MODULE_LICENSE("GPL");
