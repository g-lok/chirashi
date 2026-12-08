package engine

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Synthstrom Deluge kit constants. A kit is a single XML preset under KITS/.
// Sample references use SD-card paths beginning with SAMPLES/; the firmware
// also resolves a bare filename inside KITS/<kitName>/ as a fallback.
//
// The Deluge accepts 8/16/24/32-bit PCM and 32-bit float WAVs at 5-96 kHz,
// mono or stereo. chirashi forces 44.1 kHz/16-bit for predictable size and
// playback, matching the community kits used as references.
const (
	delugeMaxPads    = 128
	delugeSampleRate = 44100
	delugeBitDepth   = 16
	delugeNameLimit  = 64
	delugePadLimit   = 30
)

// ForceDelugeSpec applies Deluge audio restrictions: 44.1 kHz, 16-bit PCM.
// Mono and stereo are both accepted by the device. User rate/bit-depth flags
// intentionally cannot override these values.
func ForceDelugeSpec(extraction *SliceExtraction) error {
	if err := ForceSampleRate(extraction, delugeSampleRate); err != nil {
		return err
	}
	ConvertBitDepth(extraction, delugeBitDepth)
	return nil
}

// sanitizeDelugeKitName makes a name safe for a KITS/*.XML filename and a
// SAMPLES/<kit>/ folder. Deluge firmware stores long file names, but keeping
// names short and free of FAT-reserved characters avoids surprises.
func sanitizeDelugeKitName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "chirashi_kit"
	}
	return sanitizeName(name, delugeNameLimit)
}

func delugePadName(extraction *SliceExtraction, index int) string {
	label := ""
	if extraction != nil && index < len(extraction.CuePoints) {
		label = strings.TrimSpace(extraction.CuePoints[index].Label)
	}
	if label == "" {
		label = fmt.Sprintf("Slice %02d", index+1)
	}
	runes := []rune(label)
	if len(runes) > delugePadLimit {
		label = string(runes[:delugePadLimit])
	}
	return label
}

// EncodeDelugeKit writes a Synthstrom Deluge drum kit:
//
//	<parentDir>/KITS/<kitName>.XML
//	<parentDir>/SAMPLES/<kitName>/slice01.wav ... sliceNN.wav
//
// Each cue-delimited slice becomes one soundSource (pad) in kit order. The
// Deluge has 128 pads; inputs larger than delugeMaxPads must be split by the
// caller.
func EncodeDelugeKit(parentDir string, extraction *SliceExtraction, kitName string) error {
	if extraction == nil || len(extraction.Interleaved) == 0 {
		return fmt.Errorf("cannot encode Deluge kit: extraction data is empty")
	}

	slices := splitExtractionIntoSlices(extraction)
	if len(slices) == 0 {
		return fmt.Errorf("cannot encode Deluge kit: no slices found")
	}
	if len(slices) > delugeMaxPads {
		return fmt.Errorf("cannot encode Deluge kit: %d slices exceeds Deluge limit of %d",
			len(slices), delugeMaxPads)
	}

	kitName = sanitizeDelugeKitName(kitName)

	kitsDir := filepath.Join(parentDir, "KITS")
	samplesDir := filepath.Join(parentDir, "SAMPLES", kitName)
	if err := os.MkdirAll(kitsDir, 0o755); err != nil {
		return fmt.Errorf("deluge: create KITS directory: %w", err)
	}
	if err := os.MkdirAll(samplesDir, 0o755); err != nil {
		return fmt.Errorf("deluge: create SAMPLES directory: %w", err)
	}

	sampleRefs := make([]string, len(slices))
	for i := range slices {
		fileName := fmt.Sprintf("slice%02d.wav", i+1)
		sampleRefs[i] = "SAMPLES/" + kitName + "/" + fileName

		slice := slices[i]
		slice.Metadata.SampleRate = delugeSampleRate
		slice.Metadata.BitDepth = delugeBitDepth
		slice.CuePoints = nil

		f, err := os.Create(filepath.Join(samplesDir, fileName))
		if err != nil {
			return fmt.Errorf("deluge: create sample %s: %w", fileName, err)
		}
		if err := EncodeWavContainer(f, &slice, delugeBitDepth); err != nil {
			f.Close()
			return fmt.Errorf("deluge: encode sample %s: %w", fileName, err)
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("deluge: close sample %s: %w", fileName, err)
		}
	}

	doc := buildDelugeKitDocument(extraction, slices, kitName, sampleRefs)

	kitPath := filepath.Join(kitsDir, kitName+".XML")
	f, err := os.Create(kitPath)
	if err != nil {
		return fmt.Errorf("deluge: create kit: %w", err)
	}
	defer f.Close()

	if _, err := io.WriteString(f, xml.Header); err != nil {
		return fmt.Errorf("deluge: write XML header: %w", err)
	}
	enc := xml.NewEncoder(f)
	enc.Indent("", "\t")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("deluge: encode kit XML: %w", err)
	}
	if err := enc.Flush(); err != nil {
		return fmt.Errorf("deluge: flush kit XML: %w", err)
	}
	return nil
}

