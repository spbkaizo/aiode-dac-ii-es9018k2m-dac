# Response to the Audio Science Review measurements

[Audio Science Review reviewed the Aoide DAC II in 2019](https://www.audiosciencereview.com/forum/index.php?threads/review-and-measurements-of-aoide-dac-ii-pi-hat.8662/)
and concluded it was "a broken implementation in the configuration I tested". This note
sets out what the review got right, what it got wrong, and the likely cause of what it
saw. The measurements are in chart images that this note does not reproduce; it relies on
the reviewer's text and the replies. Nothing here was re-measured on the analogue side:
there is no analyser on the test Pi, so the explanation below is a hypothesis backed by the
datasheet and the board photos, not a measurement.

## What the review found

- At 0 dBFS, 1 kHz, 44.1 kHz/24-bit, the output was 2.3 V and "severely clipping", with
  heavy harmonic distortion.
- With the input 6 dB lower the output no longer clipped. Going lower made SINAD worse
  "as noise takes over".
- Jitter was "clean but with elevated noise floor"; multitone intermodulation was low.
- The test setup was Ropieee with Roon, on a Raspberry Pi. Pi model, kernel, volume
  setting and filter setting are not stated.

## What the review got right

- The output does clip if the DAC is driven to 0 dBFS. The ES9018K2M datasheet gives a
  full-scale swing of 0.924 x AVCC per output pin, 3.05 Vp-p at 3.3 V. Across both pins
  that is about 6.1 Vp-p, or 2.16 Vrms, which is close to the 2.3 V measured.
- The board has no output buffer. In the [board photos](../images/) the RCA sockets are fed
  from the DAC chip through MELF resistor and capacitor pairs only. Nothing limits the level
  before the socket.
- The noise floor is board-limited. With only a resistor I/V stage and a 3.3 V rail
  derived from the Pi, the chip's quoted 127 dB dynamic range is not reachable. That the
  noise floor is high is plausible; the cause is not measured here.

## Where the conclusion goes too far

1. **No driver headroom.** Other Pi DAC drivers cap the maximum volume so users cannot
   overdrive the output. A commenter in the thread made this point. Ropieee does not ship
   this driver, so the reviewer tested the board at the chip's power-on setting of 0 dB,
   the one level the board cannot reproduce cleanly. The chip, volume control and master
   trim are not defective; they are being asked for more than the analogue side can carry.
2. **Not a digital gain bug.** One commenter suggested uninitialised digital gain in the
   chip. The datasheet has no such gain: master trim "should never exceed 32'h7fffffff", so
   it can only lower the level, and THD compensation is bypassed by default. The driver in
   this repository leaves both alone.
3. **The headphone jack is not wired to the RCAs.** The review says it is, and that it has
   "high impedance and low power". The board has a separate TPA6133A2 headphone amplifier,
   as a commenter noted and the manufacturer's annotated photo shows.
4. **Only one output, one level and one setup were tested.** "Broken implementation in the
   configuration I tested" is a fair reading of the clipping result. It is not a finding
   about the board at a sensible level, and the reviewer said as much.

## What this driver does about it

- Starts at -64 dB (`ES9018K2M_VOLUME_INIT`), never at the chip's 0 dB power-on level.
- Locks the input to I2S, so a 24-bit stream cannot be mistaken for DSD.
- Starts with the narrowest DPLL bandwidth. At the chip's default the clock ratio scatters
  by 8 ppm at 44.1 kHz and 134 ppm at 48 kHz; at the narrowest it is about 1 ppm, and lock
  holds at every rate from 8 kHz to 384 kHz. This addresses clock quality, not the clipping.
- Exposes the filter, channel, DPLL, automute and soft-start settings, and a custom filter
  loader, as mixer controls.

## What it does not do

- It does not cap the maximum volume. For RCA use, keep the volume below about -6 dB. The
  headphone amplifier shares the DAC volume, so a hard cap would also quieten the
  headphones; the right limit depends on which output you use.
- It cannot raise the noise floor of the board. The datasheet figure of 127 dB needs a
  cleaner supply and an output stage the board does not have.

## Not yet checked

- The analogue output at any level, by anyone. A level sweep with an analyser would settle
  the clipping threshold and the headroom cap that is needed.
- The filter shape in the review's white-noise chart ("slow response but decent
  attenuation"). The chip's default is fast roll-off, so the review may have used a
  different setting; the setup does not say.
- Whether the clipping is in the DAC pins or somewhere after them. Both outputs are summed
  by the board resistors; the schematic would say how.
