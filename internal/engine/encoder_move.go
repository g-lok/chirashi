package engine

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
)

// Ableton Move drum-kit bundles (.ablpresetbundle) are ZIP archives holding a
// Preset.ablpreset JSON document, a BundleInfo.json manifest, and one WAV per
// pad under Samples/. Move exposes 16 pads mapped to MIDI notes 36..51 and
// plays 44.1 kHz, 16-bit PCM.
const (
	moveMaxPads      = 16
	moveFirstNote    = 36
	moveSampleRate   = 44100
	moveBitDepth     = 16
	moveHoldTailSecs = 0.1
	// Lock values observed on working Move track devices. They are present in
	// every known-good preset and are required by Move's Set schema.
	moveLockID           = 1001
	moveRackLockSeal     = -973461132
	moveDrumRackLockSeal = 830049224
)

type movePresetDoc struct {
	Schema     string         `json:"$schema"`
	Kind       string         `json:"kind"`
	Name       string         `json:"name"`
	LockID     int            `json:"lockId,omitempty"`
	LockSeal   int            `json:"lockSeal,omitempty"`
	Parameters map[string]any `json:"parameters"`
	Chains     []moveChain    `json:"chains"`
}

type moveChain struct {
	Name     string        `json:"name"`
	Color    int           `json:"color"`
	Devices  []moveDevice  `json:"devices"`
	Mixer    *moveMixer    `json:"mixer,omitempty"`
	DrumZone *moveDrumZone `json:"drumZoneSettings,omitempty"`
}

type moveDevice struct {
	PresetURI  any            `json:"presetUri"`
	Kind       string         `json:"kind"`
	Name       string         `json:"name"`
	LockID     int            `json:"lockId,omitempty"`
	LockSeal   int            `json:"lockSeal,omitempty"`
	Parameters map[string]any `json:"parameters"`
	DeviceData map[string]any `json:"deviceData,omitempty"`
	Chains     []moveChain    `json:"chains,omitempty"`
}

type moveMixer struct {
	Pan       float64 `json:"pan"`
	SoloCue   bool    `json:"solo-cue"`
	SpeakerOn bool    `json:"speakerOn"`
	Volume    float64 `json:"volume"`
	Sends     []any   `json:"sends"`
}

type moveDrumZone struct {
	ReceivingNote int `json:"receivingNote"`
	SendingNote   int `json:"sendingNote"`
	ChokeGroup    any `json:"chokeGroup"`
}

type moveBundleInfo struct {
	OriginalSampleURIs map[string]string `json:"originalSampleUris"`
}

// moveDrumCellParamsJSON is the 43-parameter default drumCell block observed
// in working Move bundles (device-preset schema 1.8.3). Voice_Envelope_Hold is
// replaced per pad with the slice duration plus a short tail.
const moveDrumCellParamsJSON = `{
  "Effect_EightBitFilterDecay": 5.0,
  "Effect_EightBitResamplingRate": 14080.0,
  "Effect_FmAmount": 0.0,
  "Effect_FmFrequency": 999.9998779296876,
  "Effect_LoopLength": 0.30000001192092896,
  "Effect_LoopOffset": 0.019999997690320015,
  "Effect_NoiseAmount": 0.0,
  "Effect_NoiseFrequency": 10000.0009765625,
  "Effect_On": false,
  "Effect_PitchEnvelopeAmount": 0.0,
  "Effect_PitchEnvelopeDecay": 0.29999998211860657,
  "Effect_PunchAmount": 0.0,
  "Effect_PunchTime": 0.12015999853610992,
  "Effect_RingModAmount": 0.0,
  "Effect_RingModFrequency": 999.9998168945312,
  "Effect_StretchFactor": 1.0,
  "Effect_StretchGrainSize": 0.09999999403953552,
  "Effect_SubOscAmount": 0.0,
  "Effect_SubOscFrequency": 65.39999389648438,
  "Effect_Type": "Stretch",
  "Enabled": true,
  "NotePitchBend": true,
  "Pan": 0.0,
  "Voice_Detune": 0.0,
  "Voice_Envelope_Attack": 9.999999747378752e-05,
  "Voice_Envelope_Decay": 1.0,
  "Voice_Envelope_Hold": 0.0,
  "Voice_Envelope_Mode": "A-H-D",
  "Voice_Filter_Frequency": 21999.990234375,
  "Voice_Filter_On": true,
  "Voice_Filter_PeakGain": 1.0,
  "Voice_Filter_Resonance": 0.0,
  "Voice_Filter_Type": "Lowpass",
  "Voice_Gain": 1.0,
  "Voice_ModulationAmount": 0.0,
  "Voice_ModulationSource": "Velocity",
  "Voice_ModulationTarget": "Filter",
  "Voice_PitchToEnvelopeModulation": true,
  "Voice_PlaybackLength": 1.0,
  "Voice_PlaybackStart": 0.0,
  "Voice_Transpose": 0,
  "Voice_VelocityToVolume": 0.3499999940395355,
  "Volume": 0.0
}`

func moveDrumCellParameters() map[string]any {
	var params map[string]any
	if err := json.Unmarshal([]byte(moveDrumCellParamsJSON), &params); err != nil {
		panic("engine: invalid move drumCell parameter template: " + err.Error())
	}
	return params
}

func moveMacros() map[string]any {
	return map[string]any{
		"Enabled": true,
		"Macro0":  0.0,
		"Macro1":  0.0,
		"Macro2":  0.0,
		"Macro3":  0.0,
		"Macro4":  0.0,
		"Macro5":  0.0,
		"Macro6":  0.0,
		"Macro7":  0.0,
	}
}