type delugeKitDocument struct {
	XMLName                    xml.Name           `xml:"kit"`
	FirmwareVersion            string             `xml:"firmwareVersion,attr"`
	EarliestCompatibleFirmware string             `xml:"earliestCompatibleFirmware,attr"`
	ModFXCurrentParam          string             `xml:"modFXCurrentParam,attr"`
	CurrentFilterType          string             `xml:"currentFilterType,attr"`
	ModFXType                  string             `xml:"modFXType,attr"`
	LPFMode                    string             `xml:"lpfMode,attr"`
	HPFMode                    string             `xml:"hpfMode,attr"`
	FilterRoute                string             `xml:"filterRoute,attr"`
	DefaultParams              delugeGlobalParams `xml:"defaultParams"`
	SoundSources               delugeSoundSources `xml:"soundSources"`
	SelectedDrumIndex          int                `xml:"selectedDrumIndex"`
}

type delugeGlobalParams struct {
	ReverbAmount string `xml:"reverbAmount,attr"`
	Volume       string `xml:"volume,attr"`
	Pan          string `xml:"pan,attr"`
}

type delugeSoundSources struct {
	Sounds []delugeSound `xml:"sound"`
}

type delugeSound struct {
	Name          string            `xml:"name,attr"`
	Polyphonic    string            `xml:"polyphonic,attr"`
	VoicePriority string            `xml:"voicePriority,attr"`
	Mode          string            `xml:"mode,attr"`
	ModFXType     string            `xml:"modFXType,attr"`
	LPFMode       string            `xml:"lpfMode,attr"`
	HPFMode       string            `xml:"hpfMode,attr"`
	FilterRoute   string            `xml:"filterRoute,attr"`
	Path          string            `xml:"path,attr"`
	MaxVoices     string            `xml:"maxVoices,attr"`
	Osc1          delugeOscillator  `xml:"osc1"`
	Osc2          delugeOscillator  `xml:"osc2"`
	DefaultParams delugeSoundParams `xml:"defaultParams"`
}

type delugeOscillator struct {
	Type              string     `xml:"type,attr"`
	LoopMode          string     `xml:"loopMode,attr"`
	Reversed          string     `xml:"reversed,attr"`
	TimeStretchEnable string     `xml:"timeStretchEnable,attr"`
	TimeStretchAmount string     `xml:"timeStretchAmount,attr"`
	FileName          string     `xml:"fileName,attr,omitempty"`
	Zone              delugeZone `xml:"zone"`
}

type delugeZone struct {
	StartSamplePos string `xml:"startSamplePos,attr"`
	EndSamplePos   string `xml:"endSamplePos,attr"`
}

