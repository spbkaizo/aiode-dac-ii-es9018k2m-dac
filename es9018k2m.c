/*
 * Driver for the ESS SABRE9018Q2C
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


#include <linux/init.h>
#include <linux/module.h>
#include <linux/regmap.h>
#include <linux/i2c.h>
#include <linux/version.h>
#include <sound/soc.h>
#include <sound/pcm_params.h>
#include <sound/tlv.h>

#include "es9018k2m.h"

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
 * overwritten.  The ASoC core calls this from process context, where
 * sleeping I2C transfers are allowed.
 */
static int es9018k2m_mute_stream(struct snd_soc_dai *dai, int mute,
				 int direction)
{
	int ret;

	ret = snd_soc_component_update_bits(dai->component,
					    ES9018K2M_GENERAL_SET,
					    ES9018K2M_MUTE_MASK,
					    mute ? ES9018K2M_MUTE_MASK : 0);

	return ret < 0 ? ret : 0;
}

/* Volume Scale: 0 dB down to -127.5 dB in 0.5 dB steps */
static const DECLARE_TLV_DB_SCALE(volume_tlv, -12750, 50, 1);

/* Control */
static const struct snd_kcontrol_new es9018k2m_controls[] = {
	SOC_DOUBLE_R_TLV("Digital Playback Volume", ES9018K2M_VOLUME1,
			 ES9018K2M_VOLUME2, 0, 255, 1, volume_tlv),
};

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
	struct regmap *regmap;
	unsigned int status, chip_id;
	int ret;

	regmap = devm_regmap_init_i2c(i2c, &es9018k2m_regmap);
	if (IS_ERR(regmap))
		return PTR_ERR(regmap);

	ret = regmap_read(regmap, ES9018K2M_CHIP_STATUS, &status);
	if (ret)
		return dev_err_probe(dev, ret, "no response from chip\n");

	chip_id = (status & ES9018K2M_CHIP_ID_MASK) >> ES9018K2M_CHIP_ID_SHIFT;
	if (chip_id != ES9018K2M_CHIP_ID)
		dev_warn(dev, "unexpected chip id %u\n", chip_id);

	/* Stay muted until a stream starts */
	ret = regmap_update_bits(regmap, ES9018K2M_GENERAL_SET,
				 ES9018K2M_MUTE_MASK, ES9018K2M_MUTE_MASK);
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
	.id_table = es9018k2m_i2c_id,
};
module_i2c_driver(es9018k2m_i2c_driver);

MODULE_DESCRIPTION("AIODE DAC II codec driver");
MODULE_AUTHOR("Simon B <simonb@kaizo.org>");
MODULE_AUTHOR("Satoru Kawase <satoru.kawase@gmail.com>");
MODULE_LICENSE("GPL");