func moveEmptyMixer() *moveMixer {
	return &moveMixer{
		Pan:       0.0,
		SoloCue:   false,
		SpeakerOn: true,
		Volume:    0.0,
		Sends:     []any{},
	}
}

// ForceMoveSpec applies Ableton Move audio restrictions: 44.1 kHz, 16-bit PCM.
// Mono and stereo are both accepted by the device. User rate/bit-depth flags
// intentionally cannot override these values.
func ForceMoveSpec(extraction *SliceExtraction) error {
	if err := ForceSampleRate(extraction, moveSampleRate); err != nil {
		return err
	}
	ConvertBitDepth(extraction, moveBitDepth)
	return nil
}

// EncodeMoveBundle writes an Ableton Move drum kit:
//
//	Preset.ablpreset
//	BundleInfo.json
//	Samples/slice01.wav ... sliceNN.wav
//
// Each cue-delimited slice becomes one pad, mapped in order from MIDI note 36.
// Inputs larger than 16 slices must be split by the caller.
func EncodeMoveBundle(w io.Writer, extraction *SliceExtraction, kitName string) error {
	if extraction == nil || len(extraction.Interleaved) == 0 {
		return fmt.Errorf("cannot encode Move bundle: extraction data is empty")
	}

	slices := splitExtractionIntoSlices(extraction)
	if len(slices) == 0 {
		return fmt.Errorf("cannot encode Move bundle: no slices found")
	}
	if len(slices) > moveMaxPads {
		return fmt.Errorf("cannot encode Move bundle: %d slices exceeds Ableton Move limit of %d", len(slices), moveMaxPads)
	}

	kitName = strings.TrimSpace(kitName)
	if kitName == "" {
		kitName = "Move Kit"
	}

	sampleURIs := make([]string, len(slices))
	for i := range slices {
		sampleURIs[i] = fmt.Sprintf("Samples/slice%02d.wav", i+1)
	}

	preset := buildMovePreset(kitName, slices, sampleURIs)
	presetData, err := json.MarshalIndent(preset, "", "  ")
	if err != nil {
		return fmt.Errorf("move: marshal preset: %w", err)
	}

	bundleInfo := moveBundleInfo{OriginalSampleURIs: make(map[string]string, len(sampleURIs))}
	for i, uri := range sampleURIs {
		bundleInfo.OriginalSampleURIs[uri] = fmt.Sprintf("file:///chirashi/slice%02d.wav", i+1)
	}
	bundleData, err := json.MarshalIndent(bundleInfo, "", "  ")
	if err != nil {
		return fmt.Errorf("move: marshal bundle info: %w", err)
	}

	zw := zip.NewWriter(w)
	if err := writeZipEntry(zw, "Preset.ablpreset", presetData, zip.Deflate); err != nil {
		return err
	}
	if err := writeZipEntry(zw, "BundleInfo.json", bundleData, zip.Deflate); err != nil {
		return err
	}

	for i := range slices {
		slice := slices[i]
		slice.CuePoints = nil

		var wavBuf bytes.Buffer
		if err := EncodeWavContainer(&writeSeekBuffer{Buffer: &wavBuf}, &slice, moveBitDepth); err != nil {
			return fmt.Errorf("move: encode sample %s: %w", sampleURIs[i], err)
		}
		if err := writeZipEntry(zw, sampleURIs[i], wavBuf.Bytes(), zip.Store); err != nil {
			return err
		}
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("move: close bundle: %w", err)
	}
	return nil
}

func writeZipEntry(zw *zip.Writer, name string, data []byte, method uint16) error {
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return fmt.Errorf("move: create %s: %w", name, err)
	}
	if _, err := fw.Write(data); err != nil {
		return fmt.Errorf("move: write %s: %w", name, err)
	}
	return nil
}

func buildMovePreset(name string, slices []SliceExtraction, sampleURIs []string) movePresetDoc {
	pads := make([]moveChain, len(slices))
	for i := range slices {
		params := moveDrumCellParameters()
		params["Voice_Envelope_Hold"] = moveHoldSeconds(slices[i])

		pads[i] = moveChain{
			Name:  "",
			Color: 23,
			Devices: []moveDevice{{
				PresetURI:  nil,
				Kind:       "drumCell",
				Name:       "",
				Parameters: params,
				DeviceData: map[string]any{"sampleUri": sampleURIs[i]},
			}},
			Mixer: moveEmptyMixer(),
			DrumZone: &moveDrumZone{
				ReceivingNote: moveFirstNote + i,
				SendingNote:   60,
				ChokeGroup:    nil,
			},
		}
	}

	drumRack := moveDevice{
		PresetURI:  nil,
		Kind:       "drumRack",
		Name:       name,
		LockID:     moveLockID,
		LockSeal:   moveDrumRackLockSeal,
		Parameters: moveMacros(),
		Chains:     pads,
	}

	return movePresetDoc{
		Schema:     "http://tech.ableton.com/schema/song/1.8.3/devicePreset.json",
		Kind:       "instrumentRack",
		Name:       name,
		LockID:     moveLockID,
		LockSeal:   moveRackLockSeal,
		Parameters: moveMacros(),
		Chains: []moveChain{{
			Name:    "",
			Color:   23,
			Devices: []moveDevice{drumRack},
			Mixer:   moveEmptyMixer(),
		}},
	}
}

func moveHoldSeconds(slice SliceExtraction) float64 {
	frames := slice.TotalFrames
	if frames <= 0 && slice.Metadata.Channels > 0 {
		frames = len(slice.Interleaved) / slice.Metadata.Channels
	}
	rate := slice.Metadata.SampleRate
	if rate <= 0 {
		rate = moveSampleRate
	}
	hold := float64(frames)/float64(rate) + moveHoldTailSecs
	return math.Round(hold*1000) / 1000
}