type delugeSoundParams struct {
	OscAVolume   string         `xml:"oscAVolume,attr"`
	OscBVolume   string         `xml:"oscBVolume,attr"`
	NoiseVolume  string         `xml:"noiseVolume,attr"`
	Volume       string         `xml:"volume,attr"`
	Pan          string         `xml:"pan,attr"`
	LPFFrequency string         `xml:"lpfFrequency,attr"`
	LPFResonance string         `xml:"lpfResonance,attr"`
	HPFFrequency string         `xml:"hpfFrequency,attr"`
	HPFResonance string         `xml:"hpfResonance,attr"`
	Envelope1    delugeEnvelope `xml:"envelope1"`
	Envelope2    delugeEnvelope `xml:"envelope2"`
}

type delugeEnvelope struct {
	Attack  string `xml:"attack,attr"`
	Decay   string `xml:"decay,attr"`
	Sustain string `xml:"sustain,attr"`
	Release string `xml:"release,attr"`
}

func buildDelugeKitDocument(extraction *SliceExtraction, slices []SliceExtraction, kitName string, sampleRefs []string) delugeKitDocument {
	sounds := make([]delugeSound, len(slices))
	for i := range slices {
		frames := slices[i].TotalFrames
		if frames <= 0 {
			frames = 1
		}
		sounds[i] = delugeSound{
			Name:          delugePadName(extraction, i),
			Polyphonic:    "auto",
			VoicePriority: "1",
			Mode:          "subtractive",
			ModFXType:     "none",
			LPFMode:       "24dB",
			HPFMode:       "HPLadder",
			FilterRoute:   "H2L",
			Path:          "",
			MaxVoices:     "8",
			Osc1: delugeOscillator{
				Type:              "sample",
				LoopMode:          "1", // ONCE: a pad tap plays the whole slice
				Reversed:          "0",
				TimeStretchEnable: "0",
				TimeStretchAmount: "0",
				FileName:          sampleRefs[i],
				Zone: delugeZone{
					StartSamplePos: "0",
					EndSamplePos:   fmt.Sprintf("%d", frames),
				},
			},
			Osc2: delugeOscillator{
				Type:              "sample",
				LoopMode:          "0",
				Reversed:          "0",
				TimeStretchEnable: "0",
				TimeStretchAmount: "0",
				Zone: delugeZone{
					StartSamplePos: "0",
					EndSamplePos:   "0",
				},
			},
			DefaultParams: delugeSoundParams{
				OscAVolume:   "0x7FFFFFFF",
				OscBVolume:   "0x80000000",
				NoiseVolume:  "0x80000000",
				Volume:       "0x4CCCCCA8",
				Pan:          "0x00000000",
				LPFFrequency: "0x7FFFFFFF",
				LPFResonance: "0x80000000",
				HPFFrequency: "0x80000000",
				HPFResonance: "0x80000000",
				// Envelope 1 is the amplitude envelope. Default-kit values:
				// instant attack, short decay, near-full sustain, instant
				// release. ONCE loop mode keeps one-shots playing to the end.
				Envelope1: delugeEnvelope{
					Attack:  "0x80000000",
					Decay:   "0xE6666654",
					Sustain: "0x7FFFFFD2",
					Release: "0x80000000",
				},
				Envelope2: delugeEnvelope{
					Attack:  "0xE6666654",
					Decay:   "0xE6666654",
					Sustain: "0xFFFFFFE9",
					Release: "0xE6666654",
				},
			},
		}
	}

	return delugeKitDocument{
		FirmwareVersion:            "c1.3.0",
		EarliestCompatibleFirmware: "4.1.0-alpha",
		ModFXCurrentParam:          "feedback",
		CurrentFilterType:          "lpf",
		ModFXType:                  "none",
		LPFMode:                    "24dB",
		HPFMode:                    "HPLadder",
		FilterRoute:                "H2L",
		DefaultParams: delugeGlobalParams{
			ReverbAmount: "0x80000000",
			Volume:       "0x00000000",
			Pan:          "0x00000000",
		},
		SoundSources:      delugeSoundSources{Sounds: sounds},
		SelectedDrumIndex: 0,
	}
}
