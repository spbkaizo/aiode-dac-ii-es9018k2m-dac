# Aoide DAC II hardware notes (draft)

No schematic for this board is public. This is rebuilt from the product photos in
[`images/`](../images/), the [ES9018K2M datasheet](https://www.mouser.com/datasheet/2/1082/ES9018K2M_Datasheet_v3_4-1923459.pdf)
and the [TPA6133A2 datasheet](https://www.ti.com/document-viewer/TPA6133A2/datasheet).
Every entry says whether it was **read** from a photo, **inferred**, or is **unknown**.
Status (2026-12-02): photos of the real board are in and four resistors have been measured;
continuity and live measurements are parked. See the measurement log.

## Photos

The unannotated photos below are of the real board (mine); the vendor product shots are in
the [README](../README.md#the-board) and [`images/`](../images/).

| Photo | Shows |
|---|---|
| [Top, full board](../images/board-top-full-2794.jpg) | Whole top side, silkscreen readable |
| [RCA jacks, clock and U2](../images/board-top-rca-jacks-xo-clock-2787.jpg) | J1/J2, output resistors R19 to R23, Y1/Y2 clock area |
| [Headphone jack and IR header](../images/board-top-headphone-jack-ir-header-2788.jpg) | P6, SJ4, U4, IR sensor |
| [U2 and I2S header, wide](../images/board-top-u2-i2s-closeup-wide-2799.jpg) | U2 with its I2C pads, I2S header and the output resistors |
| [U2 macro](../images/board-u2-es9018k2m-macro-2796.jpg) | ES9018K2M marking and pins |
| [Bottom, full board](../images/board-bottom-full-2789.jpg) | SJ1, SJ2, JP2, R/RB/L/LB pads, empty header pads |
| [Bottom: JP2 and I2S pads](../images/board-bottom-jp2-i2s-pads-2801.jpg) | Close-up of the unpopulated header and JP2 |

## Parts

| Ref | Part | Basis |
|---|---|---|
| U2 | ES9018K2M DAC (28-QFN) | read: annotated photo |
| U4 | TPA6133A2 headphone amplifier | read: annotated photo and silkscreen |
| Y1 | 100 MHz oscillator | read: annotated photo |
| Y2 | TCXO footprint, looks empty | inferred: silkscreen "TCXO", no part visible |
| J1, J2 | White and red RCA sockets | read: silkscreen |
| R19, R20, R22, R23 | Four axial MELF resistors between U2 and the sockets | read: photo. Values unknown |
| C21, C22, C29, C30 | Plain ceramic chips beside the output resistors, not electrolytics | read: photo. Values unknown. Probably shunt or filter, not series coupling |
| R18, R21 | MELF resistors by the P6 pads, with different bands from R19 to R23 (red and dark brown visible) | read: photo. Values unknown. Probably the headphone-amp side |
| L1 | 6R8 inductor beside the black block | read: photo |
| Black block by L1 | Unknown. Earlier read as a MORNSUN B0505S-1W DC-DC converter; no text is readable in the new photos | unconfirmed |
| U1, U3, U5, U6, U7 | Small regulators and similar | inferred: SOT packages near the converter and header |
| SJ1, SJ2 | Open solder jumpers on the underside, top edge | read: photo. Function unknown |
| SJ4 | Solder jumper by the headphone socket (top side) | read: photo. Function unknown |
| RCA centre contacts | A bent wire from each socket's centre contact to a pad beside the resistor row; nothing else between | read: photos |
| Unpopulated header | Three round pads and one square pad on the underside | read: photo. Function unknown |
| P6 (AL, G, AR), JP2 | Jumper pad groups | read: silkscreen. Function unknown |
| R / RB, L / LB | Pads near the RCA sockets on the bottom | read: bottom photo. Function unknown |
| IR sensor, D2 | Infrared receiver and a power LED | read: photo |

## What the datasheets say about the output

- Each output pin (DACL, DACLB, DACR, DACRB) is a voltage source with a peak-to-peak range
  of 0.924 x AVCC, 3.05 V at 3.3 V, centred on AVCC/2 = 1.65 V, **in series with 806 ohm
  (11% tolerance)**. The chip is designed to drive a current-to-voltage stage into a virtual
  ground, not a high-impedance load directly.
- The output voltage range is GND < Vout < AVCC. The centred 3.05 V swing leaves only about
  0.125 V from each rail, so any shortfall in AVCC or a DC offset leaves no room.
- One pin alone, into a load much larger than 806 ohm, gives at most 3.05 Vp-p, 1.08 Vrms.
  Taking both pins of a channel as a difference gives 6.1 Vp-p, 2.16 Vrms.
- TPA6133A2: gain 1.597 V/V (about +4 dB), input impedance 36.6 kohm, inputs may not
  exceed 3 V, supply 2.5 to 5.5 V, 133 mW into 16 ohm at 3.6 V. At 3.3 V and 32 ohm the
  datasheet gives graphs only.

## Hypotheses (from the plan)

1. **RCA level. Partly rejected.** The four output resistors read 470 ohm, which is too low
   to set the level as an I/V resistor and too high to matter as a series resistor into a
   10 kohm or larger load (loss under about 1 dB). The level is then close to the chip's own
   output, as the datasheet says, but how the two pins of each channel are combined is
   unknown. Original text: ASR measured 2.3 V at 0 dBFS. One output pin cannot give that (1.08 Vrms
   at most), so the board must take both pins of each channel as a difference. The four
   MELF resistors R19 to R23 suggest two per channel. If so, the DAC's full-scale difference
   signal is going straight to the RCA sockets.
2. **Clipping.** Because each pin has a 806 ohm source and a hard GND-to-AVCC limit, an
   output that uses nearly the whole range at both pins has no margin. The clipping may be
   in the DAC pins. The ceramic chips C21, C22, C29 and C30 are probably not series
   coupling, so there may be no AC coupling at all.
3. **Headphone amp.** Taking its input from the same nodes through the P6 and SJ pads would
   make the headphone level depend on those pads. Unknown.
4. **Noise floor.** Weaker now: the part may not be that converter at all (unconfirmed).
   If the analogue rail comes from the isolated converter, its switching
   ripple could be the noise floor ASR saw. Per the
   [B-S-1W datasheet](https://datasheet.eeworld.com.cn/view/61578741.html), a B0505S-1W has 75 mVp-p
   typical ripple at about 100 kHz, and the manufacturer says to use it where "regulated and
   low ripple noise is not required". That is a guess until the rail is measured.

## Measurements wanted (about 45 minutes, board powered off unless stated)

Do these in order. Write the numbers into a message and I will add them to this page.

1. **Photos**, 12 MP or better, with the HAT lifted off the Pi: whole top; whole bottom;
   macro of R19 to R23 and C21 to C30; macro of U2 and its pins; macro of U4 and the jumper
   pads P6, SJ1, SJ2, SJ4; the colour bands on one resistor. Even light, then raking light.
2. **Resistance:** R19, R20, R22, R23 and the two or three parts nearest to each.
3. **Continuity** (meter on the beeper): each DAC output pin (U2 pins 9, 10, 13, 14) to its
   resistor pad, and the resistor pad to the RCA centre pin and to the RCA shell.
4. **Jumpers:** continuity across each of SJ1, SJ2, SJ4 and between the pads of P6.
5. **Live, read-only, Pi on:** DC volts on U2 pins 15 and 16 (AVCC_L, AVCC_R) and on the
   converter's output. Then I play a 1 kHz tone at stepped levels from the Pi and you read
   AC millivolts at an RCA socket.

## Measurement log

- 2026-12-02, board off, meter in place (all four, same day): R19, R20, R22 and R23 each read 0.47 kohm
  (470 ohm). Equal readings in place suggest no strong parallel path, but it is not a
  proof. Photos of both sides taken, but colour bands are not readable. 470 ohm is far
  too low for a plain I/V resistor with no virtual ground, so hypothesis 1 (resistors set
  the level) is rejected for now; they look like series resistors.

## Not yet known

Continuity (U2 pins 9, 10, 13, 14 to the resistors to the RCA centres), jumper states,
live voltages and AC level, and everything marked unknown above, the whole signal path between U2 and the RCA sockets and
between U2 and U4, and where the analogue supply comes from.
